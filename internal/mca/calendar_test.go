package mca

import (
	"strings"
	"testing"
)

// fy2526 is the financial year every case below works in: 1 April 2025 to 31
// March 2026, the one whose filings fall due through 2026.
var fy2526 = FY{Start: MustParseDate("2025-04-01"), End: MustParseDate("2026-03-31")}

func build(e Entity, asOf string, filings ...Filing) Calendar {
	e.Normalise()
	index := map[FilingKey]Filing{}
	for _, f := range filings {
		f.Entity = e.ID
		index[f.Key()] = f
	}
	return BuildCalendar(e, fy2526, MustParseDate(asOf), DefaultTiers(), nil, index)
}

func find(t *testing.T, cal Calendar, form FormCode) Item {
	t.Helper()
	for _, it := range cal.Items {
		if it.Form == form {
			return it
		}
	}
	t.Fatalf("%s is not on the calendar; it holds %v", form, formsOn(cal))
	return Item{}
}

func absent(t *testing.T, cal Calendar, form FormCode) {
	t.Helper()
	for _, it := range cal.Items {
		if it.Form == form {
			t.Fatalf("%s should not be on this entity's calendar", form)
		}
	}
}

func formsOn(cal Calendar) []FormCode {
	var out []FormCode
	for _, it := range cal.Items {
		out = append(out, it.Form)
	}
	return out
}

func TestTheDatesForAnOrdinaryPrivateCompany(t *testing.T) {
	e := Entity{Name: "Acme Widgets Private Limited", Kind: KindPrivate,
		IncorporatedOn: MustParseDate("2019-06-01"), DINHolders: 2}
	cal := build(e, "2026-12-08")

	want := map[FormCode]string{
		// Six months from the 31 March close.
		FormAGM: "2026-09-30",
		// Thirty days from the last permissible meeting date.
		FormAOC4: "2026-10-29",
		// Sixty days from the same.
		FormMGT7: "2026-11-28",
		// Fixed dates in their own rules.
		FormDPT3:    "2026-06-30",
		FormDIR3KYC: "2026-09-30",
	}
	for form, due := range want {
		if got := find(t, cal, form).DueOn; got != MustParseDate(due) {
			t.Errorf("%s due %s, want %s", form, got, due)
		}
	}
	// Not a small company, so the full annual return and not the abridged one.
	absent(t, cal, FormMGT7A)
	// No auditor appointment recorded in the year, so no ADT-1.
	absent(t, cal, FormADT1)
	// No micro and small suppliers flagged, so no MSME-1.
	absent(t, cal, FormMSME1)
	// It is a company, not an LLP.
	absent(t, cal, FormLLP8)
	absent(t, cal, FormLLP11)

	// Date order, soonest first.
	for i := 1; i < len(cal.Items); i++ {
		if cal.Items[i].DueOn.Before(cal.Items[i-1].DueOn) {
			t.Fatalf("the calendar is out of order at %s", cal.Items[i].Form)
		}
	}
}

