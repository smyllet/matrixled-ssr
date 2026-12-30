package device

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/coder/websocket"

	"github.com/smyllet/matrixled-ssr/renderer/internal/credential"
	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
	"github.com/smyllet/matrixled-ssr/renderer/internal/scene"
)

func bubble(t *testing.T, name string, test func(*testing.T)) {
	t.Helper()
	t.Run(name, func(t *testing.T) { synctest.Test(t, test) })
}

func TestSession(t *testing.T) {
	device := alone()["a"]

	bubble(t, "81-2 a valid token receives CONFIG, then frames numbered from 0", func(t *testing.T) {
		h := start(t, testScenes, alone())
		for range 2 { // The sequence restarts with each connection.
			c := h.connect(device)
			c.expectConfig(config(device, testFPS))
			for range 10 {
				c.frame()
			}
			c.conn.CloseNow()
		}
	})

	bubble(t, "STATUS_UPDATE and ERROR from the device keep the connection open", func(t *testing.T) {
		c := start(t, testScenes, alone()).connect(device)
		c.expectConfig(config(device, testFPS))
		status := make([]byte, protocol.StatusUpdateSize)
		status[0] = protocol.TypeStatusUpdate
		c.send(websocket.MessageBinary, status)
		c.send(websocket.MessageBinary, protocol.Error{Code: protocol.CodeMalformed}.Encode())
		for range 10 {
			c.frame()
		}
	})

	for name, data := range map[string][]byte{
		"a second DEVICE_HELLO":     helloFor(device).Encode(),
		"a truncated STATUS_UPDATE": {protocol.TypeStatusUpdate},
	} {
		bubble(t, name+" gets ERROR 0x01", func(t *testing.T) {
			c := start(t, testScenes, alone()).connect(device)
			c.expectConfig(config(device, testFPS))
			c.send(websocket.MessageBinary, data)
			c.expectError(protocol.CodeMalformed)
		})
	}
}

