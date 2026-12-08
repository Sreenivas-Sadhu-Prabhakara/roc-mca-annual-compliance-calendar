package mca

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseDateRefusesADayThatDoesNotExist(t *testing.T) {
	for _, raw := range []string{"2026-02-30", "2027-02-29", "2026-13-01", "2026-00-10", "31-03-2026", "2026/03/31", "today"} {
		if got, err := ParseDate(raw); err == nil {
			t.Errorf("ParseDate(%q) = %s, want an error", raw, got)
		}
	}
	if got, err := ParseDate(""); err != nil || !got.Zero() {
		t.Errorf("an empty date should be the zero date without complaint, got %s, %v", got, err)
	}
	if got, err := ParseDate("  2026-03-31  "); err != nil || got != NewDate(2026, time.March, 31) {
		t.Errorf("ParseDate with spaces = %s, %v", got, err)
	}
	// A leap day that does exist must be accepted.
	if _, err := ParseDate("2028-02-29"); err != nil {
		t.Errorf("2028 is a leap year: %v", err)
	}
}

func TestDateRoundTripsThroughJSONAsAnISOString(t *testing.T) {
	type holder struct {
		On Date `json:"on"`
	}
	raw, err := json.Marshal(holder{On: MustParseDate("2026-09-30")})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(raw) != `{"on":"2026-09-30"}` {
		t.Errorf("a date encoded as %s, want the ISO string the date input sends", raw)
	}
	var back holder
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.On != MustParseDate("2026-09-30") {
		t.Errorf("the date came back as %s", back.On)
	}

	// The zero date has to survive as "", because no <input type="date"> will
	// accept 0000-00-00.
	raw, _ = json.Marshal(holder{})
	if string(raw) != `{"on":""}` {
		t.Errorf("the zero date encoded as %s", raw)
	}
	var zero holder
	if err := json.Unmarshal([]byte(`{"on":""}`), &zero); err != nil || !zero.On.Zero() {
		t.Errorf(`"" decoded as %s, %v`, zero.On, err)
	}

	// An older data file wrote the object form.
	var old holder
	if err := json.Unmarshal([]byte(`{"on":{"year":2026,"month":3,"day":31}}`), &old); err != nil {
		t.Fatalf("the object form should still load: %v", err)
	}
	if old.On != MustParseDate("2026-03-31") {
		t.Errorf("the object form loaded as %s", old.On)
	}
}

func TestAddMonthsClampsIntoAShorterMonth(t *testing.T) {
	cases := []struct {
		from, want string
		months     int
	}{
		// Six months from a 31 March year end is 30 September, not 1 October.
		{"2026-03-31", "2026-09-30", 6},
		// Nine months, the first annual general meeting.
		{"2026-03-31", "2026-12-31", 9},
		// A clamp into February, leap and non-leap.
		{"2027-08-31", "2028-02-29", 6},
		{"2026-08-31", "2027-02-28", 6},
		// Backwards over a year boundary.
		{"2026-01-15", "2025-10-15", -3},
	}
	for _, c := range cases {
		if got := AddMonths(MustParseDate(c.from), c.months); got != MustParseDate(c.want) {
			t.Errorf("AddMonths(%s, %d) = %s, want %s", c.from, c.months, got, c.want)
		}
	}
	if got := AddMonths(Date{}, 6); !got.Zero() {
		t.Errorf("AddMonths on the zero date = %s", got)
	}
}

func TestDaysBetweenIsExactAcrossALeapFebruary(t *testing.T) {
	// 2028 is a leap year, so this span is 366 days and not 365.
	if got := DaysBetween(MustParseDate("2028-01-01"), MustParseDate("2029-01-01")); got != 366 {
		t.Errorf("DaysBetween across 2028 = %d, want 366", got)
	}
	if got := DaysBetween(MustParseDate("2026-01-01"), MustParseDate("2027-01-01")); got != 365 {
		t.Errorf("DaysBetween across 2026 = %d, want 365", got)
	}
	if got := DaysBetween(MustParseDate("2026-03-31"), MustParseDate("2026-03-30")); got != -1 {
		t.Errorf("a day backwards = %d, want -1", got)
	}
	if got := DaysBetween(Date{}, MustParseDate("2026-01-01")); got != 0 {
		t.Errorf("DaysBetween with an unset date = %d, want 0", got)
	}
}

func TestTheTwoWaysOfCountingAPeriod(t *testing.T) {
	// Thirty days from a 30 September annual general meeting, counting the day
	// of the meeting as day one: 29 October. This is the conservative reading
	// and the one the sibling filing-deadline tool uses.
	if got := DaysAfterEvent(MustParseDate("2026-09-30"), AOC4DaysFromAGM); got != MustParseDate("2026-10-29") {
		t.Errorf("AOC-4 from a 30 September meeting = %s, want 2026-10-29", got)
	}
	// Sixty days from the same meeting: 28 November.
	if got := DaysAfterEvent(MustParseDate("2026-09-30"), MGT7DaysFromAGM); got != MustParseDate("2026-11-28") {
		t.Errorf("MGT-7 from a 30 September meeting = %s, want 2026-11-28", got)
	}
	// A period from the close of a year starts the day after it: sixty days
	// from 31 March is 30 May, which is the date for LLP Form 11.
	if got := DaysAfterPeriodEnd(MustParseDate("2026-03-31"), LLP11DaysFromFYEnd); got != MustParseDate("2026-05-30") {
		t.Errorf("Form 11 = %s, want 2026-05-30", got)
	}
	// One hundred and eighty days from 31 March is 27 September, the One
	// Person Company AOC-4 date.
	if got := DaysAfterPeriodEnd(MustParseDate("2026-03-31"), AOC4OPCDaysFromFYEnd); got != MustParseDate("2026-09-27") {
		t.Errorf("OPC AOC-4 = %s, want 2026-09-27", got)
	}
	for _, zero := range []Date{{}} {
		if got := DaysAfterEvent(zero, 30); !got.Zero() {
			t.Errorf("a period from an unset date = %s", got)
		}
		if got := DaysAfterPeriodEnd(zero, 30); !got.Zero() {
			t.Errorf("a period from an unset close = %s", got)
		}
	}
}

func TestEndOfMonthAndDaysInMonth(t *testing.T) {
	if got := EndOfMonth(MustParseDate("2028-02-01")); got != MustParseDate("2028-02-29") {
		t.Errorf("end of February 2028 = %s", got)
	}
	if got := DaysInMonth(2026, time.February); got != 28 {
		t.Errorf("February 2026 has %d days", got)
	}
	if got := DaysInMonth(2028, time.February); got != 29 {
		t.Errorf("February 2028 has %d days", got)
	}
}

func TestLongRendersTheWayAComplianceNoteWritesIt(t *testing.T) {
	if got := MustParseDate("2026-09-30").Long(); got != "30 September 2026" {
		t.Errorf("Long() = %q", got)
	}
	if got := (Date{}).Long(); got != "" {
		t.Errorf("Long() on the zero date = %q", got)
	}
}