func TestHoldingTheMeetingLateMovesTwoDeadlinesWithIt(t *testing.T) {
	// This is the fact a list of fixed dates cannot give you: AOC-4 and MGT-7
	// both run from the meeting, so a meeting held on 15 August buys no time —
	// it costs it.
	e := Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01")}
	e.Normalise()

	held := build(e, "2026-12-08", Filing{Form: FormAGM, Period: "2025-26", Status: StatusFiled,
		On: MustParseDate("2026-08-15")})
	if got := find(t, held, FormAOC4).DueOn; got != MustParseDate("2026-09-13") {
		t.Errorf("AOC-4 after a 15 August meeting is due %s, want 2026-09-13", got)
	}
	if got := find(t, held, FormMGT7).DueOn; got != MustParseDate("2026-10-13") {
		t.Errorf("MGT-7 after a 15 August meeting is due %s, want 2026-10-13", got)
	}
	if note := find(t, held, FormAOC4).DueNote; note == "" || !strings.Contains(note, "15 August 2026") {
		t.Errorf("the note does not say which meeting the date came from: %q", note)
	}

	// With no meeting recorded the tool falls back to the last date it could
	// lawfully have been held, which is what s.92(4) directs, and says so.
	none := build(e, "2026-12-08")
	if got := find(t, none, FormAOC4).DueOn; got != MustParseDate("2026-10-29") {
		t.Errorf("with no meeting recorded AOC-4 is due %s, want 2026-10-29", got)
	}
	if note := find(t, none, FormMGT7).DueNote; !strings.Contains(note, "last date") {
		t.Errorf("the fallback is not explained: %q", note)
	}

	// A meeting marked pending is not a meeting held: the fallback stands.
	pending := build(e, "2026-12-08", Filing{Form: FormAGM, Period: "2025-26", Status: StatusPending,
		On: MustParseDate("2026-08-15")})
	if got := find(t, pending, FormAOC4).DueOn; got != MustParseDate("2026-10-29") {
		t.Errorf("a pending meeting moved the deadline to %s", got)
	}
}

func TestTheFirstYearGetsNineMonthsForTheMeeting(t *testing.T) {
	e := Entity{Name: "Fresh Co", Kind: KindPrivate, IncorporatedOn: MustParseDate("2025-06-01")}
	e.Normalise()
	first := FirstFY(e)
	cal := BuildCalendar(e, first, MustParseDate("2026-12-08"), DefaultTiers(), nil, nil)
	// Nine months from 31 March 2026 is 31 December 2026, not 30 September.
	if got := find(t, cal, FormAGM).DueOn; got != MustParseDate("2026-12-31") {
		t.Errorf("the first annual general meeting is due %s, want 2026-12-31", got)
	}
	if got := find(t, cal, FormAOC4).DueOn; got != MustParseDate("2027-01-29") {
		t.Errorf("AOC-4 for the first year is due %s, want 2027-01-29", got)
	}
	if got := find(t, cal, FormMGT7).DueOn; got != MustParseDate("2027-02-28") {
		t.Errorf("MGT-7 for the first year is due %s, want 2027-02-28", got)
	}
}

func TestAOnePersonCompanyHasNoMeetingButStillFiles(t *testing.T) {
	e := Entity{Name: "Solo OPC", Kind: KindOPC, IncorporatedOn: MustParseDate("2019-06-01"), DINHolders: 1}
	cal := build(e, "2026-12-08")

	absent(t, cal, FormAGM)
	absent(t, cal, FormMGT7)
	// 180 days from the close of the year.
	if got := find(t, cal, FormAOC4).DueOn; got != MustParseDate("2026-09-27") {
		t.Errorf("OPC AOC-4 is due %s, want 2026-09-27", got)
	}
	if note := find(t, cal, FormAOC4).DueNote; !strings.Contains(note, "no annual general meeting") {
		t.Errorf("the OPC basis is not explained: %q", note)
	}
	// The abridged annual return, measured from the date a meeting would have
	// had to be held by.
	mgt := find(t, cal, FormMGT7A)
	if mgt.DueOn != MustParseDate("2026-11-28") {
		t.Errorf("OPC MGT-7A is due %s, want 2026-11-28", mgt.DueOn)
	}
	if !strings.Contains(mgt.DueNote, "no meeting") {
		t.Errorf("the MGT-7A basis is not explained: %q", mgt.DueNote)
	}
}

