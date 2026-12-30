package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	firstID  = "1f0e4c52-6a0b-4d3f-9a55-0b6d3c1a7e01"
	secondID = "1f0e4c52-6a0b-4d3f-9a55-0b6d3c1a7e02"
	sceneID  = "7c9b2d10-3e4f-4a5b-8c6d-9e0f1a2b3c4d"
)

func examplePayload(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "protocol", "control", "sync_full.json"))
	if err != nil {
		t.Fatal(err)
	}
	var message struct{ Payload json.RawMessage }
	if err := json.Unmarshal(data, &message); err != nil {
		t.Fatal(err)
	}
	return string(message.Payload)
}

func TestDecodeSharedExample(t *testing.T) {
	r, err := Decode([]byte(examplePayload(t)))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Devices()) != 2 || r.SceneCount() != 1 {
		t.Fatalf("%d devices, %d scenes", len(r.Devices()), r.SceneCount())
	}
	first, ok := r.DeviceByPrefix("0123456789ab")
	if !ok || first.ID != firstID || first.Width != 128 || first.Height != 64 ||
		first.Brightness != 128 || first.MaxFPS != 20 || first.SceneID != sceneID ||
		first.OfflineGrace != 7*24*time.Hour {
		t.Errorf("first device = %+v", first)
	}
	second, ok := r.Device(secondID)
	if !ok || second.MaxFPS != 0 || second.SceneID != "" || second.Brightness != 255 || second.OfflineGrace != 0 {
		t.Errorf("second device = %+v", second)
	}
	if _, ok := r.DeviceByPrefix("unknown"); ok {
		t.Error("an unknown prefix finds a device")
	}

	output, err := r.Output(first)
	want := Output{Scene: Scene{ID: sceneID, Version: 12, Width: 64, Height: 32, TargetFPS: 30, Config: output.Scene.Config}, Scale: 2, Every: 2, FPS: 15}
	if err != nil || output != want || !strings.Contains(output.Scene.Config, "Cœur") {
		t.Errorf("output = %+v, %v, want %+v", output, err, want)
	}
	if output, err := r.Output(second); err != nil || !output.Black() || output.FPS != 1 {
		t.Errorf("without a scene: %+v, %v", output, err)
	}
}

