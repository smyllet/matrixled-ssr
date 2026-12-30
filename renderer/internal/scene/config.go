package scene

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	configVersion = 1

	maxCharacters = 500
	maxPosition   = 65536
	maxSpeed      = 200
)

// NodeTypes lists the primitives this package draws.
var NodeTypes = []string{"text"}

var colorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// textNode is described in docs/DATA-MODEL.md. The pointers tell a missing field.
type textNode struct {
	Type   string  `json:"type"`
	Text   string  `json:"text"`
	X      *int    `json:"x"`
	Y      *int    `json:"y"`
	Color  string  `json:"color"`
	Size   *string `json:"size"`
	Scroll *scroll `json:"scroll"`
}

type scroll struct {
	Direction string `json:"direction"`
	Speed     int    `json:"speed"`
}

// Normalize checks the config of a scene and returns its only form: two configs
// that draw the same nodes are equal, however their JSON was written.
func Normalize(config []byte) (string, error) {
	nodes, err := decode(config)
	if err != nil {
		return "", err
	}
	normalized, err := json.Marshal(map[string]any{"version": configVersion, "nodes": nodes})
	return string(normalized), err
}

func decode(config []byte) ([]textNode, error) {
	// The version goes first: another one may lay out the rest differently.
	var version struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(config, &version); err != nil {
		return nil, err
	}
	if version.Version != configVersion {
		return nil, fmt.Errorf("unknown version %d", version.Version)
	}
	var envelope struct {
		Nodes *[]json.RawMessage `json:"nodes"`
	}
	if err := json.Unmarshal(config, &envelope); err != nil {
		return nil, err
	}
	if envelope.Nodes == nil {
		return nil, errors.New("nodes is required")
	}
	nodes := make([]textNode, len(*envelope.Nodes))
	for i, data := range *envelope.Nodes {
		if err := nodes[i].decode(data); err != nil {
			return nil, fmt.Errorf("node %d: %w", i, err)
		}
	}
	return nodes, nil
}

func (n *textNode) decode(data []byte) error {
	var kind struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &kind); err != nil {
		return err
	}
	if kind.Type != "text" {
		return fmt.Errorf("unknown type %q", kind.Type)
	}
	if err := json.Unmarshal(data, n); err != nil {
		return err
	}
	if n.Size == nil {
		n.Size = new("medium")
	}
	n.Color = strings.ToLower(n.Color)
	return n.check()
}

func (n *textNode) check() error {
	if length := utf8.RuneCountInString(n.Text); length < 1 || length > maxCharacters {
		return fmt.Errorf("text of %d characters, want 1 to %d", length, maxCharacters)
	}
	for _, character := range n.Text {
		if unicode.In(character, unicode.Cc, unicode.Zl, unicode.Zp) {
			return fmt.Errorf("control character or line break %U in the text", character)
		}
	}
	if n.X == nil || n.Y == nil {
		return errors.New("x and y are required")
	}
	if *n.X < -maxPosition || *n.X > maxPosition || *n.Y < -maxPosition || *n.Y > maxPosition {
		return fmt.Errorf("position (%d, %d) out of bounds", *n.X, *n.Y)
	}
	if !colorPattern.MatchString(n.Color) {
		return fmt.Errorf("invalid color %q", n.Color)
	}
	if fonts[*n.Size] == nil {
		return fmt.Errorf("unknown size %q", *n.Size)
	}
	if n.Scroll != nil {
		if n.Scroll.Direction != "left" && n.Scroll.Direction != "right" {
			return fmt.Errorf("unknown scroll direction %q", n.Scroll.Direction)
		}
		if n.Scroll.Speed < 1 || n.Scroll.Speed > maxSpeed {
			return fmt.Errorf("scroll speed %d, want 1 to %d", n.Scroll.Speed, maxSpeed)
		}
	}
	return nil
}
