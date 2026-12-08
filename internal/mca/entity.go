package mca

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// EntityKind is what the entity is, which decides which forms it owes. These
// four cover what a small practice actually carries; a company limited by
// guarantee or a section 8 company files as a private or a public company
// depending on how it is set up, so it is entered as whichever it is.
type EntityKind string

const (
	KindPrivate EntityKind = "private"
	KindPublic  EntityKind = "public"
	KindOPC     EntityKind = "opc"
	KindLLP     EntityKind = "llp"
)

// Label is the kind in words.
func (k EntityKind) Label() string {
	switch k {
	case KindPrivate:
		return "Private limited company"
	case KindPublic:
		return "Public limited company"
	case KindOPC:
		return "One Person Company"
	case KindLLP:
		return "Limited liability partnership"
	}
	return string(k)
}

// IsCompany separates the three company kinds from an LLP, which is governed
// by a different Act and files different forms.
func (k EntityKind) IsCompany() bool {
	return k == KindPrivate || k == KindPublic || k == KindOPC
}

// AllKinds is the list the interface offers.
func AllKinds() []EntityKind { return []EntityKind{KindPrivate, KindPublic, KindOPC, KindLLP} }

// ParseEntityKind reads the kind from the interface or a CSV, and accepts the
// words a practitioner would type.
func ParseEntityKind(raw string) (EntityKind, error) {
	switch normaliseCode(raw) {
	case "private", "pvt", "pvtltd", "privatelimited", "privatecompany":
		return KindPrivate, nil
	case "public", "publicltd", "publiclimited", "publiccompany", "ltd":
		return KindPublic, nil
	case "opc", "onepersoncompany":
		return KindOPC, nil
	case "llp", "limitedliabilitypartnership":
		return KindLLP, nil
	case "":
		return "", fmt.Errorf("no entity kind was given")
	}
	return "", fmt.Errorf("%q is not one of: private, public, opc, llp", strings.TrimSpace(raw))
}

// Entity is one client on the register: a company or an LLP whose filings this
// practice keeps. The facts here are the only inputs the calendar needs — the
// kind, the date it was incorporated, and a handful of flags — because every
// due date follows from them and from the rules in forms.go.
type Entity struct {
	// ID is the stable key for the entity, derived from its name when it is
	// first added and never changed afterwards, so a rename does not orphan
	// the filings recorded against it.
	ID   string     `json:"id"`
	Name string     `json:"name"`
	Kind EntityKind `json:"kind"`
	// Registration is the CIN for a company or the LLPIN for an LLP. It is
	// free text: the tool records what is on the certificate and does not
	// validate the format, because the format has changed.
	Registration   string `json:"registration"`
	IncorporatedOn Date   `json:"incorporatedOn"`
	// SmallCompany decides MGT-7A against MGT-7. It is the user's call, not a
	// computation: the paid-up capital and turnover thresholds in s.2(85) have
	// been revised more than once and are not hard-coded here.
	SmallCompany bool `json:"smallCompany"`
	// ExtendFirstFY takes the option an LLP incorporated in the second half of
	// a financial year has, to run its first financial year through to the
	// following 31 March — LLP Act s.2(1)(l). It is an option, so the tool
	// asks rather than assuming. A company has no such option: the proviso to
	// s.2(41) extends a company's first financial year automatically and the
	// tool applies it.
	ExtendFirstFY bool `json:"extendFirstFY"`
	// DINHolders is how many people held a Director Identification Number (or
	// a DPIN, for an LLP) on the 31st of March. It drives the DIR-3 KYC
	// exposure, which is charged per person.
	DINHolders int `json:"dinHolders"`
	// MSMESuppliers marks an entity that has amounts outstanding to micro or
	// small enterprise suppliers past the payment period, which is what brings
	// the half-yearly MSME-1 return onto its calendar. Off by default: the
	// return is owed by a company that has such dues, not by every company.
	MSMESuppliers bool `json:"msmeSuppliers"`
	// AuditorAppointedOn is the date of the meeting at which an auditor was
	// appointed. ADT-1 appears on the calendar of the financial year that date
	// falls in, and in no other year, because an auditor appointed for a term
	// is notified once.
	AuditorAppointedOn Date `json:"auditorAppointedOn"`
	// Contact is who at the client sends the papers.
	Contact string `json:"contact"`
	Notes   string `json:"notes"`
}

