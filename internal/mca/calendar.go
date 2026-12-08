package mca

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Status is what has happened to one obligation.
type Status string

const (
	// StatusPending: not filed. The default for everything the calendar
	// generates, because the calendar generates obligations, not history.
	StatusPending Status = "pending"
	StatusFiled   Status = "filed"
	// StatusNotApplicable: the user has decided this one does not apply to
	// this entity for this period, and said why. It is recorded rather than
	// hidden, because next year somebody will ask.
	StatusNotApplicable Status = "not-applicable"
)

// ParseStatus reads a status from the interface or a CSV.
func ParseStatus(raw string) (Status, error) {
	switch normaliseCode(raw) {
	case "", "pending", "due", "open":
		return StatusPending, nil
	case "filed", "done", "complete":
		return StatusFiled, nil
	case "notapplicable", "na", "nonapplicable", "notapplicablena":
		return StatusNotApplicable, nil
	}
	return "", fmt.Errorf("%q is not a status: pending, filed or not-applicable", strings.TrimSpace(raw))
}

// State is the colour the row gets: what the practitioner has to do about it
// today. It is derived from the status, the due date and the reminder tiers,
// and is never stored.
type State string

const (
	StateOverdue  State = "overdue"
	StateUrgent   State = "urgent"
	StateWarn     State = "warn"
	StateNotice   State = "notice"
	StateUpcoming State = "upcoming"
	StateFiled    State = "filed"
	// StateFiledLate: filed, but after the due date, so an additional fee was
	// incurred. It stays on the calendar in its own colour because it is the
	// number the client is going to ask about.
	StateFiledLate State = "filed-late"
	StateNA        State = "not-applicable"
	// StateUndated: the obligation applies but the tool cannot date it
	// without a fact the user has not given — in practice an annual general
	// meeting whose date is not recorded on an entity whose own facts make the
	// fallback meaningless.
	StateUndated State = "undated"
)

// Tick is one line of a form's document checklist and whether it is done.
type Tick struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Exposure is the estimated additional fee for being late. It is an estimate
// and the struct says so: Priced is false wherever the tool will not put a
// number on it.
type Exposure struct {
	Model    FeeKind `json:"model"`
	DaysLate int     `json:"daysLate"`
	// Rate is the per-day or per-person amount actually used, after the user's
	// own override.
	Rate Paise `json:"rate"`
	// Persons is the count a per-person fee was multiplied by.
	Persons int   `json:"persons"`
	Amount  Paise `json:"amount"`
	// Tomorrow is what the amount becomes one day later, which is the figure
	// that gets a client to sign the engagement letter. It equals Amount where
	// the fee does not grow with the delay, and is zero once the form is filed.
	Tomorrow Paise `json:"tomorrow"`
	// Priced is false where the tool declines to estimate — a fee that steps
	// by bands of a normal fee that itself depends on authorised capital.
	Priced bool   `json:"priced"`
	Note   string `json:"note"`
}

// Item is one dated obligation for one entity: a row of the calendar.
type Item struct {
	Entity     string   `json:"entity"`
	EntityName string   `json:"entityName"`
	Form       FormCode `json:"form"`
	FormName   string   `json:"formName"`
	Rule       string   `json:"rule"`
	// Period is the key the filing is recorded against — "2025-26" for an
	// annual form, "H1-2025" for a half-yearly one.
	Period      string `json:"period"`
	PeriodLabel string `json:"periodLabel"`
	FYLabel     string `json:"fyLabel"`

	DueOn Date `json:"dueOn"`
	// DueNote is how that date was arrived at, in words, including which
	// anchor was used where there was a choice.
	DueNote string `json:"dueNote"`
	// Dated is false when a missing fact leaves the obligation undatable.
	Dated bool `json:"dated"`

	Status  Status `json:"status"`
	FiledOn Date   `json:"filedOn"`
	SRN     string `json:"srn"`
	Reason  string `json:"reason"`
	Note    string `json:"note"`

	State State `json:"state"`
	// DaysLeft is days from the asked-about day to the due date; negative past
	// it. Zero on the due date itself, which is still in time.
	DaysLeft int      `json:"daysLeft"`
	Exposure Exposure `json:"exposure"`

	Checklist []Tick `json:"checklist"`
	// Ready is how many checklist lines are ticked, out of how many.
	Ready int `json:"ready"`
	Of    int `json:"of"`
}

