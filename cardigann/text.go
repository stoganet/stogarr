package cardigann

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// trimFilter takes white space, or every copy of its one character, off both ends of the value.
func trimFilter(f Filter) (filterStep, error) {
	if len(f.Args) > 1 {
		return nil, fmt.Errorf("needs 0 or 1 argument, got %d", len(f.Args))
	}
	if len(f.Args) == 0 {
		// Go's white space is the same set as .NET's Char.IsWhiteSpace, which Jackett trims.
		return func(value string, _ map[string]any, _ time.Time) (string, error) {
			return strings.TrimSpace(value), nil
		}, nil
	}
	cut := f.Args[0]
	// Jackett trims the first character only, which a longer argument wouldn't expect.
	if utf8.RuneCountInString(cut) != 1 {
		return nil, errors.New("argument must be one character")
	}
	return func(value string, _ map[string]any, _ time.Time) (string, error) {
		return strings.Trim(value, cut), nil
	}, nil
}

// siteEncoding is the text encoding a site's pages use, as its definition names it.
type siteEncoding int

const (
	encodingUTF8 siteEncoding = iota
	encodingLatin1
	encodingOther // one that can't be converted; filters that need the encoding refuse it
)

// parseEncoding reads a definition's encoding name. No name means UTF-8, as in Jackett.
func parseEncoding(name string) siteEncoding {
	switch {
	case name == "", strings.EqualFold(name, "UTF-8"):
		return encodingUTF8
	case strings.EqualFold(name, "ISO-8859-1"):
		return encodingLatin1
	}
	return encodingOther
}

// encode gives the bytes of s in e. In Latin-1 a character it lacks becomes '?', as in .NET.
func (e siteEncoding) encode(s string) []byte {
	if e != encodingLatin1 {
		return []byte(s)
	}
	b := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xFF {
			r = '?'
		}
		b = append(b, byte(r))
	}
	return b
}

// decode reads b as text in e. In UTF-8 bad bytes become U+FFFD.
func (e siteEncoding) decode(b []byte) string {
	if e != encodingLatin1 {
		return strings.ToValidUTF8(string(b), "\uFFFD")
	}
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

// wantConvertible refuses an encoding the URL filters can't convert text to and from.
func wantConvertible(enc siteEncoding) error {
	if enc == encodingOther {
		return errors.New("needs a UTF-8 or ISO-8859-1 site")
	}
	return nil
}

// urldecodeFilter decodes %XX escapes and '+' in the value, as bytes in the site's encoding.
func urldecodeFilter(f Filter, enc siteEncoding) (filterStep, error) {
	if err := wantArgs(f, 0); err != nil {
		return nil, err
	}
	if err := wantConvertible(enc); err != nil {
		return nil, err
	}
	return func(value string, _ map[string]any, _ time.Time) (string, error) {
		return enc.decode(urlDecodeBytes(enc.encode(value))), nil
	}, nil
}

// urlDecodeBytes decodes b as .NET's WebUtility does: '+' becomes a space, %XX becomes its
// byte, and a '%' without two hex digits after it is kept.
func urlDecodeBytes(b []byte) []byte {
	out := make([]byte, 0, len(b))
	var x [1]byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '+':
			c = ' '
		case c == '%' && i+2 < len(b):
			if _, err := hex.Decode(x[:], b[i+1:i+3]); err == nil {
				c = x[0]
				i += 2
			}
		}
		out = append(out, c)
	}
	return out
}

// urlencodeFilter escapes the value for a URL, as bytes in the site's encoding.
func urlencodeFilter(f Filter, enc siteEncoding) (filterStep, error) {
	if err := wantArgs(f, 0); err != nil {
		return nil, err
	}
	if err := wantConvertible(enc); err != nil {
		return nil, err
	}
	return func(value string, _ map[string]any, _ time.Time) (string, error) {
		b := enc.encode(value)
		out := make([]byte, 0, len(b))
		for _, c := range b {
			switch {
			case isURLSafe(c):
				out = append(out, c)
			case c == ' ':
				out = append(out, '+')
			default:
				out = append(out, '%', "0123456789ABCDEF"[c>>4], "0123456789ABCDEF"[c&15])
			}
		}
		return string(out), nil
	}, nil
}

// isURLSafe reports whether .NET's WebUtility keeps c as it is in a URL.
func isURLSafe(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-_.!*()", c) >= 0
}

// base64URLAlphabet maps base64url's two characters to the standard ones, as .NET's
// WebEncoders.Base64UrlDecode does before decoding.
var base64URLAlphabet = strings.NewReplacer("-", "+", "_", "/")

