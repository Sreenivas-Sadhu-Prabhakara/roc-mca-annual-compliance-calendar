package mca

import (
	"encoding/json"
	"strings"
	"testing"
)

func seeded(t *testing.T) *Register {
	t.Helper()
	r := New()
	for _, e := range []Entity{
		{Name: "Acme Widgets Private Limited", Kind: KindPrivate, Registration: "U12345KA2019PTC000001",
			IncorporatedOn: MustParseDate("2019-06-01"), DINHolders: 2},
		{Name: "Solo Ventures (OPC) Private Limited", Kind: KindOPC,
			IncorporatedOn: MustParseDate("2021-08-15"), DINHolders: 1},
		{Name: "Beta Partners LLP", Kind: KindLLP, Registration: "AAB-1234",
			IncorporatedOn: MustParseDate("2020-04-10"), DINHolders: 2},
	} {
		if _, err := r.PutEntity(e); err != nil {
			t.Fatalf("seeding %s: %v", e.Name, err)
		}
	}
	return r
}

func TestPutEntityAddsEditsAndKeepsTwoClientsOfTheSameNameApart(t *testing.T) {
	r := New()
	first, err := r.PutEntity(Entity{Name: "Shree Traders Private Limited", Kind: KindPrivate,
		IncorporatedOn: MustParseDate("2020-04-01")})
	if err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	if first.ID != "shree-traders-private-limited" {
		t.Errorf("id = %q", first.ID)
	}

	// A second client of the same name is a different client, not an edit of
	// the first. Overwriting would lose somebody's filing history.
	second, err := r.PutEntity(Entity{Name: "Shree Traders Private Limited", Kind: KindPrivate,
		IncorporatedOn: MustParseDate("2022-07-01")})
	if err != nil {
		t.Fatalf("the second namesake was refused: %v", err)
	}
	if second.ID == first.ID {
		t.Fatalf("both namesakes took the id %q", second.ID)
	}
	if len(r.Entities) != 2 {
		t.Fatalf("the register holds %d entities", len(r.Entities))
	}

	// An edit carries the id and does replace.
	edit := first
	edit.SmallCompany = true
	edit.Contact = "Lata, accounts"
	if _, err := r.PutEntity(edit); err != nil {
		t.Fatalf("editing: %v", err)
	}
	if len(r.Entities) != 2 {
		t.Errorf("an edit added a third entity")
	}
	back, _ := r.FindEntity(first.ID)
	if !back.SmallCompany || back.Contact != "Lata, accounts" {
		t.Errorf("the edit did not land: %+v", back)
	}

	// An edit naming an id that is not there is a mistake, not a new client.
	if _, err := r.PutEntity(Entity{ID: "does-not-exist", Name: "Ghost Ltd", Kind: KindPrivate,
		IncorporatedOn: MustParseDate("2020-04-01")}); err == nil {
		t.Error("an edit to a missing entity was accepted")
	}
}

func TestRemovingAnEntityTakesItsFilingsWithIt(t *testing.T) {
	r := seeded(t)
	acme, _ := r.FindEntity("acme-widgets-private-limited")
	if _, err := r.PutFiling(Filing{Entity: acme.ID, Form: FormAOC4, Period: "2025-26",
		Status: StatusFiled, On: MustParseDate("2026-10-20"), SRN: "X1"}); err != nil {
		t.Fatalf("PutFiling: %v", err)
	}
	if len(r.Filings) != 1 {
		t.Fatalf("the filing was not recorded")
	}
	if !r.RemoveEntity(acme.ID) {
		t.Fatal("RemoveEntity reported nothing removed")
	}
	// Left behind, the filing would reappear under a later client that
	// happened to take the same id.
	if len(r.Filings) != 0 {
		t.Errorf("%d filings outlived their entity", len(r.Filings))
	}
	if r.RemoveEntity(acme.ID) {
		t.Error("removing it twice reported success")
	}
}

