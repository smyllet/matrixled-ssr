package device

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"net"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
)

const testToken = "mxd_test"

var validHello = protocol.DeviceHello{FirmwareVersion: 0x0102, Width: 3, Height: 2, Token: testToken}

func testOptions() Options {
	return Options{
		TokenHash: sha256.Sum256([]byte(testToken)),
		Config:    protocol.Config{Width: 3, Height: 2, Brightness: 128, TargetFPS: 60, StatusIntervalS: 10},
		Render: func(frame int) []byte {
			pixels := make([]byte, 3*2*3)
			pixels[0] = byte(frame)
			return pixels
		},
		AuthTimeout: 5 * time.Second,
		Log:         slog.New(slog.DiscardHandler),
	}
}

// startServer returns the address of a running server, and what stops it.
func startServer(t *testing.T, options Options) (url string, stop func()) {
	t.Helper()
	server := NewServer(options)
	listener := httptest.NewServer(server)
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		server.Run(ctx)
	}()
	stop = func() {
		cancel()
		select {
		case <-stopped:
		case <-time.After(3 * time.Second):
			t.Error("the server does not stop")
		}
		listener.Close()
	}
	t.Cleanup(stop)
	return listener.URL, stop
}

type client struct {
	*testing.T
	conn *websocket.Conn
	ctx  context.Context
}

func dial(t *testing.T, url string) client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(-1)
	t.Cleanup(func() { conn.CloseNow() })
	return client{t, conn, ctx}
}

func (c client) send(kind websocket.MessageType, data []byte) {
	c.Helper()
	if err := c.conn.Write(c.ctx, kind, data); err != nil {
		c.Fatal(err)
	}
}

func (c client) read() []byte {
	c.Helper()
	kind, data, err := c.conn.Read(c.ctx)
	if err != nil {
		c.Fatal(err)
	}
	if kind != websocket.MessageBinary {
		c.Fatalf("received a %v message", kind)
	}
	return data
}

func (c client) expectConfig(want protocol.Config) {
	c.Helper()
	got, err := protocol.DecodeConfig(c.read())
	if err != nil || got != want {
		c.Fatalf("CONFIG = %+v, %v, want %+v", got, err, want)
	}
}

func (c client) expectFrame(config protocol.Config, sequence uint32) {
	c.Helper()
	frame, err := protocol.DecodeFullFrame(c.read(), config.Width, config.Height)
	if err != nil {
		c.Fatal(err)
	}
	if frame.Sequence != sequence {
		c.Fatalf("sequence = %d, want %d", frame.Sequence, sequence)
	}
}

// expectError reads up to the ERROR, skipping the frames sent before it when
// allowed, then checks that the connection is closed.
func (c client) expectError(code uint8, skipFrames bool) {
	c.Helper()
	data := c.read()
	for skipFrames && data[0] == protocol.TypeFullFrame {
		data = c.read()
	}
	got, err := protocol.DecodeError(data)
	if err != nil {
		c.Fatalf("received %x: %v", data, err)
	}
	if got.Code != code {
		c.Fatalf("ERROR 0x%02X (%s), want 0x%02X", got.Code, got.Message, code)
	}
	c.expectClosed(websocket.StatusPolicyViolation)
}

func (c client) expectClosed(status websocket.StatusCode) {
	c.Helper()
	for {
		_, data, err := c.conn.Read(c.ctx)
		if err == nil && data[0] == protocol.TypeFullFrame && status == websocket.StatusGoingAway {
			continue // Sent before the shutdown.
		}
		if got := websocket.CloseStatus(err); got != status {
			c.Fatalf("read = %x, %v, want close status %d", data, err, status)
		}
		return
	}
}

func TestSession(t *testing.T) {
	options := testOptions()
	url, _ := startServer(t, options)

	t.Run("81-2 a valid token receives CONFIG, then frames numbered from 0", func(t *testing.T) {
		for range 2 { // The sequence restarts with each connection.
			c := dial(t, url)
			c.send(websocket.MessageBinary, validHello.Encode())
			c.expectConfig(options.Config)
			for sequence := range uint32(10) {
				c.expectFrame(options.Config, sequence)
			}
			c.conn.Close(websocket.StatusNormalClosure, "")
		}
	})

	t.Run("STATUS_UPDATE and ERROR from the device keep the connection open", func(t *testing.T) {
		c := dial(t, url)
		c.send(websocket.MessageBinary, validHello.Encode())
		c.expectConfig(options.Config)
		status := make([]byte, 27)
		status[0] = protocol.TypeStatusUpdate
		c.send(websocket.MessageBinary, status)
		c.send(websocket.MessageBinary, protocol.Error{Code: protocol.CodeMalformed}.Encode())
		for sequence := range uint32(10) {
			c.expectFrame(options.Config, sequence)
		}
	})

	t.Run("an unexpected message after authentication gets ERROR 0x01", func(t *testing.T) {
		c := dial(t, url)
		c.send(websocket.MessageBinary, validHello.Encode())
		c.expectConfig(options.Config)
		c.send(websocket.MessageBinary, validHello.Encode())
		c.expectError(protocol.CodeMalformed, true)
	})
}

