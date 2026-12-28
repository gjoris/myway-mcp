package myway

import (
	"strings"
	"testing"
)

func TestHeatPumpModelRules(t *testing.T) {
	cases := []struct {
		make, model string
		year        int
		status      string // expected Flag.Status when nothing is mentioned
		optional    bool   // expect the "optional on this model" note
	}{
		{"AUDI", "Q6 e-tron", 2025, "standard", false},
		{"AUDI", "SQ6 e-tron", 2026, "standard", false},
		{"AUDI", "Q6 Sportback e-tron", 2025, "standard", false},
		{"AUDI", "Q6 e-tron", 2023, "not mentioned", false},
		{"AUDI", "Q8 e-tron Sportback", 2024, "standard", false},
		{"AUDI", "SQ8 e-tron Sportback", 2023, "standard", false},
		{"AUDI", "e-tron Sportback", 2021, "standard", false},
		{"AUDI", "e-tron", 2022, "standard", false},
		{"AUDI", "e-tron", 2019, "not mentioned", false},
		{"AUDI", "E-tron GT", 2021, "standard", false},
		{"AUDI", "RS e-tron GT", 2024, "standard", false},
		{"AUDI", "A6 Avant e-tron", 2025, "standard", false},
		{"AUDI", "S6 Sportback e-tron", 2025, "standard", false},
		{"VOLKSWAGEN", "E-Transporter T7 32 Caravelle Swb", 2025, "standard", false},
		{"AUDI", "Q4 e-tron", 2023, "not mentioned", true},
		{"AUDI", "Q4 Sportback e-tron", 2022, "not mentioned", true},
		{"AUDI", "A2 e-tron", 2026, "not mentioned", true},
		{"VOLKSWAGEN", "ID.3", 2022, "not mentioned", true},
		{"VOLKSWAGEN", "ID.3 Neo", 2026, "not mentioned", true},
		{"VOLKSWAGEN", "ID.7 Tourer", 2025, "not mentioned", true},
		{"VOLKSWAGEN", "ID.Buzz Lwb", 2025, "not mentioned", true},
		{"VOLKSWAGEN", "ID.Polo", 2026, "not mentioned", true},
		{"SKODA", "Enyaq Coupé", 2024, "not mentioned", true},
		{"SKODA", "Elroq", 2025, "not mentioned", true},
		{"CUPRA", "Born", 2023, "not mentioned", true},
		{"CUPRA", "Tavascan", 2025, "not mentioned", true},
		{"CITROEN", "e-C3", 2025, "not mentioned", false},
		{"AUDI", "Q6 e-tron", 0, "not mentioned", false},
	}
	for _, tc := range cases {
		f := heatPumpFlag(tc.make, tc.model, tc.year, "", "", nil)
		if f.Status != tc.status {
			t.Errorf("%s %s %d: status %q, want %q", tc.make, tc.model, tc.year, f.Status, tc.status)
		}
		if tc.status == "standard" && (!f.Present || !strings.Contains(f.Source, "https://")) {
			t.Errorf("%s %s: standard flag needs present=true and a source URL: %+v", tc.make, tc.model, f)
		}
		if got := strings.Contains(f.Note, "optional"); got != tc.optional {
			t.Errorf("%s %s %d: note %q, optional note expected %v", tc.make, tc.model, tc.year, f.Note, tc.optional)
		}
	}
}

func TestHeatPumpTextWinsOverRules(t *testing.T) {
	f := heatPumpFlag("VOLKSWAGEN", "ID.3", 2024, "", "Met warmtepomp en trekhaak", nil)
	if !f.Present || f.Status != "yes" || f.Source != "seller comment text" {
		t.Errorf("mentioned on optional model: %+v", f)
	}
	f = heatPumpFlag("CUPRA", "Born", 2024, "", "", []Equipment{{Key: "EXTRA", Value: "Winter Performance Pack"}})
	if !f.Present || f.Status != "yes" {
		t.Errorf("Cupra Winter Performance Pack: %+v", f)
	}
	f = heatPumpFlag("CUPRA", "Raval", 2026, "", "Incluye bomba de calor", nil)
	if !f.Present {
		t.Errorf("Spanish wording: %+v", f)
	}
	f = heatPumpFlag("AUDI", "Q6 e-tron", 2025, "", "Wagen zonder warmtepomp", nil)
	if f.Present || f.Status != "no" || f.Source != "seller comment text" {
		t.Errorf("negation must win over the model rule: %+v", f)
	}
	for _, neg := range []string{"geen warmtepomp", "sans pompe à chaleur", "ohne Wärmepumpe", "without heat pump"} {
		if f := heatPumpFlag("VOLKSWAGEN", "ID.4", 2023, neg, "", nil); f.Status != "no" {
			t.Errorf("%q: %+v", neg, f)
		}
	}
	f = heatPumpFlag("SKODA", "Peaq", 2026, "", "", []Equipment{{Key: "WINTER PACKAGE", Value: "Pack winter"}})
	if f.Present {
		t.Errorf("a winter pack is not a heat pump: %+v", f)
	}
}
