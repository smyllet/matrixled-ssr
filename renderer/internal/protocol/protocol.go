// Package protocol encodes and decodes the binary device protocol, version 1.
// The reference is docs/PROTOCOL-DEVICE.md; every multi-byte value is
// little-endian.
package protocol

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Version is the only protocol version this package speaks.
const Version = 1

// Message types: the first byte of every message.
const (
	TypeDeviceHello  = 0x01
	TypeConfig       = 0x02
	TypeFullFrame    = 0x03
	TypeDeltaFrame   = 0x04
	TypeStatusUpdate = 0x05
	TypeError        = 0x06
)

// Codes carried by an ERROR message. They are a separate namespace from the
// message types.
const (
	CodeMalformed          = 0x01
	CodeGeometryMismatch   = 0x03
	CodeAuthRefused        = 0x04
	CodeAuthTimeout        = 0x05
	CodeUnsupportedVersion = 0x06
	CodeReplaced           = 0x08
	CodeRevoked            = 0x09
	CodeLeaseExpired       = 0x0A
)

// Reject is the reason why a message was not decoded. The values are shared by
// all the implementations, see protocol/vectors/README.md.
type Reject string

const (
	WrongSize          Reject = "wrong_size"
	WrongType          Reject = "wrong_type"
	UnsupportedVersion Reject = "unsupported_version"
	GeometryMismatch   Reject = "geometry_mismatch"
	InvalidValue       Reject = "invalid_value"
)

func (r Reject) Error() string { return string(r) }

const (
	helloHeaderSize = 11
	configSize      = 10
	fullHeaderSize  = 9
	deltaHeaderSize = 7
	deltaEntrySize  = 5
	errorHeaderSize = 4

	// StatusUpdateSize is the fixed size of a STATUS_UPDATE.
	StatusUpdateSize = 27

	// MaxTokenLen is the longest token its length byte can describe.
	MaxTokenLen = math.MaxUint8

	flagSimulated = 1 << 0
)

// DeviceHello is the first message of a device.
type DeviceHello struct {
	FirmwareVersion uint16 // major × 256 + minor
	Width           uint16
	Height          uint16
	PanelType       uint8
	Flags           uint8
	Token           string
}

// Simulated tells whether the device declares itself as a simulator.
func (h DeviceHello) Simulated() bool { return h.Flags&flagSimulated != 0 }

// Config is the renderer's answer to an accepted DeviceHello.
type Config struct {
	Width           uint16
	Height          uint16
	Brightness      uint8
	TargetFPS       uint8
	StatusIntervalS uint16
}

// FullFrame carries a whole image, laid out as described by PixelOffset.
type FullFrame struct {
	Sequence uint32
	Width    uint16
	Height   uint16
	Pixels   []byte
}

// DeltaFrame carries the pixels that differ from the previous frame.
type DeltaFrame struct {
	Sequence uint32
	Entries  []DeltaEntry
}

// DeltaEntry is the new color of the pixel at Index, counted in row-major order.
type DeltaEntry struct {
	Index   uint16
	R, G, B uint8
}

// Error precedes the closing of the connection.
type Error struct {
	Code    uint8
	Message string
}

// PixelOffset returns where the R, G and B bytes of a pixel start in an RGB888
// row-major image.
func PixelOffset(width, x, y int) int { return (y*width + x) * 3 }

// Encode panics if the token is longer than MaxTokenLen.
func (h DeviceHello) Encode() []byte {
	mustFit("token", len(h.Token), MaxTokenLen)
	b := make([]byte, 0, helloHeaderSize+len(h.Token))
	b = append(b, TypeDeviceHello, Version)
	b = binary.LittleEndian.AppendUint16(b, h.FirmwareVersion)
	b = binary.LittleEndian.AppendUint16(b, h.Width)
	b = binary.LittleEndian.AppendUint16(b, h.Height)
	b = append(b, h.PanelType, h.Flags, uint8(len(h.Token)))
	return append(b, h.Token...)
}

func DecodeDeviceHello(b []byte) (DeviceHello, error) {
	if err := checkPrefix(b, TypeDeviceHello, true); err != nil {
		return DeviceHello{}, err
	}
	if len(b) < helloHeaderSize || len(b) != helloHeaderSize+int(b[10]) {
		return DeviceHello{}, WrongSize
	}
	return DeviceHello{
		FirmwareVersion: binary.LittleEndian.Uint16(b[2:]),
		Width:           binary.LittleEndian.Uint16(b[4:]),
		Height:          binary.LittleEndian.Uint16(b[6:]),
		PanelType:       b[8],
		Flags:           b[9],
		Token:           string(b[helloHeaderSize:]),
	}, nil
}

func (c Config) Encode() []byte {
	b := make([]byte, 0, configSize)
	b = append(b, TypeConfig, Version)
	b = binary.LittleEndian.AppendUint16(b, c.Width)
	b = binary.LittleEndian.AppendUint16(b, c.Height)
	b = append(b, c.Brightness, c.TargetFPS)
	return binary.LittleEndian.AppendUint16(b, c.StatusIntervalS)
}

func DecodeConfig(b []byte) (Config, error) {
	if err := checkPrefix(b, TypeConfig, true); err != nil {
		return Config{}, err
	}
	if len(b) != configSize {
		return Config{}, WrongSize
	}
	c := Config{
		Width:           binary.LittleEndian.Uint16(b[2:]),
		Height:          binary.LittleEndian.Uint16(b[4:]),
		Brightness:      b[6],
		TargetFPS:       b[7],
		StatusIntervalS: binary.LittleEndian.Uint16(b[8:]),
	}
	if c.TargetFPS < 1 || c.TargetFPS > 60 {
		return Config{}, InvalidValue
	}
	return c, nil
}

