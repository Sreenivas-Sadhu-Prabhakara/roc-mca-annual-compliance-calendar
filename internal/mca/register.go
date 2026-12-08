package mca

import (
	"fmt"
	"sort"
	"strings"
)

// PortfolioYears is how many closed financial years the practice-wide views
// carry, on top of the one in progress. Three is enough to cover the backlog a
// practice inherits when it takes on a client whose filings have slipped, and
// few enough that the board stays readable.
const PortfolioYears = 3

// Practice is who is keeping the register. It appears on the exports so a
// printed calendar says whose it is.
type Practice struct {
	Name    string `json:"name"`
	Contact string `json:"contact"`
}

// Register is the whole data file: the practice, its clients, what has been
// filed for them, and the user's own reminder bands and fee rates.
type Register struct {
	Practice Practice `json:"practice"`
	Tiers    Tiers    `json:"tiers"`
	// Rates overrides the shipped additional-fee rate for a form, in paise.
	// Only the forms the user has changed appear here, so a later correction
	// to a default still reaches everybody who never touched it.
	Rates    map[FormCode]Paise `json:"rates"`
	Entities []Entity           `json:"entities"`
	Filings  []Filing           `json:"filings"`
}

// New is an empty register with the default reminder bands.
func New() *Register {
	return &Register{
		Tiers:    DefaultTiers(),
		Rates:    map[FormCode]Paise{},
		Entities: []Entity{},
		Filings:  []Filing{},
	}
}

// Normalise repairs whatever was loaded: trims text, fixes the bands, drops
// duplicate entities and filings, drops filings whose entity is gone, and
// sorts both lists. It never fails — a hand-edited file should open.
func (r *Register) Normalise() {
	r.Practice.Name = clampText(r.Practice.Name)
	r.Practice.Contact = clampText(r.Practice.Contact)
	r.Tiers = r.Tiers.Normalise()
	if r.Tiers == (Tiers{}) {
		r.Tiers = DefaultTiers()
	}
	if r.Rates == nil {
		r.Rates = map[FormCode]Paise{}
	}
	for code, rate := range r.Rates {
		if rate < 0 || rate > MaxPaise {
			delete(r.Rates, code)
			continue
		}
		if _, known := FormByCode(code); !known {
			delete(r.Rates, code)
		}
	}

	seenEntity := map[string]bool{}
	entities := make([]Entity, 0, len(r.Entities))
	for _, e := range r.Entities {
		e.Normalise()
		if e.ID == "" || seenEntity[e.ID] || len(entities) >= MaxEntities {
			continue
		}
		seenEntity[e.ID] = true
		entities = append(entities, e)
	}
	sort.SliceStable(entities, func(a, b int) bool {
		if entities[a].Name != entities[b].Name {
			return strings.ToLower(entities[a].Name) < strings.ToLower(entities[b].Name)
		}
		return entities[a].ID < entities[b].ID
	})
	r.Entities = entities

	seenFiling := map[FilingKey]bool{}
	filings := make([]Filing, 0, len(r.Filings))
	for _, f := range r.Filings {
		f.normalise()
		if f.Entity == "" || f.Period == "" || !seenEntity[f.Entity] {
			continue
		}
		if _, known := FormByCode(f.Form); !known {
			continue
		}
		if seenFiling[f.Key()] {
			continue
		}
		seenFiling[f.Key()] = true
		filings = append(filings, f)
	}
	sort.SliceStable(filings, func(a, b int) bool {
		if filings[a].Entity != filings[b].Entity {
			return filings[a].Entity < filings[b].Entity
		}
		if filings[a].Period != filings[b].Period {
			return filings[a].Period < filings[b].Period
		}
		return filings[a].Form < filings[b].Form
	})
	r.Filings = filings
}

