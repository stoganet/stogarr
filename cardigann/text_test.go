package cardigann

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTextFilters(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		filter Filter
		enc    siteEncoding
		value  string
		want   string
	}{
		{name: "split", filter: Filter{Name: "split", Args: Args{"|", "1"}}, value: "a|b|c", want: "b"},
		{name: "split first", filter: Filter{Name: "split", Args: Args{"/", "0"}}, value: "a/b", want: "a"},
		{name: "split from the end", filter: Filter{Name: "split", Args: Args{"=", "-1"}}, value: "a=b=c", want: "c"},
		{name: "split from the end to the first", filter: Filter{Name: "split", Args: Args{"|", "-3"}}, value: "a|b|c", want: "a"},
		{name: "split without the separator", filter: Filter{Name: "split", Args: Args{"|", "0"}}, value: "abc", want: "abc"},
		{name: "split empty part", filter: Filter{Name: "split", Args: Args{"|", "1"}}, value: "a||b", want: ""},
		{name: "split on a letter", filter: Filter{Name: "split", Args: Args{"b", "0"}}, value: "12 Gb", want: "12 G"},
		{name: "split on a non-ASCII character", filter: Filter{Name: "split", Args: Args{"é", "1"}}, value: "aéb", want: "b"},
		{name: "trim", filter: Filter{Name: "trim"}, value: " \t\na b\r\n ", want: "a b"},
		{name: "trim Unicode spaces", filter: Filter{Name: "trim"}, value: "\u00a0\u0085a\u3000\u2029", want: "a"},
		{name: "trim keeps a zero-width space", filter: Filter{Name: "trim"}, value: "\u200ba", want: "\u200ba"},
		{name: "trim a character", filter: Filter{Name: "trim", Args: Args{"x"}}, value: "xxaxbxx", want: "axb"},
		{name: "trim quotes", filter: Filter{Name: "trim", Args: Args{`"`}}, value: `"a"`, want: "a"},
		{name: "trim a character keeps spaces", filter: Filter{Name: "trim", Args: Args{"."}}, value: " .a. ", want: " .a. "},
		{name: "trim a non-ASCII character", filter: Filter{Name: "trim", Args: Args{"é"}}, value: "éaé", want: "a"},
		{name: "tolower", filter: Filter{Name: "tolower"}, value: "The Movie 2026", want: "the movie 2026"},
		{name: "tolower non-ASCII", filter: Filter{Name: "tolower"}, value: "ÄÖ ΣΑΣ Жук", want: "äö σασ жук"},
		{name: "toupper", filter: Filter{Name: "toupper"}, value: "abcdef0123", want: "ABCDEF0123"},
		{name: "toupper keeps sharp s", filter: Filter{Name: "toupper"}, value: "straße", want: "STRAßE"},
		{name: "validfilename", filter: Filter{Name: "validfilename"}, value: "AC/DC\x00Live", want: "AC_DC_Live"},
		{name: "validfilename keeps other characters", filter: Filter{Name: "validfilename"}, value: `Movie: "Part" 2? <x>|*\`, want: `Movie: "Part" 2? <x>|*\`},
		{name: "validfilename of nothing", filter: Filter{Name: "validfilename"}, value: "", want: "_"},
		{name: "validfilename keeps bad UTF-8", filter: Filter{Name: "validfilename"}, value: "a\xff/", want: "a\xff_"},
		{name: "diacritics", filter: Filter{Name: "diacritics", Args: Args{"replace"}}, value: "Amélie Ångström", want: "Amelie Angstrom"},
		{name: "diacritics keeps letters without a base", filter: Filter{Name: "diacritics", Args: Args{"replace"}}, value: "ŠĐĆŽ - šđčćž", want: "SĐCZ - sđccz"},
		{name: "diacritics on decomposed text", filter: Filter{Name: "diacritics", Args: Args{"replace"}}, value: "e\u0301", want: "e"},
		{name: "diacritics keeps Hangul", filter: Filter{Name: "diacritics", Args: Args{"replace"}}, value: "한국", want: "한국"},
		{name: "diacritics keeps spacing marks", filter: Filter{Name: "diacritics", Args: Args{"replace"}}, value: "कि", want: "कि"},
		{name: "urldecode", filter: Filter{Name: "urldecode"}, value: "a%20b+c%2B", want: "a b c+"},
		{name: "urldecode UTF-8", filter: Filter{Name: "urldecode"}, value: "Fil%C3%A9", want: "Filé"},
		{name: "urldecode lower-case hex", filter: Filter{Name: "urldecode"}, value: "%c3%a9", want: "é"},
		{name: "urldecode a Latin-1 escape on a UTF-8 site", filter: Filter{Name: "urldecode"}, value: "Fil%E9", want: "Fil\uFFFD"},
		{name: "urldecode keeps bad escapes", filter: Filter{Name: "urldecode"}, value: "100% a%zz %4", want: "100% a%zz %4"},
		{name: "urldecode an escape at the end", filter: Filter{Name: "urldecode"}, value: "a%41", want: "aA"},
		{name: "urldecode Latin-1", filter: Filter{Name: "urldecode"}, enc: encodingLatin1, value: "Fil%E9+2", want: "Filé 2"},
		{name: "urldecode Latin-1 keeps its characters", filter: Filter{Name: "urldecode"}, enc: encodingLatin1, value: "é", want: "é"},
		{name: "urldecode Latin-1 loses others", filter: Filter{Name: "urldecode"}, enc: encodingLatin1, value: "€%20", want: "? "},
		{name: "urldecode Latin-1 look-alike", filter: Filter{Name: "urldecode"}, enc: encodingLatin1, value: "?name=Spider–Man%20x", want: "?name=Spider-Man x"},
		{name: "urlencode Latin-1 look-alike", filter: Filter{Name: "urlencode"}, enc: encodingLatin1, value: "Spider–Man", want: "Spider-Man"},
		{name: "urlencode", filter: Filter{Name: "urlencode"}, value: "a b&c=d/e", want: "a+b%26c%3Dd%2Fe"},
		{name: "urlencode UTF-8", filter: Filter{Name: "urlencode"}, value: "Filé", want: "Fil%C3%A9"},
		{name: "urlencode keeps safe characters", filter: Filter{Name: "urlencode"}, value: "aZ09-_.!*()", want: "aZ09-_.!*()"},
		{name: "urlencode others", filter: Filter{Name: "urlencode"}, value: "~'+%", want: "%7E%27%2B%25"},
		{name: "urlencode nothing", filter: Filter{Name: "urlencode"}, value: "", want: ""},
		{name: "urlencode Latin-1", filter: Filter{Name: "urlencode"}, enc: encodingLatin1, value: "Filé €", want: "Fil%E9+%3F"},
		{name: "base64decode", filter: Filter{Name: "base64decode"}, value: "bWFnbmV0Oj94dD11cm46YnRpaDo=", want: "magnet:?xt=urn:btih:"},
		{name: "base64decode without padding", filter: Filter{Name: "base64decode"}, value: "bWFnbmV0Oj94dD11cm46YnRpaDo", want: "magnet:?xt=urn:btih:"},
		{name: "base64decode with half the padding", filter: Filter{Name: "base64decode"}, value: "YQ=", want: "a"},
		{name: "base64decode URL alphabet", filter: Filter{Name: "base64decode"}, value: "Pz8_", want: "???"},
		{name: "base64decode standard alphabet", filter: Filter{Name: "base64decode"}, value: "Pz8/", want: "???"},
		{name: "base64decode nothing", filter: Filter{Name: "base64decode"}, value: "", want: ""},
		{name: "base64decode bad UTF-8", filter: Filter{Name: "base64decode"}, value: "/w", want: "\uFFFD"},
		{name: "htmldecode", filter: Filter{Name: "htmldecode"}, value: "AT&amp;T", want: "AT&T"},
		{name: "htmldecode named", filter: Filter{Name: "htmldecode"}, value: "&lt;b&gt; &quot;x&quot; &apos;y&apos; &hellip;&Ccedil;", want: `<b> "x" 'y' …Ç`},
		{name: "htmldecode once", filter: Filter{Name: "htmldecode"}, value: "&amp;amp;", want: "&amp;"},
		{name: "htmldecode a lone ampersand", filter: Filter{Name: "htmldecode"}, value: "a & b &amp; c", want: "a & b & c"},
		{name: "htmldecode starts again at an ampersand", filter: Filter{Name: "htmldecode"}, value: "&a&amp;", want: "&a&"},
		{name: "htmldecode keeps link parameters", filter: Filter{Name: "htmldecode"}, value: "?a=1&region=eu&param=2&copy=3&amp;notify=4", want: "?a=1&region=eu&param=2&copy=3&notify=4"},
		{name: "htmldecode needs the whole name", filter: Filter{Name: "htmldecode"}, value: "&copy2020; &#65x;", want: "&copy2020; &#65x;"},
		{name: "htmldecode a semicolon", filter: Filter{Name: "htmldecode"}, value: "a&semi;b&#59;", want: "a;b;"},
		{name: "htmldecode keeps bad numbers", filter: Filter{Name: "htmldecode"}, value: "&#x; &#xD800; &#x110000; &#4294967361; &#xG;", want: "&#x; &#xD800; &#x110000; &#4294967361; &#xG;"},
		{name: "htmldecode numbers as written", filter: Filter{Name: "htmldecode"}, value: "&#0;&#150;", want: "\x00\u0096"},
		{name: "htmldecode numbers", filter: Filter{Name: "htmldecode"}, value: "&#233;&#xE9;&#XE9;&#xe9;&#128512;", want: "éééé😀"},
		{name: "htmldecode keeps bad UTF-8", filter: Filter{Name: "htmldecode"}, value: "a\xff&amp;", want: "a\xff&"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			chain, err := compileFilters(testPath, []Filter{tt.filter}, testScope(), tt.enc)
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

func TestParseEncoding(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		want siteEncoding
	}{
		{name: "", want: encodingUTF8},
		{name: "UTF-8", want: encodingUTF8},
		{name: "utf-8", want: encodingUTF8},
		{name: "ISO-8859-1", want: encodingLatin1},
		{name: "iso-8859-1", want: encodingLatin1},
		{name: "windows-1251", want: encodingOther},
		{name: "utf8", want: encodingOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := parseEncoding(tt.name); got != tt.want {
				t.Errorf("parseEncoding(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestSiteEncoding(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		enc   siteEncoding
		text  string
		bytes string
	}{
		{name: "UTF-8", enc: encodingUTF8, text: "aé€", bytes: "a\xc3\xa9\xe2\x82\xac"},
		{name: "Latin-1", enc: encodingLatin1, text: "aéÿ", bytes: "a\xe9\xff"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := string(tt.enc.encode(tt.text)); got != tt.bytes {
				t.Errorf("encode(%q) = %q, want %q", tt.text, got, tt.bytes)
			}
			if got := tt.enc.decode([]byte(tt.bytes)); got != tt.text {
				t.Errorf("decode(%q) = %q, want %q", tt.bytes, got, tt.text)
			}
		})
	}
}

func TestLatin1EncodeReplaces(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "look-alikes", text: "Spider–Man “x” ’Ā Ł", want: `Spider-Man "x" 'A L`},
		{name: "no look-alike", text: "a€b", want: "a?b"},
		{name: "above U+FFFF", text: "a😀b", want: "a??b"},
		{name: "bad UTF-8", text: "a\xffb", want: "a?b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := string(encodingLatin1.encode(tt.text)); got != tt.want {
				t.Errorf("encode(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestUTF8DecodeReplaces(t *testing.T) {
	t.Parallel()
	if got, want := encodingUTF8.decode([]byte("a\xe9b")), "a\uFFFDb"; got != want {
		t.Errorf("decode() = %q, want %q", got, want)
	}
}

func TestSplitDoesNotAllocate(t *testing.T) {
	step, err := splitFilter(Filter{Name: "split", Args: Args{"|", "-2"}})
	if err != nil {
		t.Fatalf("splitFilter() error = %v", err)
	}
	value := strings.Repeat("|", 1<<16)
	// A list of parts would cost far more than the value on a reply made of separators.
	var got string
	n := testing.AllocsPerRun(10, func() { got, err = step(value, nil, testNow()) })
	if err != nil || got != "" {
		t.Fatalf("step() = %q, %v, want an empty part", got, err)
	}
	if n != 0 {
		t.Errorf("split allocated %v times, want 0", n)
	}
}

// FuzzURLEncode checks that urldecode gives back what urlencode made, on both encodings.
func FuzzURLEncode(f *testing.F) {
	for _, s := range []string{"a b&c", "Filé", "%2B+", "😀"} {
		f.Add(s, false)
	}
	f.Fuzz(func(t *testing.T, s string, latin1 bool) {
		enc, want := encodingUTF8, s
		if latin1 {
			enc, want = encodingLatin1, encodingLatin1.decode(encodingLatin1.encode(s))
		}
		if !utf8.ValidString(s) {
			return
		}
		encode, err := urlencodeFilter(Filter{Name: "urlencode"}, enc)
		if err != nil {
			t.Fatalf("urlencodeFilter() error = %v", err)
		}
		decode, err := urldecodeFilter(Filter{Name: "urldecode"}, enc)
		if err != nil {
			t.Fatalf("urldecodeFilter() error = %v", err)
		}
		mid, err := encode(s, nil, testNow())
		if err != nil {
			t.Fatalf("urlencode(%q) error = %v", s, err)
		}
		got, err := decode(mid, nil, testNow())
		if err != nil {
			t.Fatalf("urldecode(%q) error = %v", mid, err)
		}
		if got != want {
			t.Errorf("urldecode(urlencode(%q)) = %q, want %q", s, got, want)
		}
	})
}

func TestTextFiltersReject(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		filter Filter
		enc    siteEncoding
		want   string
	}{
		{name: "split with one argument", filter: Filter{Name: "split", Args: Args{"|"}}, want: "split: needs 2 arguments, got 1"},
		{name: "split with three arguments", filter: Filter{Name: "split", Args: Args{"|", "0", "1"}}, want: "split: needs 2 arguments, got 3"},
		{name: "split on nothing", filter: Filter{Name: "split", Args: Args{"", "0"}}, want: "split: separator must be one character"},
		{name: "split on two characters", filter: Filter{Name: "split", Args: Args{"ab", "0"}}, want: "split: separator must be one character"},
		{name: "split at a word", filter: Filter{Name: "split", Args: Args{"|", "x"}}, want: `split: position "x" is not a whole number`},
		{name: "split at a fraction", filter: Filter{Name: "split", Args: Args{"|", "1.5"}}, want: `split: position "1.5" is not a whole number`},
		{name: "trim with two arguments", filter: Filter{Name: "trim", Args: Args{"a", "b"}}, want: "trim: needs 0 or 1 argument, got 2"},
		{name: "trim nothing", filter: Filter{Name: "trim", Args: Args{""}}, want: "trim: argument must be one character"},
		{name: "trim two characters", filter: Filter{Name: "trim", Args: Args{"ab"}}, want: "trim: argument must be one character"},
		{name: "tolower with an argument", filter: Filter{Name: "tolower", Args: Args{"a"}}, want: "tolower: takes no arguments, got 1"},
		{name: "toupper with an argument", filter: Filter{Name: "toupper", Args: Args{"a"}}, want: "toupper: takes no arguments, got 1"},
		{name: "validfilename with an argument", filter: Filter{Name: "validfilename", Args: Args{"_"}}, want: "validfilename: takes no arguments, got 1"},
		{name: "diacritics without argument", filter: Filter{Name: "diacritics"}, want: "diacritics: needs 1 argument, got 0"},
		{name: "diacritics with another argument", filter: Filter{Name: "diacritics", Args: Args{"remove"}}, want: `diacritics: argument must be "replace", got "remove"`},
		{name: "urldecode with an argument", filter: Filter{Name: "urldecode", Args: Args{"a"}}, want: "urldecode: takes no arguments, got 1"},
		{name: "urlencode with an argument", filter: Filter{Name: "urlencode", Args: Args{"a"}}, want: "urlencode: takes no arguments, got 1"},
		{name: "urldecode on another encoding", filter: Filter{Name: "urldecode"}, enc: encodingOther, want: "urldecode: needs a UTF-8 or ISO-8859-1 site"},
		{name: "urlencode on another encoding", filter: Filter{Name: "urlencode"}, enc: encodingOther, want: "urlencode: needs a UTF-8 or ISO-8859-1 site"},
		{name: "base64decode with an argument", filter: Filter{Name: "base64decode", Args: Args{"a"}}, want: "base64decode: takes no arguments, got 1"},
		{name: "htmldecode with an argument", filter: Filter{Name: "htmldecode", Args: Args{"a"}}, want: "htmldecode: takes no arguments, got 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := compileFilters(testPath, []Filter{tt.filter}, testScope(), tt.enc)
			if err == nil {
				t.Fatal("compileFilters() error = nil")
			}
			if want := testPath + "[0] " + tt.want; !strings.Contains(err.Error(), want) {
				t.Errorf("compileFilters() error = %v, want it to mention %q", err, want)
			}
		})
	}
}

func TestTextFilterRunErrors(t *testing.T) {
	t.Parallel()
	const secret = "0123456789abcdef"
	tests := []struct {
		name   string
		filter Filter
		value  string
		want   string
	}{
		{name: "split past the end", filter: Filter{Name: "split", Args: Args{"|", "2"}}, value: "a|" + secret, want: "split: position 2 out of range for 2 parts"},
		{name: "split before the start", filter: Filter{Name: "split", Args: Args{"|", "-3"}}, value: "a|" + secret, want: "split: position -3 out of range for 2 parts"},
		{name: "base64decode one character over", filter: Filter{Name: "base64decode"}, value: secret + "a", want: "base64decode: not base64"},
		{name: "base64decode bad character", filter: Filter{Name: "base64decode"}, value: secret + "*abc", want: "base64decode: not base64"},
		{name: "base64decode padding inside", filter: Filter{Name: "base64decode"}, value: "YQ==" + secret, want: "base64decode: not base64"},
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
			if want := "filter " + testPath + "[0] " + tt.want; !strings.Contains(err.Error(), want) {
				t.Errorf("run() error = %v, want it to mention %q", err, want)
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("run() error = %v, contains the value", err)
			}
		})
	}
}
