package scene

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/smyllet/matrixled-ssr/renderer/internal/protocol"
)

type color [3]byte

func at(pixels []byte, width, x, y int) color {
	return color(pixels[protocol.PixelOffset(width, x, y):][:3])
}

// textAt returns the config of a text node in white. extra adds fields to it.
func textAt(text string, x, y int, extra string) string {
	return fmt.Sprintf(`{"type":"text","text":%q,"x":%d,"y":%d,"color":"#ffffff"%s}`, text, x, y, extra)
}

func scrolling(direction string, speed int) string {
	return fmt.Sprintf(`,"size":"small","scroll":{"direction":%q,"speed":%d}`, direction, speed)
}

func drawing(t *testing.T, width, height, targetFPS int, nodes ...string) *Drawing {
	t.Helper()
	config, err := Normalize([]byte(`{"version":1,"nodes":[` + strings.Join(nodes, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	return New(width, height, targetFPS, config)
}

// ascii shows the lit pixels of an image, one line of text per row.
func ascii(pixels []byte, width int) string {
	var b strings.Builder
	for i := 0; i < len(pixels); i += 3 {
		if color(pixels[i:i+3]) == (color{}) {
			b.WriteByte('.')
		} else {
			b.WriteByte('#')
		}
		if (i/3+1)%width == 0 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func TestStillText(t *testing.T) {
	for _, test := range []struct {
		size          string
		width, height int
		want          string
	}{
		{"small", 12, 10, `
............
...#........
..#.........
.####.......
.#......##..
.###...#....
.#.....#....
.####...##..
........#...
............
`},
		{"medium", 14, 15, `
..............
..............
....#.........
...#..........
..............
.#####........
.#......###...
.#.....#...#..
.####..#......
.#.....#......
.#.....#...#..
.#####..###...
.........#....
........#.....
..............
`},
		{"large", 22, 22, `
......................
......................
......##..............
.....##...............
....##................
......................
..########............
..##..................
..##..................
..##..........#####...
..##.........##...##..
..######....##........
..##........##........
..##........##........
..##........##........
..##.........##...##..
..########....#####...
...............##.....
................##....
.............##.##....
..............###.....
......................
`},
	} {
		t.Run("107-4 the glyphs are placed in their cells: "+test.size, func(t *testing.T) {
			d := drawing(t, test.width, test.height, 30, textAt("Éç", 1, 1, `,"size":"`+test.size+`"`))
			if got := ascii(d.Frame(0), test.width); got != strings.TrimPrefix(test.want, "\n") {
				t.Errorf("image:\n%s", got)
			}
		})
	}

	t.Run("107-1 two texts display two images", func(t *testing.T) {
		first := drawing(t, 64, 32, 30, textAt("Bonjour", 0, 0, ""))
		second := drawing(t, 64, 32, 30, textAt("Bonsoir", 0, 0, ""))
		if bytes.Equal(first.Frame(0), second.Frame(0)) {
			t.Error("same image")
		}
	})

	t.Run("107-2 a still text is the same on every frame", func(t *testing.T) {
		d := drawing(t, 64, 32, 30, textAt("Bonjour", 3, 5, ""))
		for frame := range 100 {
			if !bytes.Equal(d.Frame(frame), d.Frame(0)) {
				t.Fatalf("frame %d differs", frame)
			}
		}
	})

	t.Run("107-6 a scene without nodes is black", func(t *testing.T) {
		if pixels := drawing(t, 64, 32, 30).Frame(7); !bytes.Equal(pixels, make([]byte, 64*32*3)) {
			t.Error("not black")
		}
	})

	t.Run("a config that can not be drawn is black", func(t *testing.T) {
		if pixels := New(64, 32, 30, "{}").Frame(0); !bytes.Equal(pixels, make([]byte, 64*32*3)) {
			t.Error("not black")
		}
	})

	t.Run("an absent size is medium", func(t *testing.T) {
		if !bytes.Equal(drawing(t, 64, 32, 30, textAt("a", 0, 0, "")).Frame(0),
			drawing(t, 64, 32, 30, textAt("a", 0, 0, `,"size":"medium"`)).Frame(0)) {
			t.Error("another size")
		}
	})

	t.Run("a character the font does not have is replaced", func(t *testing.T) {
		if !bytes.Equal(drawing(t, 64, 32, 30, textAt("a😀b", 0, 0, "")).Frame(0),
			drawing(t, 64, 32, 30, textAt("a\uFFFDb", 0, 0, "")).Frame(0)) {
			t.Error("not the replacement character")
		}
	})

	t.Run("the last node goes over the others, which show between its letters", func(t *testing.T) {
		under := `{"type":"text","text":"E","x":0,"y":0,"color":"#ff0000"}`
		over := `{"type":"text","text":"I","x":0,"y":0,"color":"#0102ff"}`
		first, second := drawing(t, 6, 13, 30, under).Frame(0), drawing(t, 6, 13, 30, over).Frame(0)
		both := drawing(t, 6, 13, 30, under, over).Frame(0)
		seen := map[color]bool{}
		for y := range 13 {
			for x := range 6 {
				want := at(second, 6, x, y)
				if want == (color{}) {
					want = at(first, 6, x, y)
				}
				if got := at(both, 6, x, y); got != want {
					t.Errorf("pixel (%d, %d) = %v, want %v", x, y, got, want)
				}
				seen[want] = true
			}
		}
		if !seen[color{255, 0, 0}] || !seen[color{1, 2, 255}] {
			t.Errorf("colors = %v", seen)
		}
	})
}

func TestClipping(t *testing.T) {
	const width, height = 20, 10
	large := drawing(t, 3*width, 3*height, 30, textAt("Été", width, height, `,"size":"small"`)).Frame(0)

	// Each position shows the part of the whole text the scene covers.
	for x := -16; x <= width; x++ {
		for y := -9; y <= height; y++ {
			pixels := drawing(t, width, height, 30, textAt("Été", x, y, `,"size":"small"`)).Frame(0)
			for row := range height {
				for column := range width {
					want := color{}
					if fromX, fromY := column-x, row-y; fromX >= 0 && fromX < 15 && fromY >= 0 && fromY < 8 {
						want = at(large, 3*width, width+fromX, height+fromY)
					}
					if got := at(pixels, width, column, row); got != want {
						t.Fatalf("107-5 text at (%d, %d): pixel (%d, %d) = %v, want %v", x, y, column, row, got, want)
					}
				}
			}
		}
	}

	for _, size := range [][2]int{{1, 1}, {1, 2}, {7, 5}, {65536, 1}, {1, 65536}, {256, 256}} {
		t.Run(fmt.Sprintf("107-5 89-10 any geometry and position is drawn: %dx%d", size[0], size[1]), func(t *testing.T) {
			for _, position := range [][2]int{{0, 0}, {-65536, -65536}, {65536, 65536}, {-65536, 0}, {0, 65536}, {65535, -3}} {
				for _, extra := range []string{"", scrolling("left", 200), scrolling("right", 1)} {
					d := drawing(t, size[0], size[1], 60, textAt(strings.Repeat("é", 500), position[0], position[1], extra))
					for _, frame := range []int{0, 1, 1 << 40} {
						if got, want := len(d.Frame(frame)), size[0]*size[1]*3; got != want {
							t.Fatalf("image of %d bytes, want %d", got, want)
						}
					}
				}
			}
		})
	}
}

func TestScrollingText(t *testing.T) {
	const width, height = 16, 8
	const period = width + 2*5 // Of the two small characters below.
	still := func(x int) []byte {
		return drawing(t, width, height, 30, textAt("Aé", x, 0, `,"size":"small"`)).Frame(0)
	}

	for _, fps := range []int{1, 7, 25, 30, 60} {
		t.Run(fmt.Sprintf("107-3 the speed does not depend on the cadence: %d images per second", fps), func(t *testing.T) {
			const speed = 20
			left := drawing(t, width, height, fps, textAt("Aé", 3, 0, scrolling("left", speed)))
			right := drawing(t, width, height, fps, textAt("Aé", 3, 0, scrolling("right", speed)))
			for second := range 10 {
				distance := second * speed % period
				// The text leaves entirely before it comes back.
				toLeft, toRight := 3-distance, 3+distance
				if toLeft <= -10 {
					toLeft += period
				}
				if toRight >= width {
					toRight -= period
				}
				if !bytes.Equal(left.Frame(second*fps), still(toLeft)) {
					t.Errorf("leftwards, after %d s: not at %d", second, toLeft)
				}
				if !bytes.Equal(right.Frame(second*fps), still(toRight)) {
					t.Errorf("rightwards, after %d s: not at %d", second, toRight)
				}
			}
		})
	}

	t.Run("107-3 it moves pixel by pixel, and loops after the width of the scene and of the text", func(t *testing.T) {
		d := drawing(t, width, height, 30, textAt("Aé", width, 0, scrolling("left", 30)))
		for frame := range 3 * period {
			if !bytes.Equal(d.Frame(frame), still(width-frame%period)) {
				t.Fatalf("frame %d: not at %d", frame, width-frame%period)
			}
		}
	})

	t.Run("107-3 slower than the cadence, it keeps its place between two pixels", func(t *testing.T) {
		d := drawing(t, width, height, 30, textAt("Aé", 3, 0, scrolling("left", 10)))
		for frame := range 30 {
			if !bytes.Equal(d.Frame(frame), still(3-frame/3)) {
				t.Fatalf("frame %d: not at %d", frame, 3-frame/3)
			}
		}
	})

	t.Run("107-3 a start outside the loop is brought back into it", func(t *testing.T) {
		for _, direction := range []string{"left", "right"} {
			inside := drawing(t, width, height, 30, textAt("Aé", 3, 0, scrolling(direction, 30)))
			for _, x := range []int{3 + 1000*period, 3 - 1000*period} {
				outside := drawing(t, width, height, 30, textAt("Aé", x, 0, scrolling(direction, 30)))
				for frame := range period {
					if !bytes.Equal(outside.Frame(frame), inside.Frame(frame)) {
						t.Fatalf("%s from %d: frame %d differs", direction, x, frame)
					}
				}
			}
		}
	})

	t.Run("107-3 years of scrolling do not overflow", func(t *testing.T) {
		d := drawing(t, width, height, 60, textAt("Aé", 3, 0, scrolling("left", 200)))
		const turns = 1 << 40 // Each group of 10 takes period*3 frames.
		if !bytes.Equal(d.Frame(turns*period*3), still(3)) {
			t.Error("not at its start")
		}
	})
}

func TestExpand(t *testing.T) {
	image := make([]byte, 5*3*3)
	for i := range image {
		image[i] = byte(i)
	}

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
