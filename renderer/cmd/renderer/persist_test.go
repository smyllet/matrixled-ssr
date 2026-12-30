package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"github.com/smyllet/matrixled-ssr/renderer/internal/device"
	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
	"github.com/smyllet/matrixled-ssr/renderer/internal/state"
)

func newStatePath(t *testing.T) string { return filepath.Join(t.TempDir(), "state.json") }

func (b *logBuffer) waitFor(t *testing.T, text string) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !strings.Contains(b.String(), text); {
		if time.Now().After(deadline) {
			t.Fatalf("no %q in the logs: %s", text, b)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return
		} else if time.Now().After(deadline) {
			t.Fatal("the registry is not saved before the end")
		}
	}
}

// firstAnswer connects as a device to a renderer whose platform may be down.
func firstAnswer(t *testing.T, logs *logBuffer, token string) []byte {
	t.Helper()
	const pattern = `endpoints=\[(ws://[^\]]+)\]`
	logs.waitFor(t, "endpoints=")
	endpoint := regexp.MustCompile(pattern).FindStringSubmatch(logs.String())
	if endpoint == nil {
		t.Fatalf("no endpoint in the logs: %s", logs)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, endpoint[1], nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	hello := protocol.DeviceHello{Width: 128, Height: 64, Token: token}
	if err := conn.Write(ctx, websocket.MessageBinary, hello.Encode()); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func expectRefused(t *testing.T, data []byte) {
	t.Helper()
	if got, err := protocol.DecodeError(data); err != nil || got.Code != protocol.CodeAuthRefused {
		t.Errorf("ERROR = %+v, %v, want 0x04", got, err)
	}
}

// syncingPlatform sends the shared example to each renderer.
func syncingPlatform(t *testing.T) *httptest.Server {
	t.Helper()
	return platformSyncingThen(t, func(conn *websocket.Conn) {
		conn.Read(context.Background()) // Until the renderer leaves.
	})
}

func platformSyncingThen(t *testing.T, then func(*websocket.Conn)) *httptest.Server {
	t.Helper()
	sync, err := os.ReadFile(filepath.Join("..", "..", "..", "protocol", "control", "sync_full.json"))
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		conn.Read(context.Background())
		conn.Write(context.Background(), websocket.MessageText, sync)
		then(conn)
	}))
}

func TestRestart(t *testing.T) {
	known := "mxd_0123456789ab_" + strings.Repeat("a1", 32)
	unknown := "mxd_aaaaaaaaaaaa_" + strings.Repeat("a1", 32)
	platform := syncingPlatform(t)
	defer platform.Close()
	path := newStatePath(t)

	result, stop, logs := startRenderer(t, platform.URL, path)
	logs.waitFor(t, "registry applied")
	waitForFile(t, path) // Saved at once: a crash must not lose it.
	stop()
	if err := waitFor(t, "end of the renderer", result); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	platform.Close()

	t.Run("32-1 a cached device is served after a restart, the platform being down", func(t *testing.T) {
		_, _, logs := startRenderer(t, platform.URL, path)
		want := protocol.Config{Width: 128, Height: 64, Brightness: 128, TargetFPS: 15, StatusIntervalS: 10}
		if got, err := protocol.DecodeConfig(firstAnswer(t, logs, known)); err != nil || got != want {
			t.Errorf("CONFIG = %+v, %v", got, err)
		}
	})

	t.Run("32-2 a device unknown to the cache is refused", func(t *testing.T) {
		_, _, logs := startRenderer(t, platform.URL, path)
		expectRefused(t, firstAnswer(t, logs, unknown))
	})

	t.Run("32-3 restarting does not reset an expired lease", func(t *testing.T) {
		old := newStatePath(t)
		dates := regexp.MustCompile(`"(saved_at|last_contact)":"[^"]+"`)
		if err := os.WriteFile(old, dates.ReplaceAll(saved, []byte(`"$1":"2020-01-01T00:00:00Z"`)), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, logs := startRenderer(t, platform.URL, old)
		if got, err := protocol.DecodeError(firstAnswer(t, logs, known)); err != nil || got.Code != 0x0A {
			t.Errorf("ERROR = %+v, %v, want 0x0A", got, err)
		}
	})

	t.Run("32-1 a renderer refused after a restart serves its last registry", func(t *testing.T) {
		revoked := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer revoked.Close()
		// The state only belongs to the address it was saved for.
		moved := newStatePath(t)
		content := strings.Replace(string(saved), strings.TrimPrefix(platform.URL, "http://"), strings.TrimPrefix(revoked.URL, "http://"), 1)
		if err := os.WriteFile(moved, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, logs := startRenderer(t, revoked.URL, moved)
		logs.waitFor(t, "serving the last registry")
		if _, err := protocol.DecodeConfig(firstAnswer(t, logs, known)); err != nil {
			t.Error(err)
		}
	})

	t.Run("the state of another platform is not served", func(t *testing.T) {
		_, _, logs := startRenderer(t, "http://127.0.0.1:1", path)
		logs.waitFor(t, "another platform or renderer")
	})
}

func exampleRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "protocol", "control", "sync_full.json"))
	if err != nil {
		t.Fatal(err)
	}
	var message struct{ Payload json.RawMessage }
	if err := json.Unmarshal(data, &message); err != nil {
		t.Fatal(err)
	}
	r, err := registry.Decode(message.Payload)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPlatformContact(t *testing.T) {
	t.Run("32-5 an answered ping re-arms the leases of the devices", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			log := slog.New(slog.DiscardHandler)
			devices := device.NewServer(device.Options{Log: log})
			defer devices.Close()
			platform := newPlatform(config{}, devices, func() {}, log)
			platform.Apply(exampleRegistry(t))
			time.Sleep(time.Hour)
			platform.Contact()
			if _, contact := devices.State(); time.Since(contact) != 0 {
				t.Errorf("last contact %v ago", time.Since(contact))
			}
		})
	})
}

