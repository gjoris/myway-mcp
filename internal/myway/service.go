package myway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	pageSize          = 100
	defaultMaxResults = 100
	hardMaxResults    = 1000
	// maxScanPages bounds client-side filtering (model refinement, query,
	// distance sort): 30 pages of 100 cars, about 35 s at the throttle.
	maxScanPages = 30
	maxRadiusKm  = 310 // largest radius offered by the site
)

// Service implements the tool logic on top of Client.
type Service struct {
	C *Client
}

// ---------- search ----------

// SearchParams are the search_cars inputs. All fields are optional.
type SearchParams struct {
	Make            string  `json:"make,omitempty" jsonschema:"make, e.g. Volkswagen, Skoda, Audi, Cupra (case-insensitive)"`
	Model           string  `json:"model,omitempty" jsonschema:"model, e.g. ID.3, ID.Polo, Enyaq, Q4 e-tron (case-insensitive, punctuation ignored)"`
	Fuel            string  `json:"fuel,omitempty" jsonschema:"electric | gasoline | diesel | hybrid_gasoline | hybrid_diesel (Dutch/English aliases such as elektrisch, ev, benzine accepted)"`
	PriceMin        float64 `json:"price_min,omitempty" jsonschema:"minimum price in EUR incl. VAT"`
	PriceMax        float64 `json:"price_max,omitempty" jsonschema:"maximum price in EUR incl. VAT"`
	YearMin         int     `json:"year_min,omitempty" jsonschema:"minimum first-registration year"`
	MileageMax      int     `json:"mileage_max,omitempty" jsonschema:"maximum mileage in km"`
	Postcode        string  `json:"postcode,omitempty" jsonschema:"Belgian postcode to search around, e.g. 1000"`
	RadiusKm        int     `json:"radius_km,omitempty" jsonschema:"search radius around postcode in km (default 50, max 310)"`
	Query           string  `json:"query,omitempty" jsonschema:"free text matched client-side against make, model, version, dealer and municipality; every word must match (e.g. 'GTX', 'Pro S', 'Boortmeerbeek'). Seller comments and equipment are not searched. Combine with other filters to keep it fast."`
	ExcludeReserved bool    `json:"exclude_reserved,omitempty" jsonschema:"drop cars that are already reserved"`
	Sort            string  `json:"sort,omitempty" jsonschema:"price (default) | -price | mileage | year | -year | distance"`
	MaxResults      int     `json:"max_results,omitempty" jsonschema:"maximum number of cars to return (default 100, max 1000)"`
}

// CarSummary is one search hit.
type CarSummary struct {
	ID                string   `json:"id"`
	URL               string   `json:"url"`
	Title             string   `json:"title"`
	Version           string   `json:"version"`
	Price             float64  `json:"price_eur"`
	MileageKm         int      `json:"mileage_km"`
	FirstRegistration string   `json:"first_registration,omitempty"`
	Fuel              string   `json:"fuel,omitempty"`
	BatteryKWh        *float64 `json:"battery_kwh,omitempty"`
	BatterySource     string   `json:"battery_source,omitempty"`
	WLTPRangeKm       *float64 `json:"wltp_range_km,omitempty"`
	PowerKW           *float64 `json:"power_kw,omitempty"`
	WarrantyYears     *float64 `json:"warranty_years,omitempty"`
	Reserved          bool     `json:"reserved,omitempty"`
	Availability      string   `json:"availability,omitempty"`
	Dealer            string   `json:"dealer"`
	DealerPostcode    string   `json:"dealer_postcode,omitempty"`
	Municipality      string   `json:"municipality"`
	DistanceKm        *float64 `json:"distance_km,omitempty"`
}

// SearchResult is the search_cars output.
type SearchResult struct {
	TotalMatchingOnSite int          `json:"total_matching_on_site"`
	Returned            int          `json:"returned"`
	Truncated           bool         `json:"truncated"`
	Origin              *Origin      `json:"origin,omitempty"`
	Notes               []string     `json:"notes,omitempty"`
	Cars                []CarSummary `json:"cars"`
}

