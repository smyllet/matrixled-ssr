// Package state keeps on disk what the renderer needs to serve its devices when it
// restarts while the platform is unreachable: its registry, and when the platform
// last confirmed it.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
)

const format = 1

// File is where a renderer keeps its state. Platform and Renderer tell whom the
// state belongs to: neither is a secret.
type File struct {
	Path     string
	Platform string
	Renderer string
}

type content struct {
	Format   int    `json:"format"`
	Platform string `json:"platform"`
	Renderer string `json:"renderer"`
	// SavedAt detects a clock that went back.
	SavedAt     time.Time       `json:"saved_at"`
	LastContact time.Time       `json:"last_contact"`
	Registry    json.RawMessage `json:"registry"`
}

// Load returns the registry and the time of the last contact. The error is
// fs.ErrNotExist when nothing was ever saved.
func (f File) Load() (*registry.Registry, time.Time, error) {
	fail := func(err error) (*registry.Registry, time.Time, error) { return nil, time.Time{}, err }
	data, err := os.ReadFile(f.Path)
	if err != nil {
		return fail(err)
	}
	var saved content
	if err := json.Unmarshal(data, &saved); err != nil {
		return fail(err)
	}
	if saved.Format != format {
		return fail(fmt.Errorf("unknown format %d", saved.Format))
	}
	if saved.Platform != f.Platform || saved.Renderer != f.Renderer {
		return fail(errors.New("it belongs to another platform or renderer"))
	}
	if saved.LastContact.IsZero() || saved.LastContact.After(saved.SavedAt) {
		return fail(errors.New("inconsistent dates"))
	}
	r, err := registry.Decode(saved.Registry)
	if err != nil {
		return fail(err)
	}
	// A clock set back must not make the contact more recent than it was when saved.
	now := time.Now()
	latest := now
	if saved.SavedAt.After(now) {
		latest = saved.SavedAt
	}
	return r, now.Add(-latest.Sub(saved.LastContact)), nil
}

// Save replaces the file in one step: a crash leaves either state, never half of
// one.
func (f File) Save(r *registry.Registry, contact time.Time) error {
	payload, err := json.Marshal(r)
	if err != nil {
		return err
	}
	now := time.Now()
	data, err := json.Marshal(content{
		Format:   format,
		Platform: f.Platform,
		Renderer: f.Renderer,
		SavedAt:  now.UTC(),
		// Expressed in the current clock, which may have been set since the contact.
		LastContact: now.Add(-now.Sub(contact)).UTC(),
		Registry:    payload,
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o700); err != nil {
		return err
	}
	// A fixed name, so that crashes do not pile up copies of the hashes.
	temporary := f.Path + ".tmp"
	if err := writeNew(temporary, data); err != nil {
		os.Remove(temporary)
		return err
	}
	return os.Rename(temporary, f.Path)
}

func writeNew(path string, data []byte) error {
	// What a crash left may have other permissions.
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}
