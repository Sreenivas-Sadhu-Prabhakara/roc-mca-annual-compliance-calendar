package mca

import (
	"encoding/json"
	"testing"
)

func TestADailyFeeAcrossAYearIsExact(t *testing.T) {
	// This is the whole reason the type exists. A hundred rupees a day for a
	// year has to be exactly ₹36,500.00, and a float cannot promise that.
	rate := FromRupees(100)
	got := rate.Times(365)
	if got != FromRupees(36500) {
		t.Fatalf("100 a day for 365 days = %s, want 36,500.00", got)
	}
	if got.String() != "36,500.00" {
		t.Errorf("rendered as %q, want Indian grouping", got.String())
	}
}

func TestTimesRefusesNonsenseAndSaturates(t *testing.T) {
	rate := FromRupees(100)
	if got := rate.Times(0); got != 0 {
		t.Errorf("nothing late costs %s", got)
	}
	if got := rate.Times(-5); got != 0 {
		t.Errorf("a negative delay costs %s", got)
	}
	// A rate typed as the maximum, multiplied by a long delay, must not wrap
	// into a negative amount.
	if got := MaxPaise.Times(1000); got != MaxPaise {
		t.Errorf("an absurd product = %s, want the cap", got)
	}
	if MaxPaise.Times(1000).Times(2) < 0 {
		t.Error("the product went negative")
	}
}

func TestStringUsesIndianGrouping(t *testing.T) {
	cases := []struct {
		in   Paise
		want string
	}{
		{0, "0.00"},
		{1, "0.01"},
		{99, "0.99"},
		{FromRupees(100), "100.00"},
		{FromRupees(1000), "1,000.00"},
		{FromRupees(100000), "1,00,000.00"},
		{FromRupees(10000000), "1,00,00,000.00"},
		{FromRupees(5000) + 50, "5,000.50"},
		{-FromRupees(1500), "-1,500.00"},
	}
	for _, c := range cases {
		if got := c.in.String(); got != c.want {
			t.Errorf("%d paise rendered %q, want %q", int64(c.in), got, c.want)
		}
	}
}

func TestParsePaiseReadsWhatAPersonTypes(t *testing.T) {
	cases := []struct {
		in   string
		want Paise
	}{
		{"", 0},
		{"100", FromRupees(100)},
		{"100.50", FromRupees(100) + 50},
		{"100.5", FromRupees(100) + 50},
		{"1,00,000", FromRupees(100000)},
		{"₹5000", FromRupees(5000)},
		{"Rs. 5,000.00", FromRupees(5000)},
		{" 250 ", FromRupees(250)},
		{".75", 75},
		{"-100", -FromRupees(100)},
	}
	for _, c := range cases {
		got, err := ParsePaise(c.in)
		if err != nil {
			t.Errorf("ParsePaise(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParsePaise(%q) = %d paise, want %d", c.in, int64(got), int64(c.want))
		}
	}
	// Three decimal places is somebody's mistake, and rounding it silently
	// would be the tool making it for them.
	for _, bad := range []string{"100.555", "one hundred", "100rupees", "99999999999999"} {
		if _, err := ParsePaise(bad); err == nil {
			t.Errorf("ParsePaise(%q) was accepted", bad)
		}
	}
}

func TestPaiseJSONIsWholePaiseAndNeverAFloat(t *testing.T) {
	raw, err := json.Marshal(FromRupees(100) + 50)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(raw) != "10050" {
		t.Errorf("encoded as %s, want whole paise", raw)
	}
	var back Paise
	if err := json.Unmarshal([]byte("10050"), &back); err != nil || back != FromRupees(100)+50 {
		t.Errorf("decoded as %d, %v", int64(back), err)
	}
	// A hand edit of the data file in rupees still loads.
	if err := json.Unmarshal([]byte(`"1,500.25"`), &back); err != nil || back != FromRupees(1500)+25 {
		t.Errorf("a rupee string decoded as %d, %v", int64(back), err)
	}
	if err := json.Unmarshal([]byte(`"not money"`), &back); err == nil {
		t.Error("rubbish was accepted as an amount")
	}
}
