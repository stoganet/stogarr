package cardigann

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// dateLayout is a .NET date layout translated for time.Parse, with the parts it leaves out.
type dateLayout struct {
	goLayout string
	hasYear  bool
	hasDate  bool
	hasZone  bool
}

// parseDotnetLayout translates the .NET custom date format definitions use into a Go layout.
// It accepts the tokens definitions use and refuses the rest, because Go layouts have no
// escape and an unknown token would be read as text.
func parseDotnetLayout(layout string) (dateLayout, error) {
	// Jackett collapses spaces in the value, so a layout with two spaces could never match.
	layout = strings.Join(strings.Fields(layout), " ")
	if layout == "" {
		return dateLayout{}, errors.New("layout is empty")
	}
	var l dateLayout
	var b strings.Builder
	// want is the example time written one part at a time, as the layout means it.
	var want strings.Builder
	example := time.Date(2009, 3, 7, 21, 4, 8, 0, time.FixedZone("", 5*3600+1800))
	afterSeconds := false
	seen := map[string]bool{}
	for i := 0; i < len(layout); {
		c := layout[i]
		n := 1
		for i+n < len(layout) && layout[i+n] == c {
			n++
		}
		token := layout[i : i+n]
		if !isASCIILetter(c) {
			r, size := utf8.DecodeRuneInString(layout[i:])
			// Go could read an ASCII digit as part of a layout, and .NET escapes text with the others.
			if '0' <= r && r <= '9' || strings.ContainsRune(`'"\%`, r) {
				return dateLayout{}, fmt.Errorf("literal %q can't be read", string(r))
			}
			// Go reads a period or comma and digits after the seconds as a fraction.
			if afterSeconds && (r == '.' || r == ',') {
				return dateLayout{}, fmt.Errorf("literal %q after seconds can't be read", string(r))
			}
			afterSeconds = false
			b.WriteString(layout[i : i+size])
			want.WriteString(layout[i : i+size])
			i += size
			continue
		}
		g, err := goToken(token)
		if err != nil {
			return dateLayout{}, err
		}
		field := dateField(token)
		// Go keeps the last value of a field it reads twice, where .NET checks they agree.
		if seen[field] {
			return dateLayout{}, fmt.Errorf("%q repeats the %s", token, field)
		}
		seen[field] = true
		switch field {
		case "year":
			l.hasYear = true
			l.hasDate = true
		case "month", "day":
			l.hasDate = true
		case "zone":
			l.hasZone = true
		}
		afterSeconds = c == 's'
		b.WriteString(g)
		want.WriteString(example.Format(g))
		i += n
	}
	l.goLayout = b.String()
	// Go layouts have no separators, so parts next to each other can read as another token,
	// such as "M" and "s" giving "15", the hour.
	if example.Format(l.goLayout) != want.String() {
		return dateLayout{}, errors.New("layout can't be translated to Go")
	}
	return l, nil
}

// goToken gives the Go layout for one .NET token.
func goToken(token string) (string, error) {
	switch token {
	case "yyyy":
		return "2006", nil
	case "yy":
		return "06", nil
	case "MMMM":
		return "January", nil
	case "MMM":
		return "Jan", nil
	case "MM":
		return "01", nil
	case "M":
		return "1", nil
	case "dddd":
		return "Monday", nil
	case "ddd":
		return "Mon", nil
	case "dd":
		return "02", nil
	case "d":
		return "2", nil
	case "HH", "H":
		return "15", nil
	case "hh":
		return "03", nil
	case "h":
		return "3", nil
	case "mm":
		return "04", nil
	case "m":
		return "4", nil
	case "ss":
		return "05", nil
	case "s":
		return "5", nil
	case "tt":
		return "PM", nil
	case "zzz":
		return "-07:00", nil
	}
	return "", fmt.Errorf("unknown token %q", token)
}

// dateField names the part of a date a known token sets.
func dateField(token string) string {
	switch token[0] {
	case 'y':
		return "year"
	case 'M':
		return "month"
	case 'd':
		if len(token) > 2 {
			return "weekday"
		}
		return "day"
	case 'H', 'h':
		return "hour"
	case 'm':
		return "minute"
	case 's':
		return "second"
	case 't':
		return "AM or PM"
	}
	return "zone"
}

func isASCIILetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
