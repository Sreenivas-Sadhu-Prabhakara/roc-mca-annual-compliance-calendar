package mca

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day with no time and no zone. Every date here is a day
// written on a filing — "annual general meeting held on 30 September 2026" —
// and a clock or a zone has no business near it. Two time.Time values parsed
// in different zones are the classic way to be a day out on a deadline, so
// the type carries only the three numbers.
type Date struct {
	Year  int        `json:"year"`
	Month time.Month `json:"month"`
	Day   int        `json:"day"`
}

// ISO is the only format read or written: YYYY-MM-DD, which is what an
// <input type="date"> sends and what a spreadsheet sorts correctly.
const ISO = "2006-01-02"

// NewDate normalises as it builds, so NewDate(2026, 13, 1) is January 2027.
// Callers that need the stricter behaviour use ParseDate, which rejects a day
// that does not exist in its month.
func NewDate(year int, month time.Month, day int) Date {
	return fromTime(time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
}

func fromTime(t time.Time) Date {
	return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// Time is the midnight UTC instant of the day, used only as the engine for
// date arithmetic. It never escapes this package as a time.
func (d Date) Time() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// Zero reports whether the date was never set. "Not recorded" is a meaningful
// state here: an annual general meeting whose date nobody has typed in is the
// difference between a deadline this tool can date and one it has to guess.
func (d Date) Zero() bool { return d.Year == 0 && d.Month == 0 && d.Day == 0 }

// String renders YYYY-MM-DD, or an empty string for a date never set.
func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return d.Time().Format(ISO)
}

// Long renders the date the way a compliance note writes it: 30 September 2026.
func (d Date) Long() string {
	if d.Zero() {
		return ""
	}
	return fmt.Sprintf("%d %s %d", d.Day, d.Month.String(), d.Year)
}

// Before, After and Equal compare calendar days.
func (d Date) Before(o Date) bool { return d.Time().Before(o.Time()) }
func (d Date) After(o Date) bool  { return d.Time().After(o.Time()) }
func (d Date) Equal(o Date) bool  { return d == o }

// ParseDate reads YYYY-MM-DD and rejects a day that does not exist in its
// month, so 2026-02-30 is an error rather than quietly becoming March. An
// empty string parses to the zero date without complaint, because "not
// recorded" is a legitimate answer from a form.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Date{}, nil
	}
	t, err := time.ParseInLocation(ISO, raw, time.UTC)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date in YYYY-MM-DD form", raw)
	}
	// time.Parse normalises an impossible day instead of refusing it, so the
	// only reliable check is to format it back and compare.
	if t.Format(ISO) != raw {
		return Date{}, fmt.Errorf("%q is not a real date", raw)
	}
	return fromTime(t), nil
}

// MustParseDate is for tests and for literals in this repository, where a bad
// date is a bug rather than bad input.
func MustParseDate(raw string) Date {
	d, err := ParseDate(raw)
	if err != nil {
		panic(err)
	}
	return d
}

// MarshalJSON writes the ISO string the interface expects, and the zero date
// as "" rather than a 0000-00-00 that no date input will accept.
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON accepts the ISO string, and also the year/month/day object a
// data file written by an older build may hold.
func (d *Date) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		parsed, err := ParseDate(s)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	}
	var shape struct {
		Year  int        `json:"year"`
		Month time.Month `json:"month"`
		Day   int        `json:"day"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return fmt.Errorf("could not read a date from %s", string(raw))
	}
	if shape.Year == 0 && shape.Month == 0 && shape.Day == 0 {
		*d = Date{}
		return nil
	}
	*d = NewDate(shape.Year, shape.Month, shape.Day)
	return nil
}

// Today is the day on this machine, in this machine's own zone. A Registrar's
// deadline runs on the local day, and the person filing is in the same place.
func Today() Date {
	now := time.Now()
	return NewDate(now.Year(), now.Month(), now.Day())
}

// DaysBetween counts whole days from a to b, negative when b is earlier. It is
// exact across February in a leap year because it works in days of UTC
// midnight, where every day is the same length.
func DaysBetween(a, b Date) int {
	if a.Zero() || b.Zero() {
		return 0
	}
	return int(b.Time().Sub(a.Time()).Hours() / 24)
}

// AddDays moves a date by whole days.
func AddDays(d Date, days int) Date {
	if d.Zero() {
		return d
	}
	return fromTime(d.Time().AddDate(0, 0, days))
}

// AddMonths moves a date by whole months and clamps to the end of the target
// month instead of overflowing into the next one. Go's own AddDate turns 31
// December plus nine months into 1 October; the Companies Act means the last
// day of September. The clamp is also what makes a leap year behave.
func AddMonths(d Date, months int) Date {
	if d.Zero() {
		return d
	}
	year := d.Year
	month := int(d.Month) + months
	// Normalise into 1..12, carrying into the year. Go's integer division
	// truncates towards zero, so a negative month needs the floor.
	year += (month - 1) / 12
	month = (month - 1) % 12
	if month < 0 {
		month += 12
		year--
	}
	month++

	day := d.Day
	if last := DaysInMonth(year, time.Month(month)); day > last {
		day = last
	}
	return Date{Year: year, Month: time.Month(month), Day: day}
}

// DaysInMonth is the length of one month, 29 for February in a leap year.
func DaysInMonth(year int, month time.Month) int {
	// The zeroth day of the next month is the last day of this one.
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// EndOfMonth is the last day of the month the date falls in.
func EndOfMonth(d Date) Date {
	if d.Zero() {
		return d
	}
	return Date{Year: d.Year, Month: d.Month, Day: DaysInMonth(d.Year, d.Month)}
}

// MonthsAfter is the date a period of whole months measured from the end of a
// day runs to: "within six months from the date of closing of the financial
// year" counted from 31 March 2026 is 30 September 2026, not 1 October.
//
// This is the reading the Registrar's own portal and every practitioner's
// calendar use for the AGM, and it is the conservative one: it never produces
// a deadline later than the alternative.
func MonthsAfter(d Date, months int) Date {
	if d.Zero() || months == 0 {
		return Date{}
	}
	return AddMonths(d, months)
}

// DaysAfterEvent dates a period of days measured from an event — an annual
// general meeting, an auditor's appointment — counting the day of the event
// itself as day one. "Within thirty days of the annual general meeting" held
// on 30 September 2026 is therefore 29 October 2026.
//
// There are two readings. Excluding the day of the event, which is the general
// rule of construction, gives 30 October; including it gives 29 October. This
// tool takes the earlier date for the same reason the sibling filing-deadline
// tool does: the two differ by one day, the tool is telling somebody when to
// file, and the conservative date is never the wrong advice. Where a single day
// decides it, file early.
func DaysAfterEvent(event Date, days int) Date {
	if event.Zero() || days <= 0 {
		return Date{}
	}
	return AddDays(event, days-1)
}

// DaysAfterPeriodEnd dates a period of days measured from the close of a
// financial year or half-year, which starts the day after it: "within sixty
// days of the closure of the financial year" ending 31 March 2026 is 30 May
// 2026, which is the date every LLP practitioner uses for Form 11.
func DaysAfterPeriodEnd(end Date, days int) Date {
	if end.Zero() || days <= 0 {
		return Date{}
	}
	return AddDays(end, days)
}
