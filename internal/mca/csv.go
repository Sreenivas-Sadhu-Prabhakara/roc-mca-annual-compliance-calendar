package mca

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// itemHeader is the header row of a calendar export. It is wide on purpose:
// the file goes to a partner who wants to sort it, or into a working paper
// that has to show how a figure was arrived at.
var itemHeader = []string{
	"entity", "entity_name", "kind", "form", "form_name", "fy", "period", "period_label",
	"due_on", "due_basis", "status", "filed_on", "srn", "state", "days_left",
	"days_late", "fee_model", "rate_rupees", "exposure_rupees", "exposure_estimated",
	"checklist_done", "checklist_total", "rule", "reason", "note",
}

// WriteItemsCSV writes calendar rows — one financial year's calendar, or the
// whole practice agenda, since both are lists of the same item. kind is the
// entity kind where every row belongs to one entity, and empty on a
// practice-wide list where the rows do not.
func WriteItemsCSV(w io.Writer, items []Item, kind string) error {
	out := csv.NewWriter(w)
	if err := out.Write(itemHeader); err != nil {
		return err
	}
	for _, it := range items {
		priced := "no"
		if it.Exposure.Priced {
			priced = "yes"
		}
		row := []string{
			it.Entity, it.EntityName, kind, string(it.Form), it.FormName,
			it.FYLabel, it.Period, it.PeriodLabel,
			it.DueOn.String(), it.DueNote, string(it.Status), it.FiledOn.String(), it.SRN,
			string(it.State), strconv.Itoa(it.DaysLeft),
			strconv.Itoa(it.Exposure.DaysLate), string(it.Exposure.Model),
			it.Exposure.Rate.String(), it.Exposure.Amount.String(), priced,
			strconv.Itoa(it.Ready), strconv.Itoa(it.Of),
			it.Rule, it.Reason, it.Note,
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// WriteCalendarCSV writes one entity's calendar.
func WriteCalendarCSV(w io.Writer, cal Calendar) error {
	return WriteItemsCSV(w, cal.Items, cal.Kind)
}

// WriteEntitiesCSV writes the client list with the facts the calendar is built
// from, so a partner can check the inputs rather than only the outputs.
func WriteEntitiesCSV(w io.Writer, entities []Entity, asOf Date) error {
	out := csv.NewWriter(w)
	header := []string{
		"id", "name", "kind", "registration", "incorporated_on",
		"first_fy_start", "first_fy_end", "current_fy", "last_closed_fy",
		"small_company", "extend_first_fy", "din_holders", "msme_suppliers",
		"auditor_appointed_on", "contact", "notes",
	}
	if err := out.Write(header); err != nil {
		return err
	}
	for _, e := range entities {
		first := FirstFY(e)
		current, _ := CurrentFY(e, asOf)
		closed, _ := LastClosedFY(e, asOf)
		row := []string{
			e.ID, e.Name, string(e.Kind), e.Registration, e.IncorporatedOn.String(),
			first.Start.String(), first.End.String(), current.Label(), closed.Label(),
			yesNo(e.SmallCompany), yesNo(e.ExtendFirstFY), strconv.Itoa(e.DINHolders),
			yesNo(e.MSMESuppliers), e.AuditorAppointedOn.String(), e.Contact, e.Notes,
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// WriteCalendarICS writes the pending obligations as an iCalendar file of
// all-day events, so the practice's own calendar carries the deadlines. Each
// event gets a reminder the configured number of days ahead.
//
// It is written by hand rather than with a library: an .ics file for all-day
// events is a dozen lines of text, and the tool has no dependencies.
func WriteCalendarICS(w io.Writer, items []Item, remindDays int) error {
	if remindDays < 0 {
		remindDays = 0
	}
	lines := []string{
		"BEGIN:VCALENDAR",
		"VERSION:2.0",
		"PRODID:-//Open MSME//ROC MCA Annual Compliance Calendar//EN",
		"CALSCALE:GREGORIAN",
		"METHOD:PUBLISH",
	}
	for _, it := range items {
		if !it.Dated || !isPending(it.State) {
			continue
		}
		start := it.DueOn.Time().Format("20060102")
		// DTEND of an all-day event is exclusive, so it is the following day.
		end := AddDays(it.DueOn, 1).Time().Format("20060102")
		summary := fmt.Sprintf("%s · %s (%s)", it.Form, it.EntityName, it.PeriodLabel)
		description := fmt.Sprintf("%s. Due: %s. %s Rule: %s. Prepared by the Open MSME ROC/MCA annual compliance calendar; confirm against current rules before relying on it.",
			it.FormName, it.DueOn.Long(), it.DueNote, it.Rule)
		lines = append(lines,
			"BEGIN:VEVENT",
			"UID:"+icsText(fmt.Sprintf("%s-%s-%s@openmsme.local", it.Entity, normaliseCode(string(it.Form)), it.Period)),
			"DTSTART;VALUE=DATE:"+start,
			"DTEND;VALUE=DATE:"+end,
			"SUMMARY:"+icsText(summary),
			"DESCRIPTION:"+icsText(description),
			"TRANSP:TRANSPARENT",
		)
		if remindDays > 0 {
			lines = append(lines,
				"BEGIN:VALARM",
				"ACTION:DISPLAY",
				"DESCRIPTION:"+icsText(summary),
				fmt.Sprintf("TRIGGER:-P%dD", remindDays),
				"END:VALARM",
			)
		}
		lines = append(lines, "END:VEVENT")
	}
	lines = append(lines, "END:VCALENDAR")
	for _, line := range lines {
		if _, err := io.WriteString(w, line+"\r\n"); err != nil {
			return err
		}
	}
	return nil
}

// icsText escapes the characters iCalendar treats as structure. A client's
// name can contain a comma and a note can contain a newline, and either will
// corrupt the file if it goes through raw.
func icsText(raw string) string {
	out := make([]rune, 0, len(raw))
	for _, r := range raw {
		switch r {
		case '\\', ';', ',':
			out = append(out, '\\', r)
		case '\n':
			out = append(out, '\\', 'n')
		case '\r':
			// A carriage return is structure in an .ics file; drop it and let
			// the newline beside it carry the break.
		default:
			out = append(out, r)
		}
	}
	return string(out)
}
