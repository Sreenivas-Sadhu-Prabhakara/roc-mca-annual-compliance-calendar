package mca

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Paise is an amount of Indian rupees held in whole paise. Additional fees
// here are multiplied by a day count and added across a whole portfolio of
// client entities, and a binary float cannot be trusted to do either: a
// hundred rupees a day for three hundred and sixty-five days has to come out
// at exactly ₹36,500 and not ₹36,499.999999999996.
//
// One hundred paise make a rupee. The type is an int64, which runs to about
// ninety-two thousand crore rupees — far past any additional fee.
type Paise int64

// Rupee is one rupee in paise.
const Rupee Paise = 100

// MaxPaise caps any amount somebody types, at ten crore rupees. It exists so
// a mistyped rate cannot produce an exposure figure in the lakhs of crores and
// so the day multiplication below cannot overflow.
const MaxPaise Paise = 10_00_00_000 * Rupee

// FromRupees converts a whole number of rupees.
func FromRupees(rupees int64) Paise { return Paise(rupees) * Rupee }

// Times multiplies an amount by a count — a rate by a number of days late, or
// a per-person fee by a number of directors. It saturates at MaxPaise rather
// than overflowing, so an absurd input produces an absurd-but-finite number
// the user can see is wrong instead of a negative one they cannot.
func (p Paise) Times(n int) Paise {
	if n <= 0 || p <= 0 {
		return 0
	}
	if p > MaxPaise/Paise(n) {
		return MaxPaise
	}
	return p * Paise(n)
}

// String renders the amount in rupees with two decimals and Indian digit
// grouping: 36500 rupees is "36,500.00", and a crore is "1,00,00,000.00".
func (p Paise) String() string {
	negative := p < 0
	if negative {
		p = -p
	}
	whole := int64(p / Rupee)
	fraction := int64(p % Rupee)
	out := groupIndian(whole) + "." + fmt.Sprintf("%02d", fraction)
	if negative {
		return "-" + out
	}
	return out
}

// groupIndian puts a comma after the last three digits and then after every
// two, which is how an amount is written on an Indian invoice.
func groupIndian(n int64) string {
	digits := strconv.FormatInt(n, 10)
	if len(digits) <= 3 {
		return digits
	}
	head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	if head != "" {
		parts = append([]string{head}, parts...)
	}
	return strings.Join(parts, ",") + "," + tail
}

// ParsePaise reads an amount of rupees as a person types it — "100", "100.50",
// "1,00,000", "₹5000" — and refuses anything with more than two decimal places
// rather than rounding somebody's money silently.
func ParsePaise(raw string) (Paise, error) {
	cleaned := strings.NewReplacer(",", "", " ", "", "₹", "", "Rs.", "", "Rs", "", "INR", "").Replace(raw)
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" {
		return 0, nil
	}
	negative := strings.HasPrefix(cleaned, "-")
	cleaned = strings.TrimPrefix(cleaned, "-")
	cleaned = strings.TrimPrefix(cleaned, "+")

	rupees, fraction, hasFraction := strings.Cut(cleaned, ".")
	if rupees == "" {
		rupees = "0"
	}
	whole, err := strconv.ParseInt(rupees, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount in rupees", raw)
	}
	var paise int64
	if hasFraction {
		switch len(fraction) {
		case 0:
		case 1:
			digit, err := strconv.ParseInt(fraction, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("%q is not an amount in rupees", raw)
			}
			paise = digit * 10
		case 2:
			pair, err := strconv.ParseInt(fraction, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("%q is not an amount in rupees", raw)
			}
			paise = pair
		default:
			return 0, fmt.Errorf("%q has more than two decimal places; rupees go to paise and no further", raw)
		}
	}
	if whole > int64(MaxPaise/Rupee) {
		return 0, fmt.Errorf("%q is larger than this tool will work with", raw)
	}
	total := Paise(whole)*Rupee + Paise(paise)
	if negative {
		total = -total
	}
	return total, nil
}

// MarshalJSON writes the amount as a whole number of paise, so the data file
// never holds a float and a saved exposure reloads as the same number.
func (p Paise) MarshalJSON() ([]byte, error) { return json.Marshal(int64(p)) }

// UnmarshalJSON accepts whole paise, and also a string of rupees from a hand
// edit of the data file.
func (p *Paise) UnmarshalJSON(raw []byte) error {
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		*p = Paise(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("could not read an amount from %s", string(raw))
	}
	parsed, err := ParsePaise(s)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}