// Normalise trims text, clamps the counts, and fills in the ID. It never
// rejects: a register loaded from a file somebody hand-edited should come up
// usable rather than refusing to open.
func (e *Entity) Normalise() {
	e.Name = clampText(e.Name)
	e.Registration = clampText(e.Registration)
	e.Contact = clampText(e.Contact)
	e.Notes = clampText(e.Notes)
	if e.Kind == "" {
		e.Kind = KindPrivate
	}
	if parsed, err := ParseEntityKind(string(e.Kind)); err == nil {
		e.Kind = parsed
	}
	if e.DINHolders < 0 {
		e.DINHolders = 0
	}
	if e.DINHolders > MaxDINHolders {
		e.DINHolders = MaxDINHolders
	}
	if !e.Kind.IsCompany() {
		// An LLP is not a small company and has no statutory auditor
		// appointment to notify on ADT-1.
		e.SmallCompany = false
		e.AuditorAppointedOn = Date{}
		e.MSMESuppliers = false
	}
	if e.Kind.IsCompany() {
		// The first-year extension is automatic for a company under the
		// proviso to s.2(41), so the flag has no meaning on one.
		e.ExtendFirstFY = false
	}
	if e.ID == "" {
		e.ID = slug(e.Name)
	}
	e.ID = slug(e.ID)
}

// Validate refuses an edit the user is making now, which is a different
// question from whether a loaded file is usable.
func (e Entity) Validate() error {
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("the entity needs a name")
	}
	if _, err := ParseEntityKind(string(e.Kind)); err != nil {
		return err
	}
	if e.IncorporatedOn.Zero() {
		return fmt.Errorf("%s needs its date of incorporation: every due date on the calendar is measured from the financial year, and the first financial year runs from that date", e.Name)
	}
	if e.IncorporatedOn.Year < EarliestYear || e.IncorporatedOn.Year > LatestYear {
		return fmt.Errorf("%s was not incorporated in %d", e.Name, e.IncorporatedOn.Year)
	}
	if e.DINHolders > MaxDINHolders {
		return fmt.Errorf("%d directors is more than this tool will track on one entity", e.DINHolders)
	}
	if !e.AuditorAppointedOn.Zero() && e.AuditorAppointedOn.Before(e.IncorporatedOn) {
		return fmt.Errorf("the auditor cannot have been appointed on %s, before %s existed", e.AuditorAppointedOn, e.Name)
	}
	if e.ID == "" {
		return fmt.Errorf("the entity needs an id")
	}
	return nil
}