func TestTruncatedStatusUpdate(t *testing.T) {
	options := testOptions()
	url, _ := startServer(t, options)
	c := dial(t, url)
	c.send(websocket.MessageBinary, validHello.Encode())
	c.expectConfig(options.Config)
	c.send(websocket.MessageBinary, []byte{protocol.TypeStatusUpdate})
	c.expectError(protocol.CodeMalformed, true)
}

func TestRefusals(t *testing.T) {
	url, _ := startServer(t, testOptions())

	wrongToken := validHello
	wrongToken.Token = "mxd_wrong"
	noToken := validHello
	noToken.Token = ""
	wrongGeometry := validHello
	wrongGeometry.Width, wrongGeometry.Height = validHello.Height, validHello.Width
	wrongBoth := wrongGeometry
	wrongBoth.Token = "mxd_wrong"
	wrongVersion := validHello.Encode()
	wrongVersion[1] = 2

	for _, test := range []struct {
		name string
		kind websocket.MessageType
		data []byte
		code uint8
	}{
		{"81-3 wrong token gets 0x04", websocket.MessageBinary, wrongToken.Encode(), protocol.CodeAuthRefused},
		{"81-3 empty token gets 0x04", websocket.MessageBinary, noToken.Encode(), protocol.CodeAuthRefused},
		{"81-3 wrong geometry gets 0x03", websocket.MessageBinary, wrongGeometry.Encode(), protocol.CodeGeometryMismatch},
		{"81-3 wrong token hides the wrong geometry", websocket.MessageBinary, wrongBoth.Encode(), protocol.CodeAuthRefused},
		{"81-3 unsupported version gets 0x06", websocket.MessageBinary, wrongVersion, protocol.CodeUnsupportedVersion},
		{"malformed DEVICE_HELLO gets 0x01", websocket.MessageBinary, validHello.Encode()[:12], protocol.CodeMalformed},
		{"empty message gets 0x01", websocket.MessageBinary, nil, protocol.CodeMalformed},
		{"text message gets 0x01", websocket.MessageText, validHello.Encode(), protocol.CodeMalformed},
		{"oversized message gets 0x01", websocket.MessageBinary, make([]byte, 100_000), protocol.CodeMalformed},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := dial(t, url)
			c.send(test.kind, test.data)
			c.expectError(test.code, false)
		})
	}

	t.Run("81-3 silence gets 0x05", func(t *testing.T) {
		options := testOptions()
		options.AuthTimeout = 50 * time.Millisecond
		url, _ := startServer(t, options)
		start := time.Now()
		c := dial(t, url)
		c.expectError(protocol.CodeAuthTimeout, false)
		if elapsed := time.Since(start); elapsed < options.AuthTimeout {
			t.Errorf("closed after %v, before the timeout", elapsed)
		}
	})

	t.Run("81-3 the default timeout is 5 seconds", func(t *testing.T) {
		if DefaultAuthTimeout != 5*time.Second {
			t.Errorf("default timeout = %v", DefaultAuthTimeout)
		}
	})
}

func TestReplacement(t *testing.T) {
	options := testOptions()

	t.Run("81-4 a new connection evicts the previous one with 0x08", func(t *testing.T) {
		url, _ := startServer(t, options)
		first := dial(t, url)
		first.send(websocket.MessageBinary, validHello.Encode())
		first.expectConfig(options.Config)
		first.expectFrame(options.Config, 0)

		second := dial(t, url)
		second.send(websocket.MessageBinary, validHello.Encode())
		second.expectConfig(options.Config)
		first.expectError(protocol.CodeReplaced, true)
		for sequence := range uint32(10) { // The end of the first does not affect it.
			second.expectFrame(options.Config, sequence)
		}
	})

	t.Run("81-4 a refused connection evicts nobody", func(t *testing.T) {
		url, _ := startServer(t, options)
		first := dial(t, url)
		first.send(websocket.MessageBinary, validHello.Encode())
		first.expectConfig(options.Config)

		refused := validHello
		refused.Token = "mxd_wrong"
		second := dial(t, url)
		second.send(websocket.MessageBinary, refused.Encode())
		second.expectError(protocol.CodeAuthRefused, false)
		for sequence := range uint32(10) {
			first.expectFrame(options.Config, sequence)
		}
	})

	t.Run("81-4 a client that stopped reading does not hold the next one back", func(t *testing.T) {
		options := testOptions()
		options.Config.Width, options.Config.Height = 256, 256
		image := make([]byte, 256*256*3)
		options.Render = func(int) []byte { return image }
		url, _ := startServer(t, options)
		hello := validHello
		hello.Width, hello.Height = 256, 256

		stuck := dial(t, url)
		stuck.send(websocket.MessageBinary, hello.Encode())
		stuck.expectConfig(options.Config)
		time.Sleep(time.Second) // About 12 MB: more than the socket buffers.

		next := dial(t, url)
		next.send(websocket.MessageBinary, hello.Encode())
		start := time.Now()
		next.expectConfig(options.Config)
		next.expectFrame(options.Config, 0)
		if elapsed := time.Since(start); elapsed > writeTimeout/2 {
			t.Errorf("first frame after %v", elapsed)
		}
	})
}

