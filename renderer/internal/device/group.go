package device

import (
	"context"
	"time"

	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
	"github.com/smyllet/matrixled-ssr/renderer/internal/scene"
)

// group is the set of connected devices showing a scene. It has one render loop,
// hence one evaluation and one animation clock.
type group struct {
	stop    context.CancelFunc
	members map[*session]struct{} // guarded by the mutex of the server
	// joined holds a token when a member is waiting for its first frame.
	joined chan struct{}
}

// join adds a session to the group of a scene, which its first member starts.
func (s *Server) join(current *session, shown registry.Scene) {
	g := s.groups[shown]
	if g == nil {
		ctx, stop := context.WithCancel(s.ctx)
		g = &group{stop: stop, members: make(map[*session]struct{}), joined: make(chan struct{}, 1)}
		s.groups[shown] = g
		s.running.Go(func() { s.render(ctx, g, shown) })
	}
	g.members[current] = struct{}{}
	current.group = g
	current.evaluated = notStarted
	select {
	case g.joined <- struct{}{}:
	default:
	}
}

// leave removes a session from its group, which its last member stops.
func (s *Server) leave(current *session) {
	g := current.group
	if g == nil {
		return
	}
	current.group = nil
	delete(g.members, current)
	if len(g.members) == 0 {
		g.stop()
		for shown, candidate := range s.groups {
			if candidate == g {
				delete(s.groups, shown)
			}
		}
	}
}

// render evaluates a scene at its own rate and geometry until ctx is done.
func (s *Server) render(ctx context.Context, g *group, shown registry.Scene) {
	period := time.Second / time.Duration(shown.TargetFPS)
	start := time.Now()
	ticker := time.NewTicker(period)
	defer ticker.Stop()

	current := notStarted
	// images holds the current frame at each scale its members need.
	var images map[int][]byte
	for {
		// The frame number comes from the clock, not from a count of ticks: a late
		// loop skips frames instead of slowing the scene down.
		if frame := int(time.Since(start) / period); frame != current {
			current = frame
			images = map[int][]byte{1: s.Render(shown.Width, shown.Height, frame)}
		}
		s.publish(g, current, shown.Width, images)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-g.joined:
		}
	}
}

// publish gives a frame to the members that are due one. It never waits for a
// device, and enlarges the images without holding the mutex.
func (s *Server) publish(g *group, frame, width int, images map[int][]byte) {
	for _, scale := range s.scalesDue(g, frame) {
		if images[scale] == nil {
			images[scale] = scene.Expand(images[1], width, scale)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for member := range g.members {
		// A member that joined since is missing its image: it woke the loop up.
		if pixels := images[member.output.Scale]; pixels != nil && member.due(frame) {
			member.next.pixels = pixels
			member.evaluated = frame
			member.signal()
		}
	}
}

func (s *Server) scalesDue(g *group, frame int) []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	var scales []int
	for member := range g.members {
		if member.due(frame) {
			scales = append(scales, member.output.Scale)
		}
	}
	return scales
}
