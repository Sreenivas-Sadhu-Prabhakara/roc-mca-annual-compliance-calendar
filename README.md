# ROC/MCA Annual Compliance Calendar

A single Go binary that keeps the annual MCA filing calendar of a **portfolio** of Indian
companies and LLPs in one place: AOC-4, MGT-7/MGT-7A, DIR-3 KYC, DPT-3, MSME-1, ADT-1 and
LLP Forms 8 and 11 — each dated from that entity's own financial year and its own annual
general meeting, with the document checklist for every form and a live estimate of what each
further day of delay is adding to the additional fee.

Part of **Open MSME**, open-source tools for micro and small businesses in India and the
Philippines: <https://sreenivas-sadhu-prabhakara.github.io/openmsme/>

Explainer: <https://sreenivas-sadhu-prabhakara.github.io/roc-mca-annual-compliance-calendar/>

## What it does

- **Works out each entity's financial years**, including the longer first year a company
  incorporated in January–March gets under the proviso to s.2(41), and the option an LLP
  incorporated after 30 September has under s.2(1)(l).
- **Dates every obligation** the entity owes for a chosen year, from the entity's own facts.
  AOC-4 and MGT-7 run from the annual general meeting — record the date it was held and both
  move with it; with no meeting recorded the tool uses the last permissible date and says so
  on the row. A One Person Company holds no meeting and files AOC-4 within 180 days of the
  year end instead.
- **Prices the delay** where it can: a flat amount per day with no ceiling for AOC-4,
  MGT-7/7A and LLP Forms 8 and 11; a flat amount per person for late director KYC. The total
  grows every day and the board shows what tomorrow costs.
- **Refuses to price what it cannot stand behind.** DPT-3, ADT-1 and MSME-1 attract a fee
  that steps by bands of a *normal* fee which itself depends on authorised capital. Those
  rows are tracked, marked unpriced, excluded from the total, and the count of them is shown
  beside it.
- **Carries a document checklist per form**, tickable as the papers arrive, with the
  readiness of every row on the board.
- **Records what was filed**: status, date, SRN, or a reason it does not apply.
- **A practice-wide board** of every client worst first, and a flat **agenda** of everything
  still open in date order, with overdue work always included however old.
- **Exports** the calendar or the agenda as CSV, the entity register as CSV, and the pending
  work as an `.ics` file of all-day events with reminders.

## Who it's for

Practising company secretaries and the chartered accountants who keep small companies'
filings on time — the practice carrying thirty or eighty entities where nobody is paid to
notice that one of them has not filed since 2023. Equally usable by the founder of a single
private limited company, OPC or LLP.

