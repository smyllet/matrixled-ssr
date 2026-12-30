package device

import (
	"bytes"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
	"github.com/smyllet/matrixled-ssr/renderer/internal/scene"
)

func TestFrameEncoder(t *testing.T) {
	// The limits are the last count for which 7 + 5 × count < 9 + 3 × pixels.
	for _, test := range []struct {
		width, height uint16
		limit         int
	}{
		{1, 1, 0}, // Both sizes are equal for one pixel.
		{3, 2, 3},
		{64, 32, 1229},
		{256, 256, 39321},
	} {
		t.Run(fmt.Sprintf("the smallest frame is sent, FULL when equal: %dx%d", test.width, test.height), func(t *testing.T) {
			pixels := int(test.width) * int(test.height)
			for _, changed := range []int{0, 1, test.limit, test.limit + 1, pixels} {
				before, after := make([]byte, pixels*3), make([]byte, pixels*3)
				for i := pixels - changed; i < pixels; i++ { // The last ones have the highest indexes.
					after[i*3+i%3] = 1
				}
				encoder := frameEncoder{width: test.width, height: test.height}
				c := client{T: t, width: test.width, height: test.height}
				c.decode(encoder.encode(before))
				message := encoder.encode(after)

				if changed == 0 {
					if message != nil {
						t.Errorf("identical image: sent %.40x", message)
					}
					continue
				}
				kind, size := byte(protocol.TypeFullFrame), 9+3*pixels
				if changed <= test.limit {
					kind, size = protocol.TypeDeltaFrame, 7+5*changed
				}
				if message[0] != kind || len(message) != size {
					t.Errorf("%d pixels changed: type %d of %d bytes, want type %d of %d", changed, message[0], len(message), kind, size)
				}
				if !bytes.Equal(c.decode(message), after) {
					t.Errorf("%d pixels changed: wrong image", changed)
				}
			}
		})
	}

	t.Run("35-1 every multi-byte value is little-endian", func(t *testing.T) {
		encoder := frameEncoder{width: 64, height: 32, sequence: 0x01020303}
		encoder.encode(make([]byte, 64*32*3))
		after := make([]byte, 64*32*3)
		copy(after[0x0102*3:], []byte{7, 8, 9})
		want := []byte{0x04, 0x04, 0x03, 0x02, 0x01, 0x01, 0x00, 0x02, 0x01, 7, 8, 9}
		if got := encoder.encode(after); !bytes.Equal(got, want) {
			t.Errorf("sent %x, want %x", got, want)
		}
	})
}

// dotImage moves a dot over the whole image: a frame computed from an image the
// device never received would leave an old dot behind. The first byte is the frame.
func dotImage(width, height, frame int) []byte {
	pixels := make([]byte, width*height*3)
	pixels[0] = byte(frame)
	pixels[(1+frame%(width*height-1))*3+1] = 255
	return pixels
}

func TestFrames(t *testing.T) {
	device := alone()["a"]

	expectStart := func(t *testing.T, c *client) {
		t.Helper()
		c.expectConfig(config(device, testFPS))
		for i, want := range []byte{protocol.TypeFullFrame, protocol.TypeDeltaFrame, protocol.TypeDeltaFrame} {
			data := c.read()
			if data[0] != want {
				t.Fatalf("frame %d has type %d, want %d", i, data[0], want)
			}
			c.decode(data)
		}
	}

	bubble(t, "35-2 a session starts with a FULL_FRAME, then sends the changes", func(t *testing.T) {
		h := start(t, testScenes, alone())
		h.server.Render = renderWith(dotImage) // Almost black: a delta from a black image would be smaller.
		expectStart(t, h.connect(device))
	})

	bubble(t, "35-3 a reconnection starts with a FULL_FRAME again", func(t *testing.T) {
		h := start(t, testScenes, alone())
		h.server.Render = renderWith(dotImage)
		first := h.connect(device)
		expectStart(t, first)
		expectStart(t, h.connect(device)) // Replaces a connection still open.
		first.conn.CloseNow()
		synctest.Wait()
		expectStart(t, h.connect(device))
	})

	bubble(t, "35-4 an image identical to the previous one is not sent, nor numbered", func(t *testing.T) {
		h := start(t, testScenes, alone())
		h.server.Render = renderWith(func(width, height, frame int) []byte { return testImage(width, height, frame/testFPS) })
		c := h.connect(device)
		c.expectConfig(config(device, testFPS))
		connected := time.Now()
		for second := range 5 {
			if got := c.frame()[0]; got != byte(second) || time.Since(connected) != time.Duration(second)*time.Second {
				t.Fatalf("image %d after %v, want %d", got, time.Since(connected), second)
			}
		}
	})

	bubble(t, "35-4 another scene with the same image sends nothing", func(t *testing.T) {
		h := start(t, testScenes, alone())
		h.server.Render = renderWith(func(width, height, _ int) []byte { return testImage(width, height, 0) })
		c := h.connect(device)
		c.expectConfig(config(device, testFPS))
		c.frame()
		h.apply(scenes{"small": {Version: 2, Width: 3, Height: 2, TargetFPS: testFPS}}, alone())
		if data, err := c.tryRead(time.Minute); err == nil {
			t.Errorf("received %x", data)
		}
	})

	bubble(t, "35-4 a new brightness over a still image sends CONFIG alone", func(t *testing.T) {
		h := start(t, testScenes, alone())
		h.server.Render = renderWith(func(width, height, _ int) []byte { return testImage(width, height, 0) })
		c := h.connect(device)
		c.expectConfig(config(device, testFPS))
		c.frame()
		brighter := alone().with("a", func(d *registry.Device) { d.Brightness = 200 })
		h.apply(testScenes, brighter)
		c.expectConfig(config(brighter["a"], testFPS))
		if data, err := c.tryRead(time.Minute); err == nil {
			t.Errorf("received %x", data)
		}
	})

	bubble(t, "a device that skips frames and changes scene always shows an exact image", func(t *testing.T) {
		device := registry.Device{TokenPrefix: "pa", TokenHash: "sa", Width: 6, Height: 4, SceneID: "native"}
		all := scenes{
			"native":   {Width: 6, Height: 4, TargetFPS: testFPS},
			"enlarged": {Width: 3, Height: 2, TargetFPS: 25},
		}
		h := startUnbuffered(t, all, devices{"a": device})
		h.server.Render = renderWith(dotImage)
		c := h.connect(device)
		c.expectConfig(config(device, testFPS))

		skipped, deltas := 0, 0
		follow := func(shown registry.Scene) {
			previous := -1
			for i := range 30 {
				data := c.read()
				image := c.decode(data)
				frame := int(image[0])
				want := scene.Expand(dotImage(shown.Width, shown.Height, frame), shown.Width, device.Width/shown.Width)
				if !bytes.Equal(image, want) {
					t.Fatalf("scene %dx%d, frame %d: shows %v, want %v", shown.Width, shown.Height, frame, image, want)
				}
				if previous >= 0 && frame > previous+1 {
					skipped++
					if data[0] == protocol.TypeDeltaFrame {
						deltas++
					}
				}
				previous = frame
				time.Sleep(time.Duration(i%4) * testPeriod * 3 / 2)
			}
		}
		follow(all["native"])
		device.SceneID = "enlarged"
		h.apply(all, devices{"a": device})
		c.expectNewConfig(config(device, 25))
		follow(all["enlarged"])
		if skipped == 0 || deltas == 0 {
			t.Errorf("%d skips, %d of them followed by a DELTA_FRAME", skipped, deltas)
		}
	})
}