func TestRefusals(t *testing.T) {
	valid := helloFor(alone()["a"])
	withToken := func(token string) []byte {
		hello := valid
		hello.Token = token
		return hello.Encode()
	}
	wrongGeometry := valid
	wrongGeometry.Width, wrongGeometry.Height = valid.Height, valid.Width
	wrongBoth := wrongGeometry
	wrongBoth.Token = "mxd_pa_wrong"
	wrongVersion := valid.Encode()
	wrongVersion[1] = 2

	for _, test := range []struct {
		name string
		kind websocket.MessageType
		data []byte
		code uint8
	}{
		{"81-3 wrong secret gets 0x04", websocket.MessageBinary, withToken("mxd_pa_wrong"), protocol.CodeAuthRefused},
		{"81-3 empty token gets 0x04", websocket.MessageBinary, withToken(""), protocol.CodeAuthRefused},
		{"89-8 a renderer token gets 0x04", websocket.MessageBinary, withToken("mxr_pa_secret"), protocol.CodeAuthRefused},
		{"81-3 wrong geometry gets 0x03", websocket.MessageBinary, wrongGeometry.Encode(), protocol.CodeGeometryMismatch},
		{"81-3 wrong token hides the wrong geometry", websocket.MessageBinary, wrongBoth.Encode(), protocol.CodeAuthRefused},
		{"81-3 unsupported version gets 0x06", websocket.MessageBinary, wrongVersion, protocol.CodeUnsupportedVersion},
		{"malformed DEVICE_HELLO gets 0x01", websocket.MessageBinary, valid.Encode()[:12], protocol.CodeMalformed},
		{"empty message gets 0x01", websocket.MessageBinary, nil, protocol.CodeMalformed},
		{"text message gets 0x01", websocket.MessageText, valid.Encode(), protocol.CodeMalformed},
		{"oversized message gets 0x01", websocket.MessageBinary, make([]byte, 100_000), protocol.CodeMalformed},
	} {
		bubble(t, test.name, func(t *testing.T) {
			c := start(t, testScenes, alone()).dial()
			c.send(test.kind, test.data)
			c.expectError(test.code)
		})
	}

	bubble(t, "89-8 an unknown prefix gets 0x04 without any computation", func(t *testing.T) {
		h := start(t, testScenes, alone())
		c := h.dial()
		c.send(websocket.MessageBinary, withToken("mxd_unknown_secret"))
		c.expectError(protocol.CodeAuthRefused)
		if h.verified != 0 {
			t.Errorf("%d verifications", h.verified)
		}
	})

	bubble(t, "89-8 an unusable hash gets 0x04, and is logged without the secret", func(t *testing.T) {
		h := start(t, testScenes, alone())
		h.server.Verify = func(context.Context, string, string) (bool, error) { return true, errors.New("too expensive") }
		h.connect(alone()["a"]).expectError(protocol.CodeAuthRefused)
		if h.logged("too expensive") != 1 || h.logged("secret") != 0 {
			t.Errorf("logs: %s", h.logs.String())
		}
	})

	bubble(t, "81-3 silence gets 0x05 after 5 seconds", func(t *testing.T) {
		c := start(t, testScenes, alone()).dial()
		opened := time.Now()
		c.expectError(protocol.CodeAuthTimeout)
		if elapsed := time.Since(opened); elapsed != 5*time.Second {
			t.Errorf("closed after %v", elapsed)
		}
	})

	bubble(t, "89-8 a verification that waits too long gets 0x05", func(t *testing.T) {
		h := start(t, testScenes, alone())
		h.server.Verify = func(ctx context.Context, _, _ string) (bool, error) {
			<-ctx.Done()
			return false, ctx.Err()
		}
		h.connect(alone()["a"]).expectError(protocol.CodeAuthTimeout)
	})

	bubble(t, "before the first registry, the upgrade gets a 503 that devices retry", func(t *testing.T) {
		h := newHarness(t)
		h.listen()
		response, err := (&http.Client{Transport: h.transport}).Get("http://renderer.example.com/")
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("status %d", response.StatusCode)
		}
	})
}

func TestSharedExample(t *testing.T) {
	bubble(t, "89-8 the devices of the platform authenticate with their tokens, at the same time", func(t *testing.T) {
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
		h := newHarness(t)
		h.server.Verify = credential.NewVerifier().Verify
		h.server.Apply(r)
		h.listen()

		first, second := h.dial(), h.dial()
		first.hello(protocol.DeviceHello{Width: 128, Height: 64, Token: "mxd_0123456789ab_" + strings.Repeat("a1", 32)})
		second.hello(protocol.DeviceHello{Width: 64, Height: 32, Token: "mxd_ba9876543210_" + strings.Repeat("b2", 32)})
		first.expectConfig(protocol.Config{Width: 128, Height: 64, Brightness: 128, TargetFPS: 15, StatusIntervalS: 10})
		second.expectConfig(protocol.Config{Width: 64, Height: 32, Brightness: 255, TargetFPS: 1, StatusIntervalS: 10})
		first.frame()
		if pixels := second.frame(); !bytes.Equal(pixels, make([]byte, 64*32*3)) {
			t.Error("the device without a scene is not black")
		}
	})
}

func TestReplacement(t *testing.T) {
	device := alone()["a"]

	bubble(t, "81-4 89-8 a new connection evicts the previous one with 0x08", func(t *testing.T) {
		h := start(t, testScenes, alone())
		first := h.connect(device)
		first.expectConfig(config(device, testFPS))
		second := h.connect(device)
		second.expectConfig(config(device, testFPS))
		first.expectError(protocol.CodeReplaced)
		for range 10 { // The end of the first does not affect it.
			second.frame()
		}
	})

	bubble(t, "81-4 a refused connection evicts nobody", func(t *testing.T) {
		h := start(t, testScenes, alone())
		first := h.connect(device)
		first.expectConfig(config(device, testFPS))
		wrong := device
		wrong.TokenHash = "wrong"
		h.connect(wrong).expectError(protocol.CodeAuthRefused)
		for range 10 {
			first.frame()
		}
	})

	bubble(t, "81-4 a client that stopped reading does not hold the next one back", func(t *testing.T) {
		h := startUnbuffered(t, testScenes, alone())
		h.connect(device)
		time.Sleep(time.Second)
		opened := time.Now()
		next := h.connect(device)
		next.expectConfig(config(device, testFPS))
		next.frame()
		if elapsed := time.Since(opened); elapsed != 0 {
			t.Errorf("first frame after %v", elapsed)
		}
	})
}

