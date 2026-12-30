package scene

import (
	_ "embed"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

var (
	//go:embed fonts/5x8.bdf
	smallBDF string
	//go:embed fonts/6x13.bdf
	mediumBDF string
	//go:embed fonts/10x20.bdf
	largeBDF string
)

// fonts holds the font of each size, parsed at its first use.
var fonts = map[string]func() *font{
	"small":  sync.OnceValue(func() *font { return mustParseBDF(smallBDF) }),
	"medium": sync.OnceValue(func() *font { return mustParseBDF(mediumBDF) }),
	"large":  sync.OnceValue(func() *font { return mustParseBDF(largeBDF) }),
}

// replacement stands for the characters a font does not have.
const replacement = '\uFFFD'

// maxCellWidth is the number of bits of a glyph row.
const maxCellWidth = 32

// glyph holds the rows of a character cell from top to bottom. The highest bit of
// a row is its leftmost pixel.
type glyph []uint32

// font is a fixed-width bitmap font.
type font struct {
	width, height int // of a character cell
	glyphs        map[rune]glyph
}

func (f *font) glyph(character rune) glyph {
	if g, ok := f.glyphs[character]; ok {
		return g
	}
	return f.glyphs[replacement]
}

func mustParseBDF(data string) *font {
	f, err := parseBDF(data)
	if err != nil {
		panic(err) // The fonts are part of the program.
	}
	return f
}

// parseBDF reads a fixed-width font in the Glyph Bitmap Distribution Format 2.1.
func parseBDF(data string) (*font, error) {
	f := &font{glyphs: make(map[rune]glyph)}
	var ascent, descent int
	var character, advance, width, height, left, bottom int
	bitmapRow := -1 // Outside a bitmap.
	var current glyph

	number := 0
	for line := range strings.Lines(data) {
		number++
		line = strings.TrimSpace(line)
		keyword, arguments, _ := strings.Cut(line, " ")
		var err error
		switch {
		case keyword == "ENDCHAR":
			if bitmapRow != height {
				err = fmt.Errorf("%d rows, want %d", bitmapRow, height)
			}
			f.glyphs[rune(character)] = current
			bitmapRow = -1
		case bitmapRow >= 0:
			var bits uint64
			if bits, err = strconv.ParseUint(line, 16, 32); err != nil {
				break
			}
			// A row is padded on the right to a whole number of bytes. The box of the
			// glyph is placed from the baseline, the cell from its top.
			aligned := uint32(bits << (32 - 4*len(line)))
			if row := ascent - bottom - height + bitmapRow; row >= 0 && row < f.height {
				if left >= 0 {
					current[row] = aligned >> left
				} else {
					current[row] = aligned << -left
				}
			}
			bitmapRow++
		case keyword == "FONT_ASCENT":
			ascent, err = strconv.Atoi(arguments)
		case keyword == "FONT_DESCENT":
			descent, err = strconv.Atoi(arguments)
		case keyword == "ENCODING":
			character, err = strconv.Atoi(arguments)
		case keyword == "DWIDTH":
			_, err = fmt.Sscan(arguments, &advance)
			if f.width == 0 {
				f.width = advance
			}
			if err == nil && (advance != f.width || advance < 1 || advance > maxCellWidth) {
				err = fmt.Errorf("unsupported width %d", advance)
			}
		case keyword == "BBX":
			_, err = fmt.Sscan(arguments, &width, &height, &left, &bottom)
		case keyword == "BITMAP":
			f.height = ascent + descent
			current = make(glyph, f.height)
			bitmapRow = 0
		}
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", number, err)
		}
	}
	if f.glyphs[replacement] == nil {
		return nil, errors.New("no replacement character")
	}
	return f, nil
}
