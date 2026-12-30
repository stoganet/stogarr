package cardigann

import (
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dlclark/regexp2/v2"
)

// maxFilterValue is the longest value a filter may give. It fits a whole reply,
// because preprocessing filters run on the reply body.
const maxFilterValue = 16 << 20

// errFilterTooLarge is returned when a filter gives a value longer than maxFilterValue.
var errFilterTooLarge = fmt.Errorf("filter result larger than %d MiB", maxFilterValue>>20)

// filterStep runs one prepared filter on value. v holds the template values,
// for filters whose argument is a template, and now is the time dates are read at.
type filterStep func(value string, v map[string]any, now time.Time) (string, error)

// filterChain is a field's filters, run in order.
type filterChain []filterStep

// run passes value through every step in order and stops at the first error.
func (c filterChain) run(value string, v map[string]any, now time.Time) (string, error) {
	for _, step := range c {
		var err error
		if value, err = step(value, v, now); err != nil {
			return "", err
		}
	}
	return value, nil
}

// compileFilters prepares the filter list at path in a definition, checked against scope s,
// for a site whose pages use encoding enc.
// It reports every broken filter, each named by its path and place in the list.
func compileFilters(path string, filters []Filter, s scope, enc siteEncoding) (filterChain, error) {
	var chain filterChain
	var errs []error
	for i, f := range filters {
		step, err := compileFilter(f, s, enc)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s[%d] %s: %w", path, i, f.Name, err))
			continue
		}
		// A filter that isn't built yet has no step and is skipped.
		if step == nil {
			continue
		}
		chain = append(chain, func(value string, v map[string]any, now time.Time) (string, error) {
			out, err := step(value, v, now)
			if err == nil && len(out) > maxFilterValue {
				err = errFilterTooLarge
			}
			if err != nil {
				return "", fmt.Errorf("filter %s[%d] %s: %w", path, i, f.Name, err)
			}
			return out, nil
		})
	}
	return chain, errors.Join(errs...)
}

// compileFilter checks f's arguments, prepares what it needs once, and returns its step.
func compileFilter(f Filter, s scope, enc siteEncoding) (filterStep, error) {
	switch f.Name {
	case "append", "prepend":
		return appendFilter(f, s)
	case "replace":
		return replaceFilter(f, s)
	case "re_replace":
		return reReplaceFilter(f, s)
	case "regexp":
		return regexpFilter(f)
	case "validate":
		return validateFilter(f)
	case "querystring":
		return querystringFilter(f)
	case "dateparse", "timeparse":
		return dateparseFilter(f)
	case "timeago":
		return relDateFilter(f, timeAgo)
	case "fuzzytime":
		return relDateFilter(f, fuzzyTime)
	case "split":
		return splitFilter(f)
	case "trim":
		return trimFilter(f)
	case "tolower":
		return plainFilter(f, strings.ToLower)
	case "toupper":
		return plainFilter(f, strings.ToUpper)
	case "validfilename":
		return plainFilter(f, validFileName)
	case "diacritics":
		return diacriticsFilter(f)
	case "urldecode":
		return urldecodeFilter(f, enc)
	case "urlencode":
		return urlencodeFilter(f, enc)
	case "base64decode":
		return base64decodeFilter(f)
	case "htmldecode":
		return plainFilter(f, htmlDecode)
	}
	return nil, nil
}

func wantArgs(f Filter, n int) error {
	if len(f.Args) != n {
		if n == 0 {
			return fmt.Errorf("takes no arguments, got %d", len(f.Args))
		}
		word := "arguments"
		if n == 1 {
			word = "argument"
		}
		return fmt.Errorf("needs %d %s, got %d", n, word, len(f.Args))
	}
	return nil
}

// appendFilter adds its argument after the value, or before it for prepend.
func appendFilter(f Filter, s scope) (filterStep, error) {
	if err := wantArgs(f, 1); err != nil {
		return nil, err
	}
	t, err := parseTemplate(f.Args[0], s, false)
	if err != nil {
		return nil, err
	}
	before := f.Name == "prepend"
	return func(value string, v map[string]any, _ time.Time) (string, error) {
		text, err := t.execute(v)
		if err != nil {
			return "", err
		}
		if len(value)+len(text) > maxFilterValue {
			return "", errFilterTooLarge
		}
		if before {
			return text + value, nil
		}
		return value + text, nil
	}, nil
}

// replaceFilter replaces every copy of its first argument with its second.
func replaceFilter(f Filter, s scope) (filterStep, error) {
	if err := wantArgs(f, 2); err != nil {
		return nil, err
	}
	from := f.Args[0]
	// Jackett's .NET Replace fails on every value when from is empty, and Go's would put
	// the replacement between every character, so neither is worth loading.
	if from == "" {
		return nil, errors.New("first argument is empty")
	}
	to, err := parseTemplate(f.Args[1], s, false)
	if err != nil {
		return nil, err
	}
	return func(value string, v map[string]any, _ time.Time) (string, error) {
		text, err := to.execute(v)
		if err != nil {
			return "", err
		}
		// ReplaceAll allocates its whole result first, so refuse before it does.
		n := strings.Count(value, from)
		if len(value)+n*(len(text)-len(from)) > maxFilterValue {
			return "", errFilterTooLarge
		}
		return strings.ReplaceAll(value, from, text), nil
	}, nil
}

