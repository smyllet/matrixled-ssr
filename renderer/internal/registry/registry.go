// Package registry holds what the platform assigned to this renderer: its
// devices and the scenes they display. The reference is the sync.full section of
// docs/PROTOCOL-CONTROL.md.
package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/smyllet/matrixled-ssr/renderer/internal/scene"
)

const (
	// maxPixels is what the 16-bit pixel index of the device protocol allows.
	maxPixels = 65536
	maxFPS    = 60
)

// Scene is what the evaluation of a scene depends on. Two equal scenes share it.
type Scene struct {
	ID        string
	Version   int
	Width     int
	Height    int
	TargetFPS int
	Config    string // In its normalized form, to compare what it draws.
}

// Device is an assigned device. Its fields are comparable, so that == tells
// whether anything changed.
type Device struct {
	ID          string
	TokenPrefix string
	TokenHash   string
	Width       int
	Height      int
	Brightness  uint8
	MaxFPS      int    // 0 when the emission is not capped.
	SceneID     string // Empty when no scene is assigned.
	// OfflineGrace is how long the device may be served without any contact with
	// the platform, 0 when there is no limit.
	OfflineGrace time.Duration
}

// Registry is a complete and consistent set. It is never modified once decoded.
type Registry struct {
	devices  map[string]Device
	byPrefix map[string]string
	scenes   map[string]Scene
	refused  map[string]error // Why the config of a scene can not be drawn.
	payload  json.RawMessage
}

type scenePayload struct {
	ID        string          `json:"scene_id"`
	Version   int             `json:"version"`
	Width     int             `json:"width"`
	Height    int             `json:"height"`
	TargetFPS int             `json:"target_fps"`
	Config    json.RawMessage `json:"config"`
}

