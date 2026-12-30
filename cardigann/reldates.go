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

// nowWord finds "now" as a word, so "unknown" isn't read as now.
var nowWord = regexp.MustCompile(`(?i)\bnow\b`)

// timeAgoPair finds each number and the unit after it, such as "5 minutes" or "2h".
// Spaces include Unicode ones such as &nbsp;, as in .NET.
var timeAgoPair = regexp.MustCompile(`([\d.]+)[\s\p{Z}]*([^\d\s\p{Z}.]+)`)

// timeAgo reads a time before now, such as "1 hour, 5 minutes ago", as Jackett's FromTimeAgo does.
func timeAgo(s string, now time.Time) (time.Time, error) {
	s = strings.ToLower(s)
	if nowWord.MatchString(s) {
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

var errFuzzyTime = errors.New("date can't be read")

var (
	agoWord = regexp.MustCompile(`(?i)\bago`)
	// Sites and definitions can run the day word into the time, as in "Today03:27:27".
	dayWord = regexp.MustCompile(`(?i)\b(today|yesterday),?(?: at\b)?`)
	// The space after "at" makes a time follow, since fuzzyTime trims the value first.
	weekdayAt = regexp.MustCompile(`(?i)\b(sunday|monday|tuesday|wednesday|thursday|friday|saturday) at `)
)

// fuzzyTime reads a date in the forms Jackett's FromUnknown knows and definitions send:
// a Unix timestamp, "now", a time ago, or a time on today, yesterday or a weekday,
// such as "Yesterday, 22:47" or "Friday at 05:11". A time alone is today.
func fuzzyTime(s string, now time.Time) (time.Time, error) {
	s = strings.Join(strings.Fields(s), " ")
	switch {
	case s != "" && strings.Trim(s, "0123456789") == "":
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return time.Time{}, errFuzzyTime
		}
		t := time.Unix(n, 0).In(now.Location())
		// RFC 3339 can't write a year after 9999, which a timestamp in milliseconds gives.
		if t.Year() > 9999 {
			return time.Time{}, errFuzzyTime
		}
		return t, nil
	case nowWord.MatchString(s):
		return now, nil
	case agoWord.MatchString(s):
		return timeAgo(s, now)
	}
	daysBack, weekday, hasDay := 0, -1, true
	if m := dayWord.FindStringSubmatchIndex(s); m != nil {
		if strings.EqualFold(s[m[2]:m[3]], "yesterday") {
			daysBack = 1
		}
		s = s[:m[0]] + s[m[1]:]
	} else if m := weekdayAt.FindStringSubmatchIndex(s); m != nil {
		weekday = weekdayIndex(s[m[2]:m[3]])
		s = s[:m[0]] + s[m[1]:]
	} else {
		hasDay = false
	}
	var clock time.Time // midnight UTC, for a day without a time
	if s = strings.TrimSpace(s); s != "" || !hasDay {
		var ok bool
		if clock, ok = clockTime(s); !ok {
			return time.Time{}, errFuzzyTime
		}
	}
	// The day in the time's own zone, as dateparse takes it.
	today := now.In(clock.Location())
	if weekday >= 0 {
		daysBack = (int(today.Weekday()) - weekday + 7) % 7
	}
	return time.Date(today.Year(), today.Month(), today.Day()-daysBack,
		clock.Hour(), clock.Minute(), clock.Second(), 0, clock.Location()), nil
}

// weekdayIndex gives the time.Weekday number of an English weekday name in any case.
func weekdayIndex(name string) int {
	for d := time.Sunday; d <= time.Saturday; d++ {
		if strings.EqualFold(name, d.String()) {
			return int(d)
		}
	}
	return -1
}

// clockLayouts are the times of day definitions send, such as "14:22", "09:29:21",
// "6:00 AM" and "12:25am", each with or without a zone such as "+08:00".
var clockLayouts = []string{
	"15:04", "15:04:05", "3:04 PM", "3:04PM",
	"15:04 -07:00", "15:04:05 -07:00", "3:04 PM -07:00", "3:04PM -07:00",
}

// clockTime reads a time of day, in UTC unless it has a zone.
func clockTime(s string) (time.Time, bool) {
	s = asciiUpper(s)
	for _, layout := range clockLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, !zoneTooLarge(t)
		}
	}
	return time.Time{}, false
}
