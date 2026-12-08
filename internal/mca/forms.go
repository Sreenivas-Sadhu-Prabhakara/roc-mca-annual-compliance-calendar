package mca

import (
	"fmt"
	"strings"
)

// FormCode is the MCA form, written the way the portal writes it. AGM is not a
// form — it is the meeting the two biggest filings are measured from — but it
// sits in the same list because it is a dated obligation with its own papers
// and because an AGM that was never held is the single most common reason a
// small company's filings are late.
type FormCode string

const (
	FormAGM     FormCode = "AGM"
	FormAOC4    FormCode = "AOC-4"
	FormMGT7    FormCode = "MGT-7"
	FormMGT7A   FormCode = "MGT-7A"
	FormADT1    FormCode = "ADT-1"
	FormDPT3    FormCode = "DPT-3"
	FormDIR3KYC FormCode = "DIR-3 KYC"
	FormMSME1   FormCode = "MSME-1"
	FormLLP8    FormCode = "LLP Form 8"
	FormLLP11   FormCode = "LLP Form 11"
)

// Basis is how the due date is arrived at, which decides what the tool needs
// from the user before it can date the obligation at all.
type Basis string

const (
	// BasisFYEnd: a period measured from the close of the financial year.
	BasisFYEnd Basis = "fy-end"
	// BasisFixedDate: a date written into the rule, the same every year.
	BasisFixedDate Basis = "fixed-date"
	// BasisAGM: a period measured from the annual general meeting — from the
	// date it was actually held, or from the last date it could lawfully have
	// been held if it was not.
	BasisAGM Basis = "agm"
	// BasisEvent: a period measured from something the user records, such as
	// the meeting at which the auditor was appointed. Without that date the
	// obligation is listed and left undated.
	BasisEvent Basis = "event"
)

// FeeKind is how being late is priced.
type FeeKind string

const (
	// FeePerDay: a flat amount for every day of delay, with no ceiling.
	FeePerDay FeeKind = "per-day"
	// FeePerPerson: a flat amount for each person who filed late.
	FeePerPerson FeeKind = "per-person"
	// FeeSlab: a multiple of the normal filing fee, stepping up by bands of
	// delay. This tool does not compute it — see the note on the form.
	FeeSlab FeeKind = "slab"
	// FeeNone: no additional fee attaches to this obligation, because it is
	// not a filing. Missing it has other consequences, which the form's note
	// describes.
	FeeNone FeeKind = "none"
)

// Period is how often the obligation falls inside one financial year.
type Period string

const (
	PeriodAnnual Period = "annual"
	// PeriodHalfYear: twice a year. The calendar generates two items for one
	// financial year, April–September and October–March.
	PeriodHalfYear Period = "half-year"
)

// Form is everything the tool knows about one obligation. The Rule field is
// the citation, and nothing is listed here without one.
type Form struct {
	Code FormCode `json:"code"`
	// Name is what the form is, in words a client understands.
	Name string `json:"name"`
	// What it is for, one sentence.
	What string `json:"what"`
	// Rule is the provision that creates the obligation, by name and number.
	Rule string `json:"rule"`
	// DueRule is the timing in the words of the provision.
	DueRule string `json:"dueRule"`
	Basis   Basis  `json:"basis"`
	Period  Period `json:"period"`
	// Kinds are the entity kinds the form applies to.
	Kinds []EntityKind `json:"kinds"`
	// FeeKind and DefaultFee are the starting point for the late-fee estimate.
	// Every rate is editable in the tool; DefaultFee is zero where the tool
	// refuses to assert one.
	FeeKind    FeeKind `json:"feeKind"`
	DefaultFee Paise   `json:"defaultFee"`
	// FeeNote says what the rate is and what it is not.
	FeeNote string `json:"feeNote"`
	// Checklist is the papers that have to exist before the form can be filed.
	Checklist []string `json:"checklist"`
}