func (f *Filing) normalise() {
	f.Entity = slug(f.Entity)
	f.Period = clampText(f.Period)
	f.SRN = clampText(f.SRN)
	f.Reason = clampText(f.Reason)
	f.Note = clampText(f.Note)
	if parsed, err := ParseStatus(string(f.Status)); err == nil {
		f.Status = parsed
	} else {
		f.Status = StatusPending
	}
	if form, ok := FormByCode(f.Form); ok && len(f.Done) > len(form.Checklist) {
		// The form's checklist changed under a saved filing. Keep the ticks
		// that still line up and drop the rest rather than refusing the file.
		f.Done = f.Done[:len(form.Checklist)]
	}
}

// ---------- entities ----------

// FindEntity looks one up by id.
func (r *Register) FindEntity(id string) (Entity, bool) {
	id = slug(id)
	for _, e := range r.Entities {
		if e.ID == id {
			return e, true
		}
	}
	return Entity{}, false
}

// PutEntity adds an entity or replaces the one with the same id, and returns
// what was stored. A new entity gets an id derived from its name; if that id
// is taken, a number is appended, so two clients called the same thing can
// both be on the register.
func (r *Register) PutEntity(in Entity) (Entity, error) {
	// An edit arrives with the id the interface was given; a new entity
	// arrives without one. The difference matters: two clients can genuinely
	// have the same name, and the second must not silently overwrite the
	// first's filings.
	editing := strings.TrimSpace(in.ID) != ""
	in.Normalise()
	if err := in.Validate(); err != nil {
		return Entity{}, err
	}
	if editing {
		for i, existing := range r.Entities {
			if existing.ID == in.ID {
				r.Entities[i] = in
				r.Normalise()
				return in, nil
			}
		}
		return Entity{}, fmt.Errorf("there is no entity %q on the register to edit", in.ID)
	}
	if len(r.Entities) >= MaxEntities {
		return Entity{}, fmt.Errorf("the register already holds %d entities, which is as many as this tool will carry", MaxEntities)
	}
	base := in.ID
	for n := 2; r.idTaken(in.ID); n++ {
		in.ID = fmt.Sprintf("%s-%d", base, n)
	}
	r.Entities = append(r.Entities, in)
	r.Normalise()
	return in, nil
}

func (r *Register) idTaken(id string) bool {
	for _, e := range r.Entities {
		if e.ID == id {
			return true
		}
	}
	return false
}

// RemoveEntity drops an entity and everything recorded against it. Leaving the
// filings behind would make them reappear under a later client who happened to
// take the same id.
func (r *Register) RemoveEntity(id string) bool {
	id = slug(id)
	kept := r.Entities[:0]
	found := false
	for _, e := range r.Entities {
		if e.ID == id {
			found = true
			continue
		}
		kept = append(kept, e)
	}
	if !found {
		return false
	}
	r.Entities = kept
	keptFilings := r.Filings[:0]
	for _, f := range r.Filings {
		if f.Entity == id {
			continue
		}
		keptFilings = append(keptFilings, f)
	}
	r.Filings = keptFilings
	return true
}

// ---------- filings ----------

// FilingMap indexes what has been recorded, which is what the calendar reads.
func (r *Register) FilingMap() map[FilingKey]Filing {
	out := make(map[FilingKey]Filing, len(r.Filings))
	for _, f := range r.Filings {
		out[f.Key()] = f
	}
	return out
}

// FindFiling returns what is recorded against one obligation.
func (r *Register) FindFiling(key FilingKey) (Filing, bool) {
	for _, f := range r.Filings {
		if f.Key() == key {
			return f, true
		}
	}
	return Filing{}, false
}