// slug makes a stable key out of a name: lower case, words joined by hyphens.
func slug(raw string) string {
	var b strings.Builder
	lastHyphen := true // suppress a leading hyphen
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastHyphen = false
		default:
			if !lastHyphen {
				b.WriteRune('-')
				lastHyphen = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func clampText(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > MaxTextLen {
		return trimmed[:MaxTextLen]
	}
	return trimmed
}

// ---------- the financial year ----------

// FY is one financial year of one entity. It is not always 1 April to 31
// March: the first one runs from the date of incorporation, and may be longer
// than twelve months.
type FY struct {
	Start Date `json:"start"`
	End   Date `json:"end"`
	// First marks the entity's first financial year, which is what makes the
	// annual general meeting nine months rather than six.
	First bool `json:"first"`
}

// Label is how a practitioner writes the year: 2025-26.
func (f FY) Label() string {
	if f.End.Zero() {
		return ""
	}
	return fmt.Sprintf("%d-%02d", f.End.Year-1, f.End.Year%100)
}

// Zero reports an unset year.
func (f FY) Zero() bool { return f.Start.Zero() || f.End.Zero() }

// Months is the length of the year in whole months, which is how the interface
// shows that a first year is a long one.
func (f FY) Months() int {
	if f.Zero() {
		return 0
	}
	months := (f.End.Year-f.Start.Year)*12 + int(f.End.Month) - int(f.Start.Month)
	if f.End.Day >= f.Start.Day {
		months++
	}
	return months
}

// Contains reports whether a date falls inside the year, ends included.
func (f FY) Contains(d Date) bool {
	if f.Zero() || d.Zero() {
		return false
	}
	return !d.Before(f.Start) && !d.After(f.End)
}

// normalFYEnd is the 31 March that a date's ordinary financial year ends on.
func normalFYEnd(d Date) Date {
	year := d.Year
	if int(d.Month) >= FYStartMonth {
		year++
	}
	return NewDate(year, time.March, 31)
}

// FirstFY is the entity's first financial year, which starts on the day it was
// incorporated.
//
// For a company the proviso to s.2(41) applies automatically: incorporated on
// or after the 1st of January, the first financial statement is made up to the
// 31st of March of the following year. In practice that bites on a January,
// February or March incorporation, which would otherwise have a first year of
// under three months, and the tool extends exactly those.
//
// For an LLP s.2(1)(l) gives an option rather than a rule, for an LLP
// incorporated after the 30th of September — so October through March — and
// the tool applies it only where the user has ticked it on the entity.
func FirstFY(e Entity) FY {
	if e.IncorporatedOn.Zero() {
		return FY{}
	}
	start := e.IncorporatedOn
	end := normalFYEnd(start)
	month := int(start.Month)

	switch {
	case e.Kind.IsCompany() && month >= FirstFYExtendsFromJanuary && month < FYStartMonth:
		end = NewDate(end.Year+1, time.March, 31)
	case e.Kind == KindLLP && e.ExtendFirstFY && (month > FirstFYExtendsFromOctoberLLP || month < FYStartMonth):
		end = NewDate(end.Year+1, time.March, 31)
	}
	return FY{Start: start, End: end, First: true}
}

// FinancialYears lists every financial year of the entity from its first up to
// and including the one that contains asOf. A year that has not closed yet is
// included, because the work on it — the audit, the board meeting — starts
// before it does.
func FinancialYears(e Entity, asOf Date) []FY {
	first := FirstFY(e)
	if first.Zero() || asOf.Zero() {
		return nil
	}
	out := []FY{first}
	// Cap the run so a date typed as the year 2200 cannot generate centuries.
	for len(out) < LatestYear-EarliestYear {
		last := out[len(out)-1]
		if !last.End.Before(asOf) {
			break
		}
		start := AddDays(last.End, 1)
		out = append(out, FY{Start: start, End: normalFYEnd(start)})
	}
	return out
}

// FYByLabel finds one of the entity's financial years by its 2025-26 label.
// The label resolves whether or not the year has closed, so a practice can
// open next year's calendar in March and start collecting.
func FYByLabel(e Entity, label string) (FY, bool) {
	label = strings.TrimSpace(label)
	start, _, ok := strings.Cut(label, "-")
	if !ok {
		return FY{}, false
	}
	startYear, err := strconv.Atoi(start)
	if err != nil || startYear < EarliestYear || startYear >= LatestYear {
		return FY{}, false
	}
	// The year this label names ends on the following 31 March; generating up
	// to that date is enough to reach it and no further.
	for _, fy := range FinancialYears(e, NewDate(startYear+1, time.March, 31)) {
		if fy.Label() == label {
			return fy, true
		}
	}
	return FY{}, false
}

// CurrentFY is the financial year that contains the date, which is the one the
// interface opens on.
func CurrentFY(e Entity, asOf Date) (FY, bool) {
	for _, fy := range FinancialYears(e, asOf) {
		if fy.Contains(asOf) {
			return fy, true
		}
	}
	return FY{}, false
}

// LastClosedFY is the most recent financial year that has ended on or before
// the date. It is the year whose filings are actually due, which is what a
// compliance calendar is usually asked about: in July 2026 the audit everybody
// is chasing is the one for the year that closed on 31 March 2026.
func LastClosedFY(e Entity, asOf Date) (FY, bool) {
	years := FinancialYears(e, asOf)
	for i := len(years) - 1; i >= 0; i-- {
		if !years[i].End.After(asOf) {
			return years[i], true
		}
	}
	return FY{}, false
}