func TestPutFilingValidatesWhatWouldMisleadSomebodyLater(t *testing.T) {
	r := seeded(t)
	acme := "acme-widgets-private-limited"
	llp := "beta-partners-llp"

	if _, err := r.PutFiling(Filing{Entity: "nobody", Form: FormAOC4, Period: "2025-26"}); err == nil {
		t.Error("a filing against an entity not on the register was accepted")
	}
	if _, err := r.PutFiling(Filing{Entity: acme, Form: "INC-20A", Period: "2025-26"}); err == nil {
		t.Error("a form outside the catalog was accepted")
	}
	// An LLP does not file AOC-4, and a tool that accepts it will report it
	// as outstanding forever.
	if _, err := r.PutFiling(Filing{Entity: llp, Form: FormAOC4, Period: "2025-26"}); err == nil {
		t.Error("AOC-4 was accepted against an LLP")
	}
	if _, err := r.PutFiling(Filing{Entity: acme, Form: FormAOC4}); err == nil {
		t.Error("a filing with no period was accepted")
	}
	// "Filed" with no date cannot be tested for lateness, so it is refused.
	if _, err := r.PutFiling(Filing{Entity: acme, Form: FormAOC4, Period: "2025-26", Status: StatusFiled}); err == nil {
		t.Error("filed with no date was accepted")
	}
	// A date before the company existed is a typo.
	if _, err := r.PutFiling(Filing{Entity: acme, Form: FormAOC4, Period: "2025-26",
		Status: StatusFiled, On: MustParseDate("2015-01-01")}); err == nil {
		t.Error("a filing dated before incorporation was accepted")
	}
	// Not applicable without a reason is the row nobody can explain next year.
	if _, err := r.PutFiling(Filing{Entity: acme, Form: FormDPT3, Period: "2025-26",
		Status: StatusNotApplicable}); err == nil {
		t.Error("not-applicable with no reason was accepted")
	}
	// Pending drops a date and a service request number that cannot belong to
	// a form that has not been filed.
	saved, err := r.PutFiling(Filing{Entity: acme, Form: FormAOC4, Period: "2025-26",
		Status: StatusPending, On: MustParseDate("2026-10-20"), SRN: "X1"})
	if err != nil {
		t.Fatalf("PutFiling: %v", err)
	}
	if !saved.On.Zero() || saved.SRN != "" {
		t.Errorf("a pending filing kept %s / %q", saved.On, saved.SRN)
	}
}

func TestMarkingAFormFiledKeepsTheChecklistAlreadyTicked(t *testing.T) {
	r := seeded(t)
	acme := "acme-widgets-private-limited"
	key := FilingKey{Entity: acme, Form: FormAOC4, Period: "2025-26"}
	if err := r.SetChecklistItem(key, 0, true); err != nil {
		t.Fatalf("SetChecklistItem: %v", err)
	}
	if err := r.SetChecklistItem(key, 2, true); err != nil {
		t.Fatalf("SetChecklistItem: %v", err)
	}
	// Ticking creates the pending filing to hang the ticks on: gathering the
	// papers starts long before the form goes in.
	filing, ok := r.FindFiling(key)
	if !ok || filing.Status != StatusPending {
		t.Fatalf("the ticks did not create a pending filing: %+v", filing)
	}
	if !filing.Done[0] || filing.Done[1] || !filing.Done[2] {
		t.Errorf("the ticks landed wrong: %v", filing.Done)
	}

	// Marking it filed from the board sends no checklist. Wiping the papers
	// list would lose a day's work.
	if _, err := r.PutFiling(Filing{Entity: acme, Form: FormAOC4, Period: "2025-26",
		Status: StatusFiled, On: MustParseDate("2026-10-20")}); err != nil {
		t.Fatalf("PutFiling: %v", err)
	}
	filing, _ = r.FindFiling(key)
	if !filing.Done[0] || !filing.Done[2] {
		t.Errorf("the checklist was wiped by marking the form filed: %v", filing.Done)
	}

	// Out of range is refused rather than silently growing the list.
	if err := r.SetChecklistItem(key, 99, true); err == nil {
		t.Error("a checklist line that does not exist was accepted")
	}
	if err := r.SetChecklistItem(FilingKey{Entity: acme, Form: FormAOC4}, 0, true); err == nil {
		t.Error("a checklist with no period was accepted")
	}
}

