// Package device serves the device protocol over WebSocket, for the single
// device this renderer knows.
package device

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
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
)

// Options describes the device and what it displays.
type Options struct {
	// TokenHash is the SHA-256 of the device token. The scrypt hashes of
	// ADR-0012 protect a replicated registry; this one never leaves the memory
	// of the process that was given the token.
	TokenHash [sha256.Size]byte
	Config    protocol.Config
	// Render returns a new RGB888 image of the configured geometry.
	Render      func(frame int) []byte
	AuthTimeout time.Duration
	Log         *slog.Logger
}

// Server is the HTTP handler devices connect to. Run drives it.
type Server struct {
	Options

	// ctx ends the connections. It lives in the struct because an upgraded
	// connection outlives what net/http tracks, its shutdown included.
	ctx      context.Context
	cancel   context.CancelFunc
	handlers sync.WaitGroup

	mu      sync.Mutex
	closed  bool
	current *session // the only active connection, or nil
}

// session is an authenticated connection, as seen by the render loop.
type session struct {
	// frames holds at most one pending image.
	frames   chan []byte
	replaced chan struct{}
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

var errShutdown = errors.New("renderer shutting down")

func NewServer(options Options) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	return &Server{Options: options, ctx: ctx, cancel: cancel}
}

// Run evaluates the scene at the configured rate until ctx is done, then closes
// the connections and waits for them.
func (s *Server) Run(ctx context.Context) {
	defer s.shutdown()

	period := time.Second / time.Duration(s.Config.TargetFPS)
	start := time.Now()
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// The frame number comes from the clock, not from a count of ticks:
			// a late loop skips frames instead of slowing the scene down.
			s.publish(s.Render(int(time.Since(start) / period)))
		}
	}
}

func (s *Server) shutdown() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	s.handlers.Wait()
}

// publish never blocks: a pending image is replaced by the newer one. Only the
// render loop calls it, hence the room left after the first select.
func (s *Server) publish(pixels []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		return
	}
	select {
	case <-s.current.frames:
	default:
	}
	s.current.frames <- pixels
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		http.Error(w, errShutdown.Error(), http.StatusServiceUnavailable)
		return
	}
	s.handlers.Add(1)
	s.mu.Unlock()
	defer s.handlers.Done()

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
	hello, err := s.authenticate(messages)
	if err != nil {
		return err
	}
	log.Info("device connected",
		"firmware", fmt.Sprintf("%d.%d", hello.FirmwareVersion>>8, hello.FirmwareVersion&0xFF),
		"simulated", hello.Simulated())

	current := s.register()
	defer s.unregister(current)

	if err := s.write(conn, s.Config.Encode()); err != nil {
		return err
	}

	var sequence uint32
	for {
		select {
		case <-s.ctx.Done():
			return errShutdown
		case <-current.replaced:
			return refusal{protocol.CodeReplaced, "replaced by a newer connection"}
		case m := <-messages:
			if err := handleMessage(m, log); err != nil {
				return err
			}
		case pixels := <-current.frames:
			frame := protocol.FullFrame{
				Sequence: sequence,
				Width:    s.Config.Width,
				Height:   s.Config.Height,
				Pixels:   pixels,
			}
			if err := s.write(conn, frame.Encode()); err != nil {
				return err
			}
			sequence++
		}
	}
}

// authenticate waits for a valid DEVICE_HELLO. The token is checked before the
// geometry, so that an unknown client learns nothing about the device.
func (s *Server) authenticate(messages <-chan message) (protocol.DeviceHello, error) {
	timeout := time.NewTimer(s.AuthTimeout)
	defer timeout.Stop()

	var m message
	select {
	case <-s.ctx.Done():
		return protocol.DeviceHello{}, errShutdown
	case <-timeout.C:
		return protocol.DeviceHello{}, refusal{protocol.CodeAuthTimeout, "no DEVICE_HELLO in time"}
	case m = <-messages:
	}

	if err := m.check(); err != nil {
		return protocol.DeviceHello{}, err
	}
	hello, err := protocol.DecodeDeviceHello(m.data)
	if errors.Is(err, protocol.UnsupportedVersion) {
		return hello, refusal{protocol.CodeUnsupportedVersion, fmt.Sprintf("only protocol version %d is supported", protocol.Version)}
	}
	if err != nil {
		return hello, refusal{protocol.CodeMalformed, "invalid DEVICE_HELLO: " + err.Error()}
	}

	hash := sha256.Sum256([]byte(hello.Token))
	if subtle.ConstantTimeCompare(hash[:], s.TokenHash[:]) != 1 {
		return hello, refusal{protocol.CodeAuthRefused, "authentication refused"}
	}
	if hello.Width != s.Config.Width || hello.Height != s.Config.Height {
		return hello, refusal{protocol.CodeGeometryMismatch, fmt.Sprintf("declared %dx%d, expected %dx%d",
			hello.Width, hello.Height, s.Config.Width, s.Config.Height)}
	}
	return hello, nil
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

// register makes a new session the active one, and evicts the previous one.
func (s *Server) register() *session {
	next := &session{frames: make(chan []byte, 1), replaced: make(chan struct{})}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current != nil {
		close(s.current.replaced)
	}
	s.current = next
	return next
}

func (s *Server) unregister(old *session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == old {
		s.current = nil
	}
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
