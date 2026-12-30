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

// encode gives the bytes of s in e. In Latin-1 a character it lacks becomes its look-alike,
// or '?' without one, as in .NET.
func (e siteEncoding) encode(s string) []byte {
	if e != encodingLatin1 {
		return []byte(s)
	}
	b := make([]byte, 0, len(s))
	for _, r := range s {
		c, ok := latin1BestFit[r]
		switch {
		case 0 <= r && r <= 0xFF:
			c = byte(r)
		case r > 0xFFFF:
			// .NET holds it as two UTF-16 halves and writes '?' for each.
			b = append(b, '?')
			c = '?'
		case !ok:
			c = '?'
		}
		b = append(b, c)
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
		if num, ok := strings.CutPrefix(entity[1:n+1], "#"); ok {
			// Go reads numbers HTML 5's way, turning bad ones into U+FFFD; .NET keeps them.
			if r, ok := htmlNumber(num); ok {
				b.WriteRune(r)
			} else {
				b.WriteString(entity)
			}
			continue
		}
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

// htmlNumber reads the number of a "&#…;" entity: decimal, or hex after 'x' or 'X'. It must be
// a Unicode scalar value.
func htmlNumber(num string) (rune, bool) {
	base := 10
	if num != "" && (num[0] == 'x' || num[0] == 'X') {
		num, base = num[1:], 16
	}
	v, err := strconv.ParseUint(num, base, 32)
	if err != nil || v > unicode.MaxRune || !utf8.ValidRune(rune(v)) {
		return 0, false
	}
	return rune(v), true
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

// latin1BestFit gives the Latin-1 look-alike .NET writes for a character Latin-1 lacks, such as
// '-' for '–'. Generated from .NET's EncoderLatin1BestFitFallback.Data.cs
// (Copyright (c) .NET Foundation and Contributors, MIT License).
var latin1BestFit = map[rune]byte{
	0x0100: 0x41, 0x0101: 0x61, 0x0102: 0x41, 0x0103: 0x61, 0x0104: 0x41, 0x0105: 0x61, 0x0106: 0x43, 0x0107: 0x63,
	0x0108: 0x43, 0x0109: 0x63, 0x010A: 0x43, 0x010B: 0x63, 0x010C: 0x43, 0x010D: 0x63, 0x010E: 0x44, 0x010F: 0x64,
	0x0110: 0x44, 0x0111: 0x64, 0x0112: 0x45, 0x0113: 0x65, 0x0114: 0x45, 0x0115: 0x65, 0x0116: 0x45, 0x0117: 0x65,
	0x0118: 0x45, 0x0119: 0x65, 0x011A: 0x45, 0x011B: 0x65, 0x011C: 0x47, 0x011D: 0x67, 0x011E: 0x47, 0x011F: 0x67,
	0x0120: 0x47, 0x0121: 0x67, 0x0122: 0x47, 0x0123: 0x67, 0x0124: 0x48, 0x0125: 0x68, 0x0126: 0x48, 0x0127: 0x68,
	0x0128: 0x49, 0x0129: 0x69, 0x012A: 0x49, 0x012B: 0x69, 0x012C: 0x49, 0x012D: 0x69, 0x012E: 0x49, 0x012F: 0x69,
	0x0130: 0x49, 0x0131: 0x69, 0x0134: 0x4A, 0x0135: 0x6A, 0x0136: 0x4B, 0x0137: 0x6B, 0x0139: 0x4C, 0x013A: 0x6C,
	0x013B: 0x4C, 0x013C: 0x6C, 0x013D: 0x4C, 0x013E: 0x6C, 0x0141: 0x4C, 0x0142: 0x6C, 0x0143: 0x4E, 0x0144: 0x6E,
	0x0145: 0x4E, 0x0146: 0x6E, 0x0147: 0x4E, 0x0148: 0x6E, 0x014C: 0x4F, 0x014D: 0x6F, 0x014E: 0x4F, 0x014F: 0x6F,
	0x0150: 0x4F, 0x0151: 0x6F, 0x0152: 0x4F, 0x0153: 0x6F, 0x0154: 0x52, 0x0155: 0x72, 0x0156: 0x52, 0x0157: 0x72,
	0x0158: 0x52, 0x0159: 0x72, 0x015A: 0x53, 0x015B: 0x73, 0x015C: 0x53, 0x015D: 0x73, 0x015E: 0x53, 0x015F: 0x73,
	0x0160: 0x53, 0x0161: 0x73, 0x0162: 0x54, 0x0163: 0x74, 0x0164: 0x54, 0x0165: 0x74, 0x0166: 0x54, 0x0167: 0x74,
	0x0168: 0x55, 0x0169: 0x75, 0x016A: 0x55, 0x016B: 0x75, 0x016C: 0x55, 0x016D: 0x75, 0x016E: 0x55, 0x016F: 0x75,
	0x0170: 0x55, 0x0171: 0x75, 0x0172: 0x55, 0x0173: 0x75, 0x0174: 0x57, 0x0175: 0x77, 0x0176: 0x59, 0x0177: 0x79,
	0x0178: 0x59, 0x0179: 0x5A, 0x017A: 0x7A, 0x017B: 0x5A, 0x017C: 0x7A, 0x017D: 0x5A, 0x017E: 0x7A, 0x0180: 0x62,
	0x0189: 0x44, 0x0191: 0x46, 0x0192: 0x66, 0x0197: 0x49, 0x019A: 0x6C, 0x019F: 0x4F, 0x01A0: 0x4F, 0x01A1: 0x6F,
	0x01AB: 0x74, 0x01AE: 0x54, 0x01AF: 0x55, 0x01B0: 0x75, 0x01B6: 0x7A, 0x01CD: 0x41, 0x01CE: 0x61, 0x01CF: 0x49,
	0x01D0: 0x69, 0x01D1: 0x4F, 0x01D2: 0x6F, 0x01D3: 0x55, 0x01D4: 0x75, 0x01D5: 0x55, 0x01D6: 0x75, 0x01D7: 0x55,
	0x01D8: 0x75, 0x01D9: 0x55, 0x01DA: 0x75, 0x01DB: 0x55, 0x01DC: 0x75, 0x01DE: 0x41, 0x01DF: 0x61, 0x01E4: 0x47,
	0x01E5: 0x67, 0x01E6: 0x47, 0x01E7: 0x67, 0x01E8: 0x4B, 0x01E9: 0x6B, 0x01EA: 0x4F, 0x01EB: 0x6F, 0x01EC: 0x4F,
	0x01ED: 0x6F, 0x01F0: 0x6A, 0x0261: 0x67, 0x02B9: 0x27, 0x02BA: 0x22, 0x02BC: 0x27, 0x02C4: 0x5E, 0x02C6: 0x5E,
	0x02C8: 0x27, 0x02C9: 0x3F, 0x02CA: 0x3F, 0x02CB: 0x60, 0x02CD: 0x5F, 0x02DA: 0x3F, 0x02DC: 0x7E, 0x0300: 0x60,
	0x0302: 0x5E, 0x0303: 0x7E, 0x030E: 0x22, 0x0331: 0x5F, 0x0332: 0x5F, 0x2000: 0x20, 0x2001: 0x20, 0x2002: 0x20,
	0x2003: 0x20, 0x2004: 0x20, 0x2005: 0x20, 0x2006: 0x20, 0x2010: 0x2D, 0x2011: 0x2D, 0x2013: 0x2D, 0x2014: 0x2D,
	0x2018: 0x27, 0x2019: 0x27, 0x201A: 0x2C, 0x201C: 0x22, 0x201D: 0x22, 0x201E: 0x22, 0x2020: 0x3F, 0x2021: 0x3F,
	0x2022: 0x2E, 0x2026: 0x2E, 0x2030: 0x3F, 0x2032: 0x27, 0x2035: 0x60, 0x2039: 0x3C, 0x203A: 0x3E, 0x2122: 0x54,
	0xFF01: 0x21, 0xFF02: 0x22, 0xFF03: 0x23, 0xFF04: 0x24, 0xFF05: 0x25, 0xFF06: 0x26, 0xFF07: 0x27, 0xFF08: 0x28,
	0xFF09: 0x29, 0xFF0A: 0x2A, 0xFF0B: 0x2B, 0xFF0C: 0x2C, 0xFF0D: 0x2D, 0xFF0E: 0x2E, 0xFF0F: 0x2F, 0xFF10: 0x30,
	0xFF11: 0x31, 0xFF12: 0x32, 0xFF13: 0x33, 0xFF14: 0x34, 0xFF15: 0x35, 0xFF16: 0x36, 0xFF17: 0x37, 0xFF18: 0x38,
	0xFF19: 0x39, 0xFF1A: 0x3A, 0xFF1B: 0x3B, 0xFF1C: 0x3C, 0xFF1D: 0x3D, 0xFF1E: 0x3E, 0xFF1F: 0x3F, 0xFF20: 0x40,
	0xFF21: 0x41, 0xFF22: 0x42, 0xFF23: 0x43, 0xFF24: 0x44, 0xFF25: 0x45, 0xFF26: 0x46, 0xFF27: 0x47, 0xFF28: 0x48,
	0xFF29: 0x49, 0xFF2A: 0x4A, 0xFF2B: 0x4B, 0xFF2C: 0x4C, 0xFF2D: 0x4D, 0xFF2E: 0x4E, 0xFF2F: 0x4F, 0xFF30: 0x50,
	0xFF31: 0x51, 0xFF32: 0x52, 0xFF33: 0x53, 0xFF34: 0x54, 0xFF35: 0x55, 0xFF36: 0x56, 0xFF37: 0x57, 0xFF38: 0x58,
	0xFF39: 0x59, 0xFF3A: 0x5A, 0xFF3B: 0x5B, 0xFF3C: 0x5C, 0xFF3D: 0x5D, 0xFF3E: 0x5E, 0xFF3F: 0x5F, 0xFF40: 0x60,
	0xFF41: 0x61, 0xFF42: 0x62, 0xFF43: 0x63, 0xFF44: 0x64, 0xFF45: 0x65, 0xFF46: 0x66, 0xFF47: 0x67, 0xFF48: 0x68,
	0xFF49: 0x69, 0xFF4A: 0x6A, 0xFF4B: 0x6B, 0xFF4C: 0x6C, 0xFF4D: 0x6D, 0xFF4E: 0x6E, 0xFF4F: 0x6F, 0xFF50: 0x70,
	0xFF51: 0x71, 0xFF52: 0x72, 0xFF53: 0x73, 0xFF54: 0x74, 0xFF55: 0x75, 0xFF56: 0x76, 0xFF57: 0x77, 0xFF58: 0x78,
	0xFF59: 0x79, 0xFF5A: 0x7A, 0xFF5B: 0x7B, 0xFF5C: 0x7C, 0xFF5D: 0x7D, 0xFF5E: 0x7E,
}
