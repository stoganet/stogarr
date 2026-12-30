package cardigann

import (
	"os"
	"path/filepath"
	"testing"
)

// TestJackettDefinitions reports how many of Jackett's definitions the engine can read.
// It runs only when STOGARR_DEFINITIONS_DIR points at them (see `make definitions`), so the
// definitions, which are GPL-2.0, never need to be in this repository.
func TestJackettDefinitions(t *testing.T) {
	dir := os.Getenv("STOGARR_DEFINITIONS_DIR")
	if dir == "" {
		t.Skip("STOGARR_DEFINITIONS_DIR not set; run `make definitions-report`")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no definitions in %s: %v", dir, err)
	}

	failed := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if _, err := Parse(data); err != nil {
			failed++
			t.Errorf("cannot read %s: %v", filepath.Base(f), err)
		}
	}
	t.Logf("read %d of %d definitions", len(files)-failed, len(files))
}
