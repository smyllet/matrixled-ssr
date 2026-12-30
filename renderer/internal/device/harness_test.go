package device

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
)

// The tests run in synctest bubbles: time is simulated, and a bubble fails if a
// goroutine is still blocked once the test is over.

type scenes map[string]registry.Scene

type devices map[string]registry.Device

// 50 images per second make a period a whole number of milliseconds.
const (
	testFPS    = 50
	testPeriod = 20 * time.Millisecond
)

// emptyConfig is enough where Render draws testImage.
const emptyConfig = `{"version":1,"nodes":[]}`

var testScenes = scenes{"small": {Width: 3, Height: 2, TargetFPS: testFPS}}

// alone is a registry of one device, which shows a scene of its own geometry.
func alone() devices {
	return devices{"a": {TokenPrefix: "pa", TokenHash: "secret", Width: 3, Height: 2, Brightness: 128, SceneID: "small"}}
}

func (d devices) with(id string, change func(*registry.Device)) devices {
	changed := devices{}
	for key, device := range d {
		if key == id {
			change(&device)
		}
		changed[key] = device
	}
	return changed
}

func newRegistry(t *testing.T, scenes scenes, devices devices) *registry.Registry {
	t.Helper()
	list := map[string][]map[string]any{"scenes": {}, "devices": {}}
	for id, s := range scenes {
		list["scenes"] = append(list["scenes"], map[string]any{
			"scene_id": id, "version": s.Version, "width": s.Width, "height": s.Height, "target_fps": s.TargetFPS,
			"config": json.RawMessage(cmp.Or(s.Config, emptyConfig)),
		})
	}
	for id, d := range devices {
		fields := map[string]any{
			"device_id": id, "token_prefix": d.TokenPrefix, "token_hash": d.TokenHash,
			"width": d.Width, "height": d.Height, "brightness": d.Brightness,
		}
		if d.MaxFPS != 0 {
			fields["max_fps"] = d.MaxFPS
		}
		fields["offline_grace"] = nil
		if d.OfflineGrace != 0 {
			fields["offline_grace"] = d.OfflineGrace / time.Second
		}
		if d.SceneID != "" {
			fields["scene_id"] = d.SceneID
		}
		list["devices"] = append(list["devices"], fields)
	}
	payload, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	r, err := registry.Decode(payload)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type evaluation struct{ width, height, frame int }

// harness is a running server, whose hashes are the secrets themselves.
type harness struct {
	*testing.T
	server    *Server
	transport http.RoundTripper

	mu          sync.Mutex
	evaluations []evaluation
	verified    int
	logs        bytes.Buffer
}

func (h *harness) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.logs.Write(p)
}

func (h *harness) logged(text string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return strings.Count(h.logs.String(), text)
}

// takeEvaluations returns what was rendered since the last call.
func (h *harness) takeEvaluations() []evaluation {
	h.mu.Lock()
	defer h.mu.Unlock()
	taken := h.evaluations
	h.evaluations = nil
	return taken
}

func newHarness(t *testing.T) *harness {
	h := &harness{T: t}
	h.server = NewServer(Options{
		Verify: func(_ context.Context, secret, hash string) (bool, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.verified++
			return secret == hash, nil
		},
		// The first byte is the frame number, the others tell the pixels apart.
		Render: renderWith(func(width, height, frame int) []byte {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.evaluations = append(h.evaluations, evaluation{width, height, frame})
			return testImage(width, height, frame)
		}),
		AuthTimeout: DefaultAuthTimeout,
		Log:         slog.New(slog.NewTextHandler(h, nil)),
	})
	return h
}

func renderWith(draw func(width, height, frame int) []byte) func(registry.Scene) func(int) []byte {
	return func(shown registry.Scene) func(int) []byte {
		return func(frame int) []byte { return draw(shown.Width, shown.Height, frame) }
	}
}

func testImage(width, height, frame int) []byte {
	pixels := make([]byte, width*height*3)
	for i := range pixels {
		pixels[i] = byte(i)
	}
	pixels[0] = byte(frame)
	return pixels
}

// start serves a registry over a network whose buffers have no limit.
func start(t *testing.T, scenes scenes, devices devices) *harness {
	t.Helper()
	h := newHarness(t)
	h.server.Apply(newRegistry(t, scenes, devices))
	h.listen()
	return h
}

func (h *harness) listen() {
	h.transport = httptest.NewTestServer(h.T, h.server).Client().Transport
	h.Cleanup(h.server.Close)
}

// startUnbuffered does the same over a network that holds nothing: a client that
// does not read blocks the server at once.
func startUnbuffered(t *testing.T, scenes scenes, devices devices) *harness {
	t.Helper()
	h := newHarness(t)
	h.server.Apply(newRegistry(t, scenes, devices))
	listener := &pipeListener{conns: make(chan net.Conn), closed: make(chan struct{})}
	server := &http.Server{Handler: h.server}
	go server.Serve(listener)
	h.transport = &http.Transport{DialContext: listener.dial}
	t.Cleanup(func() {
		h.server.Close()
		server.Close()
	})
	return h
}

type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (l *pipeListener) dial(context.Context, string, string) (net.Conn, error) {
	client, server := net.Pipe()
	l.conns <- server
	return client, nil
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return &net.TCPAddr{} }

