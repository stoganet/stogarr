package cardigann

import (
	"errors"
	"fmt"
	"strings"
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
			// Go reads "_2" as a space-padded day.
			if r == '_' && strings.HasPrefix(layout[i+size:], "d") && !strings.HasPrefix(layout[i+size:], "dd") {
				return dateLayout{}, errors.New(`literal "_" before "d" can't be read`)
			}
			b.WriteString(layout[i : i+size])
			i += size
			continue
		}
		g, err := goToken(token)
		if err != nil {
			return dateLayout{}, err
		}
		switch c {
		case 'y':
			l.hasYear = true
			l.hasDate = true
		case 'M':
			l.hasDate = true
		case 'd':
			if n <= 2 {
				l.hasDate = true
			}
		case 'z':
			l.hasZone = true
		}
		b.WriteString(g)
		i += n
	}
	l.goLayout = b.String()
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

func isASCIILetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
