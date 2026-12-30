package cardigann

import (
	"strings"
	"testing"
	"time"
)

var testSettings = []Setting{
	{Name: "username", Type: "text"},
	{Name: "password", Type: "password"},
	{Name: "freeleech", Type: "checkbox"},
	{Name: "exclude_scene", Type: "checkbox"},
	{Name: "sort", Type: "select"},
	{Name: "type", Type: "select"},
	{Name: "tags", Type: "multi-select"},
	{Name: "cat-id", Type: "select"},
	{Name: "2facode", Type: "text"},
	{Name: "sub-tags", Type: "multi-select"},
}

func testScope() scope {
	s := scope{config: map[string]bool{}, query: true, keywords: true}
	for _, st := range testSettings {
		s.config[st.Name] = st.Type == "multi-select"
	}
	s.config["sitelink"] = false
	return s
}

func testValues() map[string]any {
	v := baseValues(testSettings, map[string]any{
		"username":      "alice",
		"password":      "pass word",
		"freeleech":     true,
		"exclude_scene": false,
		"sort":          "added",
		"type":          "desc",
		"tags":          []string{"a", "b"},
		"cat-id":        "5 6",
		"2facode":       "123456",
		"sub-tags":      []string{"x", "y"},
	}, "https://example.org/", time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
	v["Query"] = queryValues(map[string]any{"Q": "the matrix"})
	v["Keywords"] = "the matrix"
	v["Categories"] = []string{"8", "9"}
	return v
}

const searchPath = `torrents/browse/list{{ if .Categories }}/categories/{{ join .Categories "," }}{{ else }}{{ end }}{{ if or .Config.freeleech .Config.exclude_scene }}/facets/tags:{{ else }}{{ end }}{{ if .Config.freeleech }}FREELEECH{{ else }}{{ end }}{{ if and .Config.freeleech .Config.exclude_scene }},{{ else }}{{ end }}{{ if .Config.exclude_scene }}nonscene{{ else }}{{ end }}/{{ if .Query.IMDBID }}imdbID/{{ .Query.IMDBID }}/{{ else }}exact/1/query/{{ .Keywords }}/{{ end }}{{ if .Keywords }}{{ else }}newfilter/2/{{ end }}orderby/{{ .Config.sort }}/order/{{ .Config.type }}`

// nestedCategories is 97d's category input: one category, or 0_0 for none or several.
const nestedCategories = `{{ if eq "x{{ join .Categories "," }}" "x" }}0_0{{ else }}{{ end }}{{ if eq "x{{ join .Categories "," }}" "x{{ join .Categories "" }}" }}{{ join .Categories "," }}{{ else }}0_0{{ end }}`

func TestTemplateExecute(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		text    string
		results map[string]bool
		escape  bool
		set     map[string]any
		want    string
	}{
		{
			name:   "search path with keywords",
			text:   searchPath,
			escape: true,
			want:   "torrents/browse/list/categories/8%2C9/facets/tags:FREELEECH/exact/1/query/the+matrix/orderby/added/order/desc",
		},
		{
			name:   "search path with imdb id and no keywords",
			text:   searchPath,
			escape: true,
			set: map[string]any{
				"Query":      queryValues(map[string]any{"IMDBID": "tt0133093"}),
				"Keywords":   "",
				"Categories": []string{},
			},
			want: "torrents/browse/list/facets/tags:FREELEECH/imdbID/tt0133093/newfilter/2/orderby/added/order/desc",
		},
		{name: "login input", text: "{{ .Config.password }}", want: "pass word"},
		{name: "sitelink", text: "Login page detected at {{ .Config.sitelink }}.", want: "Login page detected at https://example.org/."},
		{name: "checkbox off prints nothing", text: "[{{ .Config.exclude_scene }}]", want: "[]"},
		{name: "checkbox on is True", text: "{{ .Config.freeleech }}", want: "True"},
		{name: "True and False", text: "{{ .True }}[{{ .False }}]", want: "True[]"},
		{name: "missing query value prints nothing", text: "[{{ .Query.Album }}]", want: "[]"},
		{name: "spaces only setting is false", text: "{{ if .Config.username }}yes{{ else }}no{{ end }}", set: map[string]any{"Config": baseValues(testSettings, map[string]any{"username": "  "}, "", time.Time{})["Config"]}, want: "no"},
		{name: "spaces only query is false", text: "{{ if .Query.Q }}yes{{ else }}no{{ end }}", set: map[string]any{"Query": queryValues(map[string]any{"Q": " "})}, want: "no"},
		{name: "if without else", text: "{{ if .Config.freeleech }}fl{{ end }}", want: "fl"},
		{name: "empty list is false", text: "{{ if .Categories }}yes{{ else }}no{{ end }}", set: map[string]any{"Categories": []string{}}, want: "no"},
		{
			name:    "result of earlier field",
			text:    "{{ if .Result.title_test }}{{ .Result.title_test }}{{ else }}No title{{ end }}",
			results: map[string]bool{"title_test": true},
			set:     map[string]any{"Result": map[string]any{"title_test": "Some.Release"}},
			want:    "Some.Release",
		},
		{
			name:    "empty result takes else",
			text:    "{{ if .Result.title_test }}{{ .Result.title_test }}{{ else }}No title{{ end }}",
			results: map[string]bool{"title_test": true},
			set:     map[string]any{"Result": map[string]any{"title_test": ""}},
			want:    "No title",
		},
		{name: "eq with literal", text: `{{ if eq .Config.sort "added" }}a{{ else }}b{{ end }}`, want: "a"},
		{name: "ne with literal", text: `{{ if ne .Config.sort "added" }}a{{ else }}b{{ end }}`, want: "b"},
		{name: "range with index", text: "{{ range $i, $e := .Categories }}c[{{ $i }}]={{ $e }}&{{ end }}", want: "c[0]=8&c[1]=9&"},
		{name: "print a range index in brackets", text: "{{ range $i, $e := .Categories }}{{ ($i) }}{{ end }}", want: "01"},
		{name: "range with dot", text: "{{ range .Config.tags }}t={{ . }}&{{ end }}", want: "t=a&t=b&"},
		{name: "range escapes elements", text: "{{ range .Categories }}{{ . }},{{ end }}", escape: true, set: map[string]any{"Categories": []string{"a b"}}, want: "a+b,"},
		{name: "range over unset query categories", text: "[{{ range .Query.Categories }}c={{ . }}&{{ end }}]", set: map[string]any{"Query": queryValues(map[string]any{"Categories": nil})}, want: "[]"},
		{name: "print or", text: "{{ or .Query.Album .Keywords }}", want: "the matrix"},
		{name: "join a multi-select", text: `{{ join .Config.tags "," }}`, want: "a,b"},
		{name: "join an unset multi-select", text: `[{{ join .Config.tags "," }}]`, set: map[string]any{"Config": baseValues(testSettings, map[string]any{}, "", time.Time{})["Config"]}, want: "[]"},
		{name: "range over an unset multi-select", text: "[{{ range .Config.tags }}t={{ . }}&{{ end }}]", set: map[string]any{"Config": baseValues(testSettings, map[string]any{}, "", time.Time{})["Config"]}, want: "[]"},
		{name: "calls in brackets", text: `{{ if and (eq .Query.IMDBID .False) (.Keywords) }}k{{ else }}i{{ end }}`, want: "k"},
		{name: "re_replace", text: `{{ re_replace .Keywords "[^a-zA-Z0-9]+" "%" }}`, want: "the%matrix"},
		{name: "re_replace group", text: `{{ re_replace .Keywords "(\w+) (\w+)" "$2 $1" }}`, want: "matrix the"},
		{name: "re_replace .NET block name", text: `{{ re_replace .Keywords "\p{IsCyrillic}+" "x" }}`, set: map[string]any{"Keywords": "a мир"}, want: "a x"},
		{name: "escape leaves literal text", text: "a b/{{ .Keywords }}", escape: true, want: "a b/the+matrix"},
		{name: "hyphenated name", text: "{{ .Config.cat-id }}", want: "5 6"},
		{name: "name starting with a digit", text: "{{ .Config.2facode }}", want: "123456"},
		{name: "hyphenated name escaped", text: "c/{{ .Config.cat-id }}", escape: true, want: "c/5+6"},
		{name: "hyphenated name in a condition", text: `{{ if eq .Config.cat-id "5 6" }}yes{{ else }}no{{ end }}`, want: "yes"},
		{name: "hyphenated list", text: `{{ join .Config.sub-tags "," }}`, want: "x,y"},
		{name: "backslash in a regex", text: `{{ re_replace .Keywords "[\s]+" "+" }}`, want: "the+matrix"},
		{name: "today year", text: "{{ .Today.Year }}", want: "2026"},
		{name: "today year in January is last year", text: "{{ .Today.Year }}", set: map[string]any{"Today": map[string]any{"Year": todayYear(time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC))}}, want: "2025"},
		{name: "nested template without categories", text: nestedCategories, set: map[string]any{"Categories": []string{}}, want: "0_0"},
		{name: "nested template with one category", text: nestedCategories, set: map[string]any{"Categories": []string{"1_2"}}, want: "1_2"},
		{name: "nested template with two categories", text: nestedCategories, want: "0_0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := testScope()
			s.results = tt.results
			tmpl, err := parseTemplate(tt.text, s, tt.escape)
			if err != nil {
				t.Fatalf("parseTemplate() error = %v", err)
			}
			v := testValues()
			for k, x := range tt.set {
				v[k] = x
			}
			got, err := tmpl.execute(v)
			if err != nil {
				t.Fatalf("execute() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("execute() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseTemplateRejects(t *testing.T) {
	t.Parallel()
	login := testScope()
	login.query = false
	login.keywords = false
	download := testScope()
	download.query = false
	download.keywords = false
	download.download = true
	fields := testScope()
	fields.results = map[string]bool{"title": true}
	tests := []struct {
		name  string
		text  string
		scope scope
		want  string
	}{
		{name: "bad syntax", text: "{{ if .Keywords }}", want: "unexpected EOF"},
		{name: "unknown hyphenated setting", text: "{{ .Config.no-such }}", want: "unknown name .Config.no-such"},
		{name: "hyphenated list printed", text: "{{ .Config.sub-tags }}", want: ".Config.sub-tags is a list"},
		{name: "hyphenated list in or", text: "{{ if or .Config.sub-tags .Keywords }}a{{ end }}", want: ".Config.sub-tags is a list"},
		{name: "hyphenated setting in login is allowed but query isn't", text: "{{ .Config.cat-id }}{{ .Query.Q }}", scope: login, want: ".Query.Q"},
		{name: "index written out", text: `{{ index .Config "sort" }}`, want: "function index is not allowed"},
		{name: "index on another value", text: `{{ (index .Query "Q") }}`, want: "is not allowed"},
		{name: "unknown setting", text: "{{ .Config.nope }}", want: ".Config.nope"},
		{name: "unknown name", text: "{{ .Nope }}", want: ".Nope"},
		{name: "unknown query", text: "{{ .Query.Nope }}", want: ".Query.Nope"},
		{name: "too deep", text: "{{ .Config.sort.x }}", want: ".Config.sort.x"},
		{name: "query in login", text: "{{ .Query.Q }}", scope: login, want: ".Query.Q"},
		{name: "keywords in login", text: "{{ .Keywords }}", scope: login, want: ".Keywords"},
		{name: "result outside fields", text: "{{ .Result.title }}", want: ".Result.title"},
		{name: "later result", text: "{{ .Result.size }}", scope: fields, want: ".Result.size"},
		{name: "download uri outside download", text: "{{ .DownloadUri.AbsoluteUri }}", want: ".DownloadUri.AbsoluteUri"},
		{name: "unknown download uri part", text: "{{ .DownloadUri.Nope }}", scope: download, want: ".DownloadUri.Nope"},
		{name: "define", text: `{{ define "x" }}a{{ end }}`, want: "define"},
		{name: "template call", text: `{{ template "x" }}`, want: "template"},
		{name: "block", text: `{{ block "x" . }}a{{ end }}`, want: "define"},
		{name: "with", text: "{{ with .Keywords }}a{{ end }}", want: "with"},
		{name: "pipeline", text: "{{ .Keywords | printf }}", want: "pipeline"},
		{name: "other function", text: "{{ printf .Keywords }}", want: "printf"},
		{name: "variable declaration", text: "{{ $x := .Keywords }}", want: "variable"},
		{name: "number literal", text: "{{ 1 }}", want: "1"},
		{name: "field inside range", text: "{{ range .Categories }}{{ .Keywords }}{{ end }}", want: "range"},
		{name: "re_replace bad regex", text: `{{ re_replace .Keywords "(" "x" }}`, want: "re_replace"},
		{name: "re_replace pattern not literal", text: `{{ re_replace .Keywords .Keywords "x" }}`, want: "re_replace"},
		{name: "re_replace wrong arity", text: `{{ re_replace .Keywords "a" }}`, want: "re_replace"},
		{name: "range over text", text: "{{ range .Config.password }}x{{ end }}", want: "not a list"},
		{name: "range over a call", text: `{{ range (join .Categories ",") }}x{{ end }}`, want: "does not give a list"},
		{name: "join over text", text: `{{ join .Keywords "," }}`, want: "not a list"},
		{name: "print a list", text: "{{ .Categories }}", want: "is a list"},
		{name: "eq on a list", text: `{{ if eq .Categories "x" }}a{{ end }}`, want: "is a list"},
		{name: "re_replace on a list", text: `{{ re_replace .Categories "a" "b" }}`, want: "is a list"},
		{name: "print true or false", text: `{{ eq .Keywords "x" }}`, want: "does not give text"},
		{name: "print or with a list", text: "{{ or .Keywords .Categories }}", want: "is a list"},
		{name: "or with a list in a condition", text: "{{ if or .Categories .Keywords }}a{{ end }}", want: "is a list"},
		{name: "and with a list in a condition", text: "{{ if and .Keywords .Categories }}a{{ end }}", want: "is a list"},
		{name: "range over or", text: "{{ range (or .Categories .Query.Categories) }}x{{ end }}", want: "does not give a list"},
		{name: "join over and", text: `{{ join (and .Categories .Query.Categories) "," }}`, want: "does not give a list"},
		{name: "eq on a range index", text: `{{ range $i, $e := .Categories }}{{ if eq $i "0" }}a{{ end }}{{ end }}`, want: "can only be printed"},
		{name: "re_replace on a range index", text: `{{ range $i, $e := .Categories }}{{ re_replace $i "0" "x" }}{{ end }}`, want: "can only be printed"},
		{name: "eq on a range element", text: `{{ range $n, $v := .Categories }}{{ if eq $v "x" }}a{{ end }}{{ end }}`, want: "can only be printed"},
		{name: "range variable in brackets", text: `{{ range $i, $e := .Categories }}{{ if eq ($i) "0" }}a{{ end }}{{ end }}`, want: "can only be printed"},
		{name: "range variable inside and", text: `{{ range $i, $e := .Categories }}{{ if eq (and $i $e) "0" }}a{{ end }}{{ end }}`, want: "can only be printed"},
		{name: "if on a range index", text: "{{ range $i, $e := .Categories }}{{ if $i }}a{{ end }}{{ end }}", want: "can only be printed"},
		{name: "if on a range index in brackets", text: "{{ range $i, $e := .Categories }}{{ if ($i) }}a{{ end }}{{ end }}", want: "can only be printed"},
		{name: "eq on true or false", text: `{{ if eq (eq .Keywords "x") "true" }}a{{ end }}`, want: "does not give text"},
		{name: "join separator not literal", text: `{{ join .Categories .Keywords }}`, want: "join"},
		{name: "nested template printing a list", text: `{{ if eq "x{{ .Categories }}" "x" }}a{{ end }}`, want: "is a list"},
		{name: "nested template giving true or false", text: `{{ if eq "x{{ eq .Keywords "a" }}" "x" }}a{{ end }}`, want: "does not give text"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := tt.scope
			if s.config == nil {
				s = testScope()
			}
			_, err := parseTemplate(tt.text, s, false)
			if err == nil {
				t.Fatal("parseTemplate() error = nil")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("parseTemplate() error = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestTemplateErrorHidesValues(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		set  map[string]any
	}{
		{name: "regex time-out", text: `{{ re_replace .Config.password "(a+)+$" "x" }}`},
		{name: "regex time-out after the first match", text: `{{ re_replace .Config.password "^a|(a+)+$" "x" }}`},
		// The load check refuses this, so a wrong value type stands in for a check that misses a case.
		{name: "range over text", text: "{{ range .Categories }}x{{ end }}", set: map[string]any{"Categories": "secret"}},
		{name: "regex time-out on a hyphenated name", text: `{{ re_replace .Config.cat-id "(a+)+$" "x" }}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tmpl, err := parseTemplate(tt.text, testScope(), false)
			if err != nil {
				t.Fatalf("parseTemplate() error = %v", err)
			}
			v := testValues()
			v["Config"].(map[string]any)["password"] = strings.Repeat("a", 50_000) + "!secret"
			v["Config"].(map[string]any)["cat-id"] = strings.Repeat("a", 50_000) + "!secret"
			for k, x := range tt.set {
				v[k] = x
			}
			_, err = tmpl.execute(v)
			if err == nil {
				t.Fatal("execute() error = nil")
			}
			if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "aaaa") {
				t.Errorf("execute() error contains a value: %.200s", err)
			}
		})
	}
}

func TestRewriteTemplate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		want string
	}{
		{"no action", "browse/.Config.cat-id/", "browse/.Config.cat-id/"},
		{"hyphenated name", "{{ .Config.cat-id }}", `{{ (index .Config "cat-id") }}`},
		{"name starting with a digit", "{{ .Config.2facode }}", `{{ (index .Config "2facode") }}`},
		{"name without spaces around it", "{{.Config.cat-id}}", `{{(index .Config "cat-id")}}`},
		{"name in a condition", `{{ if eq .Config.cat-id "1" }}a{{ else }}b{{ end }}`, `{{ if eq (index .Config "cat-id") "1" }}a{{ else }}b{{ end }}`},
		{"every action", "{{ .Config.cat-id }}-{{ .Config.filter-id }}", `{{ (index .Config "cat-id") }}-{{ (index .Config "filter-id") }}`},
		{"names Go reads kept", "{{ .Config.sort }}{{ .Config.cat_id }}{{ .Result.title }}", "{{ .Config.sort }}{{ .Config.cat_id }}{{ .Result.title }}"},
		{"backslash string made raw", `{{ re_replace .Keywords "[\s]+" "+" }}`, "{{ re_replace .Keywords `[\\s]+` \"+\" }}"},
		{"backslash string with a backquote kept", "{{ re_replace .Keywords \"\\s`\" \"\" }}", "{{ re_replace .Keywords \"\\s`\" \"\" }}"},
		{"raw string kept", "{{ re_replace .Keywords `\\s` \"\" }}", "{{ re_replace .Keywords `\\s` \"\" }}"},
		{"action without an end", "{{ .Config.cat-id", "{{ .Config.cat-id"},
		{"nested template", `{{ if eq "x{{ join .Categories "," }}" "x" }}a{{ end }}`, `{{ if eq (print "x" (join .Categories ",")) "x" }}a{{ end }}`},
		{"two nested templates", `{{ if eq "x{{ join .Categories "," }}" "x{{ join .Categories "" }}" }}a{{ end }}`, `{{ if eq (print "x" (join .Categories ",")) (print "x" (join .Categories "")) }}a{{ end }}`},
		{"nested name rewritten", `{{ if eq "x{{ .Config.cat-id }}" "x" }}a{{ end }}`, `{{ if eq (print "x" ((index .Config "cat-id"))) "x" }}a{{ end }}`},
		{"quoted template outside an action kept", `{"q":"{{ .Keywords }}"}`, `{"q":"{{ .Keywords }}"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := rewriteTemplate(tt.text); got != tt.want {
				t.Errorf("rewriteTemplate(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}
