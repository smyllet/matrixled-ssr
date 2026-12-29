package scene

import (
	"bytes"
	"testing"

	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
)

func at(pixels []byte, x, y int) color {
	return color(pixels[protocol.PixelOffset(Width, x, y):][:3])
}

func TestRender(t *testing.T) {
	first := Render(0)
	if len(first) != Width*Height*3 {
		t.Fatalf("image of %d bytes, want %d", len(first), Width*Height*3)
	}

	t.Run("the corners tell the orientation", func(t *testing.T) {
		for _, corner := range []struct {
			x, y int
			want color
		}{
			{0, 0, red}, {Width - 1, 0, green}, {0, Height - 1, blue}, {Width - 1, Height - 1, white},
		} {
			if got := at(first, corner.x, corner.y); got != corner.want {
				t.Errorf("pixel (%d, %d) = %v, want %v", corner.x, corner.y, got, corner.want)
			}
		}
	})

	t.Run("the glyph moves right by one pixel per frame and wraps", func(t *testing.T) {
		for frame := range 2 * Width {
			pixels := Render(frame)
			if got := at(pixels, frame%Width, glyphTop); got != orange {
				t.Fatalf("frame %d: left edge of the glyph = %v, want %v", frame, got, orange)
			}
			if bytes.Equal(pixels, Render(frame+1)) {
				t.Fatalf("frames %d and %d are identical", frame, frame+1)
			}
		}
	})
}