// PutFiling records what happened to one obligation. It validates against the
// entity and the form, because a filing against an entity that is not on the
// register, or a "filed" with no date, is a row that will mislead somebody
// later.
func (r *Register) PutFiling(in Filing) (Filing, error) {
	in.normalise()
	entity, ok := r.FindEntity(in.Entity)
	if !ok {
		return Filing{}, fmt.Errorf("there is no entity %q on the register", in.Entity)
	}
	form, ok := FormByCode(in.Form)
	if !ok {
		return Filing{}, fmt.Errorf("%q is not a form this tool tracks", in.Form)
	}
	if !form.AppliesTo(entity.Kind) {
		return Filing{}, fmt.Errorf("%s does not apply to a %s", form.Code, strings.ToLower(entity.Kind.Label()))
	}
	if in.Period == "" {
		return Filing{}, fmt.Errorf("the filing needs a period, such as %s", FY{End: Today()}.Label())
	}
	switch in.Status {
	case StatusFiled:
		if in.On.Zero() {
			if form.Code == FormAGM {
				return Filing{}, fmt.Errorf("record the date the annual general meeting was held: AOC-4 and MGT-7 are both measured from it")
			}
			return Filing{}, fmt.Errorf("record the date %s was filed, so the tool can tell you whether it was late", form.Code)
		}
		if in.On.Before(entity.IncorporatedOn) {
			return Filing{}, fmt.Errorf("%s cannot have been filed on %s, before %s existed", form.Code, in.On, entity.Name)
		}
	case StatusNotApplicable:
		if strings.TrimSpace(in.Reason) == "" {
			return Filing{}, fmt.Errorf("say why %s does not apply: in a year's time nobody will remember", form.Code)
		}
		in.On = Date{}
	default:
		in.Status = StatusPending
		in.On = Date{}
		in.SRN = ""
	}
	if len(in.Done) > len(form.Checklist) {
		in.Done = in.Done[:len(form.Checklist)]
	}
	in.Entity = entity.ID

	for i, existing := range r.Filings {
		if existing.Key() == in.Key() {
			// Keep the checklist the user has been ticking when the edit that
			// is coming in does not carry one — marking a form filed from the
			// board should not wipe the papers list.
			if in.Done == nil {
				in.Done = existing.Done
			}
			r.Filings[i] = in
			return in, nil
		}
	}
	r.Filings = append(r.Filings, in)
	r.Normalise()
	return in, nil
}

// RemoveFiling clears the record against one obligation, putting it back to
// pending.
func (r *Register) RemoveFiling(key FilingKey) bool {
	kept := r.Filings[:0]
	found := false
	for _, f := range r.Filings {
		if f.Key() == key {
			found = true
			continue
		}
		kept = append(kept, f)
	}
	r.Filings = kept
	return found
}

// SetChecklistItem ticks or unticks one line of one form's document checklist.
// It creates a pending filing to hang the ticks on if there is not one yet,
// because gathering the papers starts long before the form is filed.
func (r *Register) SetChecklistItem(key FilingKey, index int, done bool) error {
	entity, ok := r.FindEntity(key.Entity)
	if !ok {
		return fmt.Errorf("there is no entity %q on the register", key.Entity)
	}
	form, ok := FormByCode(key.Form)
	if !ok {
		return fmt.Errorf("%q is not a form this tool tracks", key.Form)
	}
	if index < 0 || index >= len(form.Checklist) {
		return fmt.Errorf("%s has %d items on its checklist, not an item %d", form.Code, len(form.Checklist), index+1)
	}
	if strings.TrimSpace(key.Period) == "" {
		return fmt.Errorf("the checklist needs a period")
	}
	for i, f := range r.Filings {
		if f.Key() == key {
			r.Filings[i].Done = resize(f.Done, len(form.Checklist))
			r.Filings[i].Done[index] = done
			return nil
		}
	}
	fresh := Filing{Entity: entity.ID, Form: form.Code, Period: key.Period, Status: StatusPending,
		Done: make([]bool, len(form.Checklist))}
	fresh.Done[index] = done
	r.Filings = append(r.Filings, fresh)
	return nil
}

func resize(in []bool, n int) []bool {
	out := make([]bool, n)
	copy(out, in)
	return out
}

// ---------- views ----------

