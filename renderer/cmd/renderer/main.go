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
	"github.com/smyllet/matrixled-ssr/renderer/internal/state"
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
// renderer that has no registry to serve, neither received nor saved.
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
		Render:      render,
		AuthTimeout: device.DefaultAuthTimeout,
		Log:         log,
	})
	token, _ := credential.Parse(config.token, credential.ScopeRenderer)
	file := state.File{Path: config.stateFile, Platform: config.controlURL, Renderer: token.Prefix}
	var hasRegistry atomic.Bool
	hasRegistry.Store(restore(file, devices, log))

	mux := http.NewServeMux()
	// Any path: behind a reverse proxy sharing one domain, the path is what tells
	// the renderer from the platform, and the proxy forwards it unchanged.
	mux.Handle("GET /", devices)
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	defer transport.CloseIdleConnections()
	changed := make(chan struct{}, 1)
	platform := newPlatform(config, devices, func() {
		hasRegistry.Store(true)
		select {
		case changed <- struct{}{}:
		default:
		}
	}, log)
	platform.Transport = transport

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
	// Stopped last, to save a registry received while everything else stops.
	saving, stopSaving := context.WithCancel(context.WithoutCancel(ctx))
	defer stopSaving()
	saved := make(chan struct{})
	var superseded atomic.Bool
	go func() {
		defer close(saved)
		keepSaved(saving, file, devices, changed, &superseded, log)
	}()
	running.Go(func() {
		err := platform.Run(ctx)
		if refused, ok := errors.AsType[*control.Refused](err); ok && refused.Superseded {
			superseded.Store(true)
		}
		switch {
		case err == nil:
		case hasRegistry.Load():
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
	stopSaving()
	<-saved
	// Asked to stop, the cause is that of the parent: a signal, not a failure.
	if err := context.Cause(ctx); err != context.Cause(parent) {
		return err
	}
	return nil
}

func render(shown registry.Scene) func(frame int) []byte {
	return scene.New(shown.Width, shown.Height, shown.TargetFPS, shown.Config).Frame
}

// newPlatform connects the devices to the platform. applied is called after each
// registry.
func newPlatform(config config, devices *device.Server, applied func(), log *slog.Logger) *control.Client {
	return &control.Client{
		URL:   config.controlURL,
		Token: config.token,
		Hello: hello(config.endpoints),
		Apply: func(r *registry.Registry) {
			devices.Apply(r)
			applied()
		},
		Contact: devices.Contact,
		Log:     log,
	}
}

func hello(endpoints []string) control.Hello {
	return control.Hello{
		Version:          version,
		ProtocolVersions: []int{protocol.Version},
		Capabilities: control.Capabilities{
			PanelTypes:          []string{"hub75"},
			SceneSchemaVersions: []int{1},
			SceneNodes:          scene.NodeTypes,
			MaxDevices:          32,
			MaxPixelsPerDevice:  65536,
		},
		Endpoints: endpoints,
	}
}