// reReplaceFilter replaces every match of a regex, with .NET replacement syntax.
func reReplaceFilter(f Filter, s scope) (filterStep, error) {
	if err := wantArgs(f, 2); err != nil {
		return nil, err
	}
	re, err := compileRegex(f.Args[0])
	if err != nil {
		return nil, err
	}
	repl, err := parseTemplate(f.Args[1], s, false)
	if err != nil {
		return nil, err
	}
	// Unlike replace, the result isn't limited before it is built, because a replacement can
	// insert groups of any length. Only a bad definition makes it multiply the value.
	return func(value string, v map[string]any, _ time.Time) (string, error) {
		text, err := repl.execute(v)
		if err != nil {
			return "", err
		}
		out, err := re.Replace(value, text, -1, -1)
		switch {
		case errors.Is(err, regexp2.ErrMatchTimeout):
			return "", errRegexTimeout
		case err != nil:
			// Not wrapped, because the replacement may hold a value.
			return "", errors.New("bad replacement")
		}
		return out, nil
	}, nil
}

// regexpFilter keeps group 1 of a regex's first match, or empty text without a match.
func regexpFilter(f Filter) (filterStep, error) {
	if err := wantArgs(f, 1); err != nil {
		return nil, err
	}
	re, err := compileRegex(f.Args[0])
	if err != nil {
		return nil, err
	}
	// Jackett takes group 1 and gets empty text for every value when there is none.
	if !slices.Contains(re.GetGroupNumbers(), 1) {
		return nil, errors.New("regex has no group 1")
	}
	return func(value string, _ map[string]any, _ time.Time) (string, error) {
		m, err := re.FindStringMatch(value)
		switch {
		case errors.Is(err, regexp2.ErrMatchTimeout):
			return "", errRegexTimeout
		case err != nil:
			return "", fmt.Errorf("regex failed: %w", err)
		case m == nil:
			return "", nil
		}
		g := m.GroupByNumber(1)
		if g == nil {
			return "", nil
		}
		return g.String(), nil
	}, nil
}

// validateFilter keeps the value's words that are in its list, in the list's order.
func validateFilter(f Filter) (filterStep, error) {
	if err := wantArgs(f, 1); err != nil {
		return nil, err
	}
	var allowed []string
	seen := map[string]bool{}
	for _, w := range validateWords(f.Args[0]) {
		if !seen[w] {
			seen[w] = true
			allowed = append(allowed, w)
		}
	}
	return func(value string, _ map[string]any, _ time.Time) (string, error) {
		in := map[string]bool{}
		for _, w := range validateWords(value) {
			in[w] = true
		}
		var kept []string
		for _, w := range allowed {
			if in[w] {
				kept = append(kept, w)
			}
		}
		return strings.Join(kept, ","), nil
	}, nil
}

// validateWords splits s into lowercase words on the characters Jackett's validate splits on.
func validateWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return strings.ContainsRune(`, /)(.;[]"|:`, r)
	})
}

// querystringFilter takes the first value of a query parameter from a link.
func querystringFilter(f Filter) (filterStep, error) {
	if err := wantArgs(f, 1); err != nil {
		return nil, err
	}
	name := f.Args[0]
	// The errors never quote the link, because a link can hold a passkey.
	return func(value string, _ map[string]any, _ time.Time) (string, error) {
		_, query, ok := strings.Cut(value, "?")
		if !ok {
			return "", errors.New("link has no query")
		}
		query, _, _ = strings.Cut(query, "#")
		for pair := range strings.SplitSeq(query, "&") {
			k, v, hasValue := strings.Cut(pair, "=")
			// Jackett trims and decodes only a name that has a value.
			if hasValue {
				k = queryUnescape(strings.TrimLeftFunc(k, unicode.IsSpace))
			}
			// Jackett matches parameter names in any case and takes the first.
			if strings.EqualFold(k, name) {
				return queryUnescape(v), nil
			}
		}
		return "", fmt.Errorf("parameter %q not found", name)
	}, nil
}

// queryUnescape decodes a query name or value as Jackett does: '+' becomes a space, and %XX
// escapes are decoded where their bytes form valid UTF-8 and kept as written elsewhere.
func queryUnescape(s string) string {
	s = strings.ReplaceAll(s, "+", " ")
	var b strings.Builder
	for i := 0; i < len(s); {
		// Collect a run of escapes, because one character can take several of them.
		j := i
		var raw []byte
		for j+3 <= len(s) && s[j] == '%' {
			c, err := hex.DecodeString(s[j+1 : j+3])
			if err != nil {
				break
			}
			raw = append(raw, c[0])
			j += 3
		}
		if j == i {
			b.WriteByte(s[i])
			i++
			continue
		}
		for k := 0; k < len(raw); {
			r, n := utf8.DecodeRune(raw[k:])
			if r == utf8.RuneError && n == 1 {
				b.WriteString(s[i+3*k : i+3*k+3])
			} else {
				b.Write(raw[k : k+n])
			}
			k += n
		}
		i = j
	}
	return b.String()
}