// Calendar builds one entity's calendar for one financial year, named by its
// 2025-26 label. An empty label means the most recent year that has closed,
// which is the one whose filings are actually in hand.
func (r *Register) Calendar(entityID, fyLabel string, asOf Date) (Calendar, error) {
	entity, ok := r.FindEntity(entityID)
	if !ok {
		return Calendar{}, fmt.Errorf("there is no entity %q on the register", entityID)
	}
	fy, ok := r.resolveFY(entity, fyLabel, asOf)
	if !ok {
		return Calendar{}, fmt.Errorf("%s has no financial year %q", entity.Name, fyLabel)
	}
	return BuildCalendar(entity, fy, asOf, r.Tiers, r.Rates, r.FilingMap()), nil
}

func (r *Register) resolveFY(e Entity, label string, asOf Date) (FY, bool) {
	if strings.TrimSpace(label) == "" {
		if fy, ok := LastClosedFY(e, asOf); ok {
			return fy, true
		}
		// A company in its very first year has nothing closed yet; show the
		// year it is in, so the calendar is not empty on day one.
		return CurrentFY(e, asOf)
	}
	return FYByLabel(e, label)
}

// FYLabels are the years the interface offers for an entity: every closed year
// and the one in progress, most recent first.
func (r *Register) FYLabels(e Entity, asOf Date) []string {
	years := FinancialYears(e, asOf)
	out := make([]string, 0, len(years))
	for i := len(years) - 1; i >= 0; i-- {
		out = append(out, years[i].Label())
	}
	return out
}

// openYears are the financial years the practice-wide views look at for one
// entity: the current one and up to PortfolioYears closed ones behind it.
func openYears(e Entity, asOf Date) []FY {
	years := FinancialYears(e, asOf)
	if len(years) > PortfolioYears+1 {
		years = years[len(years)-(PortfolioYears+1):]
	}
	return years
}

// Counts is the shape of a workload: how many obligations sit in each state.
type Counts struct {
	Overdue  int `json:"overdue"`
	Urgent   int `json:"urgent"`
	Warn     int `json:"warn"`
	Notice   int `json:"notice"`
	Upcoming int `json:"upcoming"`
	Filed    int `json:"filed"`
	Late     int `json:"filedLate"`
	NA       int `json:"notApplicable"`
	Undated  int `json:"undated"`
}

func (c *Counts) add(state State) {
	switch state {
	case StateOverdue:
		c.Overdue++
	case StateUrgent:
		c.Urgent++
	case StateWarn:
		c.Warn++
	case StateNotice:
		c.Notice++
	case StateUpcoming:
		c.Upcoming++
	case StateFiled:
		c.Filed++
	case StateFiledLate:
		c.Late++
	case StateNA:
		c.NA++
	case StateUndated:
		c.Undated++
	}
}

// Summarise counts a list of items by state.
func Summarise(items []Item) Counts {
	var out Counts
	for _, item := range items {
		out.add(item.State)
	}
	return out
}

