package control

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
)

const testToken = "mxr_0123456789ab_verysecret"

var testHello = Hello{
	Version:          "0.1.0",
	ProtocolVersions: []int{1},
	Capabilities: Capabilities{
		PanelTypes:          []string{"hub75"},
		SceneSchemaVersions: []int{1},
		SceneNodes:          []string{"text"},
		MaxDevices:          32,
		MaxPixelsPerDevice:  65536,
	},
	Endpoints: []string{"ws://127.0.0.1:8889"},
}

func example(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "protocol", "control", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type logs struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (l *logs) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buffer.Write(p)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buffer.String()
}

// harness runs a client against a fake platform, inside a synctest bubble.
type harness struct {
	*testing.T
	client  *Client
	logs    *logs
	applied chan *registry.Registry
	contact atomic.Int32
	dials   chan time.Time
	result  chan error
	stop    context.CancelFunc
}

// start gives each accepted connection to platform, with the message it began with.
func start(t *testing.T, platform func(conn *websocket.Conn, hello []byte)) *harness {
	t.Helper()
	return startHandler(t, func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		if _, hello, err := conn.Read(context.Background()); err == nil {
			platform(conn, hello)
		}
	})
}

func startHandler(t *testing.T, handler http.HandlerFunc) *harness {
	t.Helper()
	h := &harness{
		T:       t,
		logs:    new(logs),
		applied: make(chan *registry.Registry, 100),
		dials:   make(chan time.Time, 100),
		result:  make(chan error, 1),
	}
	server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.dials <- time.Now()
		if r.URL.Path != Path || r.Header.Get("Authorization") != "Bearer "+testToken {
			t.Errorf("request to %s, authorization %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		handler(w, r)
	}))
	h.client = &Client{
		URL:       "ws://platform.example.com" + Path,
		Token:     testToken,
		Hello:     testHello,
		Apply:     func(r *registry.Registry) { h.applied <- r },
		Contact:   func() { h.contact.Add(1) },
		Log:       slog.New(slog.NewTextHandler(h.logs, nil)),
		Transport: server.Client().Transport,
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.stop = cancel
	go func() { h.result <- h.client.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		synctest.Wait()
		if strings.Contains(h.logs.String(), "verysecret") {
			t.Error("the token was logged")
		}
	})
	return h
}

func send(t *testing.T, conn *websocket.Conn, data []byte) {
	t.Helper()
	if err := conn.Write(context.Background(), websocket.MessageText, data); err != nil {
		t.Error(err)
	}
}

// hold keeps a connection open, answering pings, until the client leaves.
func hold(conn *websocket.Conn) { conn.Read(context.Background()) }

func TestHello(t *testing.T) {
	data, err := encodeHello(testHello)
	if err != nil {
		t.Fatal(err)
	}
	var got, want map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(example(t, "renderer_hello.json"), &want); err != nil {
		t.Fatal(err)
	}
	if got["id"] == "" || got["id"] == want["id"] {
		t.Errorf("id = %v", got["id"])
	}
	delete(got, "id")
	delete(want, "id")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("hello = %v\nwant    %v", got, want)
	}
}

func TestSync(t *testing.T) {
	full := example(t, "sync_full.json")

	for _, test := range []struct {
		name, message, log string
	}{
		{"89-2 an unknown version", strings.Replace(string(full), `"v": 1`, `"v": 2`, 1), "unknown envelope version 2"},
		{"89-2 an unknown version of another shape", `{"v":2,"type":5}`, "unknown envelope version 2"},
		{"89-2 an unknown type", strings.Replace(string(full), "sync.full", "sync.delta", 1), "unknown type"},
		{"89-2 no version", strings.Replace(string(full), `"v": 1,`, "", 1), "v is required"},
		{"89-2 no identifier", `{"v":1,"type":"sync.full","payload":{"scenes":[],"devices":[]}}`, "required"},
		{"89-2 not JSON", "hello", "not an envelope"},
		{"89-6 a missing scene", `{"v":1,"type":"sync.full","id":"a","payload":{"scenes":[],"devices":[{"device_id":"d",` +
			`"token_prefix":"p","token_hash":"h","width":1,"height":1,"brightness":1,"offline_grace":null,"scene_id":"gone"}]}}`, "registry rejected"},
	} {
		t.Run(test.name+" is ignored and logged, the connection stays open", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := start(t, func(conn *websocket.Conn, _ []byte) {
					send(t, conn, []byte(test.message))
					time.Sleep(time.Second)
					send(t, conn, full)
					hold(conn)
				})
				time.Sleep(time.Second / 2)
				synctest.Wait()
				if len(h.applied) != 0 {
					t.Fatal("applied")
				}
				if !strings.Contains(h.logs.String(), test.log) {
					t.Errorf("logs without %q: %s", test.log, h.logs)
				}
				time.Sleep(time.Second)
				synctest.Wait()
				if len(h.applied) != 1 || len(h.dials) != 1 {
					t.Errorf("%d registries on %d connections, want 1 on 1", len(h.applied), len(h.dials))
				}
			})
		})
	}

	t.Run("a registry far above the default limit of the library is read", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			large := strings.Replace(string(full), `"nodes": []`, `"nodes": ["`+strings.Repeat("x", 4<<20)+`"]`, 1)
			h := start(t, func(conn *websocket.Conn, _ []byte) {
				send(t, conn, []byte(large))
				hold(conn)
			})
			synctest.Wait()
			if len(h.applied) != 1 {
				t.Errorf("not applied: %.500s", h.logs)
			}
		})
	})
}