func TestRemoveFilingPutsTheObligationBackToPending(t *testing.T) {
	r := seeded(t)
	key := FilingKey{Entity: "acme-widgets-private-limited", Form: FormAOC4, Period: "2025-26"}
	if _, err := r.PutFiling(Filing{Entity: key.Entity, Form: key.Form, Period: key.Period,
		Status: StatusFiled, On: MustParseDate("2026-10-20")}); err != nil {
		t.Fatalf("PutFiling: %v", err)
	}
	if !r.RemoveFiling(key) {
		t.Fatal("RemoveFiling reported nothing removed")
	}
	cal, err := r.Calendar(key.Entity, "2025-26", MustParseDate("2026-12-08"))
	if err != nil {
		t.Fatalf("Calendar: %v", err)
	}
	if find(t, cal, FormAOC4).State != StateOverdue {
		t.Error("clearing the record did not put the obligation back")
	}
	if r.RemoveFiling(key) {
		t.Error("removing it twice reported success")
	}
}

func TestCalendarDefaultsToTheYearWhoseFilingsAreInHand(t *testing.T) {
	r := seeded(t)
	// In December 2026 the work on the table is the year that closed on 31
	// March 2026, not the one in progress.
	cal, err := r.Calendar("acme-widgets-private-limited", "", MustParseDate("2026-12-08"))
	if err != nil {
		t.Fatalf("Calendar: %v", err)
	}
	if cal.FYLabel != "2025-26" {
		t.Errorf("the default year is %q, want 2025-26", cal.FYLabel)
	}
	if _, err := r.Calendar("nobody", "", MustParseDate("2026-12-08")); err == nil {
		t.Error("a calendar for an entity not on the register was produced")
	}
	if _, err := r.Calendar("acme-widgets-private-limited", "1999-00", MustParseDate("2026-12-08")); err == nil {
		t.Error("a year the entity never had was accepted")
	}
}

func TestFYLabelsAreOfferedNewestFirst(t *testing.T) {
	r := seeded(t)
	acme, _ := r.FindEntity("acme-widgets-private-limited")
	labels := r.FYLabels(acme, MustParseDate("2026-12-08"))
	if len(labels) < 7 {
		t.Fatalf("a company incorporated in 2019 has %d years by 2026: %v", len(labels), labels)
	}
	if labels[0] != "2026-27" || labels[len(labels)-1] != "2019-20" {
		t.Errorf("labels run %v", labels)
	}
}

func TestThePortfolioPutsTheWorstClientFirstAndTotalsTheExposure(t *testing.T) {
	r := seeded(t)
	asOf := MustParseDate("2026-12-08")

	// The practice-wide board carries the years behind as well as the one in
	// hand, which is the point of it — a client taken on with four years of
	// filings missing shows all four. Bring one client up to date across every
	// year it has, so it is the least bad of the three.
	acme := "acme-widgets-private-limited"
	acmeEntity, _ := r.FindEntity(acme)
	for _, fy := range r.FYLabels(acmeEntity, asOf) {
		cal, err := r.Calendar(acme, fy, asOf)
		if err != nil {
			t.Fatalf("Calendar %s: %v", fy, err)
		}
		for _, item := range cal.Items {
			f := Filing{Entity: acme, Form: item.Form, Period: item.Period}
			if item.Form == FormDPT3 {
				f.Status, f.Reason = StatusNotApplicable, "No deposits and no exempted receipts"
			} else if item.Dated {
				f.Status, f.On = StatusFiled, item.DueOn
			} else {
				continue
			}
			if _, err := r.PutFiling(f); err != nil {
				t.Fatalf("PutFiling %s %s: %v", item.Form, item.Period, err)
			}
		}
	}

	p := r.BuildPortfolio(asOf)
	if len(p.Rows) != 3 {
		t.Fatalf("the portfolio holds %d rows", len(p.Rows))
	}
	// The client with everything filed must not be first.
	if p.Rows[0].Entity == acme {
		t.Errorf("the up-to-date client sorted first: %+v", p.Rows[0])
	}
	var acmeRow PortfolioRow
	for _, row := range p.Rows {
		if row.Entity == acme {
			acmeRow = row
		}
	}
	if acmeRow.Counts.Overdue != 0 {
		t.Errorf("the up-to-date client has %d overdue: %+v", acmeRow.Counts.Overdue, acmeRow.Counts)
	}
	if acmeRow.Exposure != 0 {
		t.Errorf("everything filed on its due date cost %s", acmeRow.Exposure)
	}
	if acmeRow.Counts.Filed < 4 {
		t.Errorf("its filings were not counted: %+v", acmeRow.Counts)
	}
	if acmeRow.Counts.NA == 0 {
		t.Errorf("the not-applicable rows were not counted: %+v", acmeRow.Counts)
	}

	// The practice total is the sum of the rows, and the daily growth is the
	// sum of the daily rates still running.
	var sum, perDay Paise
	for _, row := range p.Rows {
		sum += row.Exposure
		perDay += row.PerDay
	}
	if p.Exposure != sum {
		t.Errorf("the practice total %s is not the sum of the rows %s", p.Exposure, sum)
	}
	if p.PerDay != perDay {
		t.Errorf("the daily growth %s is not the sum of the rows", p.PerDay)
	}
	if p.PerDay == 0 {
		t.Error("with two clients behind on daily-fee forms the exposure should be growing")
	}
	if p.Counts.Overdue == 0 {
		t.Error("nothing is overdue across a register with two untouched clients")
	}

	// Every row's next pending obligation is in the future or overdue, never
	// the empty date while something is still pending.
	for _, row := range p.Rows {
		pending := row.Counts.Overdue + row.Counts.Urgent + row.Counts.Warn + row.Counts.Notice + row.Counts.Upcoming
		if pending > 0 && row.NextDue.Zero() {
			t.Errorf("%s has %d pending but no next date", row.Name, pending)
		}
	}
}

