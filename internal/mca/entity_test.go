package mca

import (
	"strings"
	"testing"
)

func mkEntity(kind EntityKind, incorporated string) Entity {
	e := Entity{Name: "Example " + string(kind), Kind: kind, IncorporatedOn: MustParseDate(incorporated)}
	e.Normalise()
	return e
}

func TestFirstFinancialYearOfACompany(t *testing.T) {
	cases := []struct {
		name               string
		incorporated       string
		wantStart, wantEnd string
		wantLabel          string
	}{
		{
			// The ordinary case: a company incorporated in the middle of a
			// year closes its first books on the following 31 March.
			name: "mid-year", incorporated: "2025-05-15",
			wantStart: "2025-05-15", wantEnd: "2026-03-31", wantLabel: "2025-26",
		},
		{
			// The proviso to s.2(41): incorporated in January, February or
			// March, the first financial statement is made up to the 31st of
			// March of the *following* year. That is a fourteen-month first
			// year and no annual filing at all for the stub.
			name: "January", incorporated: "2026-01-20",
			wantStart: "2026-01-20", wantEnd: "2027-03-31", wantLabel: "2026-27",
		},
		{
			name: "March", incorporated: "2026-03-28",
			wantStart: "2026-03-28", wantEnd: "2027-03-31", wantLabel: "2026-27",
		},
		{
			// December is outside the proviso, so the first year is a short
			// one of under four months.
			name: "December", incorporated: "2025-12-01",
			wantStart: "2025-12-01", wantEnd: "2026-03-31", wantLabel: "2025-26",
		},
		{
			// The first day of a financial year.
			name: "1 April", incorporated: "2025-04-01",
			wantStart: "2025-04-01", wantEnd: "2026-03-31", wantLabel: "2025-26",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fy := FirstFY(mkEntity(KindPrivate, c.incorporated))
			if fy.Start != MustParseDate(c.wantStart) || fy.End != MustParseDate(c.wantEnd) {
				t.Errorf("first FY = %s..%s, want %s..%s", fy.Start, fy.End, c.wantStart, c.wantEnd)
			}
			if fy.Label() != c.wantLabel {
				t.Errorf("label = %q, want %q", fy.Label(), c.wantLabel)
			}
			if !fy.First {
				t.Error("the first financial year is not marked as the first")
			}
		})
	}
}

func TestAnLLPFirstYearExtensionIsAnOptionNotARule(t *testing.T) {
	// LLP Act s.2(1)(l) says an LLP incorporated after the 30th of September
	// *may* run its first year on to the following 31 March. The tool must
	// not take that option for the user.
	plain := mkEntity(KindLLP, "2025-11-10")
	if got := FirstFY(plain).End; got != MustParseDate("2026-03-31") {
		t.Errorf("without the option the first year ends %s, want 2026-03-31", got)
	}
	extended := plain
	extended.ExtendFirstFY = true
	extended.Normalise()
	if got := FirstFY(extended).End; got != MustParseDate("2027-03-31") {
		t.Errorf("with the option the first year ends %s, want 2027-03-31", got)
	}
	// An LLP incorporated inside April–September has no such option, so the
	// flag changes nothing.
	june := mkEntity(KindLLP, "2025-06-10")
	june.ExtendFirstFY = true
	if got := FirstFY(june).End; got != MustParseDate("2026-03-31") {
		t.Errorf("a June LLP with the flag set ends %s, want 2026-03-31", got)
	}
	// The flag is meaningless on a company, where the extension is automatic,
	// and Normalise clears it rather than leaving a misleading tick.
	pvt := mkEntity(KindPrivate, "2025-11-10")
	pvt.ExtendFirstFY = true
	pvt.Normalise()
	if pvt.ExtendFirstFY {
		t.Error("the LLP-only option survived on a company")
	}
}

func TestFinancialYearsRunFromTheFirstToTheOneInHand(t *testing.T) {
	e := mkEntity(KindPrivate, "2023-07-01")
	years := FinancialYears(e, MustParseDate("2026-07-15"))
	var labels []string
	for _, fy := range years {
		labels = append(labels, fy.Label())
	}
	want := []string{"2023-24", "2024-25", "2025-26", "2026-27"}
	if strings.Join(labels, " ") != strings.Join(want, " ") {
		t.Fatalf("years = %v, want %v", labels, want)
	}
	// Only the first is the first.
	for i, fy := range years {
		if fy.First != (i == 0) {
			t.Errorf("%s has First = %v", fy.Label(), fy.First)
		}
	}
	// Every later year is a clean 1 April to 31 March.
	for _, fy := range years[1:] {
		if fy.Start.Day != 1 || int(fy.Start.Month) != FYStartMonth || fy.End.Day != 31 {
			t.Errorf("%s runs %s..%s", fy.Label(), fy.Start, fy.End)
		}
	}
}

