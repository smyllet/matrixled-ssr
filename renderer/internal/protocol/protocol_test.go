package protocol

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type vector struct {
	Name       string
	Hex        string
	Fields     json.RawMessage
	Reject     Reject
	Negotiated struct{ Width, Height uint16 }
}

type encoder interface{ Encode() []byte }

// The structs below mirror the JSON fields of protocol/vectors/README.md.
type helloFields struct {
	ProtocolVersion uint8  `json:"protocol_version"`
	FirmwareVersion uint16 `json:"firmware_version"`
	DeclaredWidth   uint16 `json:"declared_width"`
	DeclaredHeight  uint16 `json:"declared_height"`
	PanelType       uint8  `json:"panel_type"`
	Flags           uint8  `json:"flags"`
	Token           string `json:"token"`
}

type configFields struct {
	ProtocolVersion uint8  `json:"protocol_version"`
	Width           uint16 `json:"width"`
	Height          uint16 `json:"height"`
	Brightness      uint8  `json:"brightness"`
	TargetFPS       uint8  `json:"target_fps"`
	StatusIntervalS uint16 `json:"status_interval_s"`
}

type frameFields struct {
	Sequence uint32       `json:"sequence"`
	Width    uint16       `json:"width"`
	Height   uint16       `json:"height"`
	Pixels   [][][3]uint8 `json:"pixels"`
}

type deltaFields struct {
	Sequence uint32       `json:"sequence"`
	Entries  []DeltaEntry `json:"entries"` // The names match without their case.
}

type errorFields struct {
	Code    uint8  `json:"code"`
	Message string `json:"message"`
}

func TestVectors(t *testing.T) {
	codecs := map[string]struct {
		decode func([]byte, vector) (encoder, error)
		parse  func(*testing.T, json.RawMessage) encoder
	}{
		"device_hello.json": {
			decode: func(b []byte, _ vector) (encoder, error) { return DecodeDeviceHello(b) },
			parse: func(t *testing.T, raw json.RawMessage) encoder {
				f := parseFields[helloFields](t, raw)
				checkVersion(t, f.ProtocolVersion)
				return DeviceHello{f.FirmwareVersion, f.DeclaredWidth, f.DeclaredHeight, f.PanelType, f.Flags, f.Token}
			},
		},
		"config.json": {
			decode: func(b []byte, _ vector) (encoder, error) { return DecodeConfig(b) },
			parse: func(t *testing.T, raw json.RawMessage) encoder {
				f := parseFields[configFields](t, raw)
				checkVersion(t, f.ProtocolVersion)
				return Config{f.Width, f.Height, f.Brightness, f.TargetFPS, f.StatusIntervalS}
			},
		},
		"full_frame.json": {
			decode: func(b []byte, v vector) (encoder, error) {
				return DecodeFullFrame(b, v.Negotiated.Width, v.Negotiated.Height)
			},
			parse: func(t *testing.T, raw json.RawMessage) encoder {
				f := parseFields[frameFields](t, raw)
				pixels := make([]byte, int(f.Width)*int(f.Height)*3)
				for y, row := range f.Pixels {
					for x, rgb := range row {
						copy(pixels[PixelOffset(int(f.Width), x, y):], rgb[:])
					}
				}
				return FullFrame{f.Sequence, f.Width, f.Height, pixels}
			},
		},
		"delta_frame.json": {
			decode: func(b []byte, v vector) (encoder, error) {
				return DecodeDeltaFrame(b, v.Negotiated.Width, v.Negotiated.Height)
			},
			parse: func(t *testing.T, raw json.RawMessage) encoder {
				f := parseFields[deltaFields](t, raw)
				return DeltaFrame{f.Sequence, f.Entries}
			},
		},
		"error.json": {
			decode: func(b []byte, _ vector) (encoder, error) { return DecodeError(b) },
			parse: func(t *testing.T, raw json.RawMessage) encoder {
				f := parseFields[errorFields](t, raw)
				return Error{f.Code, f.Message}
			},
		},
	}

	dir := filepath.Join("..", "..", "..", "protocol", "vectors")
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(codecs) {
		t.Fatalf("found %d vector files, want %d", len(files), len(codecs))
	}

	for _, path := range files {
		file := filepath.Base(path)
		codec, ok := codecs[file]
		if !ok {
			t.Fatalf("no codec for %s", file)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var content struct{ Vectors []vector }
		if err := json.Unmarshal(raw, &content); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if len(content.Vectors) == 0 {
			t.Fatalf("%s has no vector", file)
		}

		criteria := "81-1 "
		if file == "delta_frame.json" {
			criteria = "35-1 35-5 "
		}
		for _, v := range content.Vectors {
			t.Run(criteria+file+" "+v.Name, func(t *testing.T) {
				message, err := hex.DecodeString(v.Hex)
				if err != nil {
					t.Fatal(err)
				}
				if (v.Fields == nil) == (v.Reject == "") {
					t.Fatal("a vector has either fields or a reject reason")
				}
				got, err := codec.decode(message, v)
				if v.Reject != "" {
					if err != v.Reject {
						t.Fatalf("decode error = %v, want %v", err, v.Reject)
					}
					return
				}
				if err != nil {
					t.Fatalf("decode error = %v", err)
				}
				want := codec.parse(t, v.Fields)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("decoded %+v, want %+v", got, want)
				}
				if encoded := want.Encode(); !bytes.Equal(encoded, message) {
					t.Errorf("encoded %x, want %x", encoded, message)
				}
			})
		}
	}
}

func parseFields[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	var fields T
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

func checkVersion(t *testing.T, version uint8) {
	t.Helper()
	if version != Version {
		t.Fatalf("protocol_version = %d, want %d", version, Version)
	}
}