func TestTheAgendaCarriesOverdueWorkHoweverOldAndLooksAheadNoFurtherThanAsked(t *testing.T) {
	r := seeded(t)
	asOf := MustParseDate("2026-12-08")

	short := r.Agenda(asOf, 0)
	if len(short) == 0 {
		t.Fatal("the agenda is empty with three untouched clients")
	}
	for _, item := range short {
		if item.State != StateOverdue && item.DueOn.After(asOf) {
			t.Errorf("%s %s is due %s, past a nought-day horizon", item.EntityName, item.Form, item.DueOn)
		}
	}
	// Overdue work from a year ago is still on it, because that is the work
	// costing money.
	var oldest Date
	for _, item := range short {
		if oldest.Zero() || item.DueOn.Before(oldest) {
			oldest = item.DueOn
		}
	}
	if DaysBetween(oldest, asOf) < 180 {
		t.Errorf("the oldest overdue item is only %d days old", DaysBetween(oldest, asOf))
	}

	long := r.Agenda(asOf, 400)
	if len(long) <= len(short) {
		t.Errorf("a longer horizon returned %d items against %d", len(long), len(short))
	}
	// Date order, and nothing already filed.
	for i, item := range long {
		if !isPending(item.State) {
			t.Errorf("%s is on the agenda in state %s", item.Form, item.State)
		}
		if i > 0 && item.DueOn.Before(long[i-1].DueOn) {
			t.Error("the agenda is out of date order")
		}
	}
	// A negative horizon is treated as none rather than producing nothing at
	// all or panicking.
	if len(r.Agenda(asOf, -5)) != len(short) {
		t.Error("a negative horizon behaved differently from nought")
	}
}