func TestDecodeRejects(t *testing.T) {
	example := examplePayload(t)
	for _, test := range []struct{ name, old, new string }{
		{"89-6 a missing scene", `"scene_id": "` + sceneID + `",` + "\n        \"version\"", `"scene_id": "other",` + "\n        \"version\""},
		{"89-6 a duplicate device", secondID, firstID},
		{"89-6 a duplicate prefix", "ba9876543210", "0123456789ab"},
		{"an empty prefix", "ba9876543210", ""},
		{"a zero width", `"width": 128`, `"width": 0`},
		{"too many pixels", `"width": 128`, `"width": 1025`},
		{"a product of 2^32", `"width": 128,` + "\n        " + `"height": 64`, `"width": 65536, "height": 65536`},
		{"a brightness out of range", `"brightness": 255`, `"brightness": 256`},
		{"no brightness", `"brightness": 255`, `"brightness": null`},
		{"a zero cadence", `"target_fps": 30`, `"target_fps": 0`},
		{"a zero cap", `"max_fps": 20`, `"max_fps": 0`},
		{"32-6 a missing offline_grace, which is not null", `"offline_grace": null,`, ""},
		{"a zero offline_grace", `"offline_grace": 604800`, `"offline_grace": 0`},
		{"an offline_grace too large", `"offline_grace": 604800`, `"offline_grace": 99999999999`},
		{"a wrong type", `"width": 128`, `"width": "128"`},
		{"no list of devices", `"devices"`, `"other"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			payload := strings.Replace(example, test.old, test.new, 1)
			if payload == example {
				t.Fatal("the example was not altered")
			}
			if _, err := Decode([]byte(payload)); err == nil {
				t.Error("accepted")
			}
		})
	}

	t.Run("89-6 a duplicate scene", func(t *testing.T) {
		scene := `{"scene_id":"a","version":1,"width":1,"height":1,"target_fps":1}`
		if _, err := Decode([]byte(`{"scenes":[` + scene + `,` + scene + `],"devices":[]}`)); err == nil {
			t.Error("accepted")
		}
	})
	t.Run("an empty registry is valid", func(t *testing.T) {
		if _, err := Decode([]byte(`{"scenes":[],"devices":[]}`)); err != nil {
			t.Error(err)
		}
	})
}

func TestSceneConfig(t *testing.T) {
	decode := func(t *testing.T, config string) (Output, error) {
		t.Helper()
		r, err := Decode([]byte(`{"scenes":[{"scene_id":"s","version":1,"width":3,"height":2,"target_fps":30` + config + `}],` +
			`"devices":[{"device_id":"d","token_prefix":"p","token_hash":"h","width":3,"height":2,"brightness":1,"offline_grace":null,"scene_id":"s"}]}`))
		if err != nil {
			t.Fatal(err)
		}
		device, _ := r.Device("d")
		return r.Output(device)
	}

	t.Run("107-3 a config decoded twice gives equal scenes, however it is written", func(t *testing.T) {
		first, err := decode(t, `,"config":{"version":1,"nodes":[{"type":"text","text":"a&b","x":1,"y":2,"color":"#ffffff"}]}`)
		if err != nil {
			t.Fatal(err)
		}
		// The state file escapes the ampersand.
		second, err := decode(t, `,"config": {"nodes":[{"y":2,"x":1,"color":"#FFFFFF","size":null,"text":"a\u0026b","type":"text"}],"version":1}`)
		if err != nil || first.Scene != second.Scene {
			t.Errorf("%+v, %v, want %+v", second.Scene, err, first.Scene)
		}
		other, err := decode(t, `,"config":{"version":1,"nodes":[{"type":"text","text":"a","x":1,"y":2,"color":"#ffffff"}]}`)
		if err != nil || first.Scene == other.Scene {
			t.Errorf("another text gives the same scene, %v", err)
		}
	})

	for name, config := range map[string]string{
		"missing": "", "null": `,"config":null`, "not an object": `,"config":5`, "of another version": `,"config":{"version":2}`,
	} {
		t.Run("a config "+name+" gives a black output, not a refused registry", func(t *testing.T) {
			output, err := decode(t, config)
			if err == nil || !output.Black() {
				t.Errorf("output = %+v, %v", output, err)
			}
		})
	}
}

func TestOutput(t *testing.T) {
	for _, test := range []struct {
		name                        string
		width, height, fps, maxFPS  int
		wantScale, wantEvery, wantN int
	}{
		{"89-10 same geometry, no cap", 64, 32, 30, 0, 1, 1, 30},
		{"89-10 a cap above the scene changes nothing", 64, 32, 30, 60, 1, 1, 30},
		{"89-10 the cap rounds the ratio up", 64, 32, 30, 29, 1, 2, 15},
		{"89-10 the cadence is rounded to the nearest", 64, 32, 50, 20, 1, 3, 17},
		{"89-10 the cadence is at least 1", 64, 32, 1, 1, 1, 1, 1},
		{"89-10 a larger device", 256, 128, 60, 10, 4, 6, 10},
	} {
		t.Run(test.name, func(t *testing.T) {
			scene := Scene{ID: "s", Width: 64, Height: 32, TargetFPS: test.fps}
			r := &Registry{scenes: map[string]Scene{"s": scene}}
			got, err := r.Output(Device{SceneID: "s", Width: test.width, Height: test.height, MaxFPS: test.maxFPS})
			want := Output{Scene: scene, Scale: test.wantScale, Every: test.wantEvery, FPS: uint8(test.wantN)}
			if err != nil || got != want {
				t.Errorf("output = %+v, %v, want %+v", got, err, want)
			}
		})
	}

	for name, size := range map[string][2]int{
		"different ratios": {128, 32}, "not an integer": {96, 48}, "smaller than the scene": {32, 16},
	} {
		t.Run("89-10 a distorted scene is refused: "+name, func(t *testing.T) {
			r := &Registry{scenes: map[string]Scene{"s": {ID: "s", Width: 64, Height: 32, TargetFPS: 30}}}
			output, err := r.Output(Device{SceneID: "s", Width: size[0], Height: size[1]})
			if err == nil || !output.Black() || output.FPS != 1 {
				t.Errorf("output = %+v, %v", output, err)
			}
		})
	}
}