// Key identifies the item's filing record.
func (i Item) Key() FilingKey { return FilingKey{Entity: i.Entity, Form: i.Form, Period: i.Period} }

// FilingKey identifies one obligation of one entity for one period.
type FilingKey struct {
	Entity string   `json:"entity"`
	Form   FormCode `json:"form"`
	Period string   `json:"period"`
}

// Filing is what the practice recorded against an obligation. The calendar
// generates the obligations; this is the only thing stored about them.
type Filing struct {
	Entity string   `json:"entity"`
	Form   FormCode `json:"form"`
	Period string   `json:"period"`
	Status Status   `json:"status"`
	// On is the date the form was filed — or, for the AGM row, the date the
	// meeting was held, which moves the AOC-4 and MGT-7 deadlines with it.
	On Date `json:"on"`
	// SRN is the MCA service request number the portal gives back.
	SRN string `json:"srn"`
	// Reason is why the obligation was marked not applicable.
	Reason string `json:"reason"`
	Note   string `json:"note"`
	// Done is the checklist, one flag per line of the form's list, in order.
	Done []bool `json:"done"`
}

// Key identifies the filing.
func (f Filing) Key() FilingKey { return FilingKey{Entity: f.Entity, Form: f.Form, Period: f.Period} }

// Tiers are the reminder bands, in days before the due date.
type Tiers struct {
	NoticeDays int `json:"noticeDays"`
	WarnDays   int `json:"warnDays"`
	UrgentDays int `json:"urgentDays"`
}

// DefaultTiers are 60, 30 and 7 days.
func DefaultTiers() Tiers {
	return Tiers{NoticeDays: DefaultNoticeDays, WarnDays: DefaultWarnDays, UrgentDays: DefaultUrgentDays}
}

// Normalise sorts the three bands into order and clamps them, so a notice
// band typed smaller than the urgent one still produces a sane calendar.
func (t Tiers) Normalise() Tiers {
	days := []int{t.NoticeDays, t.WarnDays, t.UrgentDays}
	for i, d := range days {
		if d < 0 {
			days[i] = 0
		}
		if d > MaxTierDays {
			days[i] = MaxTierDays
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(days)))
	return Tiers{NoticeDays: days[0], WarnDays: days[1], UrgentDays: days[2]}
}

// Validate refuses tiers the user is typing now.
func (t Tiers) Validate() error {
	for _, d := range []int{t.NoticeDays, t.WarnDays, t.UrgentDays} {
		if d < 0 {
			return fmt.Errorf("a reminder cannot be %d days before the due date", d)
		}
		if d > MaxTierDays {
			return fmt.Errorf("%d days is more than ten years before the due date", d)
		}
	}
	return nil
}

// Days is the three bands, widest first.
func (t Tiers) Days() []int { return []int{t.NoticeDays, t.WarnDays, t.UrgentDays} }

// ---------- generating the calendar ----------

// Calendar is one entity's obligations for one financial year.
type Calendar struct {
	Entity     string `json:"entity"`
	EntityName string `json:"entityName"`
	Kind       string `json:"kind"`
	FY         FY     `json:"fy"`
	FYLabel    string `json:"fyLabel"`
	AsOf       Date   `json:"asOf"`
	Items      []Item `json:"items"`
	// Exposure is the total of the items the tool was willing to price.
	Exposure Paise `json:"exposure"`
	// Unpriced counts the late items whose fee the tool declined to estimate,
	// so the total is never read as "this is all you owe".
	Unpriced int `json:"unpriced"`
}

// buildContext carries what the generators need without threading six
// arguments through each of them.
type buildContext struct {
	entity  Entity
	fy      FY
	asOf    Date
	tiers   Tiers
	rates   map[FormCode]Paise
	filings map[FilingKey]Filing
}

