package device

import (
	"fmt"
	"time"

	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
)

// session is an authenticated connection. Everything but id and wake is guarded by
// the mutex of the server; the connection takes what it has to send with take.
type session struct {
	id string // of the device
	// wake holds a token when next has something new.
	wake chan struct{}
	next outbox

	device registry.Device
	output registry.Output
	config protocol.Config // the latest one, sent or about to be
	group  *group          // nil on a black screen
	// evaluated is the number of the last frame given to this session, or
	// notStarted when it has none of its group yet.
	evaluated int
}

const notStarted = -1

// outbox is what a connection has to do next. It keeps one frame at most: a newer
// one takes its place, and a slow device delays nobody.
type outbox struct {
	end    error
	config *protocol.Config
	pixels []byte
}

func (s *session) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// due tells whether the session has to receive this frame of its group. It
// compares the periods frames belong to, rather than testing a multiple that a
// late loop could always skip.
func (s *session) due(frame int) bool {
	return s.evaluated == notStarted || frame/s.output.Every != s.evaluated/s.output.Every
}

func (s *Server) take(current *session) outbox {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := current.next
	current.next = outbox{end: next.end}
	return next
}

func (s *Server) deviceByPrefix(prefix string) (registry.Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.registry.DeviceByPrefix(prefix)
}

// register opens the session of a device whose credential was verified, and
// evicts the previous one. It returns errStale if the registry no longer holds
// that credential.
func (s *Server) register(verified registry.Device, hello protocol.DeviceHello) (*session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errShutdown
	}
	device, ok := s.registry.Device(verified.ID)
	if !ok || !sameCredential(device, verified) {
		return nil, errStale
	}
	if expired := s.checkLease(device); expired != nil {
		return nil, *expired
	}
	if int(hello.Width) != device.Width || int(hello.Height) != device.Height {
		return nil, refusal{protocol.CodeGeometryMismatch, fmt.Sprintf("declared %dx%d, expected %dx%d",
			hello.Width, hello.Height, device.Width, device.Height)}
	}
	if previous := s.sessions[device.ID]; previous != nil {
		s.end(previous, refusal{protocol.CodeReplaced, "replaced by a newer connection"})
	}
	current := &session{id: device.ID, wake: make(chan struct{}, 1), device: device}
	s.sessions[device.ID] = current
	s.show(current)
	return current, nil
}

// unregister forgets a connection that ended, unless end already did.
func (s *Server) unregister(old *session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessions[old.id] == old {
		delete(s.sessions, old.id)
		s.leave(old)
	}
}

// end makes a connection close. Nothing more is computed for it.
func (s *Server) end(old *session, reason refusal) {
	delete(s.sessions, old.id)
	s.leave(old)
	old.next = outbox{end: reason}
	old.signal()
}

// Apply replaces the registry by the one just received, which is a contact, and
// brings each connection in line with it. What did not change has no effect.
func (s *Server) Apply(next *registry.Registry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.registry
	s.registry = next
	s.contact = time.Now()
	if s.closed {
		return // Kept for State: the next start must know of a revocation.
	}
	s.logRefusedScenes(previous, next)

	for id, current := range s.sessions {
		device, ok := next.Device(id)
		switch {
		case !ok:
			s.end(current, refusal{protocol.CodeRevoked, "device removed from this renderer"})
		case !sameCredential(device, current.device):
			s.end(current, refusal{protocol.CodeRevoked, "credential replaced"})
		case device.Width != current.device.Width || device.Height != current.device.Height:
			s.end(current, refusal{protocol.CodeGeometryMismatch, fmt.Sprintf("the geometry is now %dx%d", device.Width, device.Height)})
		default:
			current.device = device
			s.show(current)
		}
	}
}

// logRefusedScenes does not repeat what the previous registry already refused.
func (s *Server) logRefusedScenes(previous, next *registry.Registry) {
	for id, device := range next.Devices() {
		_, err := next.Output(device)
		if err == nil {
			continue
		}
		if previous != nil {
			if old, ok := previous.Device(id); ok && old.SceneID == device.SceneID {
				if _, known := previous.Output(old); known != nil && known.Error() == err.Error() {
					continue
				}
			}
		}
		s.Log.Error("scene refused, the device stays black", "device", id, "scene", device.SceneID, "reason", err)
	}
}

// show queues what differs between what a session displays and what the registry
// says. A new session has everything to receive.
func (s *Server) show(current *session) {
	output, _ := s.registry.Output(current.device) // Apply logs the error.
	started := current.output != registry.Output{}
	sameImage := started && output.Scene == current.output.Scene
	current.output = output

	config := protocol.Config{
		Width:           uint16(current.device.Width),
		Height:          uint16(current.device.Height),
		Brightness:      current.device.Brightness,
		TargetFPS:       output.FPS,
		StatusIntervalS: statusIntervalS,
	}
	if config != current.config {
		current.config = config
		current.next.config = &config
		current.signal()
	}
	if sameImage {
		return
	}

	s.leave(current)
	// A pending frame shows the scene that was just left.
	current.next.pixels = nil
	if output.Black() {
		current.next.pixels = make([]byte, current.device.Width*current.device.Height*3)
		current.signal()
		return
	}
	s.join(current, output.Scene)
}

func sameCredential(a, b registry.Device) bool {
	return a.TokenPrefix == b.TokenPrefix && a.TokenHash == b.TokenHash
}