func TestASmallCompanyFilesTheAbridgedReturn(t *testing.T) {
	e := Entity{Name: "Small Co", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01"), SmallCompany: true}
	cal := build(e, "2026-12-08")
	absent(t, cal, FormMGT7)
	if got := find(t, cal, FormMGT7A).DueOn; got != MustParseDate("2026-11-28") {
		t.Errorf("MGT-7A is due %s", got)
	}
	// And it still holds a meeting, unlike a One Person Company.
	find(t, cal, FormAGM)
}

func TestLLPDatesAndThatItOwesNoCompanyForms(t *testing.T) {
	e := Entity{Name: "Partners LLP", Kind: KindLLP, IncorporatedOn: MustParseDate("2019-06-01"), DINHolders: 2}
	cal := build(e, "2026-12-08")

	if got := find(t, cal, FormLLP11).DueOn; got != MustParseDate("2026-05-30") {
		t.Errorf("Form 11 is due %s, want 2026-05-30", got)
	}
	if got := find(t, cal, FormLLP8).DueOn; got != MustParseDate("2026-10-30") {
		t.Errorf("Form 8 is due %s, want 2026-10-30", got)
	}
	// Director KYC reaches a designated partner's number too.
	find(t, cal, FormDIR3KYC)
	for _, form := range []FormCode{FormAGM, FormAOC4, FormMGT7, FormMGT7A, FormDPT3, FormADT1, FormMSME1} {
		absent(t, cal, form)
	}
}

func TestADT1AppearsOnlyInTheYearTheAuditorWasAppointed(t *testing.T) {
	e := Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01"),
		AuditorAppointedOn: MustParseDate("2025-09-30")}
	inYear := build(e, "2026-12-08")
	adt := find(t, inYear, FormADT1)
	// Fifteen days from the meeting, counting the day of the meeting.
	if adt.DueOn != MustParseDate("2025-10-14") {
		t.Errorf("ADT-1 is due %s, want 2025-10-14", adt.DueOn)
	}

	// An appointment in a different year does not put ADT-1 on this year's
	// calendar: an auditor appointed for a term is notified once.
	other := e
	other.AuditorAppointedOn = MustParseDate("2023-09-30")
	absent(t, build(other, "2026-12-08"), FormADT1)
}

func TestMSME1IsOptInAndFollowsTheCalendarHalvesNotTheEntitysYear(t *testing.T) {
	// A company with no micro or small dues outstanding does not owe it.
	plain := Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01")}
	absent(t, build(plain, "2026-12-08"), FormMSME1)

	flagged := plain
	flagged.MSMESuppliers = true
	cal := build(flagged, "2026-12-08")
	var halves []string
	for _, it := range cal.Items {
		if it.Form == FormMSME1 {
			halves = append(halves, it.Period+"="+it.DueOn.String())
		}
	}
	if len(halves) != 2 {
		t.Fatalf("an ordinary year has two halves, got %v", halves)
	}
	if halves[0] != "H1-2025=2025-10-31" || halves[1] != "H2-2025=2026-04-30" {
		t.Errorf("the halves are %v, want H1-2025 due 31 October 2025 and H2-2025 due 30 April 2026", halves)
	}

	// A long first financial year overlaps three fixed halves, not two. This
	// is the case a tool that halved the entity's own year would get wrong.
	jan := Entity{Name: "January Co", Kind: KindPrivate, IncorporatedOn: MustParseDate("2026-01-20"), MSMESuppliers: true}
	jan.Normalise()
	longCal := BuildCalendar(jan, FirstFY(jan), MustParseDate("2026-12-08"), DefaultTiers(), nil, nil)
	var longHalves []string
	for _, it := range longCal.Items {
		if it.Form == FormMSME1 {
			longHalves = append(longHalves, it.Period)
		}
	}
	if len(longHalves) != 3 {
		t.Errorf("a fourteen-month first year overlaps %v, want three halves", longHalves)
	}
}