func TestPublishKeepsTheLatestFrame(t *testing.T) {
	server := NewServer(testOptions())
	current := server.register()
	for frame := range 5 {
		server.publish([]byte{byte(frame)})
	}
	if got := <-current.frames; got[0] != 4 {
		t.Errorf("pending frame = %d, want 4", got[0])
	}
	if len(current.frames) != 0 {
		t.Error("more than one pending frame")
	}
}

func TestRunKeepsPace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		options := testOptions()
		options.Config.TargetFPS = 50 // A whole number of milliseconds.
		period := 20 * time.Millisecond
		start := time.Now()
		var frames []int
		options.Render = func(frame int) []byte {
			frames = append(frames, frame)
			if late := time.Since(start) - time.Duration(frame)*period; late >= period {
				t.Errorf("frame %d is %v late", frame, late)
			}
			if frame == 2 {
				time.Sleep(period * 5 / 2)
			}
			return nil
		}
		ctx, cancel := context.WithTimeout(t.Context(), 7*period+period/2)
		defer cancel()
		NewServer(options).Run(ctx)
		if want := []int{1, 2, 4, 5, 6, 7}; !slices.Equal(frames, want) {
			t.Errorf("frames = %v, want %v", frames, want)
		}
	})
}

func TestShutdown(t *testing.T) {
	options := testOptions()
	url, stop := startServer(t, options)

	streaming := dial(t, url)
	streaming.send(websocket.MessageBinary, validHello.Encode())
	streaming.expectConfig(options.Config)
	silent := dial(t, url)

	// Close waits for the answer of the clients, which only comes if they read.
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		silent.conn.Read(silent.ctx)
	}()
	go stop()
	streaming.expectClosed(websocket.StatusGoingAway)
	<-closed

	deadline := time.Now().Add(3 * time.Second)
	for {
		stacks := make([]byte, 1<<20)
		stacks = stacks[:runtime.Stack(stacks, true)]
		if !strings.Contains(string(stacks), "device.(*Server)") && !strings.Contains(string(stacks), "device.readMessages") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("goroutines left behind:\n%s", stacks)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestShutdownDuringAWrite(t *testing.T) {
	options := testOptions()
	options.Config.Width, options.Config.Height = 256, 256
	image := make([]byte, 256*256*3)
	options.Render = func(int) []byte { return image }
	url, stop := startServer(t, options)
	hello := validHello
	hello.Width, hello.Height = 256, 256

	c := dial(t, url)
	c.send(websocket.MessageBinary, hello.Encode())
	c.expectConfig(options.Config)
	time.Sleep(time.Second) // About 12 MB: the server is blocked in a write.
	go stop()
	time.Sleep(100 * time.Millisecond)
	c.expectClosed(websocket.StatusGoingAway)
}

// The library waits without any limit for the rest of a message that was
// started, when it closes a connection.
func TestShutdownWithAnUnfinishedMessage(t *testing.T) {
	url, stop := startServer(t, testOptions())
	conn, err := net.Dial("tcp", strings.TrimPrefix(url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprint(conn, "GET / HTTP/1.1\r\nHost: renderer\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n")
	// A masked binary message of 2000 bytes, of which 1025 are sent.
	conn.Write(append([]byte{0x82, 0x80 | 126, 2000 >> 8, 2000 & 0xFF, 0, 0, 0, 0}, make([]byte, maxMessageSize+1)...))

	// The close frame, with status 1008, shows the server is waiting for the rest.
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var received []byte
	for !bytes.Contains(received, []byte{1008 >> 8, 1008 & 0xFF}) {
		b := make([]byte, 1024)
		n, err := conn.Read(b)
		if err != nil {
			t.Fatal(err)
		}
		received = append(received, b[:n]...)
	}
	stop() // Fails if the server does not stop.
}