// Origin is the resolved search centre.
type Origin struct {
	Postcode string  `json:"postcode"`
	Name     string  `json:"name"`
	RadiusKm int     `json:"radius_km"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
}

type dealerRef struct {
	Name      string   `json:"name"`
	Address   string   `json:"address"`
	Postal    string   `json:"postal"`
	City      string   `json:"city"`
	Tel       string   `json:"tel"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}

type vehicleNode struct {
	Reference              string    `json:"reference"`
	Identification         string    `json:"identification"`
	URL                    string    `json:"url"`
	Availability           *string   `json:"availability"`
	Make                   string    `json:"make"`
	MakeKey                string    `json:"makeKey"`
	Model                  string    `json:"model"`
	ModelKey               string    `json:"modelKey"`
	ModelFamilyKey         string    `json:"modelFamilyKey"`
	Version                string    `json:"version"`
	FirstRegistrationMonth *int      `json:"firstRegistrationMonth"`
	FirstRegistrationYear  *int      `json:"firstRegistrationYear"`
	Mileage                *float64  `json:"mileage"`
	Fuel                   string    `json:"fuel"`
	FuelKey                string    `json:"fuelKey"`
	Gearbox                string    `json:"gearbox"`
	Price                  *float64  `json:"price"`
	BatteryCapacity        flexFloat `json:"batteryCapacity"`
	WltpKmRange            flexFloat `json:"wltpKmRange"`
	KW                     flexFloat `json:"kw"`
	Sold                   bool      `json:"sold"`
	Reserved               bool      `json:"reserved"`
	Warranty               flexFloat `json:"warranty"`
	Dealer                 dealerRef `json:"dealer"`
}

type vehiclesResp struct {
	VehiclesV3 struct {
		TotalCount int `json:"totalCount"`
		Edges      []struct {
			Node vehicleNode `json:"node"`
		} `json:"edges"`
		PageInfo struct {
			HasNextPage bool    `json:"hasNextPage"`
			EndCursor   *string `json:"endCursor"`
		} `json:"pageInfo"`
	} `json:"vehiclesV3"`
}

var fuelAliases = map[string]string{
	"electric": "electric", "elektrisch": "electric", "ev": "electric", "bev": "electric", "electrique": "electric", "électrique": "electric",
	"gasoline": "gasoline", "petrol": "gasoline", "benzine": "gasoline", "essence": "gasoline",
	"diesel":          "diesel",
	"hybrid_gasoline": "hybrid_gasoline", "hybrid": "hybrid_gasoline", "hybride": "hybrid_gasoline", "phev": "hybrid_gasoline", "hybride benzine": "hybrid_gasoline",
	"hybrid_diesel": "hybrid_diesel", "hybride diesel": "hybrid_diesel",
}

