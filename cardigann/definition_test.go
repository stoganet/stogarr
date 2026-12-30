package cardigann

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

const minimal = `
id: example
name: Example
description: An example tracker
language: en-US
type: private
encoding: UTF-8
links:
  - https://example.org/
caps:
  modes:
    search: [q]
search:
  paths:
    - path: browse
  rows:
    selector: table tr
  fields:
    title:
      selector: a
    size:
      selector: td.size
    seeders:
      selector: td.seeders
`

func TestParseTrackerDefinition(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("testdata/tracker.yml")
	if err != nil {
		t.Fatal(err)
	}

	d, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if d.ID != "example" || d.RequestDelay != 4.1 || len(d.Links) != 2 {
		t.Errorf("header = %q, %v, %v", d.ID, d.RequestDelay, d.Links)
	}
	if got := d.Caps.CategoryMappings; len(got) != 2 || got[0].ID != "13" || got[1].ID != "tv" || !got[1].Default {
		t.Errorf("CategoryMappings = %+v", got)
	}
	if got := d.Caps.Modes["tv-search"]; !slices.Equal(got, []string{"q", "season", "ep"}) {
		t.Errorf("Modes[tv-search] = %v", got)
	}
	if got := d.Settings[1].Default; got != "false" {
		t.Errorf("Settings[1].Default = %q, want \"false\"", got)
	}
	if got := d.Settings[2].Options["added"]; got != "created" {
		t.Errorf("Settings[2].Options[added] = %q", got)
	}
	if d.Login == nil || d.Login.Method != "form" || d.Login.Inputs["remember"] != "1" || d.Login.Test.Selector == "" {
		t.Errorf("Login = %+v", d.Login)
	}
	if got := d.Login.Error[1].Message; got == nil || got.Text != "2FA is enabled" {
		t.Errorf("Login.Error[1].Message = %+v", got)
	}
	if got := d.Search.Paths[0].Response; got == nil || got.Type != "json" {
		t.Errorf("Search.Paths[0].Response = %+v", got)
	}
	if got := d.Search.KeywordsFilters; got[0].Name != "re_replace" || !slices.Equal(got[0].Args, []string{`(^|\s)-`, " "}) || !slices.Equal(got[1].Args, []string{" -tags:rar"}) {
		t.Errorf("KeywordsFilters = %+v", got)
	}
	if d.Search.Rows.Count == nil || d.Search.Rows.Count.Selector != "$.numFound" {
		t.Errorf("Rows.Count = %+v", d.Search.Rows.Count)
	}
	if got := d.Search.Fields[len(d.Search.Fields)-2]; got.Name != "minimumratio" || got.Text != "1.0" {
		t.Errorf("minimumratio field = %+v", got)
	}
	if got := d.Search.Fields[len(d.Search.Fields)-1].Case; len(got) != 1 || got[0].Selector != "*" || got[0].Value != "1" {
		t.Errorf("downloadvolumefactor case = %+v", got)
	}
}

func TestParseKeepsFieldOrder(t *testing.T) {
	t.Parallel()
	src := strings.Replace(minimal, "    title:\n", "    _id:\n      selector: b\n    title:\n", 1)

	d, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	var names []string
	for _, f := range d.Search.Fields {
		names = append(names, f.Name)
	}
	if want := []string{"_id", "title", "size", "seeders"}; !slices.Equal(names, want) {
		t.Errorf("field order = %v, want %v", names, want)
	}
}

