package benchio

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestAtomicJSONAndStrictInput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.json")
	if err := WriteJSON(path, map[string]int{"completed": 1}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	if err := WriteJSON(path, math.NaN()); err == nil {
		t.Fatal("nonfinite result serialized")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("failed serialization replaced completed result")
	}
	if err := WriteJSON(filepath.Join(dir, "missing", "report.json"), true); err == nil {
		t.Fatal("write error ignored")
	}
	if err := os.WriteFile(path, []byte(`{"extra":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	var dest struct {
		Completed int `json:"completed"`
	}
	if err := ReadJSON(path, &dest); err == nil {
		t.Fatal("unknown manifest fields ignored")
	}
	if err := os.WriteFile(path, []byte(`{"completed":1} {}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ReadJSON(path, &dest); err == nil {
		t.Fatal("trailing JSON accepted")
	}
}
