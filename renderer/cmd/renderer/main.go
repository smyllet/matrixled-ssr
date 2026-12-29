// Command renderer streams a hard-coded animated scene to one device.
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/smyllet/matrixled-ssr/renderer/internal/device"
	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
	"github.com/smyllet/matrixled-ssr/renderer/internal/scene"
)

const (
	listenAddrEnv  = "RENDERER_LISTEN_ADDR"
	deviceTokenEnv = "RENDERER_DEVICE_TOKEN"

	defaultListenAddr = "127.0.0.1:8889"
	shutdownTimeout   = 5 * time.Second
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv, log); err != nil {
		log.Error("renderer stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, getenv func(string) string, log *slog.Logger) error {
	tokenHash, err := hashToken(getenv(deviceTokenEnv))
	if err != nil {
		return err
	}
	addr := getenv(listenAddrEnv)
	if addr == "" {
		addr = defaultListenAddr
	}

	devices := device.NewServer(device.Options{
		TokenHash: tokenHash,
		Config: protocol.Config{
			Width:           scene.Width,
			Height:          scene.Height,
			Brightness:      128,
			TargetFPS:       30,
			StatusIntervalS: 10,
		},
		Render:      scene.Render,
		AuthTimeout: device.DefaultAuthTimeout,
		Log:         log,
	})
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", devices)
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Info("listening for the device", "address", listener.Addr().String())

	// A failing HTTP server stops the render loop, and the other way round.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	served := make(chan error, 1)
	go func() {
		defer cancel()
		served <- server.Serve(listener)
	}()

	devices.Run(ctx)

	log.Info("shutting down")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		server.Close()
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// hashToken keeps the token out of the rest of the program, and its errors never
// quote it.
func hashToken(token string) ([sha256.Size]byte, error) {
	if token == "" {
		return [sha256.Size]byte{}, fmt.Errorf("%s is required: set it to the token of the device", deviceTokenEnv)
	}
	if len(token) > protocol.MaxTokenLen {
		return [sha256.Size]byte{}, fmt.Errorf("%s is too long: at most %d bytes", deviceTokenEnv, protocol.MaxTokenLen)
	}
	return sha256.Sum256([]byte(token)), nil
}