// Search runs search_cars.
func (s *Service) Search(ctx context.Context, p SearchParams) (*SearchResult, error) {
	vars := map[string]any{"first": pageSize, "sold": false}
	res := &SearchResult{Cars: []CarSummary{}}

	switch p.Sort {
	case "", "price":
		vars["orderBy"] = []string{"price"}
	case "-price":
		vars["orderBy"] = []string{"-price"}
	case "mileage":
		vars["orderBy"] = []string{"mileage"}
	case "year":
		vars["orderBy"] = []string{"firstRegistrationYear"}
	case "-year":
		vars["orderBy"] = []string{"-firstRegistrationYear"}
	case "distance":
		if p.Postcode == "" {
			return nil, errors.New("sort=distance requires a postcode")
		}
		vars["orderBy"] = []string{"price"}
	default:
		return nil, fmt.Errorf("unknown sort %q (use price, -price, mileage, year, -year or distance)", p.Sort)
	}

	if p.Fuel != "" {
		key, ok := fuelAliases[strings.ToLower(strings.TrimSpace(p.Fuel))]
		if !ok {
			return nil, fmt.Errorf("unknown fuel %q (use electric, gasoline, diesel, hybrid_gasoline or hybrid_diesel)", p.Fuel)
		}
		vars["fuels"] = key
	}
	if p.PriceMin > 0 {
		vars["priceMin"] = p.PriceMin
	}
	if p.PriceMax > 0 {
		vars["priceMax"] = p.PriceMax
	}
	if p.YearMin > 0 {
		vars["firstRegistrationYearMin"] = float64(p.YearMin)
	}
	if p.MileageMax > 0 {
		vars["mileageMax"] = float64(p.MileageMax)
	}

	// Make / model: the API filters on families ("polo" also contains the
	// petrol Polo), so an exact model is refined client-side.
	var modelWant string
	if p.Make != "" || p.Model != "" {
		mk, fam, want, note, err := s.resolveMakeModel(ctx, p.Make, p.Model)
		if err != nil {
			return nil, err
		}
		if mk != "" {
			vars["makeFamilies"] = mk
		}
		if fam != "" {
			vars["modelFamilies"] = fam
		}
		modelWant = want
		if note != "" {
			res.Notes = append(res.Notes, note)
		}
	}

	if p.Postcode != "" {
		radius := p.RadiusKm
		if radius <= 0 {
			radius = 50
		}
		if radius > maxRadiusKm {
			radius = maxRadiusKm
		}
		city, err := s.lookupPostcode(ctx, p.Postcode)
		if err != nil {
			return nil, err
		}
		res.Origin = &Origin{Postcode: city.PostalCode, Name: city.Name, RadiusKm: radius, Lat: city.Latitude, Lon: city.Longitude}
		vars["zipRadius"] = fmt.Sprintf("%d|%d|%s|%s", city.ID, radius, city.PostalCode, city.Name)
	} else if p.RadiusKm > 0 {
		return nil, errors.New("radius_km requires a postcode")
	}

	limit := p.MaxResults
	if limit <= 0 {
		limit = defaultMaxResults
	}
	if limit > hardMaxResults {
		limit = hardMaxResults
	}
	// The site's own free-text search fails server-side (Algolia error,
	// 2026-12-28), so the query is applied here.
	tokens := queryTokens(p.Query)
	// Client-side filtering or a distance sort needs all pages before
	// truncating.
	needAll := p.Sort == "distance" || modelWant != "" || len(tokens) > 0
	maxPages := hardMaxResults/pageSize + 1
	if needAll {
		maxPages = maxScanPages
	}

	var after *string
	for page := 0; ; page++ {
		if page == maxPages {
			res.Truncated = true
			res.Notes = append(res.Notes, fmt.Sprintf("stopped after scanning %d cars; add filters (fuel, make, postcode, price) to cover all matches", page*pageSize))
			break
		}
		if after != nil {
			vars["after"] = *after
		}
		var vr vehiclesResp
		if err := s.C.Query(ctx, queryVehicles, vars, &vr); err != nil {
			return nil, err
		}
		v := vr.VehiclesV3
		res.TotalMatchingOnSite = v.TotalCount
		for _, e := range v.Edges {
			n := e.Node
			if n.Sold || (p.ExcludeReserved && n.Reserved) {
				continue
			}
			if modelWant != "" && !modelMatches(modelWant, n) {
				continue
			}
			if len(tokens) > 0 && !queryMatches(tokens, n) {
				continue
			}
			res.Cars = append(res.Cars, summarize(n, res.Origin))
		}
		if !v.PageInfo.HasNextPage || v.PageInfo.EndCursor == nil {
			break
		}
		if !needAll && len(res.Cars) >= limit {
			res.Truncated = true
			break
		}
		after = v.PageInfo.EndCursor
	}
	if modelWant != "" || len(tokens) > 0 {
		res.TotalMatchingOnSite = len(res.Cars) // the site count ignores client-side filters
	}

	if p.Sort == "distance" {
		sort.SliceStable(res.Cars, func(i, j int) bool {
			return distOr(res.Cars[i].DistanceKm) < distOr(res.Cars[j].DistanceKm)
		})
	}
	if len(res.Cars) > limit {
		res.Cars = res.Cars[:limit]
		res.Truncated = true
	}
	res.Returned = len(res.Cars)
	return res, nil
}

func distOr(d *float64) float64 {
	if d == nil {
		return math.MaxFloat64
	}
	return *d
}

