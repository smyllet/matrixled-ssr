package main

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestRun(t *testing.T) {
	env := func(values map[string]string) func(string) string {
		return func(name string) string { return values[name] }
	}

	t.Run("refuses to start without a device token", func(t *testing.T) {
		err := run(t.Context(), env(nil), slog.New(slog.DiscardHandler))
		if err == nil || !strings.Contains(err.Error(), deviceTokenEnv) {
			t.Fatalf("error = %v, want one naming %s", err, deviceTokenEnv)
		}
	})

	t.Run("refuses a token no DEVICE_HELLO can carry, without quoting it", func(t *testing.T) {
		token := strings.Repeat("x", 256)
		err := run(t.Context(), env(map[string]string{deviceTokenEnv: token}), slog.New(slog.DiscardHandler))
		if err == nil || strings.Contains(err.Error(), token) {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("stops when asked, and never logs the token", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		var logs bytes.Buffer
		err := run(ctx, env(map[string]string{
			deviceTokenEnv: "mxd_secret",
			listenAddrEnv:  "127.0.0.1:0",
		}), slog.New(slog.NewTextHandler(&logs, nil)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(logs.String(), "mxd_secret") {
			t.Fatalf("token found in the logs: %s", logs.String())
		}
	})
}
