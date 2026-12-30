package device

import "github.com/smyllet/matrixled-ssr/renderer/internal/protocol"

// frameEncoder turns the images of one connection into frames. It compares them
// to the last one sent, not to the last one rendered: a slow device skips some.
type frameEncoder struct {
	width, height uint16
	sequence      uint32
	sent          []byte                // nil before the first frame
	changes       []protocol.DeltaEntry // reused from one frame to the next
}

// encode returns the smallest message that makes the device show an image, or nil
// if it already does. It keeps the image, and expects the message to be sent.
func (e *frameEncoder) encode(pixels []byte) []byte {
	var message []byte
	if e.sent != nil && e.diff(pixels) {
		if len(e.changes) == 0 {
			return nil
		}
		message = protocol.DeltaFrame{Sequence: e.sequence, Entries: e.changes}.Encode()
	} else {
		message = protocol.FullFrame{Sequence: e.sequence, Width: e.width, Height: e.height, Pixels: pixels}.Encode()
	}
	e.sent = pixels
	e.sequence++
	return message
}

// diff lists the pixels to change. It gives up, and returns false, as soon as a
// DELTA_FRAME would not be smaller than a FULL_FRAME. This also keeps the count
// within its 16 bits: the largest panel gives up at 39,322 pixels.
func (e *frameEncoder) diff(pixels []byte) bool {
	fullSize := protocol.FullFrameSize(e.width, e.height)
	e.changes = e.changes[:0]
	for i := 0; i < len(pixels); i += 3 {
		r, g, b := pixels[i], pixels[i+1], pixels[i+2]
		if r == e.sent[i] && g == e.sent[i+1] && b == e.sent[i+2] {
			continue
		}
		if protocol.DeltaFrameSize(len(e.changes)+1) >= fullSize {
			return false
		}
		e.changes = append(e.changes, protocol.DeltaEntry{Index: uint16(i / 3), R: r, G: g, B: b})
	}
	return true
}