// BuildCalendar works out every obligation the entity owes for the financial
// year, dates each one, applies whatever has been recorded against it, and
// prices the delay on the ones it can.
//
// Nothing here is read from a network and nothing is remembered between calls:
// the whole calendar is a function of the entity's facts, the year, the day
// being asked about, and the filings on record.
func BuildCalendar(e Entity, fy FY, asOf Date, tiers Tiers, rates map[FormCode]Paise, filings map[FilingKey]Filing) Calendar {
	out := Calendar{
		Entity:     e.ID,
		EntityName: e.Name,
		Kind:       e.Kind.Label(),
		FY:         fy,
		FYLabel:    fy.Label(),
		AsOf:       asOf,
		Items:      []Item{},
	}
	if fy.Zero() || asOf.Zero() {
		return out
	}
	ctx := buildContext{entity: e, fy: fy, asOf: asOf, tiers: tiers.Normalise(), rates: rates, filings: filings}

	for _, form := range forms {
		if !form.AppliesTo(e.Kind) {
			continue
		}
		switch form.Code {
		case FormMGT7:
			// One annual return, not two: the abridged form replaces the full
			// one for a One Person Company and for a small company.
			if e.Kind == KindOPC || e.SmallCompany {
				continue
			}
		case FormMGT7A:
			if !(e.Kind == KindOPC || e.SmallCompany) {
				continue
			}
		case FormADT1:
			// Only in the year the appointment was actually made. An auditor
			// appointed for a five-year term is notified once.
			if !fy.Contains(e.AuditorAppointedOn) {
				continue
			}
		case FormDIR3KYC:
			if e.DINHolders <= 0 {
				continue
			}
		case FormMSME1:
			if !e.MSMESuppliers {
				continue
			}
		}

		if form.Period == PeriodHalfYear {
			for _, half := range halvesIn(fy, e.IncorporatedOn) {
				out.Items = append(out.Items, ctx.item(form, half.key, half.label, half.due))
			}
			continue
		}
		due, note := ctx.annualDue(form)
		item := ctx.item(form, fy.Label(), "FY "+fy.Label(), due)
		item.DueNote = note
		out.Items = append(out.Items, item)
	}

	sortItems(out.Items)
	for _, item := range out.Items {
		if item.Exposure.Priced {
			out.Exposure += item.Exposure.Amount
		} else if item.State == StateOverdue || item.State == StateFiledLate {
			out.Unpriced++
		}
	}
	return out
}

// sortItems puts the calendar in date order, undated rows last, and keeps a
// stable order within a day so the page does not shuffle between loads.
func sortItems(items []Item) {
	sort.SliceStable(items, func(a, b int) bool {
		x, y := items[a], items[b]
		if x.Dated != y.Dated {
			return x.Dated
		}
		if x.DueOn != y.DueOn {
			return x.DueOn.Before(y.DueOn)
		}
		if x.EntityName != y.EntityName {
			return x.EntityName < y.EntityName
		}
		return x.Form < y.Form
	})
}

// annualDue dates a once-a-year obligation and says how it got there. A zero
// date means the tool has no rule for the form and leaves the row undated
// rather than inventing one.
func (c buildContext) annualDue(form Form) (Date, string) {
	fy, e := c.fy, c.entity
	switch form.Code {
	case FormAGM:
		months := AGMMonthsFromFYEnd
		which := "six months"
		if fy.First {
			months, which = FirstAGMMonthsFromFYEnd, "nine months"
		}
		return MonthsAfter(fy.End, months),
			fmt.Sprintf("%s from the close of the financial year on %s.", capitalise(which), fy.End.Long())

	case FormAOC4:
		if e.Kind == KindOPC {
			return DaysAfterPeriodEnd(fy.End, AOC4OPCDaysFromFYEnd),
				fmt.Sprintf("A One Person Company holds no annual general meeting, so the %d days run from the close of the financial year on %s.", AOC4OPCDaysFromFYEnd, fy.End.Long())
		}
		anchor, anchorNote := c.agmAnchor()
		return DaysAfterEvent(anchor, AOC4DaysFromAGM),
			fmt.Sprintf("%d days from %s", AOC4DaysFromAGM, anchorNote)

	case FormMGT7, FormMGT7A:
		anchor, anchorNote := c.agmAnchor()
		return DaysAfterEvent(anchor, MGT7DaysFromAGM),
			fmt.Sprintf("%d days from %s", MGT7DaysFromAGM, anchorNote)

	case FormADT1:
		return DaysAfterEvent(e.AuditorAppointedOn, ADT1DaysFromAppointment),
			fmt.Sprintf("%d days from the meeting of %s at which the auditor was appointed.", ADT1DaysFromAppointment, e.AuditorAppointedOn.Long())

	case FormDPT3:
		return NewDate(fy.End.Year, time.Month(DPT3Due.month), DPT3Due.day),
			fmt.Sprintf("A fixed date in the rule, for the position as it stood at %s.", fy.End.Long())

	case FormDIR3KYC:
		return NewDate(fy.End.Year, time.Month(DIR3KYCDue.month), DIR3KYCDue.day),
			fmt.Sprintf("A fixed date in the rule, for each of the %d holders of a number on %s.", e.DINHolders, fy.End.Long())

	case FormLLP11:
		return DaysAfterPeriodEnd(fy.End, LLP11DaysFromFYEnd),
			fmt.Sprintf("%d days from the close of the financial year on %s.", LLP11DaysFromFYEnd, fy.End.Long())

	case FormLLP8:
		halfEnd := MonthsAfter(fy.End, LLP8MonthsFromFYEnd)
		return DaysAfterPeriodEnd(halfEnd, LLP8DaysFromHalfYear),
			fmt.Sprintf("%d days from %s, six months on from the close of the financial year.", LLP8DaysFromHalfYear, halfEnd.Long())
	}
	return Date{}, "This tool has no dating rule for this form."
}

