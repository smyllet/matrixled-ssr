// Package device serves the device protocol over WebSocket, to the devices of the
// registry.
package device

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/smyllet/matrixled-ssr/renderer/internal/credential"
	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
)

const (
	// DefaultAuthTimeout is the delay set by docs/PROTOCOL-DEVICE.md.
	DefaultAuthTimeout = 5 * time.Second

	writeTimeout = 5 * time.Second

	// closeTimeout is how long a device may take to receive the reason of the
	// close and to answer it.
	closeTimeout = 2 * time.Second

	// The longest DEVICE_HELLO takes 266 bytes. The rest leaves room for the
	// text of an ERROR.
	maxMessageSize = 1024

	statusIntervalS = 10
)

// Options are the collaborators of the server.
type Options struct {
	// Verify tells whether a secret matches the hash of a device. An error means
	// that it could not tell.
	Verify func(ctx context.Context, secret, hash string) (bool, error)
	// Render prepares a scene, and returns what draws each of its frames: an
	// RGB888 image, which nothing modifies afterwards.
	Render      func(shown registry.Scene) func(frame int) []byte
	AuthTimeout time.Duration
	Log         *slog.Logger
}

// Server is the HTTP handler devices connect to. It refuses them until Apply or
// Restore gave it a registry, and Close ends it.
type Server struct {
	Options

	// ctx ends the connections. It lives in the struct because an upgraded
	// connection outlives what net/http tracks, its shutdown included.
	ctx    context.Context
	cancel context.CancelFunc
	// running counts the connections, the render loops and the lease check.
	running sync.WaitGroup

	mu       sync.Mutex
	closed   bool
	registry *registry.Registry // nil until the first one is received
	contact  time.Time          // when the platform last confirmed the registry
	sessions map[string]*session
	groups   map[registry.Scene]*group
}

// message is what the reading goroutine hands over.
type message struct {
	kind websocket.MessageType
	data []byte
	err  error
}

// refusal ends a connection with an ERROR message.
type refusal protocol.Error

func (r refusal) Error() string { return fmt.Sprintf("error 0x%02X: %s", r.Code, r.Message) }

var (
	errShutdown = errors.New("renderer shutting down")
	errStale    = errors.New("the credential changed while it was verified")
)

func NewServer(options Options) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		Options:  options,
		ctx:      ctx,
		cancel:   cancel,
		sessions: make(map[string]*session),
		groups:   make(map[registry.Scene]*group),
	}
	s.running.Go(s.watchLeases)
	return s
}

// Close ends the connections and the render loops, and waits for them.
func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	s.running.Wait()
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		http.Error(w, errShutdown.Error(), http.StatusServiceUnavailable)
		return
	}
	if s.registry == nil {
		// Nothing is known of the devices yet: an ERROR 0x04 would tell valid ones
		// that they are refused, this only makes them try again.
		s.mu.Unlock()
		http.Error(w, "no registry received from the platform yet", http.StatusServiceUnavailable)
		return
	}
	s.running.Add(1)
	s.mu.Unlock()
	defer s.running.Done()

	log := s.Log.With("remote", r.RemoteAddr)
	upgrade := &upgradeWriter{ResponseWriter: w}
	conn, err := websocket.Accept(upgrade, r, &websocket.AcceptOptions{
		// The origin is not checked: nothing is granted before the token of the
		// first message, which no browser sends on its own, and the simulator is
		// served from another origin.
		InsecureSkipVerify: true,
	})
	if err != nil {
		log.Warn("WebSocket upgrade refused", "error", err)
		return
	}

	messages := make(chan message)
	done := make(chan struct{})
	var reader sync.WaitGroup
	reader.Go(func() { readMessages(conn, messages, done) })

	err = s.serve(conn, messages, log)
	log.Info("device connection ended", "reason", err)
	close(done)
	closeConn(conn, upgrade.conn, err)
	reader.Wait()
}

// serve runs a connection until it has to be closed, and returns why.
func (s *Server) serve(conn *websocket.Conn, messages <-chan message, log *slog.Logger) error {
	hello, current, err := s.authenticate(messages, log)
	if err != nil {
		return err
	}
	defer s.unregister(current)
	log.Info("device connected",
		"device", current.id,
		"firmware", fmt.Sprintf("%d.%d", hello.FirmwareVersion>>8, hello.FirmwareVersion&0xFF),
		"simulated", hello.Simulated())

	frames := frameEncoder{width: hello.Width, height: hello.Height}
	for {
		select {
		case <-s.ctx.Done():
			return errShutdown
		case m := <-messages:
			if err := handleMessage(m, log); err != nil {
				return err
			}
		case <-current.wake:
			next := s.take(current)
			if next.end != nil {
				return next.end
			}
			// CONFIG goes first: it applies to the frames that follow.
			if next.config != nil {
				if err := s.write(conn, next.config.Encode()); err != nil {
					return err
				}
			}
			if next.pixels != nil {
				if frame := frames.encode(next.pixels); frame != nil {
					if err := s.write(conn, frame); err != nil {
						return err
					}
				}
			}
		}
	}
}

