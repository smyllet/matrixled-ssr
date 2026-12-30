package scene

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestFonts(t *testing.T) {
	for size, want := range map[string][2]int{"small": {5, 8}, "medium": {6, 13}, "large": {10, 20}} {
		t.Run(size, func(t *testing.T) {
			f := fonts[size]()
			if got := [2]int{f.width, f.height}; got != want {
				t.Fatalf("cell = %v, want %v", got, want)
			}

			t.Run("107-4 French characters have their own glyph", func(t *testing.T) {
				seen := map[string]rune{}
				seen[fmt.Sprint(f.glyphs[replacement])] = replacement
				const letters = "abcdefghijklmnopqrstuvwxyzéèêëàâçùûüîïôœæÿ"
				for _, character := range letters + strings.ToUpper(letters) + "0123456789«»€’" {
					g, ok := f.glyphs[character]
					if !ok || !slices.ContainsFunc(g, func(row uint32) bool { return row != 0 }) {
						t.Errorf("%c has no glyph", character)
						continue
					}
					if other, ok := seen[fmt.Sprint(g)]; ok {
						t.Errorf("%c is drawn like %c", character, other)
					}
					seen[fmt.Sprint(g)] = character
				}
			})
		})
	}
}

func TestParseBDF(t *testing.T) {
	const header = "FONT_ASCENT 3\nFONT_DESCENT 1\n"
	const box = "STARTCHAR a\nENCODING 65533\nDWIDTH 4 0\nBBX 2 2 1 -1\nBITMAP\n"

	t.Run("a glyph smaller than its cell is placed from the baseline", func(t *testing.T) {
		f, err := parseBDF(header + box + "80\nC0\nENDCHAR\n")
		if err != nil {
			t.Fatal(err)
		}
		if got, want := f.glyph('x'), (glyph{0, 0, 0b01 << 30, 0b011 << 29}); !slices.Equal(got, want) {
			t.Errorf("glyph = %032b, want %032b", got, want)
		}
	})

	for name, data := range map[string]string{
		"a missing row":            header + box + "80\nENDCHAR\n",
		"a row that is not hex":    header + box + "80\nxx\nENDCHAR\n",
		"no replacement character": header,
	} {
		t.Run(name+" is refused", func(t *testing.T) {
			if _, err := parseBDF(data); err == nil {
				t.Error("accepted")
			}
		})
	}
}
