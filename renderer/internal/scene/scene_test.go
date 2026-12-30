package scene

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
)

func at(pixels []byte, width, x, y int) color {
	return color(pixels[protocol.PixelOffset(width, x, y):][:3])
}

func TestRender(t *testing.T) {
	const width, height = 64, 32

	t.Run("the corners tell the orientation", func(t *testing.T) {
		first := Render(width, height, 0)
		for _, corner := range []struct {
			x, y int
			want color
		}{
			{0, 0, red}, {width - 1, 0, green}, {0, height - 1, blue}, {width - 1, height - 1, white},
		} {
			if got := at(first, width, corner.x, corner.y); got != corner.want {
				t.Errorf("pixel (%d, %d) = %v, want %v", corner.x, corner.y, got, corner.want)
			}
		}
	})

	t.Run("the glyph moves right by one pixel per frame and wraps", func(t *testing.T) {
		const glyphTop = 9
		for frame := range 2 * width {
			pixels := Render(width, height, frame)
			if got := at(pixels, width, frame%width, glyphTop); got != orange {
				t.Fatalf("frame %d: left edge of the glyph = %v, want %v", frame, got, orange)
			}
			if bytes.Equal(pixels, Render(width, height, frame+1)) {
				t.Fatalf("frames %d and %d are identical", frame, frame+1)
			}
		}
	})

	for _, size := range [][2]int{{1, 1}, {1, 2}, {2, 1}, {3, 3}, {7, 5}, {16, 16}, {65536, 1}, {1, 65536}, {256, 256}} {
		t.Run(fmt.Sprintf("89-10 any geometry is drawn: %dx%d", size[0], size[1]), func(t *testing.T) {
			for _, frame := range []int{0, 1, size[0] - 1, size[0], 1 << 40} {
				if got, want := len(Render(size[0], size[1], frame)), size[0]*size[1]*3; got != want {
					t.Fatalf("image of %d bytes, want %d", got, want)
				}
			}
		})
	}
}

func TestExpand(t *testing.T) {
	image := Render(5, 3, 0)

	t.Run("89-10 each pixel becomes a block", func(t *testing.T) {
		const scale = 3
		expanded := Expand(image, 5, scale)
		if len(expanded) != len(image)*scale*scale {
			t.Fatalf("%d bytes", len(expanded))
		}
		for y := range 3 * scale {
			for x := range 5 * scale {
				if got, want := at(expanded, 5*scale, x, y), at(image, 5, x/scale, y/scale); got != want {
					t.Fatalf("pixel (%d, %d) = %v, want %v", x, y, got, want)
				}
			}
		}
	})

	t.Run("a scale of 1 changes nothing", func(t *testing.T) {
		if !slices.Equal(Expand(image, 5, 1), image) {
			t.Error("the image changed")
		}
	})
}
