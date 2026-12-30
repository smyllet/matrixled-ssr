package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/smyllet/matrixled-ssr/renderer/internal/control"
	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
)

type logBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

// startRenderer runs the whole program. stop asks it to end, as a signal does.
func startRenderer(t *testing.T, platform, stateFile string) (result <-chan error, stop func(), logs *logBuffer) {
	t.Helper()
	ctx, cancel := context.WithCancelCause(context.Background())
	logs = &logBuffer{}
	done := make(chan error, 1)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		done <- run(ctx, environment(map[string]string{
			platformURLEnv: platform,
			listenAddrEnv:  "127.0.0.1:0",
			stateFileEnv:   stateFile,
		}), slog.New(slog.NewTextHandler(logs, nil)))
	}()
	stop = func() { cancel(errors.New("terminated signal received")) }
	t.Cleanup(func() {
		stop()
		<-ended // It writes in a directory about to be removed.
		if strings.Contains(logs.String(), "verysecret") || strings.Contains(logs.String(), "$scrypt") {
			t.Errorf("a token or a hash was logged: %s", logs)
		}
	})
	return done, stop, logs
}

func waitFor[T any](t *testing.T, what string, c <-chan T) T {
	t.Helper()
	select {
	case value := <-c:
		return value
	case <-time.After(20 * time.Second):
		t.Fatalf("no %s", what)
		panic("unreachable")
	}
}

func TestRun(t *testing.T) {
	sync, err := os.ReadFile(filepath.Join("..", "..", "..", "protocol", "control", "sync_full.json"))
	if err != nil {
		t.Fatal(err)
	}

	t.Run("89-2 89-7 89-8 a device is served from the registry, and stays so once the platform refuses the renderer", func(t *testing.T) {
		endpoints, hellos := make(chan string, 1), make(chan control.Hello, 1)
		revoke, revoked := make(chan struct{}), make(chan struct{})
		platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != control.Path || r.Header.Get("Authorization") != "Bearer "+testToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer conn.CloseNow()
			_, data, err := conn.Read(r.Context())
			var hello struct{ Payload control.Hello }
			if err != nil || json.Unmarshal(data, &hello) != nil || len(hello.Payload.Endpoints) != 1 {
				t.Errorf("hello = %s, %v", data, err)
				return
			}
			conn.Write(r.Context(), websocket.MessageText, sync)
			hellos <- hello.Payload
			endpoints <- hello.Payload.Endpoints[0]
			<-revoke
			conn.Close(4003, "")
			close(revoked)
		}))
		defer platform.Close()
		result, stop, logs := startRenderer(t, platform.URL, newStatePath(t))
		endpoint := waitFor(t, "renderer.hello", endpoints)

		declared := control.Hello{
			Version:          version,
			ProtocolVersions: []int{1},
			Capabilities: control.Capabilities{
				PanelTypes:          []string{"hub75"},
				SceneSchemaVersions: []int{1},
				SceneNodes:          []string{"text"},
				MaxDevices:          32,
				MaxPixelsPerDevice:  65536,
			},
			Endpoints: []string{endpoint},
		}
		if got := <-hellos; !reflect.DeepEqual(got, declared) {
			t.Errorf("89-2 renderer.hello = %+v, want %+v", got, declared)
		}

		// The registry may still be on its way: devices get a 503 until then.
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		conn, _, err := websocket.Dial(ctx, endpoint, nil)
		for err != nil && ctx.Err() == nil {
			time.Sleep(5 * time.Millisecond)
			conn, _, err = websocket.Dial(ctx, endpoint, nil)
		}
		if err != nil {
			t.Fatal(err)
		}
		defer conn.CloseNow()
		conn.SetReadLimit(-1)
		hello := protocol.DeviceHello{Width: 128, Height: 64, Token: "mxd_0123456789ab_" + strings.Repeat("a1", 32)}
		if err := conn.Write(ctx, websocket.MessageBinary, hello.Encode()); err != nil {
			t.Fatal(err)
		}
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		want := protocol.Config{Width: 128, Height: 64, Brightness: 128, TargetFPS: 15, StatusIntervalS: 10}
		if got, err := protocol.DecodeConfig(data); err != nil || got != want {
			t.Fatalf("CONFIG = %+v, %v", got, err)
		}

		close(revoke)
		waitFor(t, "close of the control connection", revoked)
		for i := range 5 {
			_, data, err := conn.Read(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if i == 0 {
				_, err = protocol.DecodeFullFrame(data, 128, 64)
			} else {
				_, err = protocol.DecodeDeltaFrame(data, 128, 64)
			}
			if err != nil {
				t.Fatal(err)
			}
		}

		stop()
		for err == nil {
			_, _, err = conn.Read(ctx)
		}
		if websocket.CloseStatus(err) != websocket.StatusGoingAway {
			t.Errorf("end of the device connection: %v", err)
		}
		if err := waitFor(t, "end of the renderer", result); err != nil {
			t.Error(err)
		}
		if !strings.Contains(logs.String(), "the token was revoked") {
			t.Errorf("the cause is not logged: %s", logs)
		}
	})

	t.Run("109-3 a device is accepted on the path a reverse proxy routes to the renderer", func(t *testing.T) {
		endpoints := make(chan string, 1)
		platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer conn.CloseNow()
			_, data, err := conn.Read(r.Context())
			var hello struct{ Payload control.Hello }
			if err != nil || json.Unmarshal(data, &hello) != nil || len(hello.Payload.Endpoints) != 1 {
				t.Errorf("hello = %s, %v", data, err)
				return
			}
			conn.Write(r.Context(), websocket.MessageText, sync)
			endpoints <- hello.Payload.Endpoints[0]
			conn.Read(r.Context())
		}))
		defer platform.Close()
		_, stop, _ := startRenderer(t, platform.URL, newStatePath(t))
		defer stop()
		endpoint := waitFor(t, "renderer.hello", endpoints) + "device-stream"

		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		for {
			conn, response, err := websocket.Dial(ctx, endpoint, nil)
			if err == nil {
				conn.CloseNow()
				return
			}
			// No registry yet, see above. Anything else is final.
			if response == nil || response.StatusCode != http.StatusServiceUnavailable {
				t.Fatal(err)
			}
			time.Sleep(5 * time.Millisecond)
		}
	})

	t.Run("89-7 a refused renderer that never had a registry exits with the cause", func(t *testing.T) {
		platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer platform.Close()
		result, _, _ := startRenderer(t, platform.URL, newStatePath(t))
		if err := waitFor(t, "end of the renderer", result); err == nil || !strings.Contains(err.Error(), "401") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("a signal while the platform is unreachable is not a failure", func(t *testing.T) {
		platform := httptest.NewServer(http.NotFoundHandler())
		platform.Close()
		result, stop, _ := startRenderer(t, platform.URL, newStatePath(t))
		stop()
		if err := waitFor(t, "end of the renderer", result); err != nil {
			t.Error(err)
		}
	})

	t.Run("an invalid configuration is refused", func(t *testing.T) {
		err := run(t.Context(), environment(map[string]string{tokenEnv: ""}), slog.New(slog.DiscardHandler))
		if err == nil || !strings.Contains(err.Error(), tokenEnv) {
			t.Errorf("error = %v", err)
		}
	})
}