// base64decodeFilter decodes base64 in either alphabet, with or without padding, and reads
// the bytes as UTF-8.
func base64decodeFilter(f Filter) (filterStep, error) {
	if err := wantArgs(f, 0); err != nil {
		return nil, err
	}
	return func(value string, _ map[string]any, _ time.Time) (string, error) {
		s := base64URLAlphabet.Replace(value)
		// .NET adds the padding the length calls for, so a value already padded gets none.
		switch len(s) % 4 {
		case 1:
			return "", errors.New("not base64")
		case 2:
			s += "=="
		case 3:
			s += "="
		}
		// Not wrapped, because base64 errors give where the value went wrong.
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return "", errors.New("not base64")
		}
		return strings.ToValidUTF8(string(b), "\uFFFD"), nil
	}, nil
}

// plainFilter runs fn on the value, for filters without arguments.
func plainFilter(f Filter, fn func(string) string) (filterStep, error) {
	if err := wantArgs(f, 0); err != nil {
		return nil, err
	}
	return func(value string, _ map[string]any, _ time.Time) (string, error) {
		return fn(value), nil
	}, nil
}

// diacriticsFilter takes accents off letters, as Jackett does: it splits letters from their marks,
// drops the marks, and joins what is left. Letters such as 'Đ' have no mark to drop.
// Jackett checks UTF-16 halves and so keeps marks above U+FFFF; this drops them too.
func diacriticsFilter(f Filter) (filterStep, error) {
	if err := wantArgs(f, 1); err != nil {
		return nil, err
	}
	if f.Args[0] != "replace" {
		return nil, fmt.Errorf(`argument must be "replace", got %q`, f.Args[0])
	}
	return func(value string, _ map[string]any, _ time.Time) (string, error) {
		bare := strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Mn, r) {
				return -1
			}
			return r
		}, norm.NFD.String(value))
		return norm.NFC.String(bare), nil
	}, nil
}

// htmlDecode decodes the HTML entities in s that end with ';', as .NET's WebUtility.HtmlDecode
// needs. html.UnescapeString alone also decodes old names without it, which would turn
// "&region=" in a link into "®ion=".
func htmlDecode(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '&')
		if i < 0 {
			break
		}
		b.WriteString(s[:i])
		s = s[i:]
		// An entity ends at ';' before any other '&'.
		n := strings.IndexAny(s[1:], ";&")
		if n < 0 || s[1+n] != ';' {
			b.WriteByte('&')
			s = s[1:]
			continue
		}
		entity := s[:n+2]
		s = s[n+2:]
		// A decoding that leaves the ';' read only part of the name, as in "&copy2020;".
		if text := html.UnescapeString(entity); text != html.UnescapeString(entity[:n+1])+";" {
			b.WriteString(text)
		} else {
			b.WriteString(entity)
		}
	}
	b.WriteString(s)
	return b.String()
}

// fileNameReplacer replaces the characters Jackett can't have in a file name on Linux, where most
// installs run. Windows would also replace characters such as ':' and '?' that titles often have.
var fileNameReplacer = strings.NewReplacer("/", "_", "\x00", "_")

// validFileName makes s fit for a file name, as Jackett's validfilename filter does.
func validFileName(s string) string {
	if s == "" {
		return "_"
	}
	return fileNameReplacer.Replace(s)
}

// splitFilter splits the value on one character and keeps the part at a position.
// A negative position counts from the end.
func splitFilter(f Filter) (filterStep, error) {
	if err := wantArgs(f, 2); err != nil {
		return nil, err
	}
	sep := f.Args[0]
	// Jackett splits on the first character only, which a longer separator wouldn't expect.
	if utf8.RuneCountInString(sep) != 1 {
		return nil, errors.New("separator must be one character")
	}
	pos, err := strconv.Atoi(f.Args[1])
	if err != nil {
		return nil, fmt.Errorf("position %q is not a whole number", f.Args[1])
	}
	// The parts are walked, not listed, because a reply of separators would make millions of them.
	return func(value string, _ map[string]any, _ time.Time) (string, error) {
		n := strings.Count(value, sep) + 1
		i := pos
		if i < 0 {
			i += n
		}
		if i < 0 || i >= n {
			return "", fmt.Errorf("position %d out of range for %d parts", pos, n)
		}
		for range i {
			_, value, _ = strings.Cut(value, sep)
		}
		part, _, _ := strings.Cut(value, sep)
		return part, nil
	}, nil
}
