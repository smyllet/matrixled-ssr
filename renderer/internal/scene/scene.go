// Package scene draws the hard-coded scene of the renderer.
package scene

import "github.com/smyllet/matrixled-ssr/renderer/internal/protocol"

const (
	Width  = 64
	Height = 32

	cornerSize = 3
	glyphScale = 2
	glyphTop   = 9
)

type color [3]uint8

var (
	red    = color{255, 0, 0}
	green  = color{0, 255, 0}
	blue   = color{0, 0, 255}
	white  = color{255, 255, 255}
	orange = color{255, 128, 0}
)

// An F has no symmetry: mirrored, rotated or transposed, it no longer reads.
var glyph = [...]string{
	"#####",
	"#    ",
	"#    ",
	"#### ",
	"#    ",
	"#    ",
	"#    ",
}

// Render draws the given frame into a new RGB888 row-major image. An orange F
// crosses the panel from left to right, one pixel per frame, so that two
// consecutive frames always differ. The corners are red, green, blue and white
// in reading order, and the background gets redder rightwards, bluer downwards.
func Render(frame int) []byte {
	pixels := make([]byte, Width*Height*3)
	set := func(x, y int, c color) {
		copy(pixels[protocol.PixelOffset(Width, x, y):], c[:])
	}

	for y := range Height {
		for x := range Width {
			set(x, y, color{uint8(x / 2), 0, uint8(y)})
		}
	}

	for y := range cornerSize {
		for x := range cornerSize {
			set(x, y, red)
			set(Width-1-x, y, green)
			set(x, Height-1-y, blue)
			set(Width-1-x, Height-1-y, white)
		}
	}

	for row, line := range glyph {
		for column, cell := range line {
			if cell != '#' {
				continue
			}
			for dy := range glyphScale {
				for dx := range glyphScale {
					x := (frame + column*glyphScale + dx) % Width
					set(x, glyphTop+row*glyphScale+dy, orange)
				}
			}
		}
	}
	return pixels
}