// A registry may arrive while the hash of the previous one is being verified.
func TestRegistryChangedDuringVerification(t *testing.T) {
	verifyOldFirst := func(h *harness, change func()) {
		checked := h.server.Verify
		first := true
		h.server.Verify = func(ctx context.Context, secret, hash string) (bool, error) {
			ok, err := checked(ctx, secret, hash)
			if first {
				first = false
				change()
			}
			return ok, err
		}
	}

	bubble(t, "89-8 a rotated credential does not open a session", func(t *testing.T) {
		h := start(t, testScenes, alone())
		verifyOldFirst(h, func() {
			h.apply(testScenes, alone().with("a", func(d *registry.Device) { d.TokenHash = "rotated" }))
		})
		h.connect(alone()["a"]).expectError(protocol.CodeAuthRefused)
	})

	bubble(t, "89-8 a removed device does not open a session", func(t *testing.T) {
		h := start(t, testScenes, alone())
		verifyOldFirst(h, func() { h.apply(nil, nil) })
		h.connect(alone()["a"]).expectError(protocol.CodeAuthRefused)
	})

	bubble(t, "89-8 any other change is taken into account", func(t *testing.T) {
		h := start(t, testScenes, alone())
		brighter := alone().with("a", func(d *registry.Device) { d.Brightness = 200 })
		verifyOldFirst(h, func() { h.apply(testScenes, brighter) })
		h.connect(alone()["a"]).expectConfig(config(brighter["a"], testFPS))
	})
}

