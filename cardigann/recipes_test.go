package cardigann

import (
	"os"
	"path/filepath"
	"testing"
)

// TestJackettRecipes reports how many of Jackett's recipes the engine can read.
// It runs only when STOGARR_RECIPES_DIR points at them (see `make recipes`), so the
// recipes, which are GPL-2.0, never need to be in this repository.
func TestJackettRecipes(t *testing.T) {
	dir := os.Getenv("STOGARR_RECIPES_DIR")
	if dir == "" {
		t.Skip("STOGARR_RECIPES_DIR not set; run `make recipes-report`")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no recipes in %s: %v", dir, err)
	}

	failed := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		name := filepath.Base(f)
		_, err = Parse(data)
		switch {
		case err != nil && knownFailures[name]:
			failed++
			t.Logf("cannot read %s, a known failure: %v", name, err)
		case err != nil:
			failed++
			t.Errorf("cannot read %s: %v", name, err)
		case knownFailures[name]:
			t.Errorf("%s now loads, remove it from knownFailures", name)
		}
	}
	t.Logf("read %d of %d recipes", len(files)-failed, len(files))
}

// knownFailures are recipes the engine cannot read yet. They use YAML escapes
// that YamlDotNet accepts and go-yaml rejects.
var knownFailures = map[string]bool{
	"arabtorrents.yml":  true,
	"btarg.yml":         true,
	"swarmazon-api.yml": true,
	"tormac.yml":        true,
}
