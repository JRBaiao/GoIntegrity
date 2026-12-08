// Package baseline creates, validates, and persists trusted file inventories.
package baseline

import (
	"encoding/hex"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"gointegrity/internal/model"
	"gointegrity/internal/storage"
)

func Create(snapshot model.Snapshot, exclusions []string) (model.Baseline, error) {
	if len(snapshot.Errors) != 0 {
		return model.Baseline{}, fmt.Errorf("baseline refused: %d scan error(s); resolve them and retry", len(snapshot.Errors))
	}
	return model.Baseline{SchemaVersion: model.SchemaVersion, CreatedAt: time.Now().UTC(),
		Root: snapshot.Root, ExcludedPaths: exclusions, Files: snapshot.Files}, nil
}

func Save(path string, value model.Baseline) error {
	if err := Validate(value); err != nil {
		return err
	}
	return storage.WriteJSON(path, value)
}

func Load(path string) (model.Baseline, error) {
	var value model.Baseline
	if err := storage.ReadJSON(path, &value); err != nil {
		return value, fmt.Errorf("load baseline (run 'gointegrity init --path DIR' first): %w", err)
	}
	return value, Validate(value)
}

func Validate(value model.Baseline) error {
	if value.SchemaVersion != model.SchemaVersion || value.CreatedAt.IsZero() || !filepath.IsAbs(value.Root) || value.Files == nil {
		return fmt.Errorf("invalid baseline: unsupported schema, missing creation time, absolute root, or files")
	}
	for _, excluded := range value.ExcludedPaths {
		if !filepath.IsAbs(excluded) {
			return fmt.Errorf("invalid baseline exclusion: %q", excluded)
		}
	}
	for path, file := range value.Files {
		digest, err := hex.DecodeString(file.SHA256)
		if !fs.ValidPath(path) || path == "." || !filepath.IsLocal(filepath.FromSlash(path)) || path != file.Path || err != nil || len(digest) != 32 || file.Size < 0 || file.ModifiedAt.IsZero() {
			return fmt.Errorf("invalid baseline entry: %q", path)
		}
	}
	return nil
}
