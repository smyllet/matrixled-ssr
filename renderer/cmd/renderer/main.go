// Command renderer streams the scenes of the platform to the devices assigned to
// it.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/smyllet/matrixled-ssr/renderer/internal/control"
	"github.com/smyllet/matrixled-ssr/renderer/internal/credential"
	"github.com/smyllet/matrixled-ssr/renderer/internal/device"
	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
	"github.com/smyllet/matrixled-ssr/renderer/internal/scene"
)

const (
	version = "0.1.0"

	shutdownTimeout = 5 * time.Second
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

// run serves until ctx is done, the HTTP server fails, or the platform refuses a
// renderer that never received anything to serve.
func run(ctx context.Context, getenv func(string) string, log *slog.Logger) error {
	config, err := loadConfig(getenv)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", config.listenAddr)
	if err != nil {
		return err
	}
	defer listener.Close()
	if len(config.endpoints) == 0 {
		endpoint, err := listeningEndpoint(config.listenAddr, listener.Addr())
		if err != nil {
			return err
		}
		config.endpoints = []string{endpoint}
	}
	log.Info("listening for the devices", "address", listener.Addr().String(), "endpoints", config.endpoints)

	devices := device.NewServer(device.Options{
		Verify:      credential.NewVerifier().Verify,
		Render:      scene.Render,
		AuthTimeout: device.DefaultAuthTimeout,
		Log:         log,
	})
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", devices)
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	defer transport.CloseIdleConnections()
	var synced atomic.Bool
	platform := &control.Client{
		URL:   config.controlURL,
		Token: config.token,
		Hello: hello(config.endpoints),
		Apply: func(r *registry.Registry) {
			devices.Apply(r)
			synced.Store(true)
		},
		Log:       log,
		Transport: transport,
	}

	// The first failure stops everything.
	parent := ctx
	ctx, fail := context.WithCancelCause(parent)
	defer fail(nil)
	var running sync.WaitGroup
	running.Go(func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			fail(err)
		}
	})
	running.Go(func() {
		err := platform.Run(ctx)
		switch {
		case err == nil:
		case synced.Load():
			log.Error("no longer connected to the platform, serving the last registry", "reason", err)
		default:
			fail(err)
		}
	})

	<-ctx.Done()
	log.Info("shutting down")
	devices.Close()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		server.Close()
	}
	running.Wait()
	// Asked to stop, the cause is that of the parent: a signal, not a failure.
	if err := context.Cause(ctx); err != context.Cause(parent) {
		return err
	}
	return nil
}

func hello(endpoints []string) control.Hello {
	return control.Hello{
		Version:          version,
		ProtocolVersions: []int{protocol.Version},
		Capabilities: control.Capabilities{
			PanelTypes:          []string{"hub75"},
			SceneSchemaVersions: []int{1},
			SceneNodes:          []string{}, // Not null: the platform expects a list.
			MaxDevices:          32,
			MaxPixelsPerDevice:  65536,
		},
		Endpoints: endpoints,
	}
}
