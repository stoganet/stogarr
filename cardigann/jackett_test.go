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
	t.Logf("read %d of %d definitions", len(files)-failed, len(files))
}

// knownFailures are definitions the engine cannot read yet.
var knownFailures = map[string]bool{
	// YAML escapes that YamlDotNet accepts and go-yaml rejects.
	"arabtorrents.yml":  true,
	"btarg.yml":         true,
	"swarmazon-api.yml": true,
	"tormac.yml":        true,

	// Setting names Go templates can't read, such as .Config.cat-id or .Config.2facode.
	"52bt.yml":            true,
	"animelayer.yml":      true,
	"animetorrentsro.yml": true,
	"animetosho-xyz.yml":  true,
	"carpt.yml":           true,
	"crabpt.yml":          true,
	"cyanbug.yml":         true,
	"hdclone.yml":         true,
	"hdfans.yml":          true,
	"hdvideo.yml":         true,
	"hhanclub.yml":        true,
	"kelu.yml":            true,
	"longpt.yml":          true,
	"magnetcat.yml":       true,
	"ncore.yml":           true,
	"njtupt.yml":          true,
	"oshenpt.yml":         true,
	"phoenixproject.yml":  true,
	"ptcafe.yml":          true,
	"ptgtk.yml":           true,
	"ptlgs.yml":           true,
	"railgunpt.yml":       true,
	"sbpt.yml":            true,
	"sewerpt.yml":         true,
	"soulvoice.yml":       true,
	"sukebeinyaasi.yml":   true,
	"wintersakura.yml":    true,
	"xingtan.yml":         true,

	// A backslash in a template string, such as "\s+", which Jackett reads as written.
	"btdirectory.yml": true,
	"mypornclub.yml":  true,
	"nyaasi.yml":      true, // also has hyphenated setting names
	"teamhd.yml":      true,

	// A template nested inside a template string.
	"97d.yml": true,

	// A field that reads its own value, which Jackett fails on for the first row.
	"redstartorrent.yml": true,
}
