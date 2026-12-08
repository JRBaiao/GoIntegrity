package alerts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gointegrity/internal/model"
)

func TestPrivateJSONLinesLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "security.log")
	entry := model.Alert{Timestamp: time.Now().UTC(), Path: "file\nforged alert", Event: model.New, Severity: "INFO", Details: "new file"}
	for i := 0; i < 2; i++ {
		if err := Append(path, []model.Alert{entry}); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("filename injected a log line: %s", data)
	}
	var got model.Alert
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil || got.Path != entry.Path {
		t.Fatalf("invalid logged alert: %+v, %v", got, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("log mode = %v", info.Mode())
	}
}