func TestKeepSaved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := exampleRegistry(t)
		log := slog.New(slog.DiscardHandler)
		devices := device.NewServer(device.Options{Log: log})
		defer devices.Close()
		file := state.File{Path: newStatePath(t)}
		expectContact := func(elapsed time.Duration) {
			t.Helper()
			synctest.Wait()
			if _, contact, err := file.Load(); err != nil || time.Since(contact) != elapsed {
				t.Errorf("last contact %v ago, %v, want %v", time.Since(contact), err, elapsed)
			}
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go keepSaved(ctx, file, devices, nil, new(atomic.Bool), log)
		time.Sleep(saveInterval + time.Second)
		if _, err := os.Stat(file.Path); err == nil {
			t.Error("saved without a registry")
		}
		devices.Apply(r)
		time.Sleep(saveInterval)
		expectContact(saveInterval)
		devices.Contact()
		time.Sleep(time.Minute)
		expectContact(saveInterval + time.Minute) // Not saved yet: the lease is only shorter.
		time.Sleep(saveInterval)
		expectContact(saveInterval + time.Minute)
		devices.Contact()
		cancel()
		expectContact(0)
	})
}

func TestStateFileOnceRefused(t *testing.T) {
	const replaced = "saved by another instance"
	for _, refusal := range []struct {
		name string
		code websocket.StatusCode
		kept bool
	}{
		{"a superseded renderer leaves the state file to the one that took over", 4001, true},
		{"a revoked renderer still saves its state", 4003, false},
	} {
		t.Run(refusal.name, func(t *testing.T) {
			refuse := make(chan struct{})
			platform := platformSyncingThen(t, func(conn *websocket.Conn) {
				<-refuse
				conn.Close(refusal.code, "")
			})
			defer platform.Close()
			path := newStatePath(t)
			result, stop, logs := startRenderer(t, platform.URL, path)
			waitForFile(t, path)
			if err := os.WriteFile(path, []byte(replaced), 0o600); err != nil {
				t.Fatal(err)
			}
			close(refuse)
			logs.waitFor(t, "serving the last registry")
			stop()
			if err := waitFor(t, "end of the renderer", result); err != nil {
				t.Error(err)
			}
			if data, err := os.ReadFile(path); err != nil || (string(data) == replaced) != refusal.kept {
				t.Errorf("file = %.100s, %v", data, err)
			}
		})
	}

	t.Run("a superseded renderer no longer saves at regular intervals", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			log := slog.New(slog.DiscardHandler)
			devices := device.NewServer(device.Options{Log: log})
			defer devices.Close()
			devices.Apply(exampleRegistry(t))
			file := state.File{Path: newStatePath(t)}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var superseded atomic.Bool
			superseded.Store(true)
			go keepSaved(ctx, file, devices, nil, &superseded, log)
			time.Sleep(2 * saveInterval)
			if _, err := os.Stat(file.Path); err == nil {
				t.Error("saved once superseded")
			}
		})
	})
}

func TestUnusableStateFile(t *testing.T) {
	t.Run("a corrupted file is logged, then replaced", func(t *testing.T) {
		platform := syncingPlatform(t)
		defer platform.Close()
		path := newStatePath(t)
		if err := os.WriteFile(path, []byte("{corrupted"), 0o600); err != nil {
			t.Fatal(err)
		}
		result, stop, logs := startRenderer(t, platform.URL, path)
		logs.waitFor(t, "saved state ignored")
		logs.waitFor(t, "registry applied")
		stop()
		if err := waitFor(t, "end of the renderer", result); err != nil {
			t.Error(err)
		}
		if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), "0123456789ab") {
			t.Errorf("file = %.100s, %v", data, err)
		}
	})

	t.Run("a file that can not be written does not stop the service", func(t *testing.T) {
		platform := syncingPlatform(t)
		defer platform.Close()
		notDirectory := newStatePath(t)
		if err := os.WriteFile(notDirectory, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		_, _, logs := startRenderer(t, platform.URL, filepath.Join(notDirectory, "state.json"))
		logs.waitFor(t, "state not saved")
		if _, err := protocol.DecodeConfig(firstAnswer(t, logs, "mxd_0123456789ab_"+strings.Repeat("a1", 32))); err != nil {
			t.Error(err)
		}
	})
}
