package cardigann

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestParseDotnetLayout(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		layout string
		want   dateLayout
	}{
		{"date, time and zone", "yyyy-MM-dd HH:mm:ss zzz", dateLayout{goLayout: "2006-01-02 15:04:05 -07:00", hasYear: true, hasDate: true, hasZone: true}},
		{"day first", "dd-MM-yyyy HH:mm", dateLayout{goLayout: "02-01-2006 15:04", hasYear: true, hasDate: true}},
		{"weekday and month names", "ddd, dd MMM yyyy HH:mm:ss zzz", dateLayout{goLayout: "Mon, 02 Jan 2006 15:04:05 -07:00", hasYear: true, hasDate: true, hasZone: true}},
		{"full names", "dddd, d. MMMM, yyyy", dateLayout{goLayout: "Monday, 2. January, 2006", hasYear: true, hasDate: true}},
		{"12-hour clock", "yy-MM-dd hh:mm:ss tt", dateLayout{goLayout: "06-01-02 03:04:05 PM", hasYear: true, hasDate: true, hasAMPM: true}},
		{"parts without separators", "MMM d yyyyh:mm tt", dateLayout{goLayout: "Jan 2 20063:04 PM", hasYear: true, hasDate: true, hasAMPM: true}},
		{"one-digit parts", "d/M/yyyy H:m:s", dateLayout{goLayout: "2/1/2006 15:4:5", hasYear: true, hasDate: true}},
		{"date without separators", "yyMMdd HH:mm:ss", dateLayout{goLayout: "060102 15:04:05", hasYear: true, hasDate: true}},
		{"underscores", "dd_MM_yyyy zzz", dateLayout{goLayout: "02_01_2006 -07:00", hasYear: true, hasDate: true, hasZone: true}},
		{"leading slash", "/yyyy/MM/dd zzz", dateLayout{goLayout: "/2006/01/02 -07:00", hasYear: true, hasDate: true, hasZone: true}},
		{"no year", "MM/dd HH:mm", dateLayout{goLayout: "01/02 15:04", hasDate: true}},
		{"hour before the date", "htt MMM. d", dateLayout{goLayout: "3PM Jan. 2", hasDate: true, hasAMPM: true}},
		{"time only", "HH:mm zzz", dateLayout{goLayout: "15:04 -07:00", hasZone: true}},
		{"non-ASCII separator", "HH:mm·d-MMM-yy zzz", dateLayout{goLayout: "15:04·2-Jan-06 -07:00", hasYear: true, hasDate: true, hasZone: true}},
		{"non-ASCII text", "d MMMM yyyy г.", dateLayout{goLayout: "2 January 2006 г.", hasYear: true, hasDate: true}},
		{"weekday with a date", "dddd dd MMM yyyy", dateLayout{goLayout: "Monday 02 Jan 2006", hasYear: true, hasDate: true}},
		{"double space", "d MMM yyyy  HH:mm", dateLayout{goLayout: "2 Jan 2006 15:04", hasYear: true, hasDate: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseDotnetLayout(tt.layout)
			if err != nil {
				t.Fatalf("parseDotnetLayout() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("parseDotnetLayout() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseDotnetLayoutRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		layout string
		want   string
	}{
		{"empty", "", "layout is empty"},
		{"unknown letter", "yyyy-MM-dd K", `unknown token "K"`},
		{"wrong length", "yyy-MM-dd", `unknown token "yyy"`},
		{"fraction", "HH:mm fff", `unknown token "fff"`},
		{"Go layout", "2006-01-02", `literal "2" can't be read`},
		{"quoted text", "dd 'de' MMMM", `literal "'" can't be read`},
		{"backslash", `dd\\MM`, `literal "\\" can't be read`},
		{"percent", "%d", `literal "%" can't be read`},
		{"comma after seconds", "HH:mm:ss,d", `literal "," after seconds can't be read`},
		{"period after seconds", "m:s.d", `literal "." after seconds can't be read`},
		{"one-digit month before the day", "yyyyMd", `"d" after "M" can't be read`},
		{"one-digit month before a two-digit day", "yyyyMdd", `"dd" after "M" can't be read`},
		{"one-digit minute before seconds", "H:mss", `"ss" after "m" can't be read`},
		{"12-hour clock without AM or PM", "yyyy-MM-dd hh:mm", `"hh" needs "tt"`},
		{"one-digit 12-hour clock without AM or PM", "h:mm", `"h" needs "tt"`},
		{"hour twice", "H h", `"h" repeats the hour`},
		{"day twice", "d dd", `"dd" repeats the day`},
		{"month twice", "MM MMM", `"MMM" repeats the month`},
		{"weekday twice", "ddd dddd", `"dddd" repeats the weekday`},
		{"underscore before d", "MM_d", "layout can't be translated to Go"},
		{"month and seconds together", "Msh", `"s" after "M" can't be read`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := parseDotnetLayout(tt.layout)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("parseDotnetLayout() error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestDateparseFilter(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		layout string
		value  string
		now    time.Time
		want   string
	}{
		{name: "with a zone", layout: "yyyy-MM-dd HH:mm:ss zzz", value: "2026-03-01 14:05:09 +08:00", want: "2026-03-01T14:05:09+08:00"},
		{name: "zone without a colon", layout: "ddd, dd MMM yyyy HH:mm:ss zzz", value: "Sat, 07 Mar 2009 21:04:08 +0000", want: "2009-03-07T21:04:08Z"},
		{name: "negative zone without a colon", layout: "yyyy-MM-dd HH:mm zzz", value: "2026-03-01 14:05 -0330", want: "2026-03-01T14:05:00-03:30"},
		{name: "zone at the limit", layout: "yyyy-MM-dd HH:mm zzz", value: "2026-03-01 14:05 +14:00", want: "2026-03-01T14:05:00+14:00"},
		{name: "minus zero zone", layout: "yyyy-MM-dd HH:mm zzz", value: "2026-03-01 14:05 -00:00", want: "2026-03-01T14:05:00Z"},
		{name: "without a zone is UTC", layout: "dd-MM-yyyy HH:mm", value: "01-03-2026 14:05", want: "2026-03-01T14:05:00Z"},
		{name: "spaces collapsed", layout: "dd-MM-yyyy HH:mm", value: "  01-03-2026 \t 14:05 ", want: "2026-03-01T14:05:00Z"},
		{name: "month name in any case", layout: "dd MMM yyyy", value: "01 MAR 2026", want: "2026-03-01T00:00:00Z"},
		{name: "pm in lowercase", layout: "MMM d yyyy hh:mm tt", value: "Mar 1 2026 02:05 pm", want: "2026-03-01T14:05:00Z"},
		{name: "no year takes this year", layout: "MM/dd HH:mm", value: "02/28 10:00", want: "2026-02-28T10:00:00Z"},
		{name: "no year in the future takes last year", layout: "MM/dd HH:mm", value: "12/28 10:00", want: "2025-12-28T10:00:00Z"},
		{name: "no year a little in the future stays this year", layout: "MM/dd HH:mm", value: "03/05 18:00", want: "2026-03-05T18:00:00Z"},
		{name: "no year over a day in the future takes last year", layout: "MM/dd HH:mm", value: "03/06 13:00", want: "2025-03-06T13:00:00Z"},
		{name: "leap day without a year from last year", layout: "MM/dd", value: "02/29", now: time.Date(2025, 1, 10, 12, 0, 0, 0, time.UTC), want: "2024-02-29T00:00:00Z"},
		{name: "leap day without a year after it", layout: "MM/dd", value: "02/29", now: time.Date(2028, 3, 10, 12, 0, 0, 0, time.UTC), want: "2028-02-29T00:00:00Z"},
		{name: "no year with a zone", layout: "dd MMMMHH:mm zzz", value: "05 March19:30 +08:00", want: "2026-03-05T19:30:00+08:00"},
		{name: "time only takes today", layout: "HH:mm zzz", value: "09:30 +08:00", want: "2026-03-05T09:30:00+08:00"},
		{name: "time only takes today in its zone", layout: "HH:mm zzz", value: "09:30 +13:00", want: "2026-03-06T09:30:00+13:00"},
		{name: "two-digit year", layout: "dd/MM/yy HH:mm", value: "01/03/26 14:05", want: "2026-03-01T14:05:00Z"},
		{name: "leap day without a year", layout: "MM/dd", value: "02/29", now: time.Date(2024, 3, 5, 12, 0, 0, 0, time.UTC), want: "2024-02-29T00:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			step, err := dateparseFilter(Filter{Name: "dateparse", Args: Args{tt.layout}})
			if err != nil {
				t.Fatalf("dateparseFilter() error = %v", err)
			}
			now := tt.now
			if now.IsZero() {
				now = testNow()
			}
			got, err := step(tt.value, nil, now)
			if err != nil {
				t.Fatalf("step() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("step() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDateparseFilterRunErrors(t *testing.T) {
	t.Parallel()
	const secret = "s3cr3t"
	tests := []struct {
		name   string
		layout string
		value  string
		now    time.Time
	}{
		{"no match", "dd-MM-yyyy HH:mm", "yesterday " + secret, time.Time{}},
		{"fraction the layout doesn't have", "yyyy-MM-dd HH:mm:ss", "2026-03-01 14:05:09.123", time.Time{}},
		{"fraction after a comma", "yyyy-MM-dd HH:mm:ss", "2026-03-01 14:05:09,5", time.Time{}},
		{"empty", "dd-MM-yyyy HH:mm", "", time.Time{}},
		{"invalid UTF-8", "dd-MM-yyyy HH:mm", "01-03-2026 \xff" + secret, time.Time{}},
		{"very long", "dd-MM-yyyy HH:mm", strings.Repeat("1", 1<<20) + secret, time.Time{}},
		{"one-digit zone hour", "yyyy-MM-dd HH:mm zzz", "2026-03-01 14:05 +8:00", time.Time{}},
		{"zone without minutes", "yyyy-MM-dd HH:mm zzz", "2026-03-01 14:05 +08", time.Time{}},
		{"zone over 14 hours", "yyyy-MM-dd HH:mm zzz", "2026-03-01 14:05 +24:00", time.Time{}},
		{"zone minutes over 59", "yyyy-MM-dd HH:mm zzz", "2026-03-01 14:05 +00:60", time.Time{}},
		{"zone minutes over 59 without a colon", "yyyy-MM-dd HH:mm zzz", "2026-03-01 14:05 -0160", time.Time{}},
		{"year 0", "yyyy-MM-dd HH:mm", "0000-03-01 14:05", time.Time{}},
		{"day out of range", "dd-MM-yyyy HH:mm", "32-03-2026 14:05", time.Time{}},
		{"leap day in a year without one", "MM/dd", "02/29", time.Time{}},
		{"leap day passed in a year without one", "MM/dd", "02/29", time.Date(2025, 3, 10, 12, 0, 0, 0, time.UTC)},
		{"leap day ahead and none last year", "MM/dd", "02/29", time.Date(2028, 1, 10, 12, 0, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			step, err := dateparseFilter(Filter{Name: "dateparse", Args: Args{tt.layout}})
			if err != nil {
				t.Fatalf("dateparseFilter() error = %v", err)
			}
			now := tt.now
			if now.IsZero() {
				now = testNow()
			}
			_, err = step(tt.value, nil, now)
			want := fmt.Sprintf("date doesn't match layout %q", tt.layout)
			if err == nil || err.Error() != want {
				t.Errorf("step() error = %v, want %q", err, want)
			}
		})
	}
}

func TestDateparseFilterRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args Args
		want string
	}{
		{"no layout", nil, "needs 1 argument, got 0"},
		{"two layouts", Args{"yyyy", "MM"}, "needs 1 argument, got 2"},
		{"bad layout", Args{"yyyy-MM-dd K"}, `unknown token "K"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := dateparseFilter(Filter{Name: "dateparse", Args: tt.args})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("dateparseFilter() error = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestParseDotnetLayoutLongLiteral(t *testing.T) {
	t.Parallel()
	start := time.Now()
	if _, err := parseDotnetLayout("d" + strings.Repeat("_", 1<<18)); err != nil {
		t.Fatalf("parseDotnetLayout() error = %v", err)
	}
	// A quadratic scan takes tens of seconds here, a linear one milliseconds.
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("parseDotnetLayout() took %v", d)
	}
}

// FuzzParseDotnetLayout checks that every layout parseDotnetLayout accepts gives a Go layout
// that reads back what it writes.
func FuzzParseDotnetLayout(f *testing.F) {
	for _, s := range []string{"yyyy-MM-dd HH:mm:ss zzz", "ddd, dd MMM yyyy HH:mm:ss zzz", "HH:mm·d-MMM-yy zzz", "MMM d yyyyh:mm tt", "dd_MM_yyyy", "MM_d", "'", "yyyyy", "ddd", "yyyyMd"} {
		f.Add(s)
	}
	// Fields of two digits and of one, so both widths read back.
	refs := []time.Time{
		time.Date(2026, 11, 17, 22, 34, 58, 0, time.FixedZone("", 5*3600+1800)),
		time.Date(2026, 3, 5, 9, 5, 7, 0, time.FixedZone("", -(3*3600+1800))),
	}
	f.Fuzz(func(t *testing.T, layout string) {
		l, err := parseDotnetLayout(layout)
		if err != nil {
			return
		}
		for _, ref := range refs {
			for _, goLayout := range l.goLayouts() {
				text := ref.Format(goLayout)
				got, err := time.Parse(goLayout, text)
				if err != nil {
					t.Fatalf("layout %q (%q): time.Parse(%q) error = %v", layout, goLayout, text, err)
				}
				// Go ignores the weekday when it reads, so a weekday only reads back with a full date.
				if strings.Contains(goLayout, "Mon") {
					continue
				}
				if again := got.Format(goLayout); again != text {
					t.Errorf("layout %q (%q): read %q back as %q", layout, goLayout, text, again)
				}
			}
		}
	})
}