func TestNormaliseRepairsAHandEditedFile(t *testing.T) {
	raw := `{
	  "tiers": {"noticeDays": 7, "warnDays": 30, "urgentDays": 60},
	  "rates": {"AOC-4": 25000, "NOT-A-FORM": 100, "MGT-7": -5},
	  "entities": [
	    {"name": "  Acme Widgets Private Limited  ", "kind": "Pvt Ltd", "incorporatedOn": "2019-06-01", "dinHolders": -3},
	    {"id": "acme-widgets-private-limited", "name": "A duplicate", "kind": "private", "incorporatedOn": "2020-01-01"}
	  ],
	  "filings": [
	    {"entity": "acme-widgets-private-limited", "form": "AOC-4", "period": "2025-26", "status": "FILED", "on": "2026-10-20"},
	    {"entity": "acme-widgets-private-limited", "form": "AOC-4", "period": "2025-26", "status": "pending"},
	    {"entity": "ghost-limited", "form": "AOC-4", "period": "2025-26", "status": "pending"},
	    {"entity": "acme-widgets-private-limited", "form": "INC-20A", "period": "2025-26", "status": "pending"}
	  ]
	}`
	r := New()
	if err := json.Unmarshal([]byte(raw), r); err != nil {
		t.Fatalf("a hand-edited file should load: %v", err)
	}
	r.Normalise()

	if r.Tiers != (Tiers{NoticeDays: 60, WarnDays: 30, UrgentDays: 7}) {
		t.Errorf("the tiers were not repaired: %+v", r.Tiers)
	}
	if _, ok := r.Rates["NOT-A-FORM"]; ok {
		t.Error("a rate for a form that does not exist survived")
	}
	if _, ok := r.Rates[FormMGT7]; ok {
		t.Error("a negative rate survived")
	}
	if r.Rates[FormAOC4] != FromRupees(250) {
		t.Errorf("the real override was lost: %v", r.Rates)
	}
	if len(r.Entities) != 1 {
		t.Fatalf("%d entities survived, want the duplicate id dropped", len(r.Entities))
	}
	if r.Entities[0].Name != "Acme Widgets Private Limited" {
		t.Errorf("the name was not trimmed: %q", r.Entities[0].Name)
	}
	if r.Entities[0].Kind != KindPrivate {
		t.Errorf("the kind was not read: %q", r.Entities[0].Kind)
	}
	if r.Entities[0].DINHolders != 0 {
		t.Errorf("a negative director count survived as %d", r.Entities[0].DINHolders)
	}
	if len(r.Filings) != 1 {
		t.Fatalf("%d filings survived, want one: %+v", len(r.Filings), r.Filings)
	}
	if r.Filings[0].Status != StatusFiled {
		t.Errorf("the surviving filing is %q; the first of a duplicate pair should win", r.Filings[0].Status)
	}
}

func TestNormaliseTrimsAChecklistWhoseFormHasChanged(t *testing.T) {
	// A saved filing can carry more ticks than the form now has lines, if the
	// catalog was shortened under it. Trim rather than refusing the file.
	r := New()
	if _, err := r.PutEntity(Entity{Name: "Acme", Kind: KindPrivate, IncorporatedOn: MustParseDate("2020-04-01")}); err != nil {
		t.Fatalf("PutEntity: %v", err)
	}
	form, _ := FormByCode(FormAOC4)
	r.Filings = append(r.Filings, Filing{Entity: "acme", Form: FormAOC4, Period: "2025-26",
		Status: StatusPending, Done: make([]bool, len(form.Checklist)+10)})
	r.Normalise()
	if len(r.Filings) != 1 {
		t.Fatalf("the filing was dropped")
	}
	if len(r.Filings[0].Done) != len(form.Checklist) {
		t.Errorf("the checklist is %d long against a form of %d", len(r.Filings[0].Done), len(form.Checklist))
	}
}

func TestEntitiesAreSortedByNameForAReadableRegister(t *testing.T) {
	r := New()
	for _, name := range []string{"Zeta Co", "alpha Co", "Mid Co"} {
		if _, err := r.PutEntity(Entity{Name: name, Kind: KindPrivate, IncorporatedOn: MustParseDate("2020-04-01")}); err != nil {
			t.Fatalf("PutEntity %s: %v", name, err)
		}
	}
	var names []string
	for _, e := range r.Entities {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "alpha Co,Mid Co,Zeta Co" {
		t.Errorf("the register is ordered %v; the sort must ignore case", names)
	}
}

func TestMaxEntitiesIsEnforced(t *testing.T) {
	r := New()
	for i := 0; i < MaxEntities; i++ {
		r.Entities = append(r.Entities, Entity{ID: slug(strings.Repeat("a", 1+i%5) + "-" + itoa(i)),
			Name: "Filler", Kind: KindPrivate, IncorporatedOn: MustParseDate("2020-04-01")})
	}
	if _, err := r.PutEntity(Entity{Name: "One Too Many", Kind: KindPrivate,
		IncorporatedOn: MustParseDate("2020-04-01")}); err == nil {
		t.Error("the register took more entities than its cap")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
