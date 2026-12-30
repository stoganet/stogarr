package cardigann

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// dateparseFilter reads a date in a .NET layout and writes it as RFC 3339, for dateparse and timeparse.
func dateparseFilter(f Filter) (filterStep, error) {
	if err := wantArgs(f, 1); err != nil {
		return nil, err
	}
	layout := f.Args[0]
	l, err := parseDotnetLayout(layout)
	if err != nil {
		return nil, err
	}
	// Not wrapped, because time.Parse errors quote the value.
	errNoMatch := fmt.Errorf("date doesn't match layout %q", layout)
	layouts := l.goLayouts()
	return func(value string, _ map[string]any, now time.Time) (string, error) {
		var err error
		value = strings.Join(strings.Fields(value), " ")
		// .NET reads AM and PM in any case; Go only in upper case.
		if l.hasAMPM {
			value = asciiUpper(value)
		}
		var t time.Time
		for _, goLayout := range layouts {
			if t, err = time.ParseInLocation(goLayout, value, time.UTC); err == nil {
				break
			}
		}
		// Go reads a fraction after seconds that the layout lacks and the year 0, which .NET refuses.
		if err != nil || t.Nanosecond() != 0 || l.hasYear && t.Year() < 1 || l.hasZone && !zoneValid(value, t) {
			return "", errNoMatch
		}
		t, ok := fillDate(l, t, now)
		if !ok {
			return "", errNoMatch
		}
		return t.Format(time.RFC3339), nil
	}, nil
}

// fillDate gives t the parts of the date its layout leaves out, taken from now. It reports
// false for 29 February in a year that doesn't have it.
func fillDate(l dateLayout, t, now time.Time) (time.Time, bool) {
	// The site's today, unlike Jackett, which takes the server's.
	day := now.In(t.Location())
	build := func(year int, month time.Month, d int) time.Time {
		return time.Date(year, month, d, t.Hour(), t.Minute(), t.Second(), 0, t.Location())
	}
	switch {
	case !l.hasDate:
		return build(day.Year(), day.Month(), day.Day()), true
	case !l.hasYear:
		month, d := t.Month(), t.Day()
		out := build(day.Year(), month, d)
		// A 29 February this year lacks moves to 1 March, so compare the day before.
		ahead := out
		if out.Month() != month {
			ahead = out.AddDate(0, 0, -1)
		}
		// More than a day ahead is last year; the margin allows for a fast site clock.
		if ahead.After(now.Add(24 * time.Hour)) {
			out = build(day.Year()-1, month, d)
		}
		return out, out.Month() == month && out.Day() == d
	}
	return t, true
}

// goLayouts gives the Go layouts to try. .NET reads a zone with or without the colon,
// and RSS dates leave it out.
func (l dateLayout) goLayouts() []string {
	if !l.hasZone {
		return []string{l.goLayout}
	}
	return []string{l.goLayout, strings.Replace(l.goLayout, "-07:00", "-0700", 1)}
}

// zoneValid reports whether t's zone is one .NET reads: within ±14:00, and written with
// minutes below 60, which Go would fold into the hours.
func zoneValid(value string, t time.Time) bool {
	_, off := t.Zone()
	if off < -14*3600 || off > 14*3600 {
		return false
	}
	for _, form := range []string{"-07:00", "-0700"} {
		written := t.Format(form)
		if strings.Contains(value, written) || off == 0 && strings.Contains(value, "-"+written[1:]) {
			return true
		}
	}
	return false
}

// asciiUpper upper-cases ASCII letters only.
func asciiUpper(s string) string {
	return strings.Map(func(r rune) rune {
		if 'a' <= r && r <= 'z' {
			return r - 'a' + 'A'
		}
		return r
	}, s)
}

// dateLayout is a .NET date layout translated for time.Parse, with the parts it leaves out.
type dateLayout struct {
	goLayout string
	hasYear  bool
	hasDate  bool
	hasZone  bool
	hasAMPM  bool
}

// parseDotnetLayout translates a .NET date layout into a Go one, refusing what Go would read differently.
func parseDotnetLayout(layout string) (dateLayout, error) {
	// Values have their spaces collapsed, so layouts do too.
	layout = strings.Join(strings.Fields(layout), " ")
	if layout == "" {
		return dateLayout{}, errors.New("layout is empty")
	}
	var l dateLayout
	var b strings.Builder
	var want strings.Builder
	example := time.Date(2009, 3, 7, 21, 4, 8, 0, time.FixedZone("", 5*3600+1800))
	prev := "" // the token just read, or empty after literal text
	hour12 := ""
	seen := map[string]bool{}
	for i := 0; i < len(layout); {
		c := layout[i]
		if !isASCIILetter(c) {
			r, size := utf8.DecodeRuneInString(layout[i:])
			// Go reads digits as layout; .NET escapes with the others.
			if '0' <= r && r <= '9' || strings.ContainsRune(`'"\%`, r) {
				return dateLayout{}, fmt.Errorf("literal %q can't be read", string(r))
			}
			// Go reads these after seconds as a fraction.
			if prev != "" && prev[0] == 's' && (r == '.' || r == ',') {
				return dateLayout{}, fmt.Errorf("literal %q after seconds can't be read", string(r))
			}
			prev = ""
			b.WriteString(layout[i : i+size])
			want.WriteString(layout[i : i+size])
			i += size
			continue
		}
		n := 1
		for i+n < len(layout) && layout[i+n] == c {
			n++
		}
		token := layout[i : i+n]
		g, err := goToken(token)
		if err != nil {
			return dateLayout{}, err
		}
		// Go and .NET both read up to 2 digits for it, so it would take the next number's digit.
		if len(prev) == 1 && isNumber(prev) && isNumber(token) {
			return dateLayout{}, fmt.Errorf("%q after %q can't be read", token, prev)
		}
		field := dateField(token)
		// Go keeps the last of a repeated field; .NET checks they agree.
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
		case "AM or PM":
			l.hasAMPM = true
		}
		if c == 'h' {
			hour12 = token
		}
		prev = token
		b.WriteString(g)
		want.WriteString(example.Format(g))
		i += n
	}
	// .NET would read every time as AM, which is wrong half the day.
	if hour12 != "" && !l.hasAMPM {
		return dateLayout{}, fmt.Errorf(`%q needs "tt"`, hour12)
	}
	l.goLayout = b.String()
	// Adjacent parts can merge into another Go token, such as "_" and "d" into "_2".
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

// isNumber reports whether a known token is written in digits.
func isNumber(token string) bool {
	switch token[0] {
	case 't', 'z':
		return false
	case 'M', 'd':
		return len(token) <= 2
	}
	return true
}

func isASCIILetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