func TestApply(t *testing.T) {
	device := alone()["a"]

	for _, test := range []struct {
		name    string
		devices devices
		code    uint8
	}{
		{"89-9 a removed device gets 0x09", nil, protocol.CodeRevoked},
		{"89-9 a new hash gets 0x09", alone().with("a", func(d *registry.Device) { d.TokenHash = "new" }), protocol.CodeRevoked},
		{"89-9 a new prefix gets 0x09", alone().with("a", func(d *registry.Device) { d.TokenPrefix = "new" }), protocol.CodeRevoked},
		{"89-9 a new geometry gets 0x03", alone().with("a", func(d *registry.Device) { d.Width, d.Height = 6, 4 }), protocol.CodeGeometryMismatch},
	} {
		bubble(t, test.name, func(t *testing.T) {
			h := start(t, testScenes, alone())
			c := h.connect(device)
			c.expectConfig(config(device, testFPS))
			h.apply(testScenes, test.devices)
			c.expectError(test.code)
		})
	}

	bubble(t, "89-9 the new token of a rotated device is accepted", func(t *testing.T) {
		h := start(t, testScenes, alone())
		rotated := alone().with("a", func(d *registry.Device) { d.TokenPrefix, d.TokenHash = "new", "other" })
		h.apply(testScenes, rotated)
		h.connect(rotated["a"]).expectConfig(config(device, testFPS))
		h.connect(device).expectError(protocol.CodeAuthRefused)
	})

	bubble(t, "89-9 a brightness change sends CONFIG only, the animation goes on", func(t *testing.T) {
		h := start(t, testScenes, alone())
		c := h.connect(device)
		c.expectConfig(config(device, testFPS))
		time.Sleep(10*testPeriod + testPeriod/2)
		dimmer := alone().with("a", func(d *registry.Device) { d.Brightness = 0 })
		h.apply(testScenes, dimmer)
		c.expectNewConfig(config(dimmer["a"], testFPS))
		if got := c.frame()[0]; got != 11 {
			t.Errorf("next frame = %d, want 11", got)
		}
	})

	bubble(t, "89-9 a cadence change sends CONFIG, then fewer frames", func(t *testing.T) {
		h := start(t, testScenes, alone())
		c := h.connect(device)
		c.expectConfig(config(device, testFPS))
		capped := alone().with("a", func(d *registry.Device) { d.MaxFPS = 10 })
		h.apply(testScenes, capped)
		c.expectNewConfig(config(capped["a"], 10))
		first := c.frame()[0]
		if second := c.frame()[0]; second-first != 5 {
			t.Errorf("frames %d then %d, want 5 apart", first, second)
		}
	})

	bubble(t, "89-9 another scene is shown at once, after its CONFIG", func(t *testing.T) {
		h := start(t, testScenes, alone())
		c := h.connect(device)
		c.expectConfig(config(device, testFPS))
		time.Sleep(time.Second)
		changed := time.Now()
		h.apply(scenes{"tiny": {Width: 3, Height: 2, TargetFPS: 25}}, alone().with("a", func(d *registry.Device) { d.SceneID = "tiny" }))
		c.expectNewConfig(config(device, 25))
		if got := c.frame()[0]; got != 0 {
			t.Errorf("first frame = %d, from the scene that was left", got)
		}
		if elapsed := time.Since(changed); elapsed != 0 {
			t.Errorf("shown after %v", elapsed)
		}
	})

	bubble(t, "89-9 a pending frame of the scene that was left is not sent after the new CONFIG", func(t *testing.T) {
		h := startUnbuffered(t, testScenes, alone())
		var slow atomic.Bool
		h.server.Render = renderWith(func(width, height, frame int) []byte {
			if slow.Load() {
				time.Sleep(time.Second)
				frame += 100 // The new scene has to differ from the image being sent.
			}
			return testImage(width, height, frame)
		})
		c := h.connect(device)
		c.expectConfig(config(device, testFPS))
		time.Sleep(10*testPeriod + testPeriod/2) // Frame 0 is being sent, frame 10 is pending.
		slow.Store(true)
		h.apply(scenes{"small": {Width: 3, Height: 2, TargetFPS: 25}}, alone())
		c.expectNewConfig(config(device, 25))
		if got := c.frame()[0]; got != 100 {
			t.Errorf("first frame = %d, from the scene that was left", got)
		}
	})

	bubble(t, "89-9 a modified scene restarts without CONFIG when its cadence is the same", func(t *testing.T) {
		h := start(t, testScenes, alone())
		c := h.connect(device)
		c.expectConfig(config(device, testFPS))
		for range 10 {
			c.frame()
		}
		h.apply(scenes{"small": {Version: 2, Width: 3, Height: 2, TargetFPS: testFPS}}, alone())
		if got := c.frame()[0]; got != 0 {
			t.Errorf("first frame = %d", got)
		}
	})

	bubble(t, "89-9 a removed scene turns the screen black, once", func(t *testing.T) {
		h := start(t, testScenes, alone())
		c := h.connect(device)
		c.expectConfig(config(device, testFPS))
		h.apply(nil, alone().with("a", func(d *registry.Device) { d.SceneID = "" }))
		c.expectNewConfig(config(device, 1))
		if pixels := c.frame(); !bytes.Equal(pixels, make([]byte, len(pixels))) {
			t.Error("not black")
		}
		if data, err := c.tryRead(time.Minute); err == nil {
			t.Errorf("then received %x", data)
		}
	})

	bubble(t, "89-6 the same registry again has no effect", func(t *testing.T) {
		devices := alone()
		black := registry.Device{TokenPrefix: "pb", TokenHash: "other", Width: 2, Height: 2, Brightness: 1}
		devices["b"] = black
		h := start(t, testScenes, devices)
		a, b := h.connect(device), h.connect(black)
		a.expectConfig(config(device, testFPS))
		b.expectConfig(config(black, 1))
		b.frame()
		for i := range 20 {
			h.apply(testScenes, devices)
			if got := a.frame()[0]; got != byte(i) { // Neither CONFIG, nor a restart.
				t.Fatalf("frame %d, want %d", got, i)
			}
		}
		if data, err := b.tryRead(time.Minute); err == nil {
			t.Errorf("the black device received %x", data)
		}
	})
}

