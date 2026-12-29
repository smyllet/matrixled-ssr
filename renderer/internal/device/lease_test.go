package device

import (
	"testing"
	"time"

	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
)

const testGrace = time.Hour

// leased is a registry of one black device, which receives nothing on its own.
func leased(grace time.Duration) devices {
	return devices{"a": {TokenPrefix: "pa", TokenHash: "secret", Width: 3, Height: 2, OfflineGrace: grace}}
}

// connectBlack opens a session and reads all it has to receive.
func (h *harness) connectBlack(d registry.Device) *client {
	h.Helper()
	c := h.connect(d)
	c.expectConfig(config(d, 1))
	c.frame()
	return c
}

func (c *client) expectSilence(duration time.Duration) {
	c.Helper()
	select {
	case m := <-c.background():
		c.Fatalf("received %x, %v", m.data, m.err)
	case <-time.After(duration):
	}
}

// background reads one message without closing the connection when none comes.
func (c *client) background() <-chan message {
	if c.pending == nil {
		c.pending = make(chan message, 1)
		go func() {
			var m message
			m.kind, m.data, m.err = c.conn.Read(c.Context())
			c.pending <- m
		}()
	}
	return c.pending
}

func (c *client) expectLeaseExpired(within time.Duration) {
	c.Helper()
	select {
	case m := <-c.background():
		if e, err := protocol.DecodeError(m.data); m.err != nil || err != nil || e.Code != 0x0A {
			c.Fatalf("received %x, %v, want ERROR 0x0A", m.data, m.err)
		}
	case <-time.After(within):
		c.Fatal("still open")
	}
}

func TestLease(t *testing.T) {
	device := leased(testGrace)["a"]

	bubble(t, "32-3 an expired lease closes an established connection with 0x0A", func(t *testing.T) {
		h := start(t, nil, leased(testGrace))
		c := h.connectBlack(device)
		c.expectSilence(testGrace - time.Second)
		c.expectLeaseExpired(3 * time.Second)
	})

	bubble(t, "32-3 a device that receives frames is closed too", func(t *testing.T) {
		streaming := alone().with("a", func(d *registry.Device) { d.OfflineGrace = time.Minute })
		h := start(t, testScenes, streaming)
		c := h.connect(streaming["a"])
		c.expectConfig(config(streaming["a"], testFPS))
		// Frames would otherwise keep the test going forever.
		defer time.AfterFunc(2*time.Minute, func() { c.conn.CloseNow() }).Stop()
		c.expectError(protocol.CodeLeaseExpired)
	})

	bubble(t, "32-3 each device has its own lease", func(t *testing.T) {
		both := leased(testGrace)
		long := registry.Device{TokenPrefix: "pb", TokenHash: "other", Width: 3, Height: 2, OfflineGrace: 3 * testGrace}
		both["b"] = long
		h := start(t, nil, both)
		first, second := h.connectBlack(device), h.connectBlack(long)
		first.expectLeaseExpired(testGrace + 2*time.Second)
		second.expectSilence(testGrace)
	})

	bubble(t, "32-4 reconnections get 0x0A, a wrong token 0x04, an unknown one 0x04", func(t *testing.T) {
		h := start(t, nil, leased(testGrace))
		time.Sleep(testGrace)
		h.connect(device).expectError(0x0A)
		wrong := device
		wrong.TokenHash = "wrong"
		h.connect(wrong).expectError(0x04)
		unknown := device
		unknown.TokenPrefix = "unknown"
		h.connect(unknown).expectError(0x04)
	})

	bubble(t, "32-4 a removed device gets 0x09 while its lease runs, then 0x04", func(t *testing.T) {
		h := start(t, nil, leased(testGrace))
		c := h.connectBlack(device)
		h.apply(nil, nil)
		c.expectError(0x09)
		h.connect(device).expectError(0x04)
	})

	bubble(t, "32-5 a contact re-arms every lease, before and after they expire", func(t *testing.T) {
		both := leased(testGrace)
		other := registry.Device{TokenPrefix: "pb", TokenHash: "other", Width: 3, Height: 2, OfflineGrace: testGrace}
		both["b"] = other
		h := start(t, nil, both)
		first, second := h.connectBlack(device), h.connectBlack(other)
		time.Sleep(testGrace - 2*time.Second)
		h.server.Contact()
		first.expectSilence(testGrace - 2*time.Second)
		second.expectSilence(time.Millisecond)
		first.expectLeaseExpired(4 * time.Second)
		second.expectLeaseExpired(4 * time.Second)

		h.connect(device).expectError(0x0A)
		h.server.Contact()
		h.connectBlack(device)
		h.connectBlack(other)
	})

	bubble(t, "32-5 a registry is a contact", func(t *testing.T) {
		h := start(t, nil, leased(testGrace))
		time.Sleep(testGrace)
		h.apply(nil, leased(testGrace))
		h.connectBlack(device)
	})

	bubble(t, "32-6 without offline_grace, a device is served for years", func(t *testing.T) {
		h := newHarness(t)
		h.server.Restore(newRegistry(t, nil, leased(0)), time.Now().Add(-10*365*24*time.Hour))
		h.listen()
		c := h.connectBlack(leased(0)["a"])
		c.expectSilence(time.Hour)
	})

	bubble(t, "32-1 restored, a lease goes on from the last contact", func(t *testing.T) {
		h := newHarness(t)
		h.server.Restore(newRegistry(t, nil, leased(testGrace)), time.Now().Add(-testGrace/2))
		h.listen()
		c := h.connectBlack(device)
		c.expectSilence(testGrace/2 - time.Second)
		c.expectLeaseExpired(3 * time.Second)
	})

	bubble(t, "a lease shorter than the time between two contacts does not flap", func(t *testing.T) {
		h := start(t, nil, leased(time.Second))
		c := h.connectBlack(leased(time.Second)["a"])
		c.expectSilence(minLease - time.Second)
		c.expectLeaseExpired(3 * time.Second)
	})
}

// The platform can still send a registry while the renderer stops. It has to
// reach the saved state, or the next start would serve a revoked device.
func TestApplyAfterClose(t *testing.T) {
	h := start(t, nil, leased(testGrace))
	h.server.Close()
	next := newRegistry(t, nil, nil)
	h.server.Apply(next)
	if kept, _ := h.server.State(); kept != next {
		t.Fatal("a registry received while stopping is lost")
	}
}
