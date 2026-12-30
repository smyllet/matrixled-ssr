package scene

import (
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	const valid = `{"version":1,"nodes":[{"type":"text","text":"Été","x":0,"y":9,"color":"#ffb020","size":"small","scroll":{"direction":"left","speed":20}}]}`

	for _, test := range []struct {
		name, old, new string
		accepted       bool
	}{
		{"unchanged", "", "", true},
		{"no size", `"size":"small",`, "", true},
		{"no scroll", `,"scroll":{"direction":"left","speed":20}`, "", true},
		{"the largest text, of characters and not bytes", "Été", strings.Repeat("é", 500), true},
		{"the bounds of the position", `"x":0,"y":9`, `"x":-65536,"y":65536`, true},
		{"the bounds of the speed", `"speed":20`, `"speed":200`, true},
		{"a color in capitals", "#ffb020", "#FFB020", true},
		{"a later version", `"version":1`, `"version":2`, false},
		{"no version", `"version":1,`, "", false},
		{"no nodes", `"nodes"`, `"other"`, false},
		{"an unknown type", `"type":"text"`, `"type":"image"`, false},
		{"no type", `"type":"text",`, "", false},
		{"an empty text", "Été", "", false},
		{"a text too long", "Été", strings.Repeat("é", 501), false},
		{"a line break", "Été", `a\nb`, false},
		{"a control character", "Été", `a\u0085b`, false},
		{"a line separator", "Été", `a\u2028b`, false},
		{"no x", `"x":0,`, "", false},
		{"no y", `"y":9,`, "", false},
		{"an x that is not an integer", `"x":0`, `"x":0.5`, false},
		{"an x too small", `"x":0`, `"x":-65537`, false},
		{"a y too large", `"y":9`, `"y":65537`, false},
		{"a short color", "#ffb020", "#fb0", false},
		{"a color that is not hexadecimal", "#ffb020", "#ffb02g", false},
		{"an unknown size", `"small"`, `"huge"`, false},
		{"an empty size", `"small"`, `""`, false},
		{"an unknown direction", `"left"`, `"up"`, false},
		{"a zero speed", `"speed":20`, `"speed":0`, false},
		{"a speed too large", `"speed":20`, `"speed":201`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			config := strings.Replace(valid, test.old, test.new, 1)
			if config == valid && test.old != "" {
				t.Fatal("the config was not altered")
			}
			normalized, err := Normalize([]byte(config))
			if accepted := err == nil; accepted != test.accepted {
				t.Fatalf("error = %v", err)
			}
			if err != nil {
				return
			}
			if again, err := Normalize([]byte(normalized)); err != nil || again != normalized {
				t.Errorf("normalized again: %s, %v, want %s", again, err, normalized)
			}
		})
	}
}
