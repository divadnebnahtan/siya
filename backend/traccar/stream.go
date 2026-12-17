package traccar

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/divadnebnahtan/siya/backend/config"
	"github.com/gorilla/websocket"
)

func StreamLocations(ctx context.Context, client *Client, env config.Environment, updates chan<- LocationUpdate) {
	receive := func(update LocationUpdate) {
		select {
		case updates <- update:
		case <-ctx.Done():
		}
	}

	for ctx.Err() == nil {
		err := client.StreamUpdates(ctx, env.TraccarEmail, env.TraccarPassword, receive)
		if err == nil || ctx.Err() != nil {
			return
		}

		select {
		case <-ctx.Done():
			return
		case updates <- LocationUpdate{Err: err}:
		}

		// one off
		timer := time.NewTimer(client.timing.SocketRetryInterval)

		// wait until shutdown or loop on timer end (next loop creates new timer)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (c *Client) StreamUpdates(ctx context.Context, email, password string, callback func(LocationUpdate)) error {
	// login via HTTP to get a session cookie jar for handshake
	jar, err := c.openSession(ctx, email, password)
	if err != nil {
		return err
	}

	// handshake and upgrade to WS
	conn, err := c.dialSocket(ctx, jar)
	if err != nil {
		return err
	}

	// creates child ctx from parent ctx
	// closing connection interrupts read/ping blocked in network I/O
	// context.WithCancelCause like WithCancel except close takes err input which can be read at context.Cause(ctx)
	ctx, cancel := context.WithCancelCause(ctx)
	// registers callback to run in new goroutine when ctx CANCELLED
	// returns stopClose function to unregister/stop callback if it hasnt run yet
	stopClose := context.AfterFunc(ctx, func() { conn.Close() })

	var worker sync.WaitGroup
	worker.Go(func() {
		err := c.keepAlive(ctx, conn)
		if err != nil {
			cancel(err)
		}
	})

	defer func() {
		// callback only runs on cancel so in non-cancel exit case, stop callback and close normally
		if stopClose() { // true if callback not running yet
			conn.Close()
		}
		cancel(nil)
		worker.Wait()
	}()

	err = c.readUpdates(ctx, conn, callback)

	cause := context.Cause(ctx)
	if cause != nil {
		return cause
	}
	return err
}

func (c *Client) openSession(ctx context.Context, email, password string) (http.CookieJar, error) {
	// Traccar links WS access to an auth session cookie set during /session
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("create Traccar session cookie jar: %w", err)
	}

	// shallow copy
	// reuses timeout etc
	// session cookies etc isolated
	login := *c.httpClient
	login.Jar = jar
	// do NOT follow redirects
	login.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	form := url.Values{"email": {email}, "password": {password}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/session", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build Traccar session request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	response, err := login.Do(request)
	if err != nil {
		return nil, fmt.Errorf("open Traccar session: %w", err)
	}

	// http.Client pulls connections from a pool so it doesn't have to TCP/TLS handshake each time
	// body must be read to completion then closed to put connection back into pool
	// closing w/o draining can make transport abandon connection instead of returning it to pool
	defer response.Body.Close()
	_, err = io.Copy(io.Discard, response.Body)

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("open Traccar session: %w", &HTTPError{StatusCode: response.StatusCode, Status: response.Status})
	}
	if err != nil {
		return nil, fmt.Errorf("read Traccar session response: %w", err)
	}

	return jar, nil
}

func (c *Client) dialSocket(ctx context.Context, jar http.CookieJar) (*websocket.Conn, error) {
	endpoint, err := url.Parse(c.baseURL + "/socket")
	if err != nil {
		return nil, fmt.Errorf("build Traccar socket URL: %w", err)
	}
	if endpoint.Scheme == "https" {
		endpoint.Scheme = "wss"
	} else {
		endpoint.Scheme = "ws"
	}

	// 1. open raw TCP pipe
	// 2. TLS handshake
	// 3. HTTP upgrade handshake
	// jar lets it stay authenticated and whatnot
	dialer := websocket.Dialer{Jar: jar, Proxy: http.ProxyFromEnvironment, HandshakeTimeout: c.timing.SocketHandshakeTimeout}

	// calling this later detaches the callback in context.AfterFunc
	var disarmClose func() bool

	// NetDialerContext is the callback to open raw TCP pipe
	// same but attaches shutdown to this connection
	// has to be done inside dialer because DialContext does steps 1-3 altogether
	dialer.NetDialContext = func(dialCtx context.Context, network, address string) (net.Conn, error) {
		var dial net.Dialer
		conn, err := dial.DialContext(dialCtx, network, address)
		if err == nil {
			disarmClose = context.AfterFunc(ctx, func() { conn.Close() })
		}
		return conn, err
	}

	conn, response, err := dialer.DialContext(ctx, endpoint.String(), nil)
	if disarmClose != nil {
		// after dialSocket returns, caller owns closing conn
		// otherwise the callback stays registered until ctx cancels, even though handshake is already over
		disarmClose()
	}

	if ctx.Err() != nil {
		if conn != nil {
			conn.Close()
		}
		err = ctx.Err()
	}

	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		return nil, fmt.Errorf("connect Traccar socket: %w", err)
	}

	return conn, nil
}

func (c *Client) keepAlive(ctx context.Context, conn *websocket.Conn) error {
	ticker := time.NewTicker(c.timing.SocketKeepAliveInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(c.timing.SocketWriteTimeout))
			if err != nil {
				return fmt.Errorf("ping Traccar socket: %w", err)
			}
		}
	}
}

func (c *Client) readUpdates(ctx context.Context, conn *websocket.Conn, callback func(LocationUpdate)) error {
	// register callback whenever socket gets a pong
	// pushes read idle timeout forward
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(c.timing.SocketIdleTimeout))
	})

	// read JSON messages from socket and pass into callback
	// until ctx
	for ctx.Err() == nil {
		err := conn.SetReadDeadline(time.Now().Add(c.timing.SocketIdleTimeout))
		if err != nil {
			return fmt.Errorf("set Traccar socket deadline: %w", err)
		}

		var update LocationUpdate
		// blocks until: message arrives, error occurs, idle timeout
		err = conn.ReadJSON(&update)
		if err != nil {
			// eg connection closed, timed out, or malformed JSON
			return fmt.Errorf("read Traccar socket: %w", err)
		}

		update.ReceivedAt = time.Now()
		if ctx.Err() == nil {
			callback(update)
		}
	}
	return ctx.Err()
}