// authenticate waits for a valid DEVICE_HELLO, and registers the session it
// opens. The token is checked before the geometry, so that an unknown client
// learns nothing about the device.
func (s *Server) authenticate(messages <-chan message, log *slog.Logger) (protocol.DeviceHello, *session, error) {
	ctx, cancel := context.WithTimeout(s.ctx, s.AuthTimeout)
	defer cancel()

	var hello protocol.DeviceHello
	var m message
	select {
	case <-ctx.Done():
		return hello, nil, s.authExpired("no DEVICE_HELLO in time")
	case m = <-messages:
	}

	if err := m.check(); err != nil {
		return hello, nil, err
	}
	hello, err := protocol.DecodeDeviceHello(m.data)
	if errors.Is(err, protocol.UnsupportedVersion) {
		return hello, nil, refusal{protocol.CodeUnsupportedVersion, fmt.Sprintf("only protocol version %d is supported", protocol.Version)}
	}
	if err != nil {
		return hello, nil, refusal{protocol.CodeMalformed, "invalid DEVICE_HELLO: " + err.Error()}
	}

	refused := refusal{protocol.CodeAuthRefused, "authentication refused"}
	token, ok := credential.Parse(hello.Token, credential.ScopeDevice)
	if !ok {
		return hello, nil, refused
	}
	for {
		device, ok := s.deviceByPrefix(token.Prefix)
		if !ok {
			return hello, nil, refused
		}
		valid, err := s.Verify(ctx, token.Secret, device.TokenHash)
		if ctx.Err() != nil {
			return hello, nil, s.authExpired("authentication took too long")
		}
		if err != nil {
			log.Error("credential of a device can not be verified", "device", device.ID, "error", err)
		}
		if err != nil || !valid {
			return hello, nil, refused
		}
		// The registry may have changed meanwhile: what was verified has to be what
		// it still holds.
		current, err := s.register(device, hello)
		if !errors.Is(err, errStale) {
			return hello, current, err
		}
	}
}

func (s *Server) authExpired(reason string) error {
	if s.ctx.Err() != nil {
		return errShutdown
	}
	return refusal{protocol.CodeAuthTimeout, reason}
}

// handleMessage deals with what an authenticated device sends.
func handleMessage(m message, log *slog.Logger) error {
	if err := m.check(); err != nil {
		return err
	}
	switch m.data[0] {
	case protocol.TypeStatusUpdate:
		if len(m.data) == protocol.StatusUpdateSize {
			return nil // Accepted, not used yet.
		}
	case protocol.TypeError:
		if e, err := protocol.DecodeError(m.data); err == nil {
			log.Warn("error reported by the device", "code", e.Code, "message", e.Message)
			return nil
		}
	}
	return refusal{protocol.CodeMalformed, "unexpected or malformed message"}
}

// check returns the read error, or refuses what can not be a protocol message.
func (m message) check() error {
	switch {
	case m.err != nil:
		return m.err
	case m.kind != websocket.MessageBinary:
		return refusal{protocol.CodeMalformed, "binary messages only"}
	case len(m.data) == 0:
		return refusal{protocol.CodeMalformed, "empty message"}
	case len(m.data) > maxMessageSize:
		return refusal{protocol.CodeMalformed, "message too long"}
	}
	return nil
}

// write does not depend on s.ctx: cancelling a write cuts the connection, before
// the close frame could tell the device that the renderer stops.
func (s *Server) write(conn *websocket.Conn, data []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageBinary, data)
}

// readMessages has its own goroutine because cancelling a read closes the
// connection, before any ERROR could be sent. Closing the connection ends it.
func readMessages(conn *websocket.Conn, messages chan<- message, done <-chan struct{}) {
	for {
		var m message
		var r io.Reader
		m.kind, r, m.err = conn.Reader(context.Background())
		if m.err == nil {
			// One byte more than allowed is enough to tell a message is too long.
			m.data, m.err = io.ReadAll(io.LimitReader(r, maxMessageSize+1))
		}
		select {
		case messages <- m:
		case <-done:
			return
		}
		if m.err != nil || len(m.data) > maxMessageSize {
			return
		}
	}
}

// closeConn tells the device why the connection ends, when it can still hear it.
// The deadline is on the TCP connection because Close reads, without any limit,
// the rest of a message the device has started.
func closeConn(conn *websocket.Conn, tcp net.Conn, reason error) {
	tcp.SetDeadline(time.Now().Add(closeTimeout))
	var refused refusal
	switch {
	case errors.As(reason, &refused):
		ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
		defer cancel()
		if conn.Write(ctx, websocket.MessageBinary, protocol.Error(refused).Encode()) == nil {
			conn.Close(websocket.StatusPolicyViolation, refused.Message)
			return
		}
	case errors.Is(reason, errShutdown):
		conn.Close(websocket.StatusGoingAway, reason.Error())
		return
	}
	conn.CloseNow()
}

// upgradeWriter keeps the TCP connection, which the WebSocket library hides.
type upgradeWriter struct {
	http.ResponseWriter
	conn net.Conn
}

func (w *upgradeWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffer, err := http.NewResponseController(w.ResponseWriter).Hijack()
	w.conn = conn
	return conn, buffer, err
}