// PortfolioRow is one client on the practice-wide board.
type PortfolioRow struct {
	Entity       string `json:"entity"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Registration string `json:"registration"`
	Counts       Counts `json:"counts"`
	// Exposure is the additional fee already run up on this client's late
	// filings, as far as the tool is willing to price it.
	Exposure Paise `json:"exposure"`
	// PerDay is what that exposure grows by every further day, which is the
	// number that decides who gets chased first.
	PerDay   Paise `json:"perDay"`
	Unpriced int   `json:"unpriced"`
	// Next is the next thing this client owes, if anything is still pending.
	NextDue   Date     `json:"nextDue"`
	NextForm  FormCode `json:"nextForm"`
	NextLabel string   `json:"nextLabel"`
}

// Portfolio is the practice-wide board: every client, worst first.
type Portfolio struct {
	AsOf     Date           `json:"asOf"`
	Rows     []PortfolioRow `json:"rows"`
	Counts   Counts         `json:"counts"`
	Exposure Paise          `json:"exposure"`
	PerDay   Paise          `json:"perDay"`
	Unpriced int            `json:"unpriced"`
}

// BuildPortfolio runs every client's recent calendars and reduces each one to
// a row. It is the view the practice opens on: who is late, by how much, and
// what it is costing them each day it stays that way.
func (r *Register) BuildPortfolio(asOf Date) Portfolio {
	out := Portfolio{AsOf: asOf, Rows: []PortfolioRow{}}
	filings := r.FilingMap()
	for _, e := range r.Entities {
		row := PortfolioRow{Entity: e.ID, Name: e.Name, Kind: e.Kind.Label(), Registration: e.Registration}
		for _, fy := range openYears(e, asOf) {
			cal := BuildCalendar(e, fy, asOf, r.Tiers, r.Rates, filings)
			for _, item := range cal.Items {
				row.Counts.add(item.State)
				if item.Exposure.Priced {
					row.Exposure += item.Exposure.Amount
				} else if item.State == StateOverdue || item.State == StateFiledLate {
					row.Unpriced++
				}
				if item.State == StateOverdue && item.Exposure.Model == FeePerDay {
					row.PerDay += item.Exposure.Rate
				}
				if isPending(item.State) && item.Dated {
					if row.NextDue.Zero() || item.DueOn.Before(row.NextDue) {
						row.NextDue = item.DueOn
						row.NextForm = item.Form
						row.NextLabel = item.PeriodLabel
					}
				}
			}
		}
		out.Rows = append(out.Rows, row)
	}

	// Worst first: most overdue, then biggest exposure, then soonest due.
	sort.SliceStable(out.Rows, func(a, b int) bool {
		x, y := out.Rows[a], out.Rows[b]
		if x.Counts.Overdue != y.Counts.Overdue {
			return x.Counts.Overdue > y.Counts.Overdue
		}
		if x.Exposure != y.Exposure {
			return x.Exposure > y.Exposure
		}
		if x.NextDue.Zero() != y.NextDue.Zero() {
			return !x.NextDue.Zero()
		}
		if x.NextDue != y.NextDue {
			return x.NextDue.Before(y.NextDue)
		}
		return strings.ToLower(x.Name) < strings.ToLower(y.Name)
	})

	for _, row := range out.Rows {
		out.Exposure += row.Exposure
		out.PerDay += row.PerDay
		out.Unpriced += row.Unpriced
		c := row.Counts
		out.Counts.Overdue += c.Overdue
		out.Counts.Urgent += c.Urgent
		out.Counts.Warn += c.Warn
		out.Counts.Notice += c.Notice
		out.Counts.Upcoming += c.Upcoming
		out.Counts.Filed += c.Filed
		out.Counts.Late += c.Late
		out.Counts.NA += c.NA
		out.Counts.Undated += c.Undated
	}
	return out
}

func isPending(s State) bool {
	switch s {
	case StateOverdue, StateUrgent, StateWarn, StateNotice, StateUpcoming:
		return true
	}
	return false
}

// Agenda is the flat work list: every obligation still open across every
// client, in date order, with everything already overdue at the top.
//
// withinDays limits how far ahead it looks. Overdue work is always included,
// however old, because that is the work that is costing money.
func (r *Register) Agenda(asOf Date, withinDays int) []Item {
	if withinDays < 0 {
		withinDays = 0
	}
	horizon := AddDays(asOf, withinDays)
	filings := r.FilingMap()
	out := []Item{}
	for _, e := range r.Entities {
		for _, fy := range openYears(e, asOf) {
			cal := BuildCalendar(e, fy, asOf, r.Tiers, r.Rates, filings)
			for _, item := range cal.Items {
				if !isPending(item.State) || !item.Dated {
					continue
				}
				if item.State != StateOverdue && item.DueOn.After(horizon) {
					continue
				}
				out = append(out, item)
			}
		}
	}
	sortItems(out)
	return out
}
