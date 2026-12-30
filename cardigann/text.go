package cardigann

import (
	"errors"
	"fmt"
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