type devicePayload struct {
	ID          string  `json:"device_id"`
	TokenPrefix string  `json:"token_prefix"`
	TokenHash   string  `json:"token_hash"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Brightness  *uint8  `json:"brightness"`
	MaxFPS      *int    `json:"max_fps"`
	SceneID     *string `json:"scene_id"`
	// Raw, to tell null from a missing field.
	OfflineGrace json.RawMessage `json:"offline_grace"`
}

// Decode reads the payload of a sync.full. Anything invalid rejects the whole
// message: applied in part, it would leave a registry nobody ever described. The
// config of a scene is the exception, for one scene not to hold back the devices
// of every other user: Output reports it.
func Decode(payload []byte) (*Registry, error) {
	var content struct {
		Scenes  *[]scenePayload  `json:"scenes"`
		Devices *[]devicePayload `json:"devices"`
	}
	if err := json.Unmarshal(payload, &content); err != nil {
		return nil, err
	}
	// Read as empty, a missing list would disconnect every device.
	if content.Scenes == nil || content.Devices == nil {
		return nil, errors.New("scenes and devices are required")
	}

	r := &Registry{
		devices:  make(map[string]Device, len(*content.Devices)),
		byPrefix: make(map[string]string, len(*content.Devices)),
		scenes:   make(map[string]Scene, len(*content.Scenes)),
		refused:  make(map[string]error),
		payload:  bytes.Clone(payload),
	}
	for i, p := range *content.Scenes {
		if err := r.addScene(p); err != nil {
			return nil, fmt.Errorf("scene %d (%q): %w", i, p.ID, err)
		}
	}
	for i, p := range *content.Devices {
		if err := r.addDevice(p); err != nil {
			return nil, fmt.Errorf("device %d (%q): %w", i, p.ID, err)
		}
	}
	return r, nil
}

func (r *Registry) addScene(p scenePayload) error {
	if p.ID == "" {
		return errors.New("scene_id is required")
	}
	if _, exists := r.scenes[p.ID]; exists {
		return errors.New("duplicate scene_id")
	}
	if err := checkGeometry(p.Width, p.Height); err != nil {
		return err
	}
	if err := checkFPS("target_fps", p.TargetFPS); err != nil {
		return err
	}
	config, err := scene.Normalize(p.Config)
	if err != nil {
		r.refused[p.ID] = fmt.Errorf("config: %w", err)
	}
	r.scenes[p.ID] = Scene{
		ID: p.ID, Version: p.Version, Width: p.Width, Height: p.Height, TargetFPS: p.TargetFPS, Config: config,
	}
	return nil
}

func (r *Registry) addDevice(p devicePayload) error {
	if p.ID == "" || p.TokenPrefix == "" || p.TokenHash == "" {
		return errors.New("device_id, token_prefix and token_hash are required")
	}
	if _, exists := r.devices[p.ID]; exists {
		return errors.New("duplicate device_id")
	}
	if _, exists := r.byPrefix[p.TokenPrefix]; exists {
		return errors.New("duplicate token_prefix")
	}
	if err := checkGeometry(p.Width, p.Height); err != nil {
		return err
	}
	if p.Brightness == nil {
		return errors.New("brightness is required")
	}
	device := Device{
		ID:          p.ID,
		TokenPrefix: p.TokenPrefix,
		TokenHash:   p.TokenHash,
		Width:       p.Width,
		Height:      p.Height,
		Brightness:  *p.Brightness,
	}
	if p.MaxFPS != nil {
		if err := checkFPS("max_fps", *p.MaxFPS); err != nil {
			return err
		}
		device.MaxFPS = *p.MaxFPS
	}
	var err error
	if device.OfflineGrace, err = decodeGrace(p.OfflineGrace); err != nil {
		return err
	}
	if p.SceneID != nil {
		if _, exists := r.scenes[*p.SceneID]; !exists {
			return fmt.Errorf("scene %q is missing from the message", *p.SceneID)
		}
		device.SceneID = *p.SceneID
	}
	r.devices[p.ID] = device
	r.byPrefix[p.TokenPrefix] = p.ID
	return nil
}

func decodeGrace(field json.RawMessage) (time.Duration, error) {
	// Read as null, a missing field would lift the limit.
	if field == nil {
		return 0, errors.New("offline_grace is required")
	}
	var seconds *int32
	if err := json.Unmarshal(field, &seconds); err != nil {
		return 0, fmt.Errorf("offline_grace: %w", err)
	}
	if seconds == nil {
		return 0, nil
	}
	if *seconds < 1 {
		return 0, fmt.Errorf("offline_grace = %d, want at least 1", *seconds)
	}
	return time.Duration(*seconds) * time.Second, nil
}

func checkGeometry(width, height int) error {
	// The sides are bounded first, and the product is 64-bit even where int is
	// not: it would overflow.
	if width < 1 || height < 1 || width > maxPixels || height > maxPixels ||
		int64(width)*int64(height) > maxPixels {
		return fmt.Errorf("invalid geometry %dx%d", width, height)
	}
	return nil
}

func checkFPS(field string, fps int) error {
	if fps < 1 || fps > maxFPS {
		return fmt.Errorf("%s = %d, want 1 to %d", field, fps, maxFPS)
	}
	return nil
}

// MarshalJSON returns the payload the registry was decoded from, including what
// this version does not use.
func (r *Registry) MarshalJSON() ([]byte, error) { return r.payload, nil }

// Devices returns the devices by identifier. It must not be modified.
func (r *Registry) Devices() map[string]Device { return r.devices }

// SceneCount returns the number of scenes.
func (r *Registry) SceneCount() int { return len(r.scenes) }

func (r *Registry) Device(id string) (Device, bool) {
	device, ok := r.devices[id]
	return device, ok
}

// DeviceByPrefix finds the device a token belongs to, before any verification.
func (r *Registry) DeviceByPrefix(prefix string) (Device, bool) {
	return r.Device(r.byPrefix[prefix])
}

// Output is what a device has to receive.
type Output struct {
	Scene Scene // The zero value stands for a black screen.
	Scale int   // Side of the block of device pixels each scene pixel fills.
	Every int   // One evaluated frame out of Every is sent.
	FPS   uint8 // Effective cadence, announced in CONFIG.
}

// Black tells whether there is no scene to display.
func (o Output) Black() bool { return o.Scene == Scene{} }

// Output resolves what a device of this registry displays. With an error, the
// output is black: its scene can not be drawn, or not without distorting it.
func (r *Registry) Output(device Device) (Output, error) {
	black := Output{Scale: 1, Every: 1, FPS: 1}
	if device.SceneID == "" {
		return black, nil
	}
	if err := r.refused[device.SceneID]; err != nil {
		return black, err
	}
	scene := r.scenes[device.SceneID]
	scale := device.Width / scene.Width
	if scale < 1 || device.Width != scale*scene.Width || device.Height != scale*scene.Height {
		return black, fmt.Errorf("the device is %dx%d, not a whole multiple of the %dx%d scene",
			device.Width, device.Height, scene.Width, scene.Height)
	}
	every := 1
	if device.MaxFPS > 0 {
		every = (scene.TargetFPS + device.MaxFPS - 1) / device.MaxFPS
	}
	fps := math.Round(float64(scene.TargetFPS) / float64(every))
	return Output{Scene: scene, Scale: scale, Every: every, FPS: uint8(max(1, fps))}, nil
}