func TestTheStateOfARowOnTheDayItIsDueAndTheDayAfter(t *testing.T) {
	e := Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01")}
	// AOC-4 for 2025-26 with no meeting recorded is due 29 October 2026.
	cases := []struct {
		asOf     string
		want     State
		wantLeft int
	}{
		{"2026-10-29", StateUrgent, 0},   // the due date itself is still in time
		{"2026-10-30", StateOverdue, -1}, // the day after it is not
		{"2026-10-25", StateUrgent, 4},
		{"2026-10-10", StateWarn, 19},
		{"2026-09-15", StateNotice, 44},
		{"2026-05-01", StateUpcoming, 181},
	}
	for _, c := range cases {
		item := find(t, build(e, c.asOf), FormAOC4)
		if item.State != c.want || item.DaysLeft != c.wantLeft {
			t.Errorf("on %s AOC-4 is %s with %d days left, want %s with %d",
				c.asOf, item.State, item.DaysLeft, c.want, c.wantLeft)
		}
	}
}

func TestFilingOnTimeAndFilingLate(t *testing.T) {
	e := Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01")}

	onTime := build(e, "2026-12-08", Filing{Form: FormAOC4, Period: "2025-26", Status: StatusFiled,
		On: MustParseDate("2026-10-29"), SRN: "X12345678"})
	item := find(t, onTime, FormAOC4)
	if item.State != StateFiled {
		t.Errorf("filed on the due date is %s, want filed", item.State)
	}
	if item.Exposure.Amount != 0 {
		t.Errorf("filing on the due date cost %s", item.Exposure.Amount)
	}
	if item.SRN != "X12345678" {
		t.Errorf("the service request number was lost: %q", item.SRN)
	}

	late := build(e, "2026-12-08", Filing{Form: FormAOC4, Period: "2025-26", Status: StatusFiled,
		On: MustParseDate("2026-11-28")})
	item = find(t, late, FormAOC4)
	if item.State != StateFiledLate {
		t.Errorf("filed a month late is %s", item.State)
	}
	// 29 October to 28 November is thirty days, at ₹100 a day.
	if item.Exposure.DaysLate != 30 {
		t.Errorf("days late = %d, want 30", item.Exposure.DaysLate)
	}
	if item.Exposure.Amount != FromRupees(3000) {
		t.Errorf("the additional fee came out at %s, want 3,000.00", item.Exposure.Amount)
	}
	// Already filed, so it stops growing.
	if item.Exposure.Tomorrow != item.Exposure.Amount {
		t.Errorf("a filed form's exposure still grows: %s then %s", item.Exposure.Amount, item.Exposure.Tomorrow)
	}
}

func TestExposureGrowsEveryDayAndTomorrowIsShown(t *testing.T) {
	e := Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01")}
	// Forty days past the 29 October 2026 AOC-4 date.
	item := find(t, build(e, "2026-12-08"), FormAOC4)
	if item.Exposure.DaysLate != 40 {
		t.Fatalf("days late = %d, want 40", item.Exposure.DaysLate)
	}
	if item.Exposure.Amount != FromRupees(4000) {
		t.Errorf("exposure = %s, want 4,000.00", item.Exposure.Amount)
	}
	if item.Exposure.Tomorrow != FromRupees(4100) {
		t.Errorf("tomorrow = %s, want 4,100.00", item.Exposure.Tomorrow)
	}
	if !item.Exposure.Priced {
		t.Error("a daily fee should be priced")
	}
}

func TestDirectorKYCIsPricedPerPersonAndDoesNotGrow(t *testing.T) {
	e := Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01"), DINHolders: 3}
	item := find(t, build(e, "2026-12-08"), FormDIR3KYC)
	if item.State != StateOverdue {
		t.Fatalf("DIR-3 KYC for 2025-26 is %s on 8 December 2026", item.State)
	}
	if item.Exposure.Persons != 3 || item.Exposure.Amount != FromRupees(15000) {
		t.Errorf("exposure = %s for %d people, want 15,000.00 for 3", item.Exposure.Amount, item.Exposure.Persons)
	}
	// A flat fee on reactivation does not grow with the delay.
	if item.Exposure.Tomorrow != item.Exposure.Amount {
		t.Errorf("a per-person fee grew overnight: %s then %s", item.Exposure.Amount, item.Exposure.Tomorrow)
	}
	// Nobody holding a number means nothing to file.
	none := e
	none.DINHolders = 0
	absent(t, build(none, "2026-12-08"), FormDIR3KYC)
}

