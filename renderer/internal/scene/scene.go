// Package scene draws what the scenes show. The reference is the scene section of
// docs/DATA-MODEL.md.
package scene

import (
	"encoding/hex"
	"math/bits"

	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
)

// Drawing is a scene ready to be drawn. It is never modified.
type Drawing struct {
	width, height int
	targetFPS     int
	texts         []text
	still         []byte // The only image of a scene where nothing moves, or nil.
}

// text is a line of characters.
type text struct {
	font   *font
	glyphs []glyph
	width  int
	x, y   int
	color  [3]byte
	speed  int // In pixels per second, negative leftwards and 0 when still.
}

// New prepares a scene from its normalized config. One that Normalize refuses is
// black.
func New(width, height, targetFPS int, config string) *Drawing {
	d := &Drawing{width: width, height: height, targetFPS: targetFPS}
	nodes, _ := decode([]byte(config))
	moving := false
	for _, node := range nodes {
		t := newText(node)
		if t.y >= height || t.y+t.font.height <= 0 {
			continue
		}
		d.texts = append(d.texts, t)
		moving = moving || t.speed != 0
	}
	if !moving {
		d.still = d.draw(0)
	}
	return d
}

func newText(node textNode) text {
	t := text{font: fonts[*node.Size](), x: *node.X, y: *node.Y}
	hex.Decode(t.color[:], []byte(node.Color[1:]))
	for _, character := range node.Text {
		t.glyphs = append(t.glyphs, t.font.glyph(character))
	}
	t.width = len(t.glyphs) * t.font.width
	if node.Scroll != nil {
		t.speed = node.Scroll.Speed
		if node.Scroll.Direction == "left" {
			t.speed = -t.speed
		}
	}
	return t
}

// Frame returns the given frame as an RGB888 row-major image, which must not be
// modified.
func (d *Drawing) Frame(frame int) []byte {
	if d.still != nil {
		return d.still
	}
	return d.draw(frame)
}

func (d *Drawing) draw(frame int) []byte {
	pixels := make([]byte, d.width*d.height*3)
	for i := range d.texts {
		t := &d.texts[i]
		t.draw(pixels, d.width, d.height, t.left(d.width, d.targetFPS, frame))
	}
	return pixels
}

// left returns the abscissa of the text. It depends on the frame number only, so
// that skipped frames do not slow the text down.
func (t *text) left(sceneWidth, targetFPS, frame int) int {
	if t.speed == 0 {
		return t.x
	}
	distance := int64(frame) * int64(max(t.speed, -t.speed)) / int64(targetFPS)
	if t.speed < 0 {
		distance = -distance
	}
	// A text that left the scene entirely comes back from the opposite edge.
	period := int64(sceneWidth + t.width)
	offset := (int64(t.x) + distance + int64(t.width)) % period
	if offset < 0 {
		offset += period
	}
	return int(offset) - t.width
}

// draw paints the lit pixels of the text that are inside the scene.
func (t *text) draw(pixels []byte, width, height, left int) {
	top, bottom := max(0, -t.y), min(t.font.height, height-t.y)
	for i := max(0, -left/t.font.width); i < len(t.glyphs); i++ {
		cell := left + i*t.font.width
		if cell >= width {
			return
		}
		for row := top; row < bottom; row++ {
			for lit := t.glyphs[i][row]; lit != 0; {
				column := bits.LeadingZeros32(lit)
				lit &^= 1 << (31 - column)
				if x := cell + column; x >= 0 && x < width {
					copy(pixels[protocol.PixelOffset(width, x, t.y+row):], t.color[:])
				}
			}
		}
	}
}

// Expand turns each pixel into a block of scale×scale pixels, which loses and
// blurs nothing. It returns the image itself when there is nothing to do.
func Expand(pixels []byte, width, scale int) []byte {
	if scale == 1 {
		return pixels
	}
	expanded := make([]byte, 0, len(pixels)*scale*scale)
	for stride := width * 3; len(pixels) > 0; pixels = pixels[stride:] {
		start := len(expanded)
		for x := 0; x < stride; x += 3 {
			for range scale {
				expanded = append(expanded, pixels[x:x+3]...)
			}
		}
		line := expanded[start:]
		for range scale - 1 {
			expanded = append(expanded, line...)
		}
	}
	return expanded
}