func TestContact(t *testing.T) {
	full := example(t, "sync_full.json")
	invalid := []byte(strings.Replace(string(full), `"brightness": 255`, `"brightness": 256`, 1))
	for _, test := range []struct {
		name     string
		messages [][]byte
		want     int32
	}{
		{"32-5 each answered ping is a contact once the registry is applied", [][]byte{full}, 10},
		{"32-5 a connection without a registry is not", nil, 0},
		{"32-5 nor is one whose last registry was rejected", [][]byte{full, invalid}, 0},
		{"32-5 a valid registry makes up for a rejected one", [][]byte{invalid, full}, 10},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := start(t, func(conn *websocket.Conn, _ []byte) {
					for _, message := range test.messages {
						send(t, conn, message)
					}
					hold(conn)
				})
				time.Sleep(10*pingInterval + time.Second)
				synctest.Wait()
				if got := h.contact.Load(); got != test.want {
					t.Errorf("%d contacts, want %d", got, test.want)
				}
			})
		})
	}

	t.Run("32-5 a link that no longer answers is not a contact", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := start(t, func(conn *websocket.Conn, _ []byte) {
				send(t, conn, full)
				time.Sleep(5 * time.Minute) // Without a read, no ping is answered.
			})
			time.Sleep(4 * time.Minute)
			if got := h.contact.Load(); got != 0 {
				t.Errorf("%d contacts", got)
			}
			h.stop()
			time.Sleep(10 * time.Minute)
		})
	})
}

func TestRetryDelay(t *testing.T) {
	t.Run("89-7 the delay doubles up to 30 seconds", func(t *testing.T) {
		for attempt, want := range []time.Duration{1, 2, 4, 8, 16, 24, 24, 24} {
			want *= time.Second
			if got := retryDelay(attempt, 0); got != want {
				t.Errorf("attempt %d: %v, want %v", attempt, got, want)
			}
			if got := retryDelay(attempt, 0.999); got <= want || got > 30*time.Second {
				t.Errorf("attempt %d: %v at most", attempt, got)
			}
		}
		if got := retryDelay(1<<40, 0.999); got > 30*time.Second {
			t.Errorf("after a very long outage: %v", got)
		}
	})
}

