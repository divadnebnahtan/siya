package traccar

import (
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"time"

	"github.com/divadnebnahtan/siya/backend/config"
	"github.com/gorilla/websocket"
)

func StreamLocations(client *Client, env config.Environment, done <-chan struct{}, updates chan<- LocationUpdate) {
	// TODO: Use context
	receive := func(update LocationUpdate) {
		select {
		case updates <- update:
		case <-done:
		}
	}

	for {
		err := client.StreamUpdates(env.TraccarEmail, env.TraccarPassword, done, receive)
		if err == nil {
			return
		}

		select {
		case <-done:
			return
		case updates <- LocationUpdate{Err: err}:
		}

		// one off
		timer := time.NewTimer(client.timing.SocketRetryInterval)

		// wait until shutdown or loop on timer end (next loop creates new timer)
		select {
		case <-done:
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (c *Client) StreamUpdates(email, password string, stop <-chan struct{}, callback func(LocationUpdate)) error {
	// login via HTTP to get a session cookie jar for handshake
	jar, err := c.openSession(email, password)
	if err != nil {
		return err
	}

	select {
	case <-stop:
		return nil
	default:
	}

	// handshake and upgrade to WS
	conn, err := c.dialSocket(jar)
	if err != nil {
		return err
	}
	defer conn.Close()

	done := make(chan struct{})
	// note defer is LIFO
	defer close(done)

	go c.keepAlive(conn, stop, done)

	// block while reading updates until readUpdates errors
	// (or when stop or ping fail closes conn)
	return c.readUpdates(conn, callback)
}

func (c *Client) openSession(email, password string) (http.CookieJar, error) {
	// Traccar links WS access to an auth session cookie set during /session
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}

	// shallow copy
	// reuses timeout etc
	// session cookies etc isolated
	login := *c.httpClient
	login.Jar = jar
	// do NOT follow redirects
	login.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	form := url.Values{"email": {email}, "password": {password}}
	response, err := login.PostForm(c.baseURL+"/session", form)
	if err != nil {
		return nil, fmt.Errorf("open Traccar session: %w", err)
	}

	// http.Client pulls connections from a pool so it doesn't have to TCP/TLS handshake each time
	// body must be read to completion then closed to put connection back into pool
	// closing w/o draining can make transport abandon connection instead of returning it to pool
	_, err = io.Copy(io.Discard, response.Body)
	response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("open Traccar session: %s", response.Status)
	}
	if err != nil {
		return nil, fmt.Errorf("read Traccar session response: %w", err)
	}

	return jar, nil
}

func (c *Client) dialSocket(jar http.CookieJar) (*websocket.Conn, error) {
	endpoint, err := url.Parse(c.baseURL + "/socket")
	if err != nil {
		return nil, fmt.Errorf("build Traccar socket URL: %w", err)
	}
	if endpoint.Scheme == "https" {
		endpoint.Scheme = "wss"
	} else {
		endpoint.Scheme = "ws"
	}

	// a dialer upgrades an HTTP connection into a WS one
	// jar lets it stay authenticated and whatnot
	dialer := websocket.Dialer{Jar: jar, Proxy: http.ProxyFromEnvironment, HandshakeTimeout: c.timing.SocketHandshakeTimeout}
	// dialer.Dial() runs the handshake
	conn, response, err := dialer.Dial(endpoint.String(), nil)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		return nil, fmt.Errorf("connect Traccar socket: %w", err)
	}
	return conn, nil
}

func (c *Client) keepAlive(conn *websocket.Conn, stop, done <-chan struct{}) {
	ticker := time.NewTicker(c.timing.SocketKeepAliveInterval)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case <-stop:
			conn.Close()
			return
		case <-ticker.C:
			// send a ping frame with a write deadline
			// usually due to clogged TCP send buffer, dead/stalled peer
			// only verifies write. pong handled in readUpdates()
			err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(c.timing.SocketWriteTimeout))
			if err != nil {
				conn.Close()
				return
			}
		}
	}
}

func (c *Client) readUpdates(conn *websocket.Conn, callback func(LocationUpdate)) error {
	// register callback whenever socket gets a pong
	// pushes read idle timeout forward
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(c.timing.SocketIdleTimeout))
	})

	// read JSON messages from socket until err
	for {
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
		callback(update)
	}
}
