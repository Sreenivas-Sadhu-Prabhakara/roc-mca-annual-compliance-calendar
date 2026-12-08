package mca

// Every figure this tool uses lives in this file. Each one is a default that
// the user overrides inside the tool, and each one is labelled so the
// interface can print "check current rules" beside it.
//
// The reason is not caution for its own sake. MCA moves these: the additional
// fee for a late annual filing was a multiple of the normal fee before it
// became a flat daily amount; the Registrar's fee tables are amended by
// notification; the small-company thresholds have been revised more than once;
// and in several years MCA has waived or extended a deadline by general
// circular after the statutory date had already passed. A number compiled into
// a binary is out of date the moment it ships.
//
// What this tool does assert is the shape of the obligation — which form, from
// which date, measured how — because that sits in the Act and the Rules and is
// cited against each form in forms.go.

// ---------- the financial year ----------

const (
	// FYStartMonth and FYStartDay: the financial year of a company or an LLP
	// runs from 1 April to 31 March — Companies Act, 2013 s.2(41); Limited
	// Liability Partnership Act, 2008 s.2(1)(l).
	FYStartMonth = 4
	FYStartDay   = 1

	// FirstFYExtendsFromJanuary: a company incorporated on or after the 1st of
	// January of a year makes up its first financial statement to the 31st of
	// March of the *following* year — the proviso to s.2(41). So a company
	// incorporated in February 2026 has a first financial year of fourteen
	// months ending 31 March 2027, and no annual filing at all for 2025-26.
	FirstFYExtendsFromJanuary = 1

	// FirstFYExtendsFromOctoberLLP: the equivalent for an LLP, which may end
	// its first financial year on the 31st of March of the year next following
	// where it was incorporated after the 30th of September — s.2(1)(l) of the
	// LLP Act. Note the word "may": for an LLP this is an option, so the tool
	// offers it as a tick box on the entity rather than applying it silently.
	FirstFYExtendsFromOctoberLLP = 9
)

// ---------- periods, in the units the Act uses ----------

const (
	// AGMMonthsFromFYEnd: an annual general meeting is held within six months
	// from the date of closing of the financial year — Companies Act, 2013
	// s.96(1).
	AGMMonthsFromFYEnd = 6
	// FirstAGMMonthsFromFYEnd: a company holds its first annual general
	// meeting within nine months from the closing of its first financial year
	// — the first proviso to s.96(1).
	FirstAGMMonthsFromFYEnd = 9

	// AOC4DaysFromAGM: the financial statements are filed within thirty days
	// of the annual general meeting — s.137(1).
	AOC4DaysFromAGM = 30
	// AOC4OPCDaysFromFYEnd: a One Person Company files within one hundred and
	// eighty days from the closure of the financial year — the proviso to
	// s.137(1), which is how a company with no annual general meeting files at
	// all.
	AOC4OPCDaysFromFYEnd = 180

	// MGT7DaysFromAGM: the annual return is filed within sixty days from the
	// date of the annual general meeting, or where no meeting is held, from
	// the date on which it should have been held — s.92(4).
	MGT7DaysFromAGM = 60

	// ADT1DaysFromAppointment: notice of the appointment of an auditor is
	// filed within fifteen days of the meeting at which the appointment is
	// made — s.139(1) and Rule 4(2) of the Companies (Audit and Auditors)
	// Rules, 2014.
	ADT1DaysFromAppointment = 15

	// LLP11DaysFromFYEnd: an LLP files its annual return within sixty days of
	// the closure of the financial year — LLP Act s.35 and Rule 25(1) of the
	// LLP Rules, 2009. For a 31 March year end that is 30 May.
	LLP11DaysFromFYEnd = 60
	// LLP8MonthsFromFYEnd and LLP8DaysFromHalfYear: the Statement of Account
	// and Solvency is filed within thirty days from the end of six months of
	// the financial year to which it relates — LLP Act s.34(2)–(3) and Rule 24
	// of the LLP Rules, 2009. Six months on from a 31 March year end is 30
	// September, and thirty days after that is 30 October, which is the date
	// every LLP practitioner works to.
	LLP8MonthsFromFYEnd  = 6
	LLP8DaysFromHalfYear = 30
)