var kwhRe = regexp.MustCompile(`(?i)(\d{2,3}(?:[.,]\d)?)\s*kwh`)

func summarize(n vehicleNode, origin *Origin) CarSummary {
	c := CarSummary{
		ID:           n.Reference,
		URL:          absURL(n.URL),
		Title:        strings.TrimSpace(titleCase(n.Make) + " " + n.Model),
		Version:      n.Version,
		Fuel:         n.Fuel,
		Reserved:     n.Reserved,
		Dealer:       n.Dealer.Name,
		Municipality: n.Dealer.City,
	}
	c.DealerPostcode = n.Dealer.Postal
	if n.Price != nil {
		c.Price = *n.Price
	}
	if n.Mileage != nil {
		c.MileageKm = int(*n.Mileage)
	}
	c.FirstRegistration = regDate(n.FirstRegistrationMonth, n.FirstRegistrationYear)
	if n.Availability != nil {
		c.Availability = *n.Availability
	}
	if v := n.BatteryCapacity.ptr(); v != nil {
		c.BatteryKWh, c.BatterySource = v, "site"
	} else if m := kwhRe.FindStringSubmatch(n.Version); m != nil {
		if f, err := strconv.ParseFloat(strings.Replace(m[1], ",", ".", 1), 64); err == nil {
			c.BatteryKWh, c.BatterySource = &f, "version text"
		}
	}
	c.WLTPRangeKm = n.WltpKmRange.ptr()
	c.PowerKW = n.KW.ptr()
	c.WarrantyYears = n.Warranty.ptr()
	if origin != nil && n.Dealer.Latitude != nil && n.Dealer.Longitude != nil {
		d := math.Round(haversineKm(origin.Lat, origin.Lon, *n.Dealer.Latitude, *n.Dealer.Longitude)*10) / 10
		c.DistanceKm = &d
	}
	return c
}

func regDate(m, y *int) string {
	switch {
	case y == nil || *y == 0:
		return ""
	case m == nil || *m == 0:
		return strconv.Itoa(*y)
	default:
		return fmt.Sprintf("%02d/%d", *m, *y)
	}
}

func absURL(u string) string {
	if u == "" || strings.HasPrefix(u, "http") {
		return u
	}
	return BaseURL + u
}

var keepUpper = map[string]bool{"BMW": true, "MG": true, "BYD": true, "DS": true, "GWM": true, "XEV": true}

