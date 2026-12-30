package cardigann

import (
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// relDateFilter reads the value with read and writes it as RFC 3339, for timeago and fuzzytime.
func relDateFilter(f Filter, read func(string, time.Time) (time.Time, error)) (filterStep, error) {
	if err := wantArgs(f, 0); err != nil {
		return nil, err
	}
	return func(value string, _ map[string]any, now time.Time) (string, error) {
		t, err := read(value, now)
		if err != nil {
			return "", err
		}
		return t.Format(time.RFC3339), nil
	}, nil
}

var (
	errTimeAgoNumber = errors.New("time ago has no number")
	errTimeAgoUnit   = errors.New("time ago has an unknown unit")
	errTimeAgoLong   = errors.New("time ago is too long")
)

// timeAgoPair finds each number and the unit after it, such as "5 minutes" or "2h".
// Spaces include Unicode ones such as &nbsp;, as in .NET.
var timeAgoPair = regexp.MustCompile(`([\d.]+)[\s\p{Z}]*([^\d\s\p{Z}.]+)`)

// timeAgo reads a time before now, such as "1 hour, 5 minutes ago", as Jackett's FromTimeAgo does.
func timeAgo(s string, now time.Time) (time.Time, error) {
	s = strings.ToLower(s)
	if strings.Contains(s, "now") {
		return now, nil
	}
	s = strings.NewReplacer(",", "", "ago", "", "and", "").Replace(s)
	pairs := timeAgoPair.FindAllStringSubmatch(s, -1)
	if len(pairs) == 0 {
		return time.Time{}, errTimeAgoNumber
	}
	var total float64 // in nanoseconds
	for _, p := range pairs {
		n, err := strconv.ParseFloat(p[1], 64)
		if errors.Is(err, strconv.ErrRange) {
			return time.Time{}, errTimeAgoLong
		}
		if err != nil {
			return time.Time{}, errTimeAgoNumber
		}
		size, ok := timeUnit(p[2])
		if !ok {
			return time.Time{}, errTimeAgoUnit
		}
		total += n * float64(size)
	}
	// A larger total doesn't fit in a time.Duration.
	if total >= math.MaxInt64 {
		return time.Time{}, errTimeAgoLong
	}
	return now.Add(-time.Duration(total)), nil
}

// timeUnits are the units timeAgo knows, checked in Jackett's order. A unit matches
// when it contains one of the words or equals the short form.
var timeUnits = []struct {
	words []string
	short string
	size  time.Duration
}{
	{[]string{"sec"}, "s", time.Second},
	{[]string{"min"}, "m", time.Minute},
	{[]string{"hour", "hr"}, "h", time.Hour},
	{[]string{"day"}, "d", 24 * time.Hour},
	{[]string{"week", "wk"}, "w", 7 * 24 * time.Hour},
	{[]string{"month"}, "mo", 30 * 24 * time.Hour},
	{[]string{"year"}, "y", 365 * 24 * time.Hour},
}

// timeUnit gives the size of a unit such as "minutes" or "h".
func timeUnit(unit string) (time.Duration, bool) {
	for _, u := range timeUnits {
		if unit == u.short || slices.ContainsFunc(u.words, func(w string) bool { return strings.Contains(unit, w) }) {
			return u.size, true
		}
	}
	return 0, false
}
