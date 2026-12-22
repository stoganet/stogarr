package cardigann

import (
	"os"
	"path/filepath"
	"sort"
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

	failed := map[string]string{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if _, err := Parse(data); err != nil {
			failed[filepath.Base(f)] = err.Error()
		}
	}

	names := make([]string, 0, len(failed))
	for n := range failed {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		t.Logf("cannot read %s: %s", n, failed[n])
	}
	t.Logf("read %d of %d recipes", len(files)-len(failed), len(files))

	for _, required := range []string{"torrentleech.yml"} {
		if msg, ok := failed[required]; ok {
			t.Errorf("%s must load: %s", required, msg)
		}
	}
}
