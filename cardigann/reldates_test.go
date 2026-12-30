package cardigann

import (
	"strings"
	"testing"
	"time"
)

func TestTimeAgo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"hours ago", "2 hours ago", "2026-03-05T10:00:00Z"},
		{"pairs with a comma and and", "1 hour, 5 minutes and 30 seconds ago", "2026-03-05T10:54:30Z"},
		{"short units without spaces", "2d 3h", "2026-03-03T09:00:00Z"},
		{"number against the unit", "5minutes", "2026-03-05T11:55:00Z"},
		{"pairs without a space", "2h30m", "2026-03-05T09:30:00Z"},
		{"upper case", "3 DAYS AGO", "2026-03-02T12:00:00Z"},
		{"non-breaking space before a short unit", "3\u00a0h", "2026-03-05T09:00:00Z"},
		{"non-breaking space and a space", "5\u00a0 minutes", "2026-03-05T11:55:00Z"},
		{"decimal number", "1.5 hours", "2026-03-05T10:30:00Z"},
		{"words before the number", "uploaded 2 days ago", "2026-03-03T12:00:00Z"},
		{"sec", "30 secs", "2026-03-05T11:59:30Z"},
		{"s", "30 s", "2026-03-05T11:59:30Z"},
		{"min", "10 mins", "2026-03-05T11:50:00Z"},
		{"m", "10 m", "2026-03-05T11:50:00Z"},
		{"hr", "2 hrs", "2026-03-05T10:00:00Z"},
		{"h", "2 h", "2026-03-05T10:00:00Z"},
		{"day", "1 day", "2026-03-04T12:00:00Z"},
		{"d", "1 d", "2026-03-04T12:00:00Z"},
		{"week", "2 weeks", "2026-02-19T12:00:00Z"},
		{"wk", "1 wk", "2026-02-26T12:00:00Z"},
		{"w", "1 w", "2026-02-26T12:00:00Z"},
		{"month is 30 days", "1 month", "2026-02-03T12:00:00Z"},
		{"mo", "1 mo", "2026-02-03T12:00:00Z"},
		{"year is 365 days", "1 year", "2025-03-05T12:00:00Z"},
		{"y", "1 y", "2025-03-05T12:00:00Z"},
		{"now", "just now", "2026-03-05T12:00:00Z"},
		{"now inside a word isn't now", "known 2 hours ago", "2026-03-05T10:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := timeAgo(tt.value, testNow())
			if err != nil {
				t.Fatalf("timeAgo() error = %v", err)
			}
			if s := got.Format(time.RFC3339); s != tt.want {
				t.Errorf("timeAgo() = %q, want %q", s, tt.want)
			}
		})
	}
}

// The errors are fixed text, so no part of the value, which could hold a secret, reaches them.
func TestTimeAgoErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"empty", "", "time ago has no number"},
		{"no number", "yesterday", "time ago has no number"},
		{"number without a unit", "5", "time ago has no number"},
		{"bare point", ". days", "time ago has no number"},
		{"two points", "1.2.3 days", "time ago has no number"},
		{"unknown unit", "2 fortnights", "time ago has an unknown unit"},
		{"unknown unit with now inside", "2 unknown ago", "time ago has an unknown unit"},
		{"unknown unit after a known one", "2 days 3 fortnights", "time ago has an unknown unit"},
		{"too long", "300 years", "time ago is too long"},
		{"too long in total", "200 years 100 years", "time ago is too long"},
		{"number too large to read", strings.Repeat("9", 400) + " days", "time ago is too long"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := timeAgo(tt.value, testNow())
			if err == nil || err.Error() != tt.want {
				t.Errorf("timeAgo() error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestFuzzyTime(t *testing.T) {
	t.Parallel()
	// testNow is Thursday 2026-03-05 12:00 UTC.
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"unix timestamp", "1700000000", "2023-11-14T22:13:20Z"},
		{"last timestamp RFC 3339 can write", "253402300799", "9999-12-31T23:59:59Z"},
		{"now", "just now", "2026-03-05T12:00:00Z"},
		{"ago", "2 hours ago", "2026-03-05T10:00:00Z"},
		{"today", "Today 14:22", "2026-03-05T14:22:00Z"},
		{"today with a comma", "Today, 09:09", "2026-03-05T09:09:00Z"},
		{"today at", "Today at 00:48", "2026-03-05T00:48:00Z"},
		{"today with seconds", "Today 09:29:21", "2026-03-05T09:29:21Z"},
		{"today with lower-case pm", "today 12:25pm", "2026-03-05T12:25:00Z"},
		{"yesterday with AM", "Yesterday 6:00 AM", "2026-03-04T06:00:00Z"},
		{"yesterday without a time", "yesterday", "2026-03-04T00:00:00Z"},
		{"yesterday with a zone", "Yesterday, 22:47 +08:00", "2026-03-04T22:47:00+08:00"},
		{"day word run into the time", "Today03:27:27 +01:00", "2026-03-05T03:27:27+01:00"},
		{"today in its zone", "Today 09:30 +13:00", "2026-03-06T09:30:00+13:00"},
		{"spaces collapsed", "  Today \u00a0 14:22 ", "2026-03-05T14:22:00Z"},
		{"weekday before today", "Monday at 10:00", "2026-03-02T10:00:00Z"},
		{"weekday after today is last week", "Friday at 05:11", "2026-02-27T05:11:00Z"},
		{"weekday today", "thursday at 05:11", "2026-03-05T05:11:00Z"},
		{"bare time is today", "12:25am", "2026-03-05T00:25:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := fuzzyTime(tt.value, testNow())
			if err != nil {
				t.Fatalf("fuzzyTime() error = %v", err)
			}
			if s := got.Format(time.RFC3339); s != tt.want {
				t.Errorf("fuzzyTime() = %q, want %q", s, tt.want)
			}
		})
	}
}

// The errors are fixed text, so no part of the value, which could hold a secret, reaches them.
func TestFuzzyTimeErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"empty", "", "date can't be read"},
		{"tomorrow", "Tomorrow 10:00", "date can't be read"},
		{"hour out of range", "Today 25:00", "date can't be read"},
		{"weekday without at", "Friday 05:11", "date can't be read"},
		{"weekday without a time", "Friday at", "date can't be read"},
		{"now inside a word", "unknown", "date can't be read"},
		{"full date", "2026-03-01 14:05", "date can't be read"},
		{"zone of 24 hours", "Today 14:22 +24:00", "date can't be read"},
		{"timestamp too large", strings.Repeat("9", 30), "date can't be read"},
		{"timestamp in milliseconds", "1700000000000", "date can't be read"},
		{"timestamp after 9999", "253402300800", "date can't be read"},
		{"bad ago", "2 fortnights ago", "time ago has an unknown unit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := fuzzyTime(tt.value, testNow())
			if err == nil || err.Error() != tt.want {
				t.Errorf("fuzzyTime() error = %v, want %q", err, tt.want)
			}
		})
	}
}

// The last second of 9999 in UTC is already 10000 east of it, which RFC 3339 can't write.
func TestFuzzyTimeTimestampPast9999InZone(t *testing.T) {
	t.Parallel()
	now := testNow().In(time.FixedZone("", 3600))
	if _, err := fuzzyTime("253402300799", now); err == nil || err.Error() != "date can't be read" {
		t.Errorf("fuzzyTime() error = %v, want %q", err, "date can't be read")
	}
}
