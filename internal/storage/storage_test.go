package storage

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestFailedReplacementPreservesOriginal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := WriteJSON(path, map[string]string{"original": "safe"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteJSON(path, make(chan int)); err == nil {
		t.Fatal("unsupported JSON value unexpectedly saved")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatalf("original damaged: %s, %v", after, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("state mode = %v", info.Mode())
	}
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".gointegrity-*.tmp"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("temporary files left behind: %v, %v", matches, err)
	}
}

func TestLockIsExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	unlock, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(path); err == nil {
		t.Fatal("second writer acquired the lock")
	}
	unlock()
	unlock, err = Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
}

func TestRejectSymlinkDestinations(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "original")
	if err := os.WriteFile(out, []byte("safe"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(out, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := WriteJSON(link, "unsafe"); err == nil {
		t.Fatal("symlink write accepted")
	}
	if err := ReadJSON(link, new(any)); err == nil {
		t.Fatal("symlink read accepted")
	}
	if err := EnsureDir(link); err == nil {
		t.Fatal("symlink directory accepted")
	}
	data, err := os.ReadFile(out)
	if err != nil || string(data) != "safe" {
		t.Fatal("symlink target was changed")
	}
}
