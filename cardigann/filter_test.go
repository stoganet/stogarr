package cardigann

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// testPath is where test filters sit in a definition.
const testPath = "search.fields.title.filters"

func TestFilterChainRun(t *testing.T) {
	t.Parallel()
	errStep := errors.New("step failed")
	add := func(s string) filterStep {
		return func(value string, _ map[string]any, _ time.Time) (string, error) { return value + s, nil }
	}
	fail := func(string, map[string]any, time.Time) (string, error) { return "", errStep }
	never := func(string, map[string]any, time.Time) (string, error) { panic("a step ran after an error") }
	tests := []struct {
		name    string
		chain   filterChain
		want    string
		wantErr error
	}{
		{name: "no filters", chain: nil, want: "a"},
		{name: "in order", chain: filterChain{add("b"), add("c")}, want: "abc"},
		{name: "stops at the first error", chain: filterChain{add("b"), fail, never}, wantErr: errStep},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := tt.chain.run("a", nil, time.Time{})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("run() error = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("run() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFilterChainRunPassesNow(t *testing.T) {
	t.Parallel()
	stamp := func(value string, _ map[string]any, now time.Time) (string, error) {
		return value + now.Format(time.DateOnly), nil
	}
	got, err := filterChain{stamp, stamp}.run("", nil, testNow())
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}
	if want := "2026-03-052026-03-05"; got != want {
		t.Errorf("run() = %q, want %q", got, want)
	}
}

// testNow is the time test filters run at.
func testNow() time.Time { return time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC) }

// genres is a genre list as definitions pass it to validate.
const genres = "Action, Adventure, Animation, Biography, Comedy, Crime, Documentary, Drama, Family, Fantasy, Game-Show, History, Horror, Kids, Music, Musical, Mystery, News, Reality-TV, Romance, Sci-Fi, Science-Fiction, Sport, Soap, Talk-Show, Thriller, War, Western"

func TestCompileFilters(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		filters []Filter
		value   string
		want    string
	}{
		{name: "no filters", value: "a", want: "a"},
		{name: "append text", filters: []Filter{{Name: "append", Args: Args{" x"}}}, value: "a", want: "a x"},
		{name: "append template", filters: []Filter{{Name: "append", Args: Args{"{{ if .Config.freeleech }} -tags:rar{{ else }}{{ end }}"}}}, value: "foo", want: "foo -tags:rar"},
		{name: "in order", filters: []Filter{{Name: "append", Args: Args{"b"}}, {Name: "append", Args: Args{"c"}}}, value: "a", want: "abc"},
		{name: "re_replace", filters: []Filter{{Name: "re_replace", Args: Args{`(^|\s)-`, " "}}}, value: "-foo bar -baz", want: " foo bar baz"},
		{name: "re_replace with nothing", filters: []Filter{{Name: "re_replace", Args: Args{`(?i)^\[REQ(UEST(ED)?)?\]\s*`, ""}}}, value: "[Request] Movie", want: "Movie"},
		{name: "re_replace with groups", filters: []Filter{{Name: "re_replace", Args: Args{`(\d+)x(\d+)`, "S$1E$2"}}}, value: "1x02", want: "S1E02"},
		{name: "re_replace with a template", filters: []Filter{{Name: "re_replace", Args: Args{"^", "{{ .Config.sitelink }}"}}}, value: "t", want: "https://example.org/t"},
		{name: "re_replace with a .NET block name", filters: []Filter{{Name: "re_replace", Args: Args{`\p{IsCyrillic}+`, "x"}}}, value: "abcабв", want: "abcx"},
		{name: "regexp", filters: []Filter{{Name: "regexp", Args: Args{"Uploaded (.+?) by"}}}, value: "Uploaded 2 days ago by bob", want: "2 days ago"},
		{name: "regexp first match", filters: []Filter{{Name: "regexp", Args: Args{`([A-F|a-f|0-9]{40})`}}}, value: "magnet:?xt=urn:btih:" + strings.Repeat("ab", 20) + "&x=" + strings.Repeat("cd", 20), want: strings.Repeat("ab", 20)},
		{name: "regexp without a match", filters: []Filter{{Name: "regexp", Args: Args{`(\d+)`}}}, value: "none", want: ""},
		{name: "regexp group not taking part", filters: []Filter{{Name: "regexp", Args: Args{"(a)?b"}}}, value: "b", want: ""},
		{name: "regexp with a .NET block name", filters: []Filter{{Name: "regexp", Args: Args{`(\p{IsCyrillic}+)`}}}, value: "abcабв", want: "абв"},
		{name: "validate", filters: []Filter{{Name: "validate", Args: Args{genres}}}, value: "Sci-Fi, Drama / Cooking", want: "drama,sci-fi"},
		{name: "validate every delimiter", filters: []Filter{{Name: "validate", Args: Args{"a, b, c, d, e, f, g, h, i, j, k, l, m"}}}, value: `a,b c/d)e(f.g;h[i]j"k|l:m`, want: "a,b,c,d,e,f,g,h,i,j,k,l,m"},
		{name: "validate keeps each word once", filters: []Filter{{Name: "validate", Args: Args{"Drama, drama, Horror"}}}, value: "drama DRAMA horror", want: "drama,horror"},
		{name: "validate without a known word", filters: []Filter{{Name: "validate", Args: Args{genres}}}, value: "Cooking", want: ""},
		{name: "querystring", filters: []Filter{{Name: "querystring", Args: Args{"cat"}}}, value: "browse.php?cat=5&x=1", want: "5"},
		{name: "querystring ignores case", filters: []Filter{{Name: "querystring", Args: Args{"cat"}}}, value: "browse.php?CAT=5", want: "5"},
		{name: "querystring takes the first", filters: []Filter{{Name: "querystring", Args: Args{"cat"}}}, value: "?CAT=1&cat=2", want: "1"},
		{name: "querystring decodes", filters: []Filter{{Name: "querystring", Args: Args{"name"}}}, value: "?name=a+b%20c", want: "a b c"},
		{name: "querystring keeps a bad escape", filters: []Filter{{Name: "querystring", Args: Args{"name"}}}, value: "?name=a%zz", want: "a%zz"},
		{name: "querystring stops at #", filters: []Filter{{Name: "querystring", Args: Args{"cat"}}}, value: "?cat=5#cat=6", want: "5"},
		{name: "querystring pair without =", filters: []Filter{{Name: "querystring", Args: Args{"flag"}}}, value: "?flag&cat=5", want: ""},
		{name: "querystring skips spaces before a name", filters: []Filter{{Name: "querystring", Args: Args{"cat"}}}, value: "?a=1& \tcat=5", want: "5"},
		{name: "querystring keeps a Latin-1 escape", filters: []Filter{{Name: "querystring", Args: Args{"name"}}}, value: "?name=Fil%E9+2.torrent", want: "Fil%E9 2.torrent"},
		{name: "querystring decodes UTF-8", filters: []Filter{{Name: "querystring", Args: Args{"name"}}}, value: "?name=Fil%C3%A9", want: "Filé"},
		{name: "querystring decodes around a Latin-1 escape", filters: []Filter{{Name: "querystring", Args: Args{"name"}}}, value: "?name=a%20b%E9c", want: "a b%E9c"},
		{name: "querystring decodes around a bad escape", filters: []Filter{{Name: "querystring", Args: Args{"name"}}}, value: "?name=a%zz%20b", want: "a%zz b"},
		{name: "querystring decodes a replacement character", filters: []Filter{{Name: "querystring", Args: Args{"name"}}}, value: "?name=%EF%BF%BD", want: "\uFFFD"},
		{name: "dateparse after append", filters: []Filter{{Name: "append", Args: Args{" +08:00"}}, {Name: "dateparse", Args: Args{"yyyy-MM-dd HH:mm zzz"}}}, value: "2026-03-01 14:05", want: "2026-03-01T14:05:00+08:00"},
		{name: "timeago", filters: []Filter{{Name: "timeago"}}, value: "2 hours ago", want: "2026-03-05T10:00:00Z"},
		{name: "fuzzytime", filters: []Filter{{Name: "fuzzytime"}}, value: "Yesterday 22:47", want: "2026-03-04T22:47:00Z"},
		{name: "timeparse", filters: []Filter{{Name: "timeparse", Args: Args{"HH:mm zzz"}}}, value: "09:30 +08:00", want: "2026-03-05T09:30:00+08:00"},
		{name: "querystring with brackets", filters: []Filter{{Name: "querystring", Args: Args{"categories[]"}}}, value: "?categories%5B%5D=7", want: "7"},
		{name: "prepend text", filters: []Filter{{Name: "prepend", Args: Args{"x "}}}, value: "a", want: "x a"},
		{name: "replace", filters: []Filter{{Name: "replace", Args: Args{" & ", "_&_"}}}, value: "a & b", want: "a_&_b"},
		{name: "replace every match", filters: []Filter{{Name: "replace", Args: Args{"-", "."}}}, value: "a-b-c", want: "a.b.c"},
		{name: "replace with a template", filters: []Filter{{Name: "replace", Args: Args{"/", "{{ .Config.sitelink }}"}}}, value: "/torrent", want: "https://example.org/torrent"},
		{name: "replace with nothing", filters: []Filter{{Name: "replace", Args: Args{"https://via.placeholder.com/90x135", ""}}}, value: "https://via.placeholder.com/90x135", want: ""},
		{name: "prepend template", filters: []Filter{{Name: "prepend", Args: Args{"{{ .Config.sitelink }}"}}}, value: "torrent/1", want: "https://example.org/torrent/1"},
		{name: "unknown name skipped", filters: []Filter{{Name: "nope"}, {Name: "append", Args: Args{"!"}}}, value: "a", want: "a!"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			chain, err := compileFilters(testPath, tt.filters, testScope(), encodingUTF8)
			if err != nil {
				t.Fatalf("compileFilters() error = %v", err)
			}
			got, err := chain.run(tt.value, testValues(), testNow())
			if err != nil {
				t.Fatalf("run() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("run() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCompileFiltersRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		filters []Filter
		want    []string
	}{
		{name: "append without argument", filters: []Filter{{Name: "append"}}, want: []string{testPath + "[0] append: needs 1 argument, got 0"}},
		{name: "append with two arguments", filters: []Filter{{Name: "append", Args: Args{"a", "b"}}}, want: []string{testPath + "[0] append: needs 1 argument, got 2"}},
		{name: "prepend with two arguments", filters: []Filter{{Name: "prepend", Args: Args{"a", "b"}}}, want: []string{testPath + "[0] prepend: needs 1 argument, got 2"}},
		{name: "replace with one argument", filters: []Filter{{Name: "replace", Args: Args{"a"}}}, want: []string{testPath + "[0] replace: needs 2 arguments, got 1"}},
		{name: "replace with three arguments", filters: []Filter{{Name: "replace", Args: Args{"a", "b", "c"}}}, want: []string{testPath + "[0] replace: needs 2 arguments, got 3"}},
		{name: "replace with an empty first argument", filters: []Filter{{Name: "replace", Args: Args{"", "b"}}}, want: []string{testPath + "[0] replace: first argument is empty"}},
		{name: "replace with a bad template", filters: []Filter{{Name: "replace", Args: Args{"a", "{{ .Nope }}"}}}, want: []string{testPath + "[0] replace: ", ".Nope"}},
		{name: "dateparse with a bad layout", filters: []Filter{{Name: "dateparse", Args: Args{"yyyy-MM-dd K"}}}, want: []string{testPath + `[0] dateparse: unknown token "K"`}},
		{name: "timeparse without a layout", filters: []Filter{{Name: "timeparse"}}, want: []string{testPath + "[0] timeparse: needs 1 argument, got 0"}},
		{name: "timeago with an argument", filters: []Filter{{Name: "timeago", Args: Args{"x"}}}, want: []string{testPath + "[0] timeago: takes no arguments, got 1"}},
		{name: "re_replace with one argument", filters: []Filter{{Name: "re_replace", Args: Args{"a"}}}, want: []string{testPath + "[0] re_replace: needs 2 arguments, got 1"}},
		{name: "re_replace with three arguments", filters: []Filter{{Name: "re_replace", Args: Args{"a", "b", "c"}}}, want: []string{testPath + "[0] re_replace: needs 2 arguments, got 3"}},
		{name: "re_replace with a bad regex", filters: []Filter{{Name: "re_replace", Args: Args{"(", "b"}}}, want: []string{testPath + "[0] re_replace: regex"}},
		{name: "re_replace with a bad template", filters: []Filter{{Name: "re_replace", Args: Args{"a", "{{ .Nope }}"}}}, want: []string{testPath + "[0] re_replace: ", ".Nope"}},
		{name: "regexp without argument", filters: []Filter{{Name: "regexp"}}, want: []string{testPath + "[0] regexp: needs 1 argument, got 0"}},
		{name: "regexp with two arguments", filters: []Filter{{Name: "regexp", Args: Args{"(a)", "b"}}}, want: []string{testPath + "[0] regexp: needs 1 argument, got 2"}},
		{name: "regexp with a bad regex", filters: []Filter{{Name: "regexp", Args: Args{"("}}}, want: []string{testPath + "[0] regexp: regex"}},
		{name: "regexp without group 1", filters: []Filter{{Name: "regexp", Args: Args{"a+"}}}, want: []string{testPath + "[0] regexp: regex has no group 1"}},
		{name: "regexp with only group 5", filters: []Filter{{Name: "regexp", Args: Args{"(?<5>a)"}}}, want: []string{testPath + "[0] regexp: regex has no group 1"}},
		{name: "validate without argument", filters: []Filter{{Name: "validate"}}, want: []string{testPath + "[0] validate: needs 1 argument, got 0"}},
		{name: "validate with two arguments", filters: []Filter{{Name: "validate", Args: Args{"a", "b"}}}, want: []string{testPath + "[0] validate: needs 1 argument, got 2"}},
		{name: "querystring without argument", filters: []Filter{{Name: "querystring"}}, want: []string{testPath + "[0] querystring: needs 1 argument, got 0"}},
		{name: "querystring with two arguments", filters: []Filter{{Name: "querystring", Args: Args{"a", "b"}}}, want: []string{testPath + "[0] querystring: needs 1 argument, got 2"}},
		{name: "append with a bad template", filters: []Filter{{Name: "append", Args: Args{"{{ .Nope }}"}}}, want: []string{testPath + "[0] append: ", ".Nope"}},
		{name: "every error", filters: []Filter{{Name: "append"}, {Name: "append", Args: Args{"ok"}}, {Name: "append"}}, want: []string{testPath + "[0] append", "\n" + testPath + "[2] append"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := compileFilters(testPath, tt.filters, testScope(), encodingUTF8)
			if err == nil {
				t.Fatal("compileFilters() error = nil")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("compileFilters() error = %v, want it to mention %q", err, w)
				}
			}
		})
	}
}

func TestFilterErrorHidesValues(t *testing.T) {
	t.Parallel()
	secret := strings.Repeat("a", 40) + "!"
	tests := []struct {
		name   string
		filter Filter
		want   string
	}{
		{name: "regex time-out in a template", filter: Filter{Name: "append", Args: Args{`{{ re_replace .Config.password "(a+)+$" "x" }}`}}, want: "filter " + testPath + "[0] append"},
		{name: "regex time-out", filter: Filter{Name: "re_replace", Args: Args{"(a+)+$", "x"}}, want: "filter " + testPath + "[0] re_replace"},
		{name: "regexp time-out", filter: Filter{Name: "regexp", Args: Args{"(a+)+$"}}, want: "filter " + testPath + "[0] regexp"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			chain, err := compileFilters(testPath, []Filter{tt.filter}, testScope(), encodingUTF8)
			if err != nil {
				t.Fatalf("compileFilters() error = %v", err)
			}
			v := testValues()
			v["Config"].(map[string]any)["password"] = secret
			_, err = chain.run(secret, v, testNow())
			if !errors.Is(err, errRegexTimeout) {
				t.Fatalf("run() error = %v, want %v", err, errRegexTimeout)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("run() error = %v, want it to mention %q", err, tt.want)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("run() error = %v, contains the value", err)
			}
		})
	}
}

func TestFilterRunErrors(t *testing.T) {
	t.Parallel()
	const secret = "0123456789abcdef"
	tests := []struct {
		name   string
		filter Filter
		value  string
		want   string
	}{
		{name: "querystring without a query", filter: Filter{Name: "querystring", Args: Args{"cat"}}, value: "download.php/" + secret, want: "filter " + testPath + "[0] querystring: link has no query"},
		{name: "querystring keeps a name without value as written", filter: Filter{Name: "querystring", Args: Args{"a b"}}, value: "?a+b&x=" + secret, want: `filter ` + testPath + `[0] querystring: parameter "a b" not found`},
		{name: "timeago with an unknown unit", filter: Filter{Name: "timeago"}, value: "2 " + secret, want: "filter " + testPath + "[0] timeago: time ago has an unknown unit"},
		{name: "querystring without the parameter", filter: Filter{Name: "querystring", Args: Args{"cat"}}, value: "download.php?passkey=" + secret + "#cat=5", want: "filter " + testPath + `[0] querystring: parameter "cat" not found`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			chain, err := compileFilters(testPath, []Filter{tt.filter}, testScope(), encodingUTF8)
			if err != nil {
				t.Fatalf("compileFilters() error = %v", err)
			}
			_, err = chain.run(tt.value, testValues(), testNow())
			if err == nil {
				t.Fatal("run() error = nil")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("run() error = %v, want it to mention %q", err, tt.want)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("run() error = %v, contains the value", err)
			}
		})
	}
}