// AppliesTo reports whether the form is on this kind of entity's calendar at
// all. Conditions that depend on the entity's own facts — whether it is a
// small company, whether it has micro and small suppliers overdue — are
// applied in calendar.go, not here.
func (f Form) AppliesTo(kind EntityKind) bool {
	for _, k := range f.Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// company is every incorporated-company kind, as against an LLP.
var companyKinds = []EntityKind{KindPrivate, KindPublic, KindOPC}

// forms is the catalog, in the order a practitioner works through a year.
var forms = []Form{
	{
		Code:    FormAGM,
		Name:    "Annual general meeting",
		What:    "The meeting at which the members adopt the audited accounts. Not a filing, but AOC-4 and MGT-7 are both measured from it, so an AGM that slipped moves two deadlines with it.",
		Rule:    "Companies Act, 2013 s.96(1)",
		DueRule: "Within six months from the close of the financial year; within nine months for a company's first annual general meeting. A One Person Company is outside s.96(1) and holds none.",
		Basis:   BasisFYEnd,
		Period:  PeriodAnnual,
		Kinds:   []EntityKind{KindPrivate, KindPublic},
		FeeKind: FeeNone,
		FeeNote: "No additional fee: this is a meeting, not a form. Not holding it is an offence under s.99 for which the Tribunal and the Registrar have their own powers, and it pushes AOC-4 and MGT-7 late as well.",
		Checklist: []string{
			"Notice of at least twenty-one clear days to every member, director and auditor",
			"Audited financial statements, auditor's report and board's report ready to lay before the meeting",
			"Board resolution approving the accounts and calling the meeting",
			"Quorum confirmed and the proxy register maintained",
			"Minutes entered in the minute book and signed",
		},
	},
	{
		Code:       FormAOC4,
		Name:       "Filing of financial statements",
		What:       "The audited balance sheet, profit and loss account and the reports that go with them, filed with the Registrar.",
		Rule:       "Companies Act, 2013 s.137(1)",
		DueRule:    "Within thirty days of the annual general meeting. A One Person Company files within one hundred and eighty days from the close of the financial year, because it holds no meeting.",
		Basis:      BasisAGM,
		Period:     PeriodAnnual,
		Kinds:      companyKinds,
		FeeKind:    FeePerDay,
		DefaultFee: FromRupees(DefaultDailyAdditionalFeeRupees),
		FeeNote:    "An additional fee for every day of delay, with no ceiling, under s.403 read with the Companies (Registration Offices and Fees) Rules, 2014. The daily amount is editable — check current rules. The separate penalty under s.137(3) is for the Registrar to decide and is not estimated here.",
		Checklist: []string{
			"Audited balance sheet and profit and loss account, signed by the directors and the auditor",
			"Auditor's report",
			"Board's report with its annexures",
			"AOC-2 particulars of related party contracts and arrangements, if any",
			"AOC-1 statement of subsidiaries, associates and joint ventures, if any",
			"The resolution of the annual general meeting adopting the accounts",
			"Secretarial audit report, where the company is required to obtain one",
			"Digital signature of a director, and certification by a professional where required",
		},
	},
	{
		Code:       FormMGT7,
		Name:       "Annual return",
		What:       "The company's own record of its members, directors, capital, indebtedness and meetings for the year.",
		Rule:       "Companies Act, 2013 s.92(4)",
		DueRule:    "Within sixty days from the date of the annual general meeting, or where no meeting was held, from the last date on which it should have been held.",
		Basis:      BasisAGM,
		Period:     PeriodAnnual,
		Kinds:      []EntityKind{KindPrivate, KindPublic},
		FeeKind:    FeePerDay,
		DefaultFee: FromRupees(DefaultDailyAdditionalFeeRupees),
		FeeNote:    "An additional fee for every day of delay, with no ceiling, under s.403 read with the Companies (Registration Offices and Fees) Rules, 2014. Editable — check current rules. The penalty under s.92(5) is separate and is not estimated here.",
		Checklist: []string{
			"Register of members and the register of transfers, written up to the financial year end",
			"List of directors and key managerial personnel, with every change during the year and its date",
			"Details of shares, debentures and other securities, and of any change in capital",
			"Indebtedness at the financial year end",
			"Meetings of members, of the board and of its committees, with attendance",
			"Penalties, punishments or compounding of offences during the year, if any",
			"MGT-8 certificate from a practising company secretary, where the company is required to obtain one",
			"Digital signature of a director, and of the company secretary where there is one",
		},
	},
	{
		Code:       FormMGT7A,
		Name:       "Abridged annual return",
		What:       "The shorter annual return prescribed for a One Person Company and for a small company.",
		Rule:       "Companies Act, 2013 s.92(4) read with Rule 11 of the Companies (Management and Administration) Rules, 2014",
		DueRule:    "Within sixty days from the date of the annual general meeting, or where no meeting was held, from the last date on which it should have been held. For a One Person Company the date it should have been held is taken as the end of the sixth month after the financial year end.",
		Basis:      BasisAGM,
		Period:     PeriodAnnual,
		Kinds:      companyKinds,
		FeeKind:    FeePerDay,
		DefaultFee: FromRupees(DefaultDailyAdditionalFeeRupees),
		FeeNote:    "The same daily additional fee as MGT-7. Editable — check current rules.",
		Checklist: []string{
			"Register of members, written up to the financial year end",
			"List of directors with every change during the year and its date",
			"Details of shares and of any change in capital",
			"Indebtedness at the financial year end",
			"Meetings of members and of the board, with attendance",
			"Penalties, punishments or compounding of offences during the year, if any",
			"Digital signature of a director",
		},
	},
	{
		Code:    FormADT1,
		Name:    "Notice of appointment of auditor",
		What:    "Intimation to the Registrar of the auditor the members appointed.",
		Rule:    "Companies Act, 2013 s.139(1) read with Rule 4(2) of the Companies (Audit and Auditors) Rules, 2014",
		DueRule: "Within fifteen days of the meeting at which the auditor is appointed. Record the date of that meeting on the entity for the tool to date it.",
		Basis:   BasisEvent,
		Period:  PeriodAnnual,
		Kinds:   companyKinds,
		FeeKind: FeeSlab,
		FeeNote: "The additional fee is a multiple of the normal filing fee, stepping up by bands of delay under the Companies (Registration Offices and Fees) Rules, 2014, and the normal fee itself depends on authorised capital. This tool does not compute it: the sibling Open MSME tool roc-mca-llp-filing-deadline-penalty prices the delay bands for one entity. Here the obligation is tracked and the exposure left at nil rather than guessed.",
		Checklist: []string{
			"Written consent of the auditor to the appointment",
			"Certificate from the auditor of eligibility under s.141",
			"Members' resolution appointing the auditor, with the term",
			"Intimation of the appointment sent to the auditor",
		},
	},
	{
		Code:    FormDPT3,
		Name:    "Return of deposits",
		What:    "The annual return of deposits, and of money received that is not treated as a deposit, as the position stood at the financial year end.",
		Rule:    "Rule 16 of the Companies (Acceptance of Deposits) Rules, 2014",
		DueRule: "On or before the 30th of June every year, for the position as at the 31st of March.",
		Basis:   BasisFixedDate,
		Period:  PeriodAnnual,
		Kinds:   companyKinds,
		FeeKind: FeeSlab,
		FeeNote: "Additional fee by band of delay under the Companies (Registration Offices and Fees) Rules, 2014, on top of the normal fee for the company's authorised capital. Not computed here — see the note on ADT-1.",
		Checklist: []string{
			"Auditor's certificate on the return",
			"Particulars of deposits outstanding at the 31st of March",
			"Particulars of money received that is not treated as a deposit, with the ledger behind it",
			"Credit rating, where the company accepts deposits from the public",
			"Deposit insurance and trust deed particulars, where applicable",
		},
	},
	{
		Code:       FormDIR3KYC,
		Name:       "Director KYC",
		What:       "Annual re-verification of every person who holds a Director Identification Number. Miss it and the DIN is deactivated, which stops that person signing any filing for any company.",
		Rule:       "Rule 12A of the Companies (Appointment and Qualification of Directors) Rules, 2014",
		DueRule:    "On or before the 30th of September of the financial year immediately after the one in which the person held the number on the 31st of March.",
		Basis:      BasisFixedDate,
		Period:     PeriodAnnual,
		Kinds:      []EntityKind{KindPrivate, KindPublic, KindOPC, KindLLP},
		FeeKind:    FeePerPerson,
		DefaultFee: FromRupees(DefaultDIR3KYCFeeRupees),
		FeeNote:    "A flat fee per person on reactivating a deactivated number, ₹5,000 when this was written, under Rule 12A read with the Fees Rules. It does not grow with the delay. Editable — check current rules, and note MCA has changed the KYC mechanics more than once, including a web-based variant for a holder with nothing to change.",
		Checklist: []string{
			"A personal mobile number and personal email address for each holder, not shared with anybody else",
			"One-time password verification completed on both",
			"PAN, and Aadhaar or passport, as proof of identity",
			"Proof of the present residential address",
			"Form certified by a practising professional and digitally signed by the holder",
		},
	},
	{
		Code:    FormMSME1,
		Name:    "Half-yearly return of dues to micro and small suppliers",
		What:    "A return of what the company still owes its micro and small enterprise suppliers past the payment period, filed twice a year.",
		Rule:    "Specified Companies (Furnishing of information about payment to micro and small enterprise suppliers) Order, 2019, made under s.405 of the Companies Act, 2013",
		DueRule: "By the 31st of October for April to September, and by the 30th of April for October to March.",
		Basis:   BasisFixedDate,
		Period:  PeriodHalfYear,
		Kinds:   companyKinds,
		FeeKind: FeeSlab,
		FeeNote: "Default under s.405(4) is for the Registrar to pursue; the ordinary additional-fee bands apply to a late filing. Not computed here — see the note on ADT-1.",
		Checklist: []string{
			"Ledger of micro and small enterprise suppliers as at the half-year end",
			"Udyam registration number of each supplier relied on",
			"Amounts outstanding beyond the payment period, with the due date of each",
			"Reasons for the delay in payment",
		},
	},
	{
		Code:       FormLLP11,
		Name:       "LLP annual return",
		What:       "The LLP's annual return of its partners and their contributions.",
		Rule:       "Limited Liability Partnership Act, 2008 s.35 read with Rule 25(1) of the LLP Rules, 2009",
		DueRule:    "Within sixty days of the closure of the financial year, which for a 31 March year end is the 30th of May.",
		Basis:      BasisFYEnd,
		Period:     PeriodAnnual,
		Kinds:      []EntityKind{KindLLP},
		FeeKind:    FeePerDay,
		DefaultFee: FromRupees(DefaultLLPDailyAdditionalFeeRupees),
		FeeNote:    "An additional fee for every day of delay under the LLP Rules, 2009. ₹100 a day is the small-LLP rate when this was written; the Rules apply a multiplier for an LLP that is not a small LLP, and this tool does not model it — raise the rate instead. Editable — check current rules.",
		Checklist: []string{
			"Details of every partner and designated partner, with contribution agreed and contribution received",
			"Every change in partners during the year, with dates and the Form 3/Form 4 filings behind them",
			"Particulars of other bodies corporate and LLPs in which the partners are directors or partners",
			"Certificate from a practising company secretary, where turnover or contribution exceeds the prescribed limit — check current rules",
			"Digital signatures of two designated partners",
		},
	},
	{
		Code:       FormLLP8,
		Name:       "Statement of Account and Solvency",
		What:       "The LLP's accounts for the year and the designated partners' declaration of solvency.",
		Rule:       "Limited Liability Partnership Act, 2008 s.34(2) and (3) read with Rule 24 of the LLP Rules, 2009",
		DueRule:    "Within thirty days from the end of six months of the financial year, which for a 31 March year end is the 30th of October.",
		Basis:      BasisFYEnd,
		Period:     PeriodAnnual,
		Kinds:      []EntityKind{KindLLP},
		FeeKind:    FeePerDay,
		DefaultFee: FromRupees(DefaultLLPDailyAdditionalFeeRupees),
		FeeNote:    "The same daily additional fee as Form 11, with the same caveat about the multiplier for an LLP that is not a small LLP. Editable — check current rules.",
		Checklist: []string{
			"Statement of account and solvency as at the 31st of March, signed by two designated partners",
			"Statement of contribution received and of contribution still due",
			"Auditor's report, where the LLP's accounts have to be audited — check the current turnover and contribution thresholds",
			"Disclosure of related party transactions and of contingent liabilities",
			"Certificate of a chartered accountant, company secretary or cost accountant",
		},
	},
}

// AllForms is the catalog, copied so a caller cannot edit it.
func AllForms() []Form {
	out := make([]Form, len(forms))
	copy(out, forms)
	return out
}

// FormByCode looks a form up.
func FormByCode(code FormCode) (Form, bool) {
	for _, f := range forms {
		if f.Code == code {
			return f, true
		}
	}
	return Form{}, false
}

// ParseFormCode reads a form code as the interface or a CSV gives it, case and
// spacing insensitive, so "aoc-4", "AOC4" and "AOC-4" are all the same form.
func ParseFormCode(raw string) (FormCode, error) {
	want := normaliseCode(raw)
	if want == "" {
		return "", fmt.Errorf("no form was named")
	}
	for _, f := range forms {
		if normaliseCode(string(f.Code)) == want {
			return f.Code, nil
		}
	}
	// "Form 8" and "Form 11" without the LLP prefix are what the portal calls
	// them once you are inside an LLP, so accept those too.
	switch want {
	case "form8", "8":
		return FormLLP8, nil
	case "form11", "11":
		return FormLLP11, nil
	}
	return "", fmt.Errorf("%q is not a form this tool tracks", strings.TrimSpace(raw))
}

func normaliseCode(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(raw) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		}
	}
	return b.String()
}