func TestParseAccepts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
	}{
		{"download selector using the before response", minimal + "download:\n  selectors:\n    - selector: a.dl\n      attribute: href\n      usebeforeresponse: true\n"},
		{"alias inside a field", strings.Replace(minimal, "      selector: a\n", "      selector: &title a\n    _title:\n      selector: *title\n", 1)},
		{"merge key inside a field", strings.Replace(minimal, "    size:\n      selector: td.size\n", "    size: &base\n      selector: td.size\n    grabs:\n      <<: *base\n      attribute: title\n", 1)},
		{"escaped slash in a quoted string", strings.Replace(minimal, "      selector: a\n", "      selector: \"a[href^=\\/]\"\n", 1)},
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

func TestParseStopsAliasBombs(t *testing.T) {
	t.Parallel()
	// Nine levels of ten aliases each would expand to 10^9 values if copied in full.
	deep := "      filters:\n        - name: append\n          args: &l0 [x, x, x, x, x, x, x, x, x, x]\n"
	for i := 1; i <= 9; i++ {
		ref := fmt.Sprintf("*l%d", i-1)
		deep += fmt.Sprintf("        - name: append\n          args: &l%d [%s]\n", i, strings.TrimSuffix(strings.Repeat(ref+", ", 10), ", "))
	}
	// Many fields that alias one large field would each copy it in full.
	wide := "    _big: &big\n      filters:\n        - name: append\n          args: [" + strings.TrimSuffix(strings.Repeat("x, ", 5000), ", ") + "]\n"
	for i := range 100 {
		wide += fmt.Sprintf("    _copy%d: *big\n", i)
	}
	// Few aliases of one long value would each copy it in full.
	long := "    _long: &long\n      selector: " + strings.Repeat("x", 100_000) + "\n"
	for i := range 20 {
		long += fmt.Sprintf("    _copy%d: *long\n", i)
	}
	tests := []struct {
		name string
		src  string
	}{
		{"long value aliased", strings.Replace(minimal, "    title:\n", long+"    title:\n", 1)},
		{"nested aliases", strings.Replace(minimal, "      selector: a\n", "      selector: a\n"+deep, 1)},
		{"many fields aliasing one", strings.Replace(minimal, "    title:\n", wide+"    title:\n", 1)},
		{"alias inside itself", strings.Replace(minimal, "      selector: a\n", "      selector: a\n      filters: &a\n        - name: append\n          args: [*a]\n", 1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Parse([]byte(tt.src))

			if err == nil || !strings.Contains(err.Error(), "too large") {
				t.Errorf("Parse() error = %v, want it to stop as too large", err)
			}
		})
	}
}

func TestParseRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"unknown top-level field", minimal + "bogus: 1\n", "bogus"},
		{"unknown nested field", strings.Replace(minimal, "    - path: browse\n", "    - path: browse\n      bogus: 1\n", 1), "bogus"},
		{"unknown field inside a field", strings.Replace(minimal, "      selector: a\n", "      selector: a\n      bogus: 1\n", 1), "bogus"},
		{"missing id", strings.Replace(minimal, "id: example\n", "", 1), "id"},
		{"missing links", strings.Replace(minimal, "links:\n  - https://example.org/\n", "", 1), "links"},
		{"missing search mode", strings.Replace(minimal, "    search: [q]\n", "    tv-search: [q]\n", 1), "caps.modes.search"},
		{"missing fields", strings.Split(minimal, "  fields:")[0], "search.fields"},
		{"duplicate field", strings.Replace(minimal, "    size:\n", "    title:\n      selector: b\n    size:\n", 1), "title"},
		{"duplicate field through an alias", strings.Replace(minimal, "    title:\n", "    &k title:\n      selector: b\n    *k :\n", 1), "title"},
		{"missing name", strings.Replace(minimal, "name: Example\n", "", 1), "name"},
		{"list where one value belongs", strings.Replace(minimal, "    search: [q]\n", "    search: [q]\n  categories:\n    \"1\": [Movies]\n", 1), "cannot construct"},
		{"scalar as a list", minimal + "settings:\n  - name: x\n    type: text\n    default: [a]\n", "single value"},
		{"filter args as a map", strings.Replace(minimal, "      selector: a\n", "      selector: a\n      filters:\n        - name: append\n          args: {a: b}\n", 1), "value or a list"},
		{"filter args with a list inside", strings.Replace(minimal, "      selector: a\n", "      selector: a\n      filters:\n        - name: append\n          args: [[a]]\n", 1), "single values"},
		{"fields as a list", strings.Split(minimal, "  fields:")[0] + "  fields: [a]\n", "fields must be a mapping"},
		{"case as a list", strings.Replace(minimal, "      selector: a\n", "      case: [a]\n", 1), "case must be a mapping"},
		{"field name as a list", strings.Replace(minimal, "    title:\n", "    [title]:\n", 1), "field name must be a single value"},
		{"case key as a list", strings.Replace(minimal, "      selector: a\n", "      case:\n        [a]: b\n", 1), "case key must be a single value"},
		{"case value as a list", strings.Replace(minimal, "      selector: a\n", "      case:\n        a: [b]\n", 1), "case value must be a single value"},
		{"not yaml", "id: [", "yaml"},
		{"second document", minimal + "---\nbogus: 1\n", "line 25: definition must be one document"},
		{"broken second document", minimal + "---\nid: [\n", "yaml"},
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