// FullFrameSize returns the size of an encoded FULL_FRAME.
func FullFrameSize(width, height uint16) int { return fullHeaderSize + pixelsSize(width, height) }

// DeltaFrameSize returns the size of an encoded DELTA_FRAME of count entries.
func DeltaFrameSize(count int) int { return deltaHeaderSize + count*deltaEntrySize }

// Encode panics if Pixels does not hold exactly Width × Height pixels.
func (f FullFrame) Encode() []byte {
	if want := pixelsSize(f.Width, f.Height); len(f.Pixels) != want {
		panic(fmt.Sprintf("protocol: %d×%d frame with %d bytes of pixels, want %d", f.Width, f.Height, len(f.Pixels), want))
	}
	b := make([]byte, 0, fullHeaderSize+len(f.Pixels))
	b = append(b, TypeFullFrame)
	b = binary.LittleEndian.AppendUint32(b, f.Sequence)
	b = binary.LittleEndian.AppendUint16(b, f.Width)
	b = binary.LittleEndian.AppendUint16(b, f.Height)
	return append(b, f.Pixels...)
}

// DecodeFullFrame rejects a frame whose geometry is not the one negotiated in
// CONFIG. The returned pixels share the memory of b.
func DecodeFullFrame(b []byte, width, height uint16) (FullFrame, error) {
	if err := checkPrefix(b, TypeFullFrame, false); err != nil {
		return FullFrame{}, err
	}
	if len(b) < fullHeaderSize {
		return FullFrame{}, WrongSize
	}
	f := FullFrame{
		Sequence: binary.LittleEndian.Uint32(b[1:]),
		Width:    binary.LittleEndian.Uint16(b[5:]),
		Height:   binary.LittleEndian.Uint16(b[7:]),
		Pixels:   b[fullHeaderSize:],
	}
	if len(f.Pixels) != pixelsSize(f.Width, f.Height) {
		return FullFrame{}, WrongSize
	}
	if f.Width != width || f.Height != height {
		return FullFrame{}, GeometryMismatch
	}
	return f, nil
}

// Encode panics if there are more entries than the 16-bit count can tell.
func (f DeltaFrame) Encode() []byte {
	mustFit("delta entries", len(f.Entries), math.MaxUint16)
	b := make([]byte, 0, DeltaFrameSize(len(f.Entries)))
	b = append(b, TypeDeltaFrame)
	b = binary.LittleEndian.AppendUint32(b, f.Sequence)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(f.Entries)))
	for _, e := range f.Entries {
		b = binary.LittleEndian.AppendUint16(b, e.Index)
		b = append(b, e.R, e.G, e.B)
	}
	return b
}

// DecodeDeltaFrame rejects a frame that has a pixel outside the geometry
// negotiated in CONFIG.
func DecodeDeltaFrame(b []byte, width, height uint16) (DeltaFrame, error) {
	if err := checkPrefix(b, TypeDeltaFrame, false); err != nil {
		return DeltaFrame{}, err
	}
	if len(b) < deltaHeaderSize || len(b) != DeltaFrameSize(int(binary.LittleEndian.Uint16(b[5:]))) {
		return DeltaFrame{}, WrongSize
	}
	f := DeltaFrame{
		Sequence: binary.LittleEndian.Uint32(b[1:]),
		Entries:  make([]DeltaEntry, 0, binary.LittleEndian.Uint16(b[5:])),
	}
	for b = b[deltaHeaderSize:]; len(b) > 0; b = b[deltaEntrySize:] {
		e := DeltaEntry{Index: binary.LittleEndian.Uint16(b), R: b[2], G: b[3], B: b[4]}
		if int(e.Index) >= int(width)*int(height) {
			return DeltaFrame{}, GeometryMismatch
		}
		f.Entries = append(f.Entries, e)
	}
	return f, nil
}

// Encode panics if the message does not fit its 16-bit length.
func (e Error) Encode() []byte {
	mustFit("error message", len(e.Message), math.MaxUint16)
	b := make([]byte, 0, errorHeaderSize+len(e.Message))
	b = append(b, TypeError, e.Code)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(e.Message)))
	return append(b, e.Message...)
}

func DecodeError(b []byte) (Error, error) {
	if err := checkPrefix(b, TypeError, false); err != nil {
		return Error{}, err
	}
	if len(b) < errorHeaderSize || len(b) != errorHeaderSize+int(binary.LittleEndian.Uint16(b[2:])) {
		return Error{}, WrongSize
	}
	if b[1] == 0 {
		return Error{}, InvalidValue
	}
	return Error{Code: b[1], Message: string(b[errorHeaderSize:])}, nil
}

// checkPrefix checks the type and, for the messages that carry one, the
// version. The version comes before any size check: another version may have
// another layout, and must be refused as such.
func checkPrefix(b []byte, messageType byte, versioned bool) error {
	switch {
	case len(b) == 0:
		return WrongSize
	case b[0] != messageType:
		return WrongType
	case versioned && len(b) > 1 && b[1] != Version:
		return UnsupportedVersion
	}
	return nil
}

func pixelsSize(width, height uint16) int { return int(width) * int(height) * 3 }

func mustFit(what string, size, limit int) {
	if size > limit {
		panic(fmt.Sprintf("protocol: %s of %d bytes, at most %d", what, size, limit))
	}
}
