package traccar

import (
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
)

type SocketUpdate struct {
	Devices   []Device   `json:"devices"`
	Positions []Position `json:"positions"`
	Events    []Event    `json:"events"`
}

func (c *Client) StreamUpdates(email, password string, stop <-chan struct{}, receive func(SocketUpdate, time.Time)) error {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return err
	}

	login := *c.httpClient
	login.Jar = jar
	login.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	form := url.Values{"email": {email}, "password": {password}}
	response, err := login.PostForm(c.baseURL+"/session", form)
	if err != nil {
		return fmt.Errorf("open Traccar session: %w", err)
	}

	_, err = io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("open Traccar session: %s", response.Status)
	}
	if err != nil {
		return fmt.Errorf("read Traccar session response: %w", err)
	}

	select {
	case <-stop:
		return nil
	default:
	}

	endpoint, err := url.Parse(c.baseURL + "/socket")
	if err != nil {
		return fmt.Errorf("build Traccar socket URL: %w", err)
	}
	if endpoint.Scheme == "https" {
		endpoint.Scheme = "wss"
	} else {
		endpoint.Scheme = "ws"
	}

	dialer := websocket.Dialer{Jar: jar, Proxy: http.ProxyFromEnvironment, HandshakeTimeout: 5 * time.Second}
	conn, response, err := dialer.Dial(endpoint.String(), nil)
	if err != nil {
		if response != nil {
			response.Body.Close()
		}
		return fmt.Errorf("connect Traccar socket: %w", err)
	}
	defer conn.Close()

	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-done:
				return
			case <-stop:
				conn.Close()
				return
			case <-ticker.C:
				if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
					conn.Close()
					return
				}
			}
		}
	}()

	const idleTimeout = 60 * time.Second
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(idleTimeout))
	})

	for {
		if err := conn.SetReadDeadline(time.Now().Add(idleTimeout)); err != nil {
			return fmt.Errorf("set Traccar socket deadline: %w", err)
		}

		var update SocketUpdate
		if err := conn.ReadJSON(&update); err != nil {
			return fmt.Errorf("read Traccar socket: %w", err)
		}

		receivedAt := time.Now()
		convertPositionSpeeds(update.Positions)
		receive(update, receivedAt)
	}
}