For the fee bands and the full penalty picture of a **single** entity, see the sibling Open
MSME tool [roc-mca-llp-filing-deadline-penalty](https://sreenivas-sadhu-prabhakara.github.io/roc-mca-llp-filing-deadline-penalty/).
This one is the portfolio register; it deliberately does not duplicate that penalty
calculator.

## The named rules it implements

| Obligation | Timing | Provision |
|---|---|---|
| Annual general meeting | Six months from the close of the financial year; nine months for the first | Companies Act, 2013 s.96(1) and its first proviso |
| AOC-4 (financial statements) | Thirty days from the AGM; OPC: 180 days from the close of the year | s.137(1) and its proviso |
| MGT-7 (annual return) | Sixty days from the AGM, or from the last date it should have been held | s.92(4) |
| MGT-7A (abridged return, OPC and small company) | As MGT-7 | s.92(4) read with Rule 11, Companies (Management and Administration) Rules, 2014 |
| ADT-1 (appointment of auditor) | Fifteen days from the meeting making the appointment | s.139(1) read with Rule 4(2), Companies (Audit and Auditors) Rules, 2014 |
| DPT-3 (return of deposits) | On or before 30 June, for the position at 31 March | Rule 16, Companies (Acceptance of Deposits) Rules, 2014 |
| DIR-3 KYC | On or before 30 September of the next financial year, per DIN/DPIN holder | Rule 12A, Companies (Appointment and Qualification of Directors) Rules, 2014 |
| MSME-1 (half-yearly) | 31 October for April–September; 30 April for October–March | Specified Companies (Furnishing of information about payment to micro and small enterprise suppliers) Order, 2019, under s.405 |
| LLP Form 11 (annual return) | Sixty days from the close of the financial year — 30 May | LLP Act, 2008 s.35; Rule 25(1), LLP Rules, 2009 |
| LLP Form 8 (Statement of Account and Solvency) | Thirty days from six months after the year end — 30 October | LLP Act, 2008 s.34(2)–(3); Rule 24, LLP Rules, 2009 |
| Financial year | 1 April to 31 March; longer first year | s.2(41); LLP Act s.2(1)(l) |

**Every rate, period and threshold is editable in the tool and labelled "check current
rules".** The shipped defaults are starting points only: ₹100 per day of delay for AOC-4,
MGT-7/7A and LLP Forms 8 and 11 under s.403 read with the Companies (Registration Offices and
Fees) Rules, 2014 and the LLP Rules; ₹5,000 per person for a late DIR-3 KYC. MCA amends these
by notification, applies a multiplier to the LLP daily fee for an LLP that is not a small LLP,
and has waived or extended deadlines by general circular after the statutory date had passed.

Money is held in whole paise as an `int64` throughout — never a binary float — because a
daily fee multiplied across a year and summed over a portfolio has to come out exact.

## Install and run

Go 1.25, standard library only. No database, no package manager, no build step for the
interface.

```sh
git clone https://github.com/Sreenivas-Sadhu-Prabhakara/roc-mca-annual-compliance-calendar.git
cd roc-mca-annual-compliance-calendar
go build -o roc-mca-annual-compliance-calendar .
./roc-mca-annual-compliance-calendar -addr 127.0.0.1:8080 -data ./my-practice.json
```

Then open <http://127.0.0.1:8080>. The register is one plain JSON file at the `-data` path,
written mode 600, saved atomically. It is never committed: `*-data.json` is in `.gitignore`.

Checks:

```sh
gofmt -l .      # must print nothing
go vet ./...
go test ./...   # and go test -race ./...
```

The rules live in `internal/mca` as pure functions over fixture data — `forms.go` is the
catalog with its citations, `calendar.go` dates and prices each obligation, `entity.go` holds
the financial-year arithmetic. `server.go` is a standard-library JSON API over `store.go`, and
`web/` is the embedded interface, which works nothing out for itself.

## Scope and accuracy

A planning aid, not legal advice. Confirm every date and figure against the current Act,
Rules and MCA circulars before you rely on it or give a client a number. What it does **not**
do:

- **File anything.** There is no connection to MCA21, no credentials and no upload. The tool
  makes no outbound network request of any kind — no telemetry, no update check.
- **Model extensions and waivers.** MCA extends deadlines and waives additional fees by
  general circular, sometimes after the statutory date. The statutory dates are used. Move the
  *as of* date or edit a rate to model a relaxation.
- **Compute penalties.** The additional fee for filing late is estimated; the separate
  penalties under s.92(5), s.137(3), s.99, s.405(4) and LLP Act s.34 and s.35 are the
  Registrar's and the Tribunal's to decide and are not calculated.
- **Compute slab fees.** Where the additional fee is a multiple of a normal fee that depends
  on authorised capital — DPT-3, ADT-1, MSME-1 — the row is tracked and left unpriced rather
  than guessed. The sibling tool prices those bands for one entity.
- **Model the LLP small-LLP multiplier.** The LLP daily fee ships at the small-LLP rate;
  raise the rate on the form if your LLP is not one.
- **Cover event-based filings.** DIR-12, MGT-14, INC-22, SH-7, CHG-1, BEN-2, PAS-6, INC-20A,
  LLP Forms 3 and 4, CSR-2, AOC-4 CFS and XBRL, and anything a listed company files, are out
  of scope. This is an annual calendar. (INC-20A, a one-off within 180 days of incorporation,
  is in the sibling tool.)
- **Decide small-company status.** The s.2(85) thresholds are revised and are not hard-coded;
  tick the box yourself. The same goes for the LLP audit threshold and the MGT-8 and Form 11
  certification limits, which appear on the checklists as prompts, not tests.
- **Check the fifteen-month gap between meetings** under s.96 — only the six-month rule from
  the year end.
- **Count days both ways.** A period measured from an event counts the day of the event as
  day one, which gives the earlier of the two readings (AOC-4 on 29 October for a 30 September
  meeting), matching the sibling tool. A period from the close of a year starts the day after
  it (LLP Form 11 on 30 May). Where one day decides it, file early.
- **Import entities in bulk.** They are added one at a time through the form; the data file is
  plain JSON if you would rather paste a list into it.
- **Validate a CIN or LLPIN.** It is recorded as free text, because the formats have changed.

MIT licensed.
