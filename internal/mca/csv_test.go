package mca

import (
	"encoding/csv"
	"strings"
	"testing"
)

func TestCalendarCSVIsReadableByASpreadsheet(t *testing.T) {
	r := seeded(t)
	cal, err := r.Calendar("acme-widgets-private-limited", "2025-26", MustParseDate("2026-12-08"))
	if err != nil {
		t.Fatalf("Calendar: %v", err)
	}
	var buf strings.Builder
	if err := WriteCalendarCSV(&buf, cal); err != nil {
		t.Fatalf("WriteCalendarCSV: %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(buf.String())).ReadAll()
	if err != nil {
		t.Fatalf("the export does not parse as CSV: %v", err)
	}
	if len(rows) != len(cal.Items)+1 {
		t.Fatalf("%d rows for %d items plus a header", len(rows), len(cal.Items))
	}
	header := rows[0]
	index := map[string]int{}
	for i, name := range header {
		index[name] = i
	}
	for _, want := range []string{"entity", "form", "due_on", "state", "exposure_rupees", "exposure_estimated", "rule"} {
		if _, ok := index[want]; !ok {
			t.Errorf("the export has no %s column: %v", want, header)
		}
	}
	for _, row := range rows[1:] {
		if len(row) != len(header) {
			t.Fatalf("a row has %d fields against %d columns", len(row), len(header))
		}
		if row[index["kind"]] != cal.Kind {
			t.Errorf("the kind column says %q, want %q", row[index["kind"]], cal.Kind)
		}
		if row[index["rule"]] == "" {
			t.Errorf("%s exported with no citation", row[index["form"]])
		}
		switch row[index["exposure_estimated"]] {
		case "yes", "no":
		default:
			t.Errorf("exposure_estimated is %q", row[index["exposure_estimated"]])
		}
	}
}

func TestACommaInAClientsNameSurvivesTheExport(t *testing.T) {
	// "Nair, Shetty & Co Private Limited" is a perfectly ordinary name and it
	// has to come out of the CSV as one field.
	r := New()
	if _, err := r.PutEntity(Entity{Name: `Nair, Shetty & Co "Holdings" Private Limited`,
		Kind: KindPrivate, IncorporatedOn: MustParseDate("2020-04-01")}); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	var buf strings.Builder
	if err := WriteEntitiesCSV(&buf, r.Entities, MustParseDate("2026-12-08")); err != nil {
		t.Fatalf("WriteEntitiesCSV: %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(buf.String())).ReadAll()
	if err != nil {
		t.Fatalf("the export does not parse: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("%d rows", len(rows))
	}
	if rows[1][1] != `Nair, Shetty & Co "Holdings" Private Limited` {
		t.Errorf("the name came back as %q", rows[1][1])
	}
}

func TestEntitiesCSVShowsTheInputsTheDatesWereDerivedFrom(t *testing.T) {
	r := New()
	if _, err := r.PutEntity(Entity{Name: "January Co", Kind: KindPrivate,
		IncorporatedOn: MustParseDate("2026-01-20"), DINHolders: 2}); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	var buf strings.Builder
	if err := WriteEntitiesCSV(&buf, r.Entities, MustParseDate("2026-12-08")); err != nil {
		t.Fatalf("WriteEntitiesCSV: %v", err)
	}
	rows, _ := csv.NewReader(strings.NewReader(buf.String())).ReadAll()
	index := map[string]int{}
	for i, name := range rows[0] {
		index[name] = i
	}
	// The long first financial year has to be visible: it is the single thing
	// most likely to surprise somebody checking the calendar.
	if rows[1][index["first_fy_end"]] != "2027-03-31" {
		t.Errorf("first_fy_end = %q, want 2027-03-31", rows[1][index["first_fy_end"]])
	}
	if rows[1][index["last_closed_fy"]] != "" {
		t.Errorf("a company incorporated in January 2026 has no closed year, got %q", rows[1][index["last_closed_fy"]])
	}
	if rows[1][index["din_holders"]] != "2" {
		t.Errorf("din_holders = %q", rows[1][index["din_holders"]])
	}
}

func TestTheICSExportCarriesOnlyPendingDatedWorkAndEscapesText(t *testing.T) {
	r := New()
	if _, err := r.PutEntity(Entity{Name: "Nair, Shetty & Co Private Limited", Kind: KindPrivate,
		IncorporatedOn: MustParseDate("2020-04-01"), DINHolders: 1}); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	items := r.Agenda(MustParseDate("2026-12-08"), 400)
	if len(items) == 0 {
		t.Fatal("nothing on the agenda to export")
	}
	var buf strings.Builder
	if err := WriteCalendarICS(&buf, items, 7); err != nil {
		t.Fatalf("WriteCalendarICS: %v", err)
	}
	out := buf.String()

	if !strings.HasPrefix(out, "BEGIN:VCALENDAR\r\n") || !strings.HasSuffix(out, "END:VCALENDAR\r\n") {
		t.Error("the file is not wrapped as a calendar")
	}
	if strings.Count(out, "BEGIN:VEVENT") != len(items) {
		t.Errorf("%d events for %d items", strings.Count(out, "BEGIN:VEVENT"), len(items))
	}
	if strings.Count(out, "BEGIN:VALARM") != len(items) {
		t.Error("the reminders are missing")
	}
	if !strings.Contains(out, "TRIGGER:-P7D") {
		t.Error("the reminder is not seven days ahead")
	}
	// A comma in the client's name is structure in an .ics file and has to be
	// escaped, or every calendar client reads the line wrongly.
	if !strings.Contains(out, `Nair\, Shetty`) {
		t.Error("the comma in the name was not escaped")
	}
	// An all-day event's end date is exclusive, so a deadline on the 29th ends
	// on the 30th.
	if !strings.Contains(out, "DTSTART;VALUE=DATE:20261029") || !strings.Contains(out, "DTEND;VALUE=DATE:20261030") {
		t.Errorf("the AOC-4 event is not a one-day all-day event:\n%s", out)
	}
	// Every line is CRLF terminated, which is what the format requires.
	for _, line := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		if strings.Contains(line, "\n") {
			t.Errorf("a bare newline survived in %q", line)
		}
	}

	// With no reminder asked for, there are no alarms.
	var plain strings.Builder
	if err := WriteCalendarICS(&plain, items, 0); err != nil {
		t.Fatalf("WriteCalendarICS: %v", err)
	}
	if strings.Contains(plain.String(), "VALARM") {
		t.Error("an alarm was written when none was asked for")
	}

	// Filed work does not belong in a diary of what still has to be done.
	filed := []Item{{Form: FormAOC4, Dated: true, DueOn: MustParseDate("2026-10-29"), State: StateFiled}}
	var none strings.Builder
	if err := WriteCalendarICS(&none, filed, 7); err != nil {
		t.Fatalf("WriteCalendarICS: %v", err)
	}
	if strings.Contains(none.String(), "VEVENT") {
		t.Error("a filed form was put in the diary")
	}
}

func TestICSTextEscapesEverythingTheFormatTreatsAsStructure(t *testing.T) {
	got := icsText("a,b;c\\d\ne\rf")
	if got != `a\,b\;c\\d\nef` {
		t.Errorf("icsText = %q", got)
	}
}
