package baseline

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gointegrity/internal/scanner"
)

func TestJSONRoundTrip(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := scanner.Scan(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	base, err := Create(snapshot, []string{})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "baseline.json")
	if err := Save(path, base); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil || !reflect.DeepEqual(base, loaded) {
		t.Fatalf("round trip mismatch: %+v, %v", loaded, err)
	}
	loaded.SchemaVersion = 999
	if err := Save(path, loaded); err == nil {
		t.Fatal("unsupported schema accepted")
	}
	for _, data := range []string{`{`, `{}`, `{"unknown":true}`, `{} {}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Fatalf("invalid JSON baseline accepted: %s", data)
		}
	}
}
