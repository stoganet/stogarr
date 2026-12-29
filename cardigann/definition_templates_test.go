package cardigann

import (
	"strings"
	"testing"
)

func TestCheckTemplatesAccepts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
	}{
		{"earlier field", strings.Replace(minimal, "      selector: td.size\n", "      text: \"{{ .Result.title }}\"\n", 1)},
		{"download link in download", minimal + "download:\n  before:\n    path: \"dl?id={{ .DownloadUri.Query.id }}\"\n"},
		{"search values in a search path", strings.Replace(minimal, "    - path: browse\n", "    - path: \"browse/{{ join .Categories \\\",\\\" }}/{{ .Keywords }}/{{ .Query.IMDBID }}\"\n", 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := Parse([]byte(tt.src)); err != nil {
				t.Errorf("Parse() error = %v", err)
			}
		})
	}
}

func TestCheckTemplatesRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"bad template in a search path", strings.Replace(minimal, "    - path: browse\n", "    - path: \"{{ .Nope }}\"\n", 1), "search.paths[0].path"},
		{"search value in a login input", minimal + "login:\n  inputs:\n    q: \"{{ .Keywords }}\"\n", "login.inputs"},
		{"later field", strings.Replace(minimal, "      selector: a\n", "      text: \"{{ .Result.size }}\"\n", 1), "search.fields.title"},
		{"field reading itself", strings.Replace(minimal, "      selector: a\n", "      selector: a\n      filters:\n        - name: prepend\n          args: \"{{ .Result.title }}\"\n", 1), ".Result.title"},
		{"keywords in keywordsfilters", strings.Replace(minimal, "  rows:\n", "  keywordsfilters:\n    - name: append\n      args: \"{{ .Keywords }}\"\n  rows:\n", 1), "search.keywordsfilters"},
		{"broken filter", strings.Replace(minimal, "      selector: a\n", "      selector: a\n      filters:\n        - name: regexp\n          args: \"a+\"\n", 1), "search.fields.title.filters[0] regexp: regex has no group 1"},
		{"unknown setting", minimal + "login:\n  inputs:\n    u: \"{{ .Config.username }}\"\n", ".Config.username"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Parse([]byte(tt.src))

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Parse() error = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}
