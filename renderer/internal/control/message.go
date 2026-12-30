// Package control connects the renderer to the platform. The reference is
// docs/PROTOCOL-CONTROL.md.
package control

import (
	"encoding/json"
	"errors"
	"fmt"
	"uuid"
)

// envelopeVersion is the only major version this package understands.
const envelopeVersion = 1

const (
	typeHello    = "renderer.hello"
	typeSyncFull = "sync.full"
)

// Hello is what the renderer declares about itself.
type Hello struct {
	Version          string       `json:"version"`
	ProtocolVersions []int        `json:"protocol_versions"`
	Capabilities     Capabilities `json:"capabilities"`
	Endpoints        []string     `json:"endpoints"`
}

type Capabilities struct {
	PanelTypes          []string `json:"panel_types"`
	SceneSchemaVersions []int    `json:"scene_schema_versions"`
	SceneNodes          []string `json:"scene_nodes"`
	MaxDevices          int      `json:"max_devices"`
	MaxPixelsPerDevice  int      `json:"max_pixels_per_device"`
}

type envelope struct {
	Version int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id"`
	Payload json.RawMessage `json:"payload"`
}

func encodeHello(hello Hello) ([]byte, error) {
	payload, err := json.Marshal(hello)
	if err != nil {
		return nil, err
	}
	return json.Marshal(envelope{Version: envelopeVersion, Type: typeHello, ID: uuid.New().String(), Payload: payload})
}

// decodeEnvelope checks the version before anything else: another one may lay out
// the rest differently.
func decodeEnvelope(data []byte) (envelope, error) {
	var version struct {
		V *int `json:"v"`
	}
	if err := json.Unmarshal(data, &version); err != nil {
		return envelope{}, fmt.Errorf("not an envelope: %w", err)
	}
	if version.V == nil {
		return envelope{}, errors.New("not an envelope: v is required")
	}
	if *version.V != envelopeVersion {
		return envelope{}, fmt.Errorf("unknown envelope version %d", *version.V)
	}
	var e envelope
	if err := json.Unmarshal(data, &e); err != nil {
		return envelope{}, fmt.Errorf("not an envelope: %w", err)
	}
	if e.Type == "" || e.ID == "" || len(e.Payload) == 0 {
		return envelope{}, errors.New("not an envelope: type, id and payload are required")
	}
	return e, nil
}
