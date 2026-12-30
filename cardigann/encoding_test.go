package cardigann

import "testing"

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