func (h *harness) apply(scenes scenes, devices devices) {
	h.Helper()
	h.server.Apply(newRegistry(h.T, scenes, devices))
}

type client struct {
	*testing.T
	conn          *websocket.Conn
	width, height uint16
	sequence      uint32
	pending       chan message // of a read left in the background
	image         []byte       // rebuilt from the frames, nil before the first one
}

func (h *harness) dial() *client {
	h.Helper()
	conn, _, err := websocket.Dial(context.Background(), "ws://renderer.example.com/",
		&websocket.DialOptions{HTTPClient: &http.Client{Transport: h.transport}})
	if err != nil {
		h.Fatal(err)
	}
	conn.SetReadLimit(-1)
	h.Cleanup(func() { conn.CloseNow() })
	return &client{T: h.T, conn: conn}
}

func helloFor(d registry.Device) protocol.DeviceHello {
	return protocol.DeviceHello{
		FirmwareVersion: 0x0102,
		Width:           uint16(d.Width),
		Height:          uint16(d.Height),
		Token:           "mxd_" + d.TokenPrefix + "_" + d.TokenHash,
	}
}

// connect opens a connection as a device, which receives nothing yet.
func (h *harness) connect(d registry.Device) *client {
	h.Helper()
	c := h.dial()
	c.hello(helloFor(d))
	return c
}

func (c *client) hello(hello protocol.DeviceHello) {
	c.Helper()
	c.width, c.height = hello.Width, hello.Height
	c.send(websocket.MessageBinary, hello.Encode())
}

func (c *client) send(kind websocket.MessageType, data []byte) {
	c.Helper()
	if err := c.conn.Write(context.Background(), kind, data); err != nil {
		c.Fatal(err)
	}
}

func (c *client) tryRead(timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	_, data, err := c.conn.Read(ctx)
	return data, err
}

func (c *client) read() []byte {
	c.Helper()
	data, err := c.tryRead(time.Minute)
	if err != nil {
		c.Fatal(err)
	}
	return data
}

func config(d registry.Device, fps uint8) protocol.Config {
	return protocol.Config{
		Width: uint16(d.Width), Height: uint16(d.Height), Brightness: d.Brightness, TargetFPS: fps, StatusIntervalS: 10,
	}
}

func (c *client) expectConfig(want protocol.Config) {
	c.Helper()
	got, err := protocol.DecodeConfig(c.read())
	if err != nil || got != want {
		c.Fatalf("CONFIG = %+v, %v, want %+v", got, err, want)
	}
}

// expectNewConfig allows the frames sent before the change.
func (c *client) expectNewConfig(want protocol.Config) {
	c.Helper()
	data := c.read()
	for isFrame(data) {
		c.decode(data)
		data = c.read()
	}
	if got, err := protocol.DecodeConfig(data); err != nil || got != want {
		c.Fatalf("CONFIG = %+v, %v, want %+v", got, err, want)
	}
}

func isFrame(data []byte) bool {
	return data[0] == protocol.TypeFullFrame || data[0] == protocol.TypeDeltaFrame
}

// frame reads a frame and returns the image the device then shows.
func (c *client) frame() []byte {
	c.Helper()
	return c.decode(c.read())
}

// decode applies a frame as a device does: a DELTA_FRAME is refused before the
// first FULL_FRAME, and the sequence has to follow the previous one.
func (c *client) decode(data []byte) []byte {
	c.Helper()
	var sequence uint32
	if c.image != nil && data[0] == protocol.TypeDeltaFrame {
		frame, err := protocol.DecodeDeltaFrame(data, c.width, c.height)
		if err != nil {
			c.Fatalf("received %.40x: %v", data, err)
		}
		sequence = frame.Sequence
		c.image = bytes.Clone(c.image)
		for _, e := range frame.Entries {
			copy(c.image[int(e.Index)*3:], []byte{e.R, e.G, e.B})
		}
	} else {
		frame, err := protocol.DecodeFullFrame(data, c.width, c.height)
		if err != nil {
			c.Fatalf("received %.40x: %v", data, err)
		}
		sequence, c.image = frame.Sequence, frame.Pixels
	}
	if sequence != c.sequence {
		c.Fatalf("sequence = %d, want %d", sequence, c.sequence)
	}
	c.sequence++
	return c.image
}

// expectError allows the frames sent before the ERROR, and checks that the
// connection is closed after it.
func (c *client) expectError(code uint8) {
	c.Helper()
	data := c.read()
	for isFrame(data) {
		data = c.read()
	}
	got, err := protocol.DecodeError(data)
	if err != nil {
		c.Fatalf("received %.40x: %v", data, err)
	}
	if got.Code != code {
		c.Fatalf("ERROR 0x%02X (%s), want 0x%02X", got.Code, got.Message, code)
	}
	if data, err := c.tryRead(time.Minute); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		c.Fatalf("after the ERROR: %x, %v", data, err)
	}
}

// expectGoingAway allows the frames sent before the shutdown.
func (c *client) expectGoingAway() {
	c.Helper()
	for {
		data, err := c.tryRead(time.Minute)
		if err == nil && (isFrame(data) || data[0] == protocol.TypeConfig) {
			continue
		}
		if websocket.CloseStatus(err) != websocket.StatusGoingAway {
			c.Fatalf("read = %x, %v", data, err)
		}
		return
	}
}