func TestCurrentAndLastClosedFinancialYear(t *testing.T) {
	e := mkEntity(KindPrivate, "2020-04-01")

	current, ok := CurrentFY(e, MustParseDate("2026-07-15"))
	if !ok || current.Label() != "2026-27" {
		t.Errorf("in July 2026 the current year is %q", current.Label())
	}
	// In July 2026 the filings everybody is chasing are the ones for the year
	// that closed on 31 March 2026.
	closed, ok := LastClosedFY(e, MustParseDate("2026-07-15"))
	if !ok || closed.Label() != "2025-26" {
		t.Errorf("in July 2026 the last closed year is %q, want 2025-26", closed.Label())
	}
	// On 31 March itself the year has closed.
	closed, ok = LastClosedFY(e, MustParseDate("2026-03-31"))
	if !ok || closed.Label() != "2025-26" {
		t.Errorf("on 31 March 2026 the last closed year is %q, want 2025-26", closed.Label())
	}
	// The day before, it has not.
	closed, _ = LastClosedFY(e, MustParseDate("2026-03-30"))
	if closed.Label() != "2024-25" {
		t.Errorf("on 30 March 2026 the last closed year is %q, want 2024-25", closed.Label())
	}

	// A company in its very first year has nothing closed at all.
	fresh := mkEntity(KindPrivate, "2026-06-01")
	if _, ok := LastClosedFY(fresh, MustParseDate("2026-07-15")); ok {
		t.Error("a company two months old has a closed financial year")
	}
}

func TestFYByLabelResolvesAYearThatHasNotClosed(t *testing.T) {
	e := mkEntity(KindPrivate, "2024-04-01")
	fy, ok := FYByLabel(e, "2027-28")
	if !ok {
		t.Fatal("a future year did not resolve; a practice plans next year in March")
	}
	if fy.End != MustParseDate("2028-03-31") {
		t.Errorf("2027-28 ends %s", fy.End)
	}
	// A year before the entity existed must not resolve.
	if _, ok := FYByLabel(e, "2019-20"); ok {
		t.Error("a year before incorporation resolved")
	}
	for _, bad := range []string{"", "rubbish", "20xx-21", "-"} {
		if _, ok := FYByLabel(e, bad); ok {
			t.Errorf("FYByLabel(%q) resolved", bad)
		}
	}
}

func TestFYMonthsShowsALongFirstYear(t *testing.T) {
	long := FirstFY(mkEntity(KindPrivate, "2026-01-20"))
	if got := long.Months(); got < 14 || got > 15 {
		t.Errorf("a January first year is %d months, want about 14", got)
	}
	ordinary := FY{Start: MustParseDate("2025-04-01"), End: MustParseDate("2026-03-31")}
	if got := ordinary.Months(); got != 12 {
		t.Errorf("an ordinary year is %d months", got)
	}
}

func TestEntityValidation(t *testing.T) {
	ok := Entity{Name: "Acme Widgets Private Limited", Kind: KindPrivate, IncorporatedOn: MustParseDate("2020-04-01")}
	ok.Normalise()
	if err := ok.Validate(); err != nil {
		t.Fatalf("a good entity was refused: %v", err)
	}
	if ok.ID != "acme-widgets-private-limited" {
		t.Errorf("id = %q", ok.ID)
	}

	noDate := ok
	noDate.IncorporatedOn = Date{}
	if err := noDate.Validate(); err == nil {
		t.Error("an entity with no incorporation date was accepted; nothing can be dated without it")
	}
	badKind := ok
	badKind.Kind = "trust"
	if err := badKind.Validate(); err == nil {
		t.Error("a kind this tool does not know was accepted")
	}
	noName := ok
	noName.Name = "   "
	if err := noName.Validate(); err == nil {
		t.Error("an unnamed entity was accepted")
	}
	earlyAuditor := ok
	earlyAuditor.AuditorAppointedOn = MustParseDate("2019-01-01")
	if err := earlyAuditor.Validate(); err == nil {
		t.Error("an auditor appointed before the company existed was accepted")
	}
}

func TestNormaliseClearsFlagsThatCannotApply(t *testing.T) {
	llp := Entity{Name: "Partners LLP", Kind: KindLLP, IncorporatedOn: MustParseDate("2022-04-01"),
		SmallCompany: true, MSMESuppliers: true, AuditorAppointedOn: MustParseDate("2023-08-01"), DINHolders: 3}
	llp.Normalise()
	if llp.SmallCompany {
		t.Error("an LLP is not a small company")
	}
	if llp.MSMESuppliers {
		t.Error("MSME-1 is a Companies Act return and does not reach an LLP")
	}
	if !llp.AuditorAppointedOn.Zero() {
		t.Error("an LLP has no ADT-1 appointment to notify")
	}
	if llp.DINHolders != 3 {
		t.Error("an LLP's designated partners hold numbers too; the count should survive")
	}

	wild := Entity{Name: "X", Kind: KindPrivate, IncorporatedOn: MustParseDate("2022-04-01"), DINHolders: -4}
	wild.Normalise()
	if wild.DINHolders != 0 {
		t.Errorf("a negative director count normalised to %d", wild.DINHolders)
	}
	wild.DINHolders = MaxDINHolders + 50
	wild.Normalise()
	if wild.DINHolders != MaxDINHolders {
		t.Errorf("the director count was not clamped: %d", wild.DINHolders)
	}
}

func TestParseEntityKindAcceptsWhatAPractitionerTypes(t *testing.T) {
	for raw, want := range map[string]EntityKind{
		"private": KindPrivate, "Pvt Ltd": KindPrivate, "PRIVATE LIMITED": KindPrivate,
		"public": KindPublic, "Ltd": KindPublic,
		"opc": KindOPC, "One Person Company": KindOPC,
		"llp": KindLLP, "Limited Liability Partnership": KindLLP,
	} {
		got, err := ParseEntityKind(raw)
		if err != nil || got != want {
			t.Errorf("ParseEntityKind(%q) = %q, %v", raw, got, err)
		}
	}
	for _, bad := range []string{"", "trust", "society", "partnership firm"} {
		if _, err := ParseEntityKind(bad); err == nil {
			t.Errorf("ParseEntityKind(%q) was accepted", bad)
		}
	}
}
