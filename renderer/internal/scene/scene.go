// Package scene draws what the scenes show. For now all of them show the same
// animated test pattern, whatever their configuration.
package scene

import "github.com/smyllet/matrixled-ssr/renderer/internal/protocol"

const (
	maxCornerSize = 3

	// levels is the number of steps of each background gradient. It is kept dark,
	// for the glyph and the corners to stand out.
	levels = 32

	glyphWidth  = 5
	glyphHeight = 7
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
var glyph = [glyphHeight]string{
	"#####",
	"#    ",
	"#    ",
	"#### ",
	"#    ",
	"#    ",
	"#    ",
}

// Render draws the given frame into a new RGB888 row-major image. An orange F
// crosses the panel from left to right, one pixel per frame. The corners are red,
// green, blue and white in reading order, and the background gets redder
// rightwards, bluer downwards. A panel too small for the F shows a part of it.
func Render(width, height, frame int) []byte {
	pixels := make([]byte, width*height*3)
	set := func(x, y int, c color) {
		copy(pixels[protocol.PixelOffset(width, x, y):], c[:])
	}

	for y := range height {
		for x := range width {
			set(x, y, color{uint8(x * levels / width), 0, uint8(y * levels / height)})
		}
	}

	cornerSize := min(maxCornerSize, width/2, height/2)
	for y := range cornerSize {
		for x := range cornerSize {
			set(x, y, red)
			set(width-1-x, y, green)
			set(x, height-1-y, blue)
			set(width-1-x, height-1-y, white)
		}
	}

	// Less than half of each side, so that the F leaves the corners visible.
	scale := max(1, min(height/(2*glyphHeight), width/(2*glyphWidth)))
	top := max(0, (height-glyphHeight*scale)/2)
	for row := range min(glyphHeight*scale, height) {
		for column := range min(glyphWidth*scale, width) {
			if glyph[row/scale][column/scale] == '#' {
				set((frame+column)%width, top+row, orange)
			}
		}
	}
	return pixels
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