// textScene shows a part of an E, larger than its 3x2 pixels. extra adds fields to
// the node.
func textScene(extra string) registry.Scene {
	node := `{"type":"text","text":"E","x":0,"y":-1,"color":"#ff0000","size":"small"` + extra + `}`
	return registry.Scene{Width: 3, Height: 2, TargetFPS: testFPS, Config: `{"version":1,"nodes":[` + node + `]}`}
}

func renderText(shown registry.Scene) func(int) []byte {
	return scene.New(shown.Width, shown.Height, shown.TargetFPS, shown.Config).Frame
}

func TestRendering(t *testing.T) {
	bubble(t, "89-10 a scene is evaluated once for all its devices, expanded and capped for each", func(t *testing.T) {
		same := registry.Device{TokenPrefix: "pa", TokenHash: "sa", Width: 3, Height: 2, SceneID: "small"}
		large := registry.Device{TokenPrefix: "pb", TokenHash: "sb", Width: 6, Height: 4, SceneID: "small"}
		capped := registry.Device{TokenPrefix: "pc", TokenHash: "sc", Width: 6, Height: 4, MaxFPS: 20, SceneID: "small"}
		h := start(t, testScenes, devices{"a": same, "b": large, "c": capped})
		a, b, c := h.connect(same), h.connect(large), h.connect(capped)
		time.Sleep(12*testPeriod + testPeriod/2)
		synctest.Wait()

		evaluations := h.takeEvaluations()
		for i, got := range evaluations {
			if want := (evaluation{3, 2, i}); got != want {
				t.Errorf("evaluation %d = %+v, want %+v", i, got, want)
			}
		}
		if len(evaluations) != 13 {
			t.Errorf("%d evaluations, want 13", len(evaluations))
		}

		a.expectConfig(config(same, testFPS))
		b.expectConfig(config(large, testFPS))
		c.expectConfig(config(capped, 17)) // One frame out of 3.
		for frame := range 13 {
			small := testImage(3, 2, frame)
			if got := a.frame(); !bytes.Equal(got, small) {
				t.Fatalf("frame %d at scale 1 = %v", frame, got)
			}
			enlarged := b.frame()
			for y := range 4 {
				for x := range 6 {
					got := enlarged[protocol.PixelOffset(6, x, y):][:3]
					want := small[protocol.PixelOffset(3, x/2, y/2):][:3]
					if !bytes.Equal(got, want) {
						t.Fatalf("frame %d, pixel (%d, %d) = %v, want %v", frame, x, y, got, want)
					}
				}
			}
			if frame%3 == 0 {
				if got := c.frame(); !bytes.Equal(got, enlarged) {
					t.Fatalf("capped device: frame %d, want %d", got[0], frame)
				}
			}
		}
	})

	bubble(t, "89-10 a device that joins gets the current frame at once, without another evaluation", func(t *testing.T) {
		devices := alone()
		late := registry.Device{TokenPrefix: "pb", TokenHash: "sb", Width: 6, Height: 4, MaxFPS: 1, SceneID: "small"}
		devices["b"] = late
		h := start(t, testScenes, devices)
		h.connect(devices["a"])
		time.Sleep(7*testPeriod + testPeriod/2)
		synctest.Wait()
		h.takeEvaluations()
		joined := time.Now()
		c := h.connect(late)
		c.expectConfig(config(late, 1))
		if got := c.frame()[0]; got != 7 || time.Since(joined) != 0 {
			t.Errorf("frame %d after %v, want 7 at once", got, time.Since(joined))
		}
		if got := h.takeEvaluations(); len(got) != 0 {
			t.Errorf("evaluated again: %v", got)
		}
	})

	bubble(t, "89-10 a scene no connected device shows is not evaluated", func(t *testing.T) {
		h := start(t, testScenes, alone())
		time.Sleep(time.Second)
		if got := h.takeEvaluations(); len(got) != 0 {
			t.Errorf("before any connection: %v", got)
		}
		c := h.connect(alone()["a"])
		c.expectConfig(config(alone()["a"], testFPS))
		c.frame()
		c.conn.CloseNow()
		synctest.Wait()
		h.takeEvaluations()
		time.Sleep(time.Second)
		if got := h.takeEvaluations(); len(got) != 0 {
			t.Errorf("after the last one: %v", got)
		}
	})

	bubble(t, "89-10 a scene that does not fit leaves the device black, and is logged once", func(t *testing.T) {
		device := registry.Device{TokenPrefix: "pa", TokenHash: "sa", Width: 6, Height: 2, SceneID: "small"}
		h := start(t, testScenes, devices{"a": device})
		c := h.connect(device)
		c.expectConfig(config(device, 1))
		if pixels := c.frame(); !bytes.Equal(pixels, make([]byte, len(pixels))) {
			t.Error("not black")
		}
		h.apply(testScenes, devices{"a": device})
		if got := h.logged("scene refused"); got != 1 {
			t.Errorf("logged %d times", got)
		}
	})

	bubble(t, "107-2 107-5 a still text cut by the panel is sent once", func(t *testing.T) {
		h := start(t, scenes{"small": textScene("")}, alone())
		h.server.Render = renderText
		c := h.connect(alone()["a"])
		c.expectConfig(config(alone()["a"], testFPS))
		if pixels := c.frame(); bytes.Equal(pixels, make([]byte, len(pixels))) {
			t.Error("black")
		}
		if data, err := c.tryRead(time.Minute); err == nil {
			t.Errorf("then received %x", data)
		}
	})

	bubble(t, "107-3 a scrolling text goes on when the registry changes around it", func(t *testing.T) {
		scrolling := textScene(`,"scroll":{"direction":"left","speed":50}`)
		h := start(t, scenes{"small": scrolling}, alone())
		h.server.Render = renderText
		c := h.connect(alone()["a"])
		c.expectConfig(config(alone()["a"], testFPS))
		time.Sleep(3*testPeriod + testPeriod/2)
		same := scrolling
		same.Config = strings.Replace(scrolling.Config, `"x":0,"y":-1`, `"y":-1,"x":0`, 1) // Written otherwise.
		h.apply(scenes{"small": same, "other": textScene("")}, alone())
		time.Sleep(testPeriod)
		synctest.Wait()
		normalized, err := scene.Normalize([]byte(scrolling.Config))
		if err != nil {
			t.Fatal(err)
		}
		drawing := scene.New(3, 2, testFPS, normalized)
		for frame := range 5 {
			if got := c.frame(); !bytes.Equal(got, drawing.Frame(frame)) {
				t.Errorf("frame %d = %v, want %v", frame, got, drawing.Frame(frame))
			}
		}
	})

	bubble(t, "a config that can not be drawn leaves its devices black, is logged once and affects no other", func(t *testing.T) {
		devices := alone()
		other := registry.Device{TokenPrefix: "pb", TokenHash: "sb", Width: 3, Height: 2, SceneID: "later"}
		devices["b"] = other
		list := scenes{"small": testScenes["small"], "later": testScenes["small"]}
		later := list["later"]
		later.Config = `{"version":1,"nodes":[{"type":"later"}]}`
		list["later"] = later
		h := newHarness(t)
		h.server.Restore(newRegistry(t, list, devices), time.Now()) // As saved by a previous run.
		h.listen()
		h.apply(list, devices)

		a, b := h.connect(devices["a"]), h.connect(other)
		b.expectConfig(config(other, 1))
		if pixels := b.frame(); !bytes.Equal(pixels, make([]byte, len(pixels))) {
			t.Error("not black")
		}
		a.expectConfig(config(devices["a"], testFPS))
		for range 5 {
			a.frame()
		}
		if got := h.logged("scene refused"); got != 1 {
			t.Errorf("logged %d times", got)
		}
	})

	bubble(t, "a slow device skips to the latest frame, and delays no other", func(t *testing.T) {
		devices := alone()
		other := registry.Device{TokenPrefix: "pb", TokenHash: "sb", Width: 3, Height: 2, SceneID: "small"}
		devices["b"] = other
		h := startUnbuffered(t, testScenes, devices)
		slow, fast := h.connect(devices["a"]), h.connect(other)
		slow.expectConfig(config(devices["a"], testFPS))
		fast.expectConfig(config(other, testFPS))
		for frame := range 100 {
			if got := fast.frame()[0]; got != byte(frame) {
				t.Fatalf("fast device: frame %d, want %d", got, frame)
			}
		}
		slow.frame() // The one whose sending was blocked.
		if got := slow.frame()[0]; got < 99 {
			t.Errorf("slow device: frame %d, want the latest", got)
		}
	})

	bubble(t, "a late loop skips frames and keeps pace", func(t *testing.T) {
		h := start(t, testScenes, alone())
		var frames []int
		h.server.Render = renderWith(func(width, height, frame int) []byte {
			frames = append(frames, frame)
			if frame == 2 {
				time.Sleep(testPeriod * 5 / 2)
			}
			return testImage(width, height, frame)
		})
		h.connect(alone()["a"])
		time.Sleep(7*testPeriod + testPeriod/2)
		synctest.Wait()
		if want := []int{0, 1, 2, 4, 5, 6, 7}; !slices.Equal(frames, want) {
			t.Errorf("frames = %v, want %v", frames, want)
		}
	})
}

