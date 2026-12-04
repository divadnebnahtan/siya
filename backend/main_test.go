package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/divadnebnahtan/siya/backend/state"
	"github.com/gorilla/websocket"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		name, positions string
		failFirst       bool
	}{
		{name: "success", positions: `[
			{"id":9,"deviceId":7,"fixTime":"2026-01-02T00:00:00Z","speed":10,"attributes":{"motion":false}},
			{"id":8,"deviceId":7,"fixTime":"2026-01-01T00:00:00Z","speed":5},
			{"id":10,"deviceId":99}
		]`},
		{name: "recovers after invalid positions", positions: `[{"id":9,"deviceId":7,"fixTime":"2026-01-02T00:00:00Z","speed":10,"attributes":{"motion":false}}]`, failFirst: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			err := os.WriteFile(".env", nil, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			var positionRequests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.RawQuery != "" {
					t.Errorf("unexpected query: %q", r.URL.RawQuery)
				}
				var body string
				switch r.URL.Path {
				case "/api/session":
					http.NotFound(w, r)
					return
				case "/api/devices":
					body = `[{"id":8,"name":"No fix"},{"id":7,"name":"test"}]`
				case "/api/positions":
					body = tc.positions
					if positionRequests.Add(1) == 1 && tc.failFirst {
						body = "["
					}
				default:
					t.Errorf("unexpected route: %s", r.URL.Path)
					http.NotFound(w, r)
					return
				}

				_, err := fmt.Fprint(w, body)
				if err != nil {
					t.Errorf("write response: %v", err)
				}
			}))
			defer server.Close()
			t.Setenv("TRACCAR_BASE_URL", server.URL+"/api")
			t.Setenv("TRACCAR_EMAIL", "user@example.com")
			t.Setenv("TRACCAR_PASSWORD", "password")

			stop := make(chan os.Signal, 1)
			timeout := time.AfterFunc(5*time.Second, func() {
				select {
				case stop <- os.Interrupt:
				default:
				}
			})
			defer timeout.Stop()
			out := &snapshotOutput{stop: stop, limit: 2}
			var diagnostics bytes.Buffer

			err = run(stop, out, &diagnostics, time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}
			if out.writes != 2 {
				t.Fatalf("got %d snapshots, want 2; diagnostics: %s", out.writes, &diagnostics)
			}
			wantRequests := int32(2)
			if tc.failFirst {
				wantRequests++
			}

			got := positionRequests.Load()
			if got != wantRequests {
				t.Fatalf("got %d position requests, want %d", got, wantRequests)
			}
			if strings.Contains(diagnostics.String(), "decode Traccar GET /positions") != tc.failFirst {
				t.Fatalf("unexpected diagnostics: %s", &diagnostics)
			}
			data := out.Bytes()
			var locations []state.Location

			err = json.NewDecoder(bytes.NewReader(data)).Decode(&locations)
			if err != nil {
				t.Fatal(err)
			}
			if len(locations) != 2 || locations[0].ID != 7 || locations[0].Name != "test" ||
				locations[0].Source != "traccar" || locations[1].ID != 8 || locations[1].Position != nil {
				t.Fatalf("unexpected snapshot: %s", data)
			}
			position := locations[0].Position
			if position == nil || position.Speed != 18.52 || position.Motion == nil ||
				*position.Motion || position.ReceivedAt.IsZero() {
				t.Fatalf("unexpected position: %s", data)
			}
		})
	}
}

type snapshotOutput struct {
	bytes.Buffer
	stop   chan<- os.Signal
	writes int
	limit  int
}

func (o *snapshotOutput) Write(data []byte) (int, error) {
	n, err := o.Buffer.Write(data)
	o.writes++
	if o.writes == o.limit {
		select {
		case o.stop <- os.Interrupt:
		default:
		}
	}
	return n, err
}

func TestRunStreamsUpdatesBeforeNextRESTPoll(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", nil, 0o600); err != nil {
		t.Fatal(err)
	}

	var requests atomic.Int32
	upgrade := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/devices":
			fmt.Fprint(w, `[{"id":7,"name":"Tracker"}]`)
		case "/api/positions":
			requests.Add(1)
			fmt.Fprint(w, `[]`)
		case "/api/session":
			if r.Method != http.MethodPost || r.FormValue("email") != "user@example.com" || r.FormValue("password") != "password" {
				t.Error("unexpected session login")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "JSESSIONID", Value: "test-session", Path: "/"})
			fmt.Fprint(w, `{}`)
		case "/api/socket":
			cookie, err := r.Cookie("JSESSIONID")
			if err != nil || cookie.Value != "test-session" {
				t.Error("missing Traccar session cookie")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			conn, err := upgrade.Upgrade(w, r, nil)
			if err != nil {
				t.Errorf("upgrade WebSocket: %v", err)
				return
			}
			defer conn.Close()
			for _, frame := range []string{
				`{}`,
				`{"positions":[{"deviceId":7,"fixTime":"2026-01-02T00:00:00Z","latitude":1,"speed":10}]}`,
				`{"devices":[{"id":7,"name":"Renamed"}],"positions":[{"deviceId":7,"fixTime":"2026-01-02T00:00:01Z","latitude":2,"speed":20}]}`,
			} {
				if err := conn.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
					t.Errorf("write WebSocket frame: %v", err)
					return
				}
			}
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			conn.ReadMessage()
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("TRACCAR_BASE_URL", server.URL+"/api")
	t.Setenv("TRACCAR_EMAIL", "user@example.com")
	t.Setenv("TRACCAR_PASSWORD", "password")

	stop := make(chan os.Signal, 1)
	timeout := time.AfterFunc(5*time.Second, func() {
		select {
		case stop <- os.Interrupt:
		default:
		}
	})
	defer timeout.Stop()
	out := &snapshotOutput{stop: stop, limit: 3}
	var diagnostics bytes.Buffer
	if err := run(stop, out, &diagnostics, time.Hour); err != nil {
		t.Fatal(err)
	}
	if out.writes != 3 || requests.Load() != 1 {
		t.Fatalf("got %d snapshots and %d REST position requests; diagnostics: %s", out.writes, requests.Load(), &diagnostics)
	}
	decoder := json.NewDecoder(bytes.NewReader(out.Bytes()))
	for i, wantName := range []string{"Tracker", "Tracker", "Renamed"} {
		var locations []state.Location
		if err := decoder.Decode(&locations); err != nil {
			t.Fatal(err)
		}
		if len(locations) != 1 || locations[0].Name != wantName {
			t.Fatalf("snapshot %d: unexpected locations: %+v", i, locations)
		}
		if i == 0 {
			continue
		}
		position := locations[0].Position
		if position == nil || position.Latitude != float64(i) || position.Speed != float64(i)*18.52 {
			t.Fatalf("snapshot %d: unexpected position: %+v", i, position)
		}
	}
}
