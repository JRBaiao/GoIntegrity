// Package scanner collects regular files without following directory symlinks.
package scanner

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gointegrity/internal/hashing"
	"gointegrity/internal/model"
)

const permissionBits = os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky

// ValidateRoot rejects an empty path, a symlink root, and non-directories.
func ValidateRoot(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("a non-empty directory path is required")
	}
	abs, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("resolve monitored path: %w", err)
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return "", fmt.Errorf("access monitored directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("monitored path must be a directory, not a symlink or file: %q", abs)
	}
	// Resolve parent aliases so artifact exclusions compare against the same paths.
	return filepath.EvalSymlinks(abs)
}

func IsWithin(path, parent string) bool {
	if runtime.GOOS == "windows" {
		path, parent = strings.ToLower(path), strings.ToLower(parent)
	}
	rel, err := filepath.Rel(parent, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func Scan(ctx context.Context, path string, exclusions []string) (model.Snapshot, error) {
	root, err := ValidateRoot(path)
	if err != nil {
		return model.Snapshot{}, err
	}
	for _, excluded := range exclusions {
		if !filepath.IsAbs(excluded) {
			return model.Snapshot{}, fmt.Errorf("exclusion must be absolute: %q", excluded)
		}
		if IsWithin(root, excluded) {
			return model.Snapshot{}, fmt.Errorf("monitored directory %q is inside application state %q", root, excluded)
		}
	}
	// Root confines file opens to this tree even if a path changes during scanning.
	// WalkDir skips links; checking identity below also catches replacement races.
	handle, err := os.OpenRoot(root)
	if err != nil {
		return model.Snapshot{}, fmt.Errorf("open monitored directory: %w", err)
	}
	defer handle.Close()
	snapshot := model.Snapshot{
		ScannedAt: time.Now().UTC(), Root: root,
		Files: make(map[string]model.File), Errors: []model.ScanError{},
		NonRegular: make(map[string]string),
	}
	addError := func(path string, err error) {
		snapshot.Errors = append(snapshot.Errors, model.ScanError{Path: path, Message: err.Error()})
	}
	err = fs.WalkDir(handle.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		abs := filepath.Join(root, filepath.FromSlash(path))
		for _, excluded := range exclusions {
			if IsWithin(abs, excluded) {
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
		}
		if walkErr != nil {
			addError(path, walkErr)
			return nil // An unreadable subtree must not stop other files being scanned.
		}
		if entry.IsDir() {
			snapshot.NonRegular[path] = "directory"
			return nil
		}
		if !entry.Type().IsRegular() {
			snapshot.NonRegular[path] = entry.Type().String()
			return nil
		}
		record, err := scanFile(ctx, handle, path)
		if err != nil {
			addError(path, err)
			return nil
		}
		snapshot.Files[path] = record
		return nil
	})
	if err != nil {
		return model.Snapshot{}, err
	}
	return snapshot, nil
}

func scanFile(ctx context.Context, root *os.Root, path string) (model.File, error) {
	before, err := root.Lstat(path)
	if err != nil {
		return model.File{}, err
	}
	if !before.Mode().IsRegular() {
		return model.File{}, fmt.Errorf("file is no longer regular; retry the scan")
	}
	file, err := root.Open(path)
	if err != nil {
		return model.File{}, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return model.File{}, err
	}
	if !os.SameFile(before, opened) || !opened.Mode().IsRegular() {
		return model.File{}, fmt.Errorf("file identity changed while opening; retry the scan")
	}
	digest, err := hashing.SHA256(ctx, file)
	if err != nil {
		return model.File{}, err
	}
	after, err := file.Stat()
	if err != nil {
		return model.File{}, err
	}
	current, err := root.Lstat(path)
	if err != nil {
		return model.File{}, err
	}
	stable := func(a, b fs.FileInfo) bool {
		return a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && a.Mode() == b.Mode()
	}
	if current.Mode()&os.ModeSymlink != 0 || !os.SameFile(opened, current) || !stable(before, opened) || !stable(opened, after) || !stable(after, current) {
		return model.File{}, fmt.Errorf("file changed during hashing; retry the scan")
	}
	return model.File{Path: path, SHA256: digest, Size: after.Size(),
		Permissions: uint32(after.Mode() & permissionBits), ModifiedAt: after.ModTime().UTC()}, nil
}
