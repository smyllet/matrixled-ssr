package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/smyllet/matrixled-ssr/renderer/internal/device"
	"github.com/smyllet/matrixled-ssr/renderer/internal/state"
)

// saveInterval spares the storage, often an SD card. After a crash, the last
// contact is known to be older than it was by this much at most.
const saveInterval = 5 * time.Minute

// restore serves the saved registry, and tells whether there was one. Without it,
// the renderer waits for the platform.
func restore(file state.File, devices *device.Server, log *slog.Logger) bool {
	registry, contact, err := file.Load()
	switch {
	case errors.Is(err, fs.ErrNotExist):
		log.Info("no saved state", "file", file.Path)
		return false
	case err != nil:
		log.Error("saved state ignored", "file", file.Path, "reason", err)
		return false
	}
	devices.Restore(registry, contact)
	log.Info("saved state restored", "devices", len(registry.Devices()), "scenes", registry.SceneCount(),
		"last_contact", contact.UTC().Format(time.RFC3339))
	return true
}

// keepSaved saves the state after each registry, at regular intervals, and when
// ctx is done. It gives up once superseded: the instance that took over may use the
// same file, and what it saved is newer.
func keepSaved(ctx context.Context, file state.File, devices *device.Server, changed <-chan struct{}, superseded *atomic.Bool, log *slog.Logger) {
	ticker := time.NewTicker(saveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
		case <-changed:
		case <-ticker.C:
		}
		if superseded.Load() {
			return
		}
		// Read before the state: what is applied during a save is saved by the next one.
		stopping := ctx.Err() != nil
		if registry, contact := devices.State(); registry != nil {
			if err := file.Save(registry, contact); err != nil {
				log.Error("state not saved, a restart would not know it", "file", file.Path, "reason", err)
			}
		}
		if stopping {
			return
		}
	}
}