// Fixed calendar dates set by the rule itself rather than measured from an
// event. Month then day.
var (
	// DPT3Due: the return of deposits, with the position as at 31 March, is
	// filed on or before the 30th of June every year — Rule 16 of the
	// Companies (Acceptance of Deposits) Rules, 2014.
	DPT3Due = monthDay{6, 30}
	// DIR3KYCDue: every individual holding a Director Identification Number as
	// on the 31st of March of a financial year files the KYC on or before the
	// 30th of September of the immediately next financial year — Rule 12A of
	// the Companies (Appointment and Qualification of Directors) Rules, 2014.
	DIR3KYCDue = monthDay{9, 30}
	// MSME1H1Due and MSME1H2Due: the half-yearly return of outstanding dues to
	// micro and small enterprise suppliers is filed by the 31st of October for
	// April to September, and by the 30th of April for October to March — the
	// Specified Companies (Furnishing of information about payment to micro and
	// small enterprise suppliers) Order, 2019, made under s.405 of the
	// Companies Act, 2013.
	MSME1H1Due = monthDay{10, 31}
	MSME1H2Due = monthDay{4, 30}
)

type monthDay struct {
	month int
	day   int
}

// MSMEOverdueDays is the forty-five days from acceptance of goods or services
// after which a payment to a micro or small enterprise is an outstanding due
// that has to be reported — s.15 of the Micro, Small and Medium Enterprises
// Development Act, 2006, which the 2019 Order under s.405 hangs on. It is here
// as a note for the checklist and is not used in any arithmetic.
const MSMEOverdueDays = 45

// ---------- additional fee defaults ----------
//
// These are starting points, not a published table this tool can stand behind
// year on year. Confirm them against the Companies (Registration Offices and
// Fees) Rules, 2014 as amended, the LLP Rules, and any MCA circular for the
// year in question, before you quote an exposure figure to a client.

const (
	// DefaultDailyAdditionalFeeRupees is ₹100 a day. The additional fee for a
	// late AOC-4 or MGT-7 is a flat amount per day of delay with no ceiling
	// under s.403 read with the Fees Rules, and ₹100 is the amount in force
	// when this was written. It is the figure that makes this tool worth
	// running: the exposure does not stop growing.
	DefaultDailyAdditionalFeeRupees = 100

	// DefaultLLPDailyAdditionalFeeRupees is ₹100 a day for a late LLP Form 8
	// or Form 11. The LLP Rules apply a multiplier to this for an LLP that is
	// not a small LLP, and the multiplier has been amended; the tool does not
	// model it. Raise the rate on the form if your LLP is not a small LLP.
	DefaultLLPDailyAdditionalFeeRupees = 100

	// DefaultDIR3KYCFeeRupees is ₹5,000, the fee payable for filing DIR-3 KYC
	// after the due date — charged per person, per Rule 12A read with the Fees
	// Rules. It is a one-off on reactivation of the deactivated DIN and does
	// not grow with the delay.
	DefaultDIR3KYCFeeRupees = 5000
)

// ---------- reminder tiers ----------

// The default tiers, in days before the due date. Sixty days is the point at
// which an audit that has not started can still be finished calmly; thirty is
// the last comfortable moment to circulate accounts; seven is a scramble.
// These are this tool's own convention and no part of any rule.
const (
	DefaultNoticeDays = 60
	DefaultWarnDays   = 30
	DefaultUrgentDays = 7
)

// MaxTierDays caps a tier so a mistyped figure cannot turn the whole calendar
// red.
const MaxTierDays = 3650

// DefaultAgendaDays is how far ahead the practice agenda looks by default.
const DefaultAgendaDays = 45

// ---------- sanity caps ----------

const (
	// MaxEntities caps the register. A one-person practice carries tens of
	// clients and a busy firm a few hundred; the cap exists so a broken import
	// cannot fill the disk.
	MaxEntities = 2000
	// MaxDINHolders caps the directors on one entity.
	MaxDINHolders = 200
	// MaxTextLen caps every free-text field, so a pasted document cannot bloat
	// the data file.
	MaxTextLen = 500
	// EarliestYear is the year the Companies Act, 2013 came into force. An
	// incorporation date before it is accepted — plenty of companies are older
	// — but a date before 1850 is a typo.
	EarliestYear = 1850
	// LatestYear stops a date typed with a transposed year from generating a
	// thousand financial years.
	LatestYear = 2200
)