// closeWithin fails if Close takes longer. What it leaves running fails the bubble.
func (h *harness) closeWithin(limit time.Duration) {
	h.Helper()
	started := time.Now()
	h.server.Close()
	if elapsed := time.Since(started); elapsed > limit {
		h.Errorf("stopped after %v", elapsed)
	}
	h.takeEvaluations()
	time.Sleep(time.Second)
	if got := h.takeEvaluations(); len(got) != 0 {
		h.Errorf("still rendering: %v", got)
	}
}

func TestShutdown(t *testing.T) {
	device := alone()["a"]

	bubble(t, "the devices are told, authenticated or not", func(t *testing.T) {
		h := start(t, testScenes, alone())
		streaming, silent := h.connect(device), h.dial()
		streaming.expectConfig(config(device, testFPS))
		go h.server.Close()
		streaming.expectGoingAway()
		silent.expectGoingAway()
		h.closeWithin(0)
	})

	bubble(t, "a device that does not read is cut", func(t *testing.T) {
		h := startUnbuffered(t, testScenes, alone())
		h.connect(device)
		time.Sleep(time.Second)
		h.closeWithin(writeTimeout + closeTimeout)
	})

	// The library waits without any limit for the rest of a message that was
	// started, when it closes a connection.
	bubble(t, "a message left unfinished does not hold it back", func(t *testing.T) {
		h := start(t, testScenes, alone())
		c := h.connect(device)
		c.expectConfig(config(device, testFPS))
		writer, err := c.conn.Writer(context.Background(), websocket.MessageBinary)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write(make([]byte, 8*maxMessageSize)); err != nil { // Flushed in part.
			t.Fatal(err)
		}
		synctest.Wait()
		h.closeWithin(closeTimeout)
	})

	bubble(t, "nothing is accepted afterwards", func(t *testing.T) {
		h := start(t, testScenes, alone())
		h.server.Close()
		h.apply(testScenes, alone())
		response, err := (&http.Client{Transport: h.transport}).Get("http://renderer.example.com/")
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusServiceUnavailable {
			t.Error(fmt.Sprint("status ", response.StatusCode))
		}
	})
}