func TestReconnection(t *testing.T) {
	t.Run("89-7 the delays grow, and start over after a registry", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			attempts := 0
			h := startHandler(t, func(w http.ResponseWriter, r *http.Request) {
				attempts++
				if attempts != 6 {
					http.Error(w, "stopping", http.StatusServiceUnavailable)
					return
				}
				conn, err := websocket.Accept(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				conn.Read(context.Background())
				send(t, conn, example(t, "sync_full.json"))
				conn.Close(websocket.StatusGoingAway, "")
			})
			previous := <-h.dials
			for i, base := range []time.Duration{1, 2, 4, 8, 16, 1, 2} {
				base *= time.Second
				next := <-h.dials
				if delay := next.Sub(previous); delay < base || delay > base*5/4 {
					t.Errorf("delay %d = %v, want %v to %v", i, delay, base, base*5/4)
				}
				previous = next
			}
		})
	})

	t.Run("89-7 a connection without a registry does not reset the delay", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := start(t, func(conn *websocket.Conn, _ []byte) {
				conn.Close(websocket.StatusInternalError, "")
			})
			first := <-h.dials
			<-h.dials
			<-h.dials
			if elapsed := (<-h.dials).Sub(first); elapsed < 7*time.Second {
				t.Errorf("4 attempts in %v", elapsed)
			}
		})
	})

	t.Run("89-7 a silently dead link is replaced", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := start(t, func(conn *websocket.Conn, _ []byte) {
				send(t, conn, example(t, "sync_full.json"))
				// Without a read, no ping is answered.
				time.Sleep(5 * time.Minute)
			})
			first := <-h.dials
			if elapsed := (<-h.dials).Sub(first); elapsed < pingInterval || elapsed > time.Minute {
				t.Errorf("replaced after %v", elapsed)
			}
			h.stop()
			time.Sleep(10 * time.Minute)
		})
	})

	t.Run("a live link is kept", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := start(t, func(conn *websocket.Conn, _ []byte) { hold(conn) })
			time.Sleep(time.Hour)
			if len(h.dials) != 1 {
				t.Errorf("%d connections", len(h.dials))
			}
		})
	})
}

func TestFinalRefusals(t *testing.T) {
	expect := func(t *testing.T, h *harness, cause string, superseded bool) {
		t.Helper()
		err := <-h.result
		refused, ok := errors.AsType[*Refused](err)
		if !ok || !strings.Contains(err.Error(), cause) {
			t.Fatalf("error = %v, want a refusal naming %q", err, cause)
		}
		if refused.Superseded != superseded {
			t.Errorf("superseded = %t", refused.Superseded)
		}
		time.Sleep(time.Hour)
		if len(h.dials) != 1 {
			t.Errorf("%d attempts", len(h.dials))
		}
	}

	t.Run("89-7 HTTP 401 stops the attempts", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := startHandler(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
			expect(t, h, "401", false)
		})
	})
	for _, code := range []websocket.StatusCode{4000, 4001, 4003} {
		t.Run(fmt.Sprintf("89-7 close code %d stops the attempts", code), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := start(t, func(conn *websocket.Conn, _ []byte) { conn.Close(code, "the reason given") })
				expect(t, h, fmt.Sprintf("the reason given (close code %d)", code), code == 4001)
			})
		})
	}
}

func TestSupersededWhileStopping(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stopping := make(chan struct{})
		h := start(t, func(conn *websocket.Conn, _ []byte) {
			<-stopping
			conn.Close(4001, "superseded")
		})
		synctest.Wait()
		h.stop()
		close(stopping)
		if refused, ok := errors.AsType[*Refused](<-h.result); !ok || !refused.Superseded {
			t.Errorf("refusal = %+v, want superseded", refused)
		}
	})
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHandler(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://elsewhere.example.com"+Path, http.StatusTemporaryRedirect)
		})
		time.Sleep(time.Second / 2)
		if len(h.dials) != 1 {
			t.Errorf("%d requests: the token was sent elsewhere", len(h.dials))
		}
	})
}

// A bubble only ends once each goroutine it started has.
func TestStop(t *testing.T) {
	t.Run("the platform is told, and nothing is left running", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			status := make(chan websocket.StatusCode, 1)
			h := start(t, func(conn *websocket.Conn, _ []byte) {
				_, _, err := conn.Read(context.Background())
				status <- websocket.CloseStatus(err)
			})
			synctest.Wait()
			h.stop()
			if err := <-h.result; err != nil {
				t.Error(err)
			}
			if got := <-status; got != websocket.StatusGoingAway {
				t.Errorf("close status %d", got)
			}
		})
	})

	t.Run("a platform that does not answer does not hold the renderer back", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := start(t, func(*websocket.Conn, []byte) { time.Sleep(time.Minute) })
			synctest.Wait()
			h.stop()
			stopped := time.Now()
			if err := <-h.result; err != nil {
				t.Error(err)
			}
			if elapsed := time.Since(stopped); elapsed > closeTimeout {
				t.Errorf("stopped after %v", elapsed)
			}
			time.Sleep(time.Minute)
		})
	})

	t.Run("while waiting to retry", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			h := startHandler(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
			time.Sleep(time.Minute)
			h.stop()
			if err := <-h.result; err != nil {
				t.Error(err)
			}
		})
	})
}
