package cardigann

import (
	"strings"
	"testing"
)

func TestParseDotnetLayout(t *testing.T) {
	t.Parallel()
	tests := []struct {
		layout string
		want   dateLayout
	}{
		{"yyyy-MM-dd HH:mm:ss zzz", dateLayout{goLayout: "2006-01-02 15:04:05 -07:00", hasYear: true, hasDate: true, hasZone: true}},
		{"dd-MM-yyyy HH:mm", dateLayout{goLayout: "02-01-2006 15:04", hasYear: true, hasDate: true}},
		{"ddd, dd MMM yyyy HH:mm:ss zzz", dateLayout{goLayout: "Mon, 02 Jan 2006 15:04:05 -07:00", hasYear: true, hasDate: true, hasZone: true}},
		{"dddd, d. MMMM, yyyy", dateLayout{goLayout: "Monday, 2. January, 2006", hasYear: true, hasDate: true}},
		{"yy-MM-dd hh:mm:ss tt", dateLayout{goLayout: "06-01-02 03:04:05 PM", hasYear: true, hasDate: true}},
		{"MMM d yyyyh:mm tt", dateLayout{goLayout: "Jan 2 20063:04 PM", hasYear: true, hasDate: true}},
		{"d/M/yyyy H:m:s", dateLayout{goLayout: "2/1/2006 15:4:5", hasYear: true, hasDate: true}},
		{"yyMMdd HH:mm:ss", dateLayout{goLayout: "060102 15:04:05", hasYear: true, hasDate: true}},
		{"dd_MM_yyyy zzz", dateLayout{goLayout: "02_01_2006 -07:00", hasYear: true, hasDate: true, hasZone: true}},
		{"/yyyy/MM/dd zzz", dateLayout{goLayout: "/2006/01/02 -07:00", hasYear: true, hasDate: true, hasZone: true}},
		{"MM/dd HH:mm", dateLayout{goLayout: "01/02 15:04", hasDate: true}},
		{"htt MMM. d", dateLayout{goLayout: "3PM Jan. 2", hasDate: true}},
		{"HH:mm zzz", dateLayout{goLayout: "15:04 -07:00", hasZone: true}},
		{"HH:mm·d-MMM-yy zzz", dateLayout{goLayout: "15:04·2-Jan-06 -07:00", hasYear: true, hasDate: true, hasZone: true}},
		{"d MMMM yyyy г.", dateLayout{goLayout: "2 January 2006 г.", hasYear: true, hasDate: true}},
		{"dddd dd MMM yyyy", dateLayout{goLayout: "Monday 02 Jan 2006", hasYear: true, hasDate: true}},
		{"d MMM yyyy  HH:mm", dateLayout{goLayout: "2 Jan 2006 15:04", hasYear: true, hasDate: true}},
	}
	for _, tt := range tests {
		t.Run(tt.layout, func(t *testing.T) {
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
		{"hour twice", "Hh", `"h" repeats the hour`},
		{"day twice", "d dd", `"dd" repeats the day`},
		{"month twice", "MM MMM", `"MMM" repeats the month`},
		{"weekday twice", "ddd dddd", `"dddd" repeats the weekday`},
		{"underscore before d", "MM_d", "layout can't be translated to Go"},
		{"month and seconds together", "Msh", "layout can't be translated to Go"},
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
