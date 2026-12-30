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
