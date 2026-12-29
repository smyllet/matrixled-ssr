package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
)

const payload = `{"scenes":[{"scene_id":"s","version":1,"width":3,"height":2,"target_fps":30,"config":{"nodes":["later"]}}],` +
	`"devices":[{"device_id":"d","token_prefix":"p","token_hash":"thehash","width":3,"height":2,"brightness":1,"offline_grace":60,"scene_id":"s"}]}`

func newFile(t *testing.T) File {
	return File{
		Path:     filepath.Join(t.TempDir(), "renderer", "state.json"),
		Platform: "https://platform.example.com",
		Renderer: "0123456789ab",
	}
}

func save(t *testing.T, f File, contact time.Time) {
	t.Helper()
	r, err := registry.Decode([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Save(r, contact); err != nil {
		t.Fatal(err)
	}
}

// edit changes fields of the file, as another version or an accident would.
func edit(t *testing.T, f File, changes map[string]any) {
	t.Helper()
	data, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	for name, value := range changes {
		fields[name] = value
	}
	if data, err = json.Marshal(fields); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.Path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSaveAndLoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFile(t)
		contact := time.Now()
		time.Sleep(2 * time.Hour)
		save(t, f, contact)
		time.Sleep(3 * time.Hour)

		r, loaded, err := f.Load()
		if err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(loaded); elapsed != 5*time.Hour {
			t.Errorf("32-1 last contact %v ago, want 5h: the time spent stopped counts", elapsed)
		}
		if d, ok := r.DeviceByPrefix("p"); !ok || d.TokenHash != "thehash" || d.OfflineGrace != time.Minute || d.SceneID != "s" {
			t.Errorf("device = %+v", d)
		}
		if data, _ := os.ReadFile(f.Path); !strings.Contains(string(data), `"later"`) {
			t.Error("what this version does not use was lost")
		}
	})
}

func TestClockSetBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFile(t)
		save(t, f, time.Now())
		saved := time.Now().Add(30 * 24 * time.Hour)
		edit(t, f, map[string]any{"saved_at": saved, "last_contact": saved.Add(-2 * time.Hour)})
		_, contact, err := f.Load()
		if err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(contact); elapsed != 2*time.Hour {
			t.Errorf("last contact %v ago, want the 2h known when it was saved", elapsed)
		}
	})
}

func TestPermissions(t *testing.T) {
	f := newFile(t)
	save(t, f, time.Now())
	// Neither the previous file nor what a crash left lends its permissions.
	for _, path := range []string{f.Path, f.Path + ".tmp"} {
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	save(t, f, time.Now())
	info, err := os.Stat(f.Path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("permissions = %v, %v", info.Mode(), err)
	}
	entries, err := os.ReadDir(filepath.Dir(f.Path))
	if err != nil || len(entries) != 1 {
		t.Errorf("left in the directory: %v, %v", entries, err)
	}
}

func TestFailedSaveKeepsThePreviousState(t *testing.T) {
	f := newFile(t)
	save(t, f, time.Now())
	before, err := os.ReadFile(f.Path)
	if err != nil {
		t.Fatal(err)
	}
	// A directory that is not empty can not be replaced by the temporary file.
	if err := os.MkdirAll(filepath.Join(f.Path+".tmp", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	r, _ := registry.Decode([]byte(payload))
	if err := f.Save(r, time.Now()); err == nil {
		t.Fatal("no error")
	}
	if after, err := os.ReadFile(f.Path); err != nil || !bytes.Equal(after, before) {
		t.Errorf("the state changed: %v", err)
	}
}

func TestLoadRefuses(t *testing.T) {
	t.Run("a missing file", func(t *testing.T) {
		if _, _, err := newFile(t).Load(); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("error = %v", err)
		}
	})
	t.Run("a truncated file", func(t *testing.T) {
		f := newFile(t)
		save(t, f, time.Now())
		if err := os.Truncate(f.Path, 200); err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.Load(); err == nil {
			t.Error("accepted")
		}
	})
	for name, changes := range map[string]map[string]any{
		"another format":             {"format": 2},
		"another platform":           {"platform": "https://other.example.com"},
		"another renderer":           {"renderer": "ba9876543210"},
		"an invalid registry":        {"registry": map[string]any{"devices": []any{}}},
		"no registry":                {"registry": nil},
		"no contact":                 {"last_contact": nil},
		"a contact after the saving": {"last_contact": time.Now().Add(time.Hour)},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFile(t)
			save(t, f, time.Now())
			edit(t, f, changes)
			_, _, err := f.Load()
			if err == nil {
				t.Fatal("accepted")
			}
			if strings.Contains(err.Error(), "thehash") {
				t.Errorf("the error quotes a hash: %v", err)
			}
		})
	}
}
