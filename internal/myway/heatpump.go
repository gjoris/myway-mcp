package myway

import (
	"regexp"
	"strings"
)

var (
	heatPumpWords = `(?:warmtepomp|heat[\s-]?pump|w[äa]rmepumpe|pompe\s+[àa]\s+chaleur|bomba\s+de\s+calor)`
	heatPumpRe    = regexp.MustCompile(`(?i)` + heatPumpWords + `|winter\s+performance`)
	heatPumpNegRe = regexp.MustCompile(`(?i)\b(?:zonder|geen|sans|ohne|without|no|sin)\s+(?:\S+\s+){0,2}?` + heatPumpWords)
)

// heatPumpRule says whether a heat pump is standard or optional on a model.
// Researched 2026-12-28; only rules with a clear source claim "standard".
// Skoda is optional in Belgium even where German lists say standard.
type heatPumpRule struct {
	make     string
	model    *regexp.Regexp // matched against the lower-case model name
	from, to int            // first-registration years, 0 = open
	standard bool
	source   string
}

var heatPumpRules = []heatPumpRule{
	{"AUDI", regexp.MustCompile(`^s?q6\b.*e-tron`), 2024, 0, true,
		"Audi Benelux price list: https://media.audi.com/is/content/audi/country/nl/assets/pdf/prijslijsten/Prijslijst-Audi-Q6-e-tron-2508b.pdf"},
	{"AUDI", regexp.MustCompile(`^s?q8\b.*e-tron`), 2023, 0, true,
		"Audi DE price list: https://media.audi.com/is/content/audi/nemo/models/misc/pdf/my-2025/preislisten/preisliste_q8-suv-etron_q8-sportback-e-tron_sq8-suv-e-tron_sq8-sportback-e-tron.pdf"},
	{"AUDI", regexp.MustCompile(`^e-tron(?: s)?(?: sportback)?$`), 2020, 2022, true,
		"ADAC (standard 03/2020–07/2022): https://www.adac.de/rund-ums-fahrzeug/autokatalog/marken-modelle/audi/e-tron/ge/308817/"},
	{"AUDI", regexp.MustCompile(`e-tron gt$`), 2021, 0, true,
		"Audi press release: https://www.audi.com/de/medieninformationen/der-neue-audi-e-tron-gtein-meisterwerk-das-elektrisiert-16054"},
	{"AUDI", regexp.MustCompile(`^[as]6\b.*e-tron`), 2025, 0, true,
		"Audi DE price list (Belgian list not checked): https://emea-dam.audi.com/adobe/assets/urn:aaid:aem:cc182a26-a1cf-4198-a2ab-2eab8229dcdd/original/as/Audi_A6_e-tron_Preisliste_MJ26_ab_01.01.2026_DE.pdf"},
	{"VOLKSWAGEN", regexp.MustCompile(`^e-transporter`), 2025, 0, true,
		"VW NL price list (Belgian list not checked): https://www.vwbedrijfswagens.nl/idhub/content/dam/onehub_nfz/importers/nl/downloads/prijslijsten-en-brochures/nieuwe-e-transporter/Prijslijst-nieuwe-e-Transporter.pdf"},
	{"VOLKSWAGEN", regexp.MustCompile(`^id\.`), 0, 0, false, ""},
	{"AUDI", regexp.MustCompile(`^(?:q4|a2)\b`), 0, 0, false, ""},
	{"SKODA", regexp.MustCompile(`^(?:enyaq|elroq|epiq|peaq)\b`), 0, 0, false, ""},
	{"CUPRA", regexp.MustCompile(`^(?:born|tavascan|raval)\b`), 0, 0, false, ""},
}

func (r heatPumpRule) matches(carMake, model string, year int) bool {
	if !strings.EqualFold(r.make, carMake) || !r.model.MatchString(strings.ToLower(model)) {
		return false
	}
	if r.from == 0 && r.to == 0 {
		return true
	}
	return year != 0 && year >= r.from && (r.to == 0 || year <= r.to)
}

// heatPumpFlag decides the heat_pump flag. Text in the listing wins (a
// negation such as "zonder warmtepomp" first); otherwise a model rule may
// say it is standard, or that it is optional and so unknown.
func heatPumpFlag(carMake, model string, year int, version, comment string, eq []Equipment) Flag {
	type text struct{ source, s string }
	texts := make([]text, 0, len(eq)+2)
	for _, e := range eq {
		texts = append(texts, text{"equipment: " + e.Value, e.Key + " " + e.Value})
	}
	texts = append(texts, text{"version text", version}, text{"seller comment text", comment})
	for _, t := range texts {
		if heatPumpNegRe.MatchString(t.s) {
			return Flag{Status: "no", Source: t.source}
		}
		if heatPumpRe.MatchString(t.s) {
			return Flag{Present: true, Status: "yes", Source: t.source}
		}
	}
	for _, r := range heatPumpRules {
		if !r.matches(carMake, model, year) {
			continue
		}
		if r.standard {
			return Flag{Present: true, Status: "standard", Source: "standard on this model and year: " + r.source}
		}
		return Flag{Status: "not mentioned", Note: "a heat pump is optional on this model; ask the dealer"}
	}
	return Flag{Status: "not mentioned"}
}