func TestFilterSizeLimitNamesTheFilter(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		filter  Filter
		value   string
		wantErr error
	}{
		{name: "re_replace up to the limit", filter: Filter{Name: "re_replace", Args: Args{"a", "aa"}}, value: strings.Repeat("a", maxFilterValue/2)},
		{name: "re_replace one byte over the limit", filter: Filter{Name: "re_replace", Args: Args{"a", "aa"}}, value: strings.Repeat("a", maxFilterValue/2) + "b", wantErr: errFilterTooLarge},
		{name: "append over the limit", filter: Filter{Name: "append", Args: Args{"x"}}, value: strings.Repeat("a", maxFilterValue), wantErr: errFilterTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			chain, err := compileFilters(testPath, []Filter{tt.filter}, testScope(), encodingUTF8)
			if err != nil {
				t.Fatalf("compileFilters() error = %v", err)
			}
			_, err = chain.run(tt.value, testValues(), testNow())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("run() error = %v, want %v", err, tt.wantErr)
			}
			if want := "filter " + testPath + "[0] " + tt.filter.Name; err != nil && !strings.Contains(err.Error(), want) {
				t.Errorf("run() error = %v, want it to mention %q", err, want)
			}
		})
	}
}

func TestFilterSizeLimit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		filter  Filter
		value   string
		wantErr error
	}{
		{name: "replace up to the limit", filter: Filter{Name: "replace", Args: Args{"/", "//"}}, value: strings.Repeat("/", maxFilterValue/2)},
		{name: "replace one byte over the limit", filter: Filter{Name: "replace", Args: Args{"/", "//"}}, value: strings.Repeat("/", maxFilterValue/2) + "a", wantErr: errFilterTooLarge},
		{name: "replace over the limit", filter: Filter{Name: "replace", Args: Args{"/", "{{ .Config.sitelink }}"}}, value: strings.Repeat("/", 1<<20), wantErr: errFilterTooLarge},
		{name: "append over the limit", filter: Filter{Name: "append", Args: Args{"x"}}, value: strings.Repeat("a", maxFilterValue), wantErr: errFilterTooLarge},
		{name: "prepend over the limit", filter: Filter{Name: "prepend", Args: Args{"x"}}, value: strings.Repeat("a", maxFilterValue), wantErr: errFilterTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			step, err := compileFilter(tt.filter, testScope(), encodingUTF8)
			if err != nil {
				t.Fatalf("compileFilter() error = %v", err)
			}
			// The step itself must refuse, before it builds the long value.
			_, err = step(tt.value, testValues(), testNow())
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("step() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// FuzzQueryUnescape checks queryUnescape against url.QueryUnescape wherever that gives valid UTF-8.
func FuzzQueryUnescape(f *testing.F) {
	for _, s := range []string{"Fil%E9+2.torrent", "Fil%C3%A9", "a%20b%E9c", "a%zz%20b", "%EF%BF%BD", "%", "%4", "%C3", "+%2B+"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		got := queryUnescape(s)
		// Jackett reads links as .NET text, which is always valid, so other input has no reference.
		if !utf8.ValidString(s) {
			return
		}
		want, err := url.QueryUnescape(s)
		if err != nil || !utf8.ValidString(want) {
			return
		}
		if got != want {
			t.Errorf("queryUnescape(%q) = %q, want %q", s, got, want)
		}
	})
}
