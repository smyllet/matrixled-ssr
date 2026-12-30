package device

import (
	"time"

	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
)

const (
	leaseCheckInterval = time.Second

	// minLease leaves time for the next contact, which comes 50 seconds after the
	// previous one at most while the platform is reachable. A shorter lease would
	// expire over and over.
	minLease = time.Minute
)

// Restore gives the server the registry of a previous run, before it serves. It
// is not a contact: the leases go on from the last one.
func (s *Server) Restore(r *registry.Registry, contact time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.registry = r
	s.contact = contact
	s.logRefusedScenes(nil, r)
}

// Contact re-arms every lease: the platform still vouches for the registry.
func (s *Server) Contact() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.contact = time.Now()
}

// State returns the registry, nil before the first one, and the last contact.
func (s *Server) State() (*registry.Registry, time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.registry, s.contact
}

// checkLease refuses a device the platform has not vouched for in too long. The
// caller holds the mutex.
func (s *Server) checkLease(device registry.Device) *refusal {
	// Both times come from the monotonic clock: setting the system clock neither
	// cuts a device nor extends its lease.
	if device.OfflineGrace == 0 || time.Since(s.contact) < max(device.OfflineGrace, minLease) {
		return nil
	}
	return &refusal{protocol.CodeLeaseExpired, "lease expired: the renderer has lost the platform"}
}

// watchLeases ends the sessions whose lease expires: a connected device never
// authenticates again.
func (s *Server) watchLeases() {
	ticker := time.NewTicker(leaseCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.endExpired()
		}
	}
}

func (s *Server) endExpired() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, current := range s.sessions {
		if expired := s.checkLease(current.device); expired != nil {
			s.end(current, *expired)
		}
	}
}