// titleCase turns the API's upper-case make ("VOLKSWAGEN") into "Volkswagen".
func titleCase(s string) string {
	if s == "" || strings.ToUpper(s) != s || keepUpper[s] {
		return s
	}
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// ---------- make / model resolution ----------

type filterModel struct {
	Key         string `json:"key"`
	MakeKey     string `json:"makeKey"`
	Description string `json:"description"`
}

type filtersResp struct {
	VehiclesFilter struct {
		Makes []struct {
			Key         string `json:"key"`
			Description string `json:"description"`
		} `json:"makes"`
		Models []filterModel `json:"models"`
	} `json:"vehiclesFilter"`
}

func norm(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// resolveMakeModel maps free text to the API's make/model-family keys.
// modelWant is non-empty when results must be refined client-side.
func (s *Service) resolveMakeModel(ctx context.Context, makeIn, modelIn string) (makeKey, familyKey, modelWant, note string, err error) {
	var fr filtersResp
	if err = s.C.Query(ctx, queryFilters, map[string]any{"params": map[string]any{}}, &fr); err != nil {
		return
	}
	f := fr.VehiclesFilter
	if makeIn != "" {
		nm := norm(makeIn)
		for _, m := range f.Makes {
			if m.Key != "" && (norm(m.Key) == nm || norm(m.Description) == nm) {
				makeKey = m.Key
				break
			}
		}
		if makeKey == "" {
			names := make([]string, 0, len(f.Makes))
			for _, m := range f.Makes {
				if m.Key != "" {
					names = append(names, m.Description)
				}
			}
			err = fmt.Errorf("unknown make %q; known makes: %s", makeIn, strings.Join(names, ", "))
			return
		}
	}
	if modelIn == "" {
		return
	}
	nm := norm(modelIn)
	var contains []filterModel
	for _, m := range f.Models {
		if makeKey != "" && m.MakeKey != makeKey {
			continue
		}
		nk := norm(m.Key)
		if nk == "" {
			continue
		}
		if nk == nm || norm(m.Description) == nm {
			familyKey = m.Key
			if makeKey == "" {
				makeKey = m.MakeKey
			}
			return
		}
		if strings.Contains(nm, nk) {
			contains = append(contains, m)
		}
	}
	modelWant = nm
	if len(contains) > 0 {
		// e.g. "ID.Polo" lives in family "polo": filter by the longest
		// matching family, refine on the exact model name.
		sort.Slice(contains, func(i, j int) bool { return len(contains[i].Key) > len(contains[j].Key) })
		familyKey = contains[0].Key
		if makeKey == "" {
			makeKey = contains[0].MakeKey
		}
		note = fmt.Sprintf("model %q is searched in model family %q and refined on the model name", modelIn, familyKey)
		return
	}
	note = fmt.Sprintf("model %q is not a known model family; matching on model/version text client-side", modelIn)
	return
}

func modelMatches(want string, n vehicleNode) bool {
	return norm(n.ModelKey) == want || norm(n.Model) == want ||
		strings.Contains(norm(n.Model), want) || strings.Contains(norm(n.Model+n.Version), want)
}

// queryTokens splits a free-text query into lower-case words.
func queryTokens(q string) []string {
	return strings.Fields(strings.ToLower(q))
}

// queryMatches reports whether every token occurs in the car's make, model,
// version, dealer or municipality; punctuation is ignored ("id3" = "ID.3").
func queryMatches(tokens []string, n vehicleNode) bool {
	hay := strings.ToLower(strings.Join([]string{n.Make, n.Model, n.Version, n.Dealer.Name, n.Dealer.City}, " "))
	flat := norm(hay)
	for _, t := range tokens {
		if !strings.Contains(hay, t) && (norm(t) == "" || !strings.Contains(flat, norm(t))) {
			return false
		}
	}
	return true
}

// ---------- postcode ----------

type city struct {
	ID         int     `json:"id"`
	Name       string  `json:"name"`
	PostalCode string  `json:"postalCode"`
	Latitude   float64 `json:"latitude"`
	Longitude  float64 `json:"longitude"`
}

var postcodeRe = regexp.MustCompile(`^\d{4}$`)

func (s *Service) lookupPostcode(ctx context.Context, pc string) (*city, error) {
	pc = strings.TrimSpace(pc)
	if !postcodeRe.MatchString(pc) {
		return nil, fmt.Errorf("postcode %q must be a 4-digit Belgian postcode", pc)
	}
	var r struct {
		Cities []city `json:"cities"`
	}
	if err := s.C.Query(ctx, queryCities, map[string]any{"countryAlpha2Code": "BE", "search": pc}, &r); err != nil {
		return nil, err
	}
	for i := range r.Cities {
		if r.Cities[i].PostalCode == pc {
			return &r.Cities[i], nil
		}
	}
	return nil, fmt.Errorf("postcode %s not known to MyWay", pc)
}

// ---------- dealers ----------

// DealersParams are the list_dealers inputs.
type DealersParams struct {
	Query    string `json:"query,omitempty" jsonschema:"optional case-insensitive filter on dealer name or municipality"`
	Postcode string `json:"postcode,omitempty" jsonschema:"optional Belgian postcode; adds distance_km and sorts by distance"`
	RadiusKm int    `json:"radius_km,omitempty" jsonschema:"optional maximum distance from postcode in km"`
}

// Dealer is one dealership.
type Dealer struct {
	ID            int      `json:"id"`
	Reference     string   `json:"reference"`
	Name          string   `json:"name"`
	Address       string   `json:"address,omitempty"`
	Postcode      string   `json:"postcode,omitempty"`
	Municipality  string   `json:"municipality"`
	Tel           string   `json:"tel,omitempty"`
	Lat           *float64 `json:"lat,omitempty"`
	Lon           *float64 `json:"lon,omitempty"`
	VehiclesCount int      `json:"vehicles_count"`
	Group         string   `json:"group,omitempty"`
	DistanceKm    *float64 `json:"distance_km,omitempty"`
}

// DealersResult is the list_dealers output.
type DealersResult struct {
	Count   int      `json:"count"`
	Origin  *Origin  `json:"origin,omitempty"`
	Note    string   `json:"note"`
	Dealers []Dealer `json:"dealers"`
}

// Dealers runs list_dealers.
func (s *Service) Dealers(ctx context.Context, p DealersParams) (*DealersResult, error) {
	var r struct {
		Dealerships []struct {
			ID            int      `json:"id"`
			Reference     string   `json:"reference"`
			Name          string   `json:"name"`
			Address       string   `json:"address"`
			Postal        string   `json:"postal"`
			City          string   `json:"city"`
			Tel           string   `json:"tel"`
			Latitude      *float64 `json:"latitude"`
			Longitude     *float64 `json:"longitude"`
			VehiclesCount int      `json:"vehiclesCount"`
			Group         *struct {
				Key string `json:"key"`
			} `json:"group"`
		} `json:"dealerships"`
	}
	if err := s.C.Query(ctx, queryDealerships, nil, &r); err != nil {
		return nil, err
	}
	out := &DealersResult{Dealers: []Dealer{}, Note: "MyWay lists one entry per brand/stock unit, so one physical site can appear several times; vehicles_count is per entry."}
	if p.Postcode != "" {
		c, err := s.lookupPostcode(ctx, p.Postcode)
		if err != nil {
			return nil, err
		}
		out.Origin = &Origin{Postcode: c.PostalCode, Name: c.Name, RadiusKm: p.RadiusKm, Lat: c.Latitude, Lon: c.Longitude}
	} else if p.RadiusKm > 0 {
		return nil, errors.New("radius_km requires a postcode")
	}
	q := strings.ToLower(strings.TrimSpace(p.Query))
	for _, d := range r.Dealerships {
		if q != "" && !strings.Contains(strings.ToLower(d.Name+" "+d.City), q) {
			continue
		}
		dl := Dealer{ID: d.ID, Reference: d.Reference, Name: d.Name, Address: d.Address, Postcode: d.Postal,
			Municipality: d.City, Tel: d.Tel, Lat: d.Latitude, Lon: d.Longitude, VehiclesCount: d.VehiclesCount}
		if d.Group != nil {
			dl.Group = d.Group.Key
		}
		if out.Origin != nil && d.Latitude != nil && d.Longitude != nil {
			dist := math.Round(haversineKm(out.Origin.Lat, out.Origin.Lon, *d.Latitude, *d.Longitude)*10) / 10
			if p.RadiusKm > 0 && dist > float64(p.RadiusKm) {
				continue
			}
			dl.DistanceKm = &dist
		} else if out.Origin != nil && p.RadiusKm > 0 {
			continue
		}
		out.Dealers = append(out.Dealers, dl)
	}
	if out.Origin != nil {
		sort.SliceStable(out.Dealers, func(i, j int) bool {
			return distOr(out.Dealers[i].DistanceKm) < distOr(out.Dealers[j].DistanceKm)
		})
	}
	out.Count = len(out.Dealers)
	return out, nil
}

// ---------- helpers ----------

func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371.0
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLon := (lon2 - lon1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}

// flexFloat accepts a JSON number, a numeric string or null.
type flexFloat struct {
	v  float64
	ok bool
}

func (f *flexFloat) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "" || s == "null" {
		return nil
	}
	v, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
	if err != nil {
		return nil // non-numeric text: treat as unknown
	}
	f.v, f.ok = v, true
	return nil
}

func (f flexFloat) ptr() *float64 {
	if !f.ok {
		return nil
	}
	v := f.v
	return &v
}

// decodeMaybeString decodes v, which the API sometimes ships as a JSON value
// encoded inside a JSON string.
func decodeMaybeString(raw json.RawMessage, out any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
		if strings.TrimSpace(s) == "" {
			return nil
		}
		return json.Unmarshal([]byte(s), out)
	}
	return json.Unmarshal(raw, out)
}