func TestTheToolRefusesToPriceAFeeItCannotStandBehind(t *testing.T) {
	// DPT-3, ADT-1 and MSME-1 attract a multiple of a normal fee that itself
	// depends on authorised capital. Guessing would be worse than silence, so
	// the row is tracked, marked unpriced, and excluded from the total.
	e := Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01"),
		MSMESuppliers: true, AuditorAppointedOn: MustParseDate("2025-09-30")}
	cal := build(e, "2026-12-08")
	for _, form := range []FormCode{FormDPT3, FormADT1, FormMSME1} {
		item := find(t, cal, form)
		if item.State != StateOverdue {
			t.Fatalf("%s should be overdue here, it is %s", form, item.State)
		}
		if item.Exposure.Priced {
			t.Errorf("%s was priced; its fee is a slab the tool does not model", form)
		}
		if item.Exposure.Amount != 0 {
			t.Errorf("%s contributed %s to the total", form, item.Exposure.Amount)
		}
		if item.Exposure.Note == "" {
			t.Errorf("%s is unpriced with no explanation", form)
		}
	}
	// The AGM is not a filing at all, so no additional fee attaches to it.
	agm := find(t, cal, FormAGM)
	if agm.Exposure.Priced || agm.Exposure.Amount != 0 {
		t.Errorf("the meeting was priced at %s", agm.Exposure.Amount)
	}
	if cal.Unpriced < 4 {
		t.Errorf("the calendar reports %d unpriced late rows, want at least four", cal.Unpriced)
	}
	// The priced total is exactly the rows the tool stands behind.
	if cal.Exposure != find(t, cal, FormAOC4).Exposure.Amount+find(t, cal, FormMGT7).Exposure.Amount {
		t.Errorf("the total %s is not the sum of the priced rows", cal.Exposure)
	}
}

func TestTheUsersOwnRateIsUsed(t *testing.T) {
	e := Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01")}
	e.Normalise()
	rates := map[FormCode]Paise{FormAOC4: FromRupees(250)}
	cal := BuildCalendar(e, fy2526, MustParseDate("2026-12-08"), DefaultTiers(), rates, nil)
	item := find(t, cal, FormAOC4)
	if item.Exposure.Rate != FromRupees(250) {
		t.Errorf("rate = %s, want the override of 250.00", item.Exposure.Rate)
	}
	if item.Exposure.Amount != FromRupees(10000) {
		t.Errorf("40 days at 250 = %s, want 10,000.00", item.Exposure.Amount)
	}
	// A form the user did not override keeps the shipped default, so a later
	// correction to it still reaches them.
	if find(t, cal, FormMGT7).Exposure.Rate != FromRupees(DefaultDailyAdditionalFeeRupees) {
		t.Error("an untouched form lost its default rate")
	}
}

func TestNotApplicableIsRecordedAndKeptOutOfTheExposure(t *testing.T) {
	e := Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01")}
	cal := build(e, "2026-12-08", Filing{Form: FormDPT3, Period: "2025-26",
		Status: StatusNotApplicable, Reason: "No deposits and no exempted receipts in the year"})
	item := find(t, cal, FormDPT3)
	if item.State != StateNA {
		t.Errorf("state = %s, want not-applicable", item.State)
	}
	if item.Reason == "" {
		t.Error("the reason was not kept; in a year nobody will remember")
	}
	if item.Exposure.Amount != 0 {
		t.Errorf("a not-applicable row carries %s of exposure", item.Exposure.Amount)
	}
}