// agmAnchor is the date AOC-4 and MGT-7 run from: the meeting that was held,
// or the last date on which it could lawfully have been held. s.92(4) says so
// in terms for the annual return, and s.137(1) can only work the same way,
// because a company that never held the meeting still has to file.
func (c buildContext) agmAnchor() (Date, string) {
	months := AGMMonthsFromFYEnd
	if c.fy.First {
		months = FirstAGMMonthsFromFYEnd
	}
	lastPermissible := MonthsAfter(c.fy.End, months)

	held := c.filings[FilingKey{Entity: c.entity.ID, Form: FormAGM, Period: c.fy.Label()}]
	if held.Status == StatusFiled && !held.On.Zero() {
		return held.On, fmt.Sprintf("the annual general meeting held on %s.", held.On.Long())
	}
	if c.entity.Kind == KindOPC {
		return lastPermissible, fmt.Sprintf("%s — a One Person Company holds no meeting, so the date one would have had to be held by is used, as s.92(4) directs where no meeting is held.", lastPermissible.Long())
	}
	return lastPermissible, fmt.Sprintf("%s, the last date the annual general meeting could have been held. Record the date it was actually held and this moves with it.", lastPermissible.Long())
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---------- half-yearly periods ----------

type halfYear struct {
	key   string
	label string
	due   Date
}

// halvesIn lists the April–September and October–March halves that overlap a
// financial year. They are fixed calendar halves set by the 2019 Order and not
// halves of the entity's own year, which matters for a long first financial
// year: a company incorporated in February 2025 with a first year running to
// 31 March 2026 has three of them, not two.
//
// A half that ended before the entity existed is left out.
func halvesIn(fy FY, incorporatedOn Date) []halfYear {
	var out []halfYear
	year := fy.Start.Year
	if int(fy.Start.Month) < FYStartMonth {
		year--
	}
	for ; year <= fy.End.Year; year++ {
		for _, h := range []int{1, 2} {
			var start, end, due Date
			var label string
			if h == 1 {
				start = NewDate(year, time.April, 1)
				end = NewDate(year, time.September, 30)
				due = NewDate(year, time.Month(MSME1H1Due.month), MSME1H1Due.day)
				label = fmt.Sprintf("April–September %d", year)
			} else {
				start = NewDate(year, time.October, 1)
				end = NewDate(year+1, time.March, 31)
				due = NewDate(year+1, time.Month(MSME1H2Due.month), MSME1H2Due.day)
				label = fmt.Sprintf("October %d–March %d", year, year+1)
			}
			if end.Before(fy.Start) || start.After(fy.End) {
				continue
			}
			if !incorporatedOn.Zero() && end.Before(incorporatedOn) {
				continue
			}
			out = append(out, halfYear{
				key:   fmt.Sprintf("H%d-%d", h, year),
				label: label,
				due:   due,
			})
		}
	}
	return out
}

// ---------- one item ----------

// item builds a row: the form, the period, the recorded filing, the state as
// of the day being asked about, and the exposure.
func (c buildContext) item(form Form, period, periodLabel string, due Date) Item {
	it := Item{
		Entity:      c.entity.ID,
		EntityName:  c.entity.Name,
		Form:        form.Code,
		FormName:    form.Name,
		Rule:        form.Rule,
		Period:      period,
		PeriodLabel: periodLabel,
		FYLabel:     c.fy.Label(),
		DueOn:       due,
		Dated:       !due.Zero(),
		Status:      StatusPending,
		Checklist:   make([]Tick, len(form.Checklist)),
		Of:          len(form.Checklist),
	}
	for n, line := range form.Checklist {
		it.Checklist[n] = Tick{Text: line}
	}
	if form.Period == PeriodHalfYear {
		it.DueNote = "A fixed date in the Order, for the half-year it covers."
	}

	filing, recorded := c.filings[FilingKey{Entity: c.entity.ID, Form: form.Code, Period: period}]
	if recorded {
		it.Status = filing.Status
		it.FiledOn = filing.On
		it.SRN = filing.SRN
		it.Reason = filing.Reason
		it.Note = filing.Note
		for n := range it.Checklist {
			if n < len(filing.Done) {
				it.Checklist[n].Done = filing.Done[n]
			}
		}
	}
	for _, tick := range it.Checklist {
		if tick.Done {
			it.Ready++
		}
	}

	it.State, it.DaysLeft = c.state(it)
	it.Exposure = c.exposure(form, it)
	return it
}

// state is the colour of the row and the days to or past the due date.
func (c buildContext) state(it Item) (State, int) {
	switch it.Status {
	case StatusNotApplicable:
		return StateNA, 0
	case StatusFiled:
		if it.Dated && !it.FiledOn.Zero() && it.FiledOn.After(it.DueOn) {
			return StateFiledLate, DaysBetween(it.DueOn, it.FiledOn)
		}
		return StateFiled, 0
	}
	if !it.Dated {
		return StateUndated, 0
	}
	left := DaysBetween(c.asOf, it.DueOn)
	switch {
	case left < 0:
		// The due date is the last day in time, so the row only goes red the
		// day after it.
		return StateOverdue, left
	case left <= c.tiers.UrgentDays:
		return StateUrgent, left
	case left <= c.tiers.WarnDays:
		return StateWarn, left
	case left <= c.tiers.NoticeDays:
		return StateNotice, left
	}
	return StateUpcoming, left
}

// exposure prices the delay. It returns an unpriced estimate wherever the fee
// is a multiple of a normal fee that itself depends on authorised capital —
// guessing there would be worse than silence.
func (c buildContext) exposure(form Form, it Item) Exposure {
	out := Exposure{Model: form.FeeKind, Note: form.FeeNote}

	switch it.State {
	case StateOverdue:
		out.DaysLate = DaysBetween(it.DueOn, c.asOf)
	case StateFiledLate:
		out.DaysLate = DaysBetween(it.DueOn, it.FiledOn)
	default:
		// Nothing is late, so nothing is owed — but keep the model and the
		// note, so the interface can still explain what being late would cost.
		if form.FeeKind == FeePerDay || form.FeeKind == FeePerPerson {
			out.Rate = c.rate(form)
			out.Priced = true
		}
		return out
	}

	switch form.FeeKind {
	case FeePerDay:
		out.Rate = c.rate(form)
		out.Amount = out.Rate.Times(out.DaysLate)
		out.Priced = true
		if it.State == StateOverdue {
			out.Tomorrow = out.Rate.Times(out.DaysLate + 1)
		} else {
			out.Tomorrow = out.Amount
		}
	case FeePerPerson:
		out.Rate = c.rate(form)
		out.Persons = c.entity.DINHolders
		out.Amount = out.Rate.Times(out.Persons)
		out.Tomorrow = out.Amount
		out.Priced = true
	case FeeSlab, FeeNone:
		// Left unpriced on purpose.
	}
	return out
}

// rate is the user's own figure for the form, or the shipped default.
func (c buildContext) rate(form Form) Paise {
	if c.rates != nil {
		if override, ok := c.rates[form.Code]; ok && override >= 0 {
			return override
		}
	}
	return form.DefaultFee
}