func TestChecklistTicksAreCountedAndCarried(t *testing.T) {
	e := Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2019-06-01")}
	cal := build(e, "2026-12-08", Filing{Form: FormAOC4, Period: "2025-26", Status: StatusPending,
		Done: []bool{true, true, false}})
	item := find(t, cal, FormAOC4)
	if item.Of < 5 {
		t.Fatalf("AOC-4 carries %d checklist lines, want a real list", item.Of)
	}
	if item.Ready != 2 {
		t.Errorf("ready = %d of %d, want 2", item.Ready, item.Of)
	}
	if !item.Checklist[0].Done || !item.Checklist[1].Done || item.Checklist[2].Done {
		t.Error("the ticks did not land on the right lines")
	}
	if item.Checklist[0].Text == "" {
		t.Error("a checklist line has no text")
	}
	// Every form carries a checklist: an empty one would make the tab useless.
	for _, form := range AllForms() {
		if len(form.Checklist) == 0 {
			t.Errorf("%s has no document checklist", form.Code)
		}
		if form.Rule == "" {
			t.Errorf("%s is listed with no citation", form.Code)
		}
	}
}

func TestTiersNormaliseIntoOrder(t *testing.T) {
	got := Tiers{NoticeDays: 7, WarnDays: 30, UrgentDays: 60}.Normalise()
	if got != (Tiers{NoticeDays: 60, WarnDays: 30, UrgentDays: 7}) {
		t.Errorf("tiers typed backwards normalised to %+v", got)
	}
	got = Tiers{NoticeDays: -5, WarnDays: MaxTierDays * 2, UrgentDays: 7}.Normalise()
	if got.NoticeDays != MaxTierDays || got.UrgentDays != 0 {
		t.Errorf("out-of-range tiers normalised to %+v", got)
	}
	if err := (Tiers{NoticeDays: -1}).Validate(); err == nil {
		t.Error("a negative tier was accepted from the form")
	}
	if err := (Tiers{NoticeDays: MaxTierDays + 1}).Validate(); err == nil {
		t.Error("an absurd tier was accepted from the form")
	}
	if err := DefaultTiers().Validate(); err != nil {
		t.Errorf("the defaults do not validate: %v", err)
	}
}

func TestParseFormCodeAndStatus(t *testing.T) {
	for raw, want := range map[string]FormCode{
		"AOC-4": FormAOC4, "aoc4": FormAOC4, "aoc 4": FormAOC4,
		"MGT-7": FormMGT7, "mgt7a": FormMGT7A,
		"dir-3 kyc": FormDIR3KYC, "DIR3KYC": FormDIR3KYC,
		"LLP Form 8": FormLLP8, "form 8": FormLLP8, "form11": FormLLP11,
		"AGM": FormAGM,
	} {
		got, err := ParseFormCode(raw)
		if err != nil || got != want {
			t.Errorf("ParseFormCode(%q) = %q, %v", raw, got, err)
		}
	}
	for _, bad := range []string{"", "INC-20A", "DIR-12", "nonsense"} {
		if _, err := ParseFormCode(bad); err == nil {
			t.Errorf("ParseFormCode(%q) was accepted; it is not in the catalog", bad)
		}
	}
	for raw, want := range map[string]Status{
		"": StatusPending, "pending": StatusPending, "filed": StatusFiled, "NA": StatusNotApplicable,
		"not-applicable": StatusNotApplicable,
	} {
		got, err := ParseStatus(raw)
		if err != nil || got != want {
			t.Errorf("ParseStatus(%q) = %q, %v", raw, got, err)
		}
	}
	if _, err := ParseStatus("maybe"); err == nil {
		t.Error("a status this tool does not know was accepted")
	}
}

func TestBuildCalendarOnNothingReturnsAnEmptyCalendarNotAPanic(t *testing.T) {
	cal := BuildCalendar(Entity{}, FY{}, Date{}, DefaultTiers(), nil, nil)
	if len(cal.Items) != 0 {
		t.Errorf("an empty entity produced %d items", len(cal.Items))
	}
	// Items is a slice and not nil, so the JSON is [] and the interface does
	// not have to special-case null.
	if cal.Items == nil {
		t.Error("Items is nil; it encodes as null rather than []")
	}
}
