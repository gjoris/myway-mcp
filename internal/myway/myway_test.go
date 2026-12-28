package myway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseCarID(t *testing.T) {
	id := "50740efe-8d43-4661-a71a-73feb9971f5b"
	for _, in := range []string{id, strings.ToUpper(id), "https://www.myway.be/nl/aanbod-tweedehandswagens/volkswagen/id.3/" + id + "/"} {
		got, err := ParseCarID(in)
		if err != nil || got != id {
			t.Errorf("ParseCarID(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "abc", "https://evil.example/" + id} {
		if _, err := ParseCarID(in); err == nil {
			t.Errorf("ParseCarID(%q) should fail", in)
		}
	}
}

func TestDetectFlags(t *testing.T) {
	eq := []Equipment{{Key: "TOWBAR PREPARATION", Value: "Voorbereiding trekhaak"}, {Key: "360° CAMERA", Value: "360° camera"}}
	tow, cam := detectFlags("Pro 77 kWh", "Met warmtepomp!", eq)
	if tow.Present || tow.Status != "prepared" {
		t.Errorf("tow: %+v", tow)
	}
	if !cam.Present {
		t.Errorf("cam: %+v", cam)
	}
	eq = append(eq, Equipment{Key: "TRAILER HITCH", Value: "Trekhaak"})
	tow, _ = detectFlags("", "", eq)
	if !tow.Present {
		t.Errorf("tow with hitch: %+v", tow)
	}
	if h := heatPumpFlag("", "", 0, "", "", []Equipment{{Key: "AUXILIARY HEATING", Value: "Standverwarming"}}); h.Present {
		t.Error("auxiliary heating is not a heat pump")
	}
}

func TestHaversine(t *testing.T) {
	// Brussels → Boortmeerbeek dealer ≈ 21 km.
	d := haversineKm(50.84275, 4.35155, 50.965099, 4.57825)
	if d < 20 || d > 22 {
		t.Errorf("distance = %.1f", d)
	}
}

func TestNormAndModelMatch(t *testing.T) {
	if norm("ID.Polo") != "idpolo" {
		t.Fatal(norm("ID.Polo"))
	}
	if !modelMatches("idpolo", vehicleNode{Model: "ID.Polo", ModelKey: "id.polo"}) {
		t.Error("ID.Polo should match")
	}
	if modelMatches("idpolo", vehicleNode{Model: "Polo", ModelKey: "polo", Version: "1.0 TSI"}) {
		t.Error("petrol Polo should not match")
	}
}

// fakeAPI answers the queries the service sends.
func fakeAPI(t *testing.T, hits *int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		if r.Header.Get("User-Agent") == "" || r.Header.Get("Accept-Language") != "nl" {
			t.Errorf("missing headers: %v", r.Header)
		}
		b, _ := io.ReadAll(r.Body)
		var req gqlRequest
		_ = json.Unmarshal(b, &req)
		switch {
		case strings.Contains(req.Query, "cities("):
			io.WriteString(w, `{"data":{"cities":[{"id":5443,"name":"Brussel","postalCode":"1000","latitude":50.84275,"longitude":4.35155}]}}`)
		case strings.Contains(req.Query, "vehiclesFilter"):
			io.WriteString(w, `{"data":{"vehiclesFilter":{"makes":[{"key":"volkswagen","description":"Volkswagen"}],"models":[{"key":"polo","makeKey":"volkswagen","description":"POLO"},{"key":"id.3","makeKey":"volkswagen","description":"ID.3"}],"fuelTypes":[]}}}`)
		case strings.Contains(req.Query, "vehiclesV3"):
			if req.Variables["zipRadius"] != "5443|50|1000|Brussel" || req.Variables["modelFamilies"] != "polo" || req.Variables["fuels"] != "electric" {
				t.Errorf("unexpected vars %v", req.Variables)
			}
			io.WriteString(w, `{"data":{"vehiclesV3":{"totalCount":3,"edges":[
			 {"node":{"reference":"a","url":"/nl/x/a/","make":"VOLKSWAGEN","model":"ID.Polo","modelKey":"id.polo","version":"52 kWh Life","price":30000,"mileage":10,"warranty":2,"firstRegistrationMonth":3,"firstRegistrationYear":2026,"batteryCapacity":null,"dealer":{"name":"D'Ieteren Mobility Center Boortmeerbeek","city":"Boortmeerbeek","latitude":50.965099,"longitude":4.57825}}},
			 {"node":{"reference":"b","url":"/nl/x/b/","make":"VOLKSWAGEN","model":"Polo","modelKey":"polo","version":"1.0 TSI","price":15000,"dealer":{"name":"X"}}},
			 {"node":{"reference":"c","url":"/nl/x/c/","make":"VOLKSWAGEN","model":"ID.Polo","modelKey":"id.polo","version":"52 kWh","price":31000,"sold":true,"dealer":{"name":"X"}}}
			],"pageInfo":{"hasNextPage":false,"endCursor":null}}}}`)
		case strings.Contains(req.Query, "vehicle("):
			io.WriteString(w, `{"data":{"vehicle":{"reference":"a","url":"/nl/x/a/","make":"VOLKSWAGEN","model":"ID.3","version":"Pro","warranty":2,
			 "equipments":"[{\"group\":\"Comfort\",\"key\":\"TRAILER HITCH\",\"value\":\"Trekhaak\"}]",
			 "comments":"\"Wagen met warmtepomp\"","images":"[\"https://img/1.jpg\"]",
			 "labelsV2":[{"key":"filter:x","name":"F"},{"key":"act-3y-warranty","name":"Extra 3 Year Warranty","description":"3 jaar extra garantie"},{"key":"2y-we-care-extended-warranty","name":"2 years weCare extended warranty","description":"2 jaar weCare verlengde garantie"},{"key":"mywaylease","name":"mywaylease","description":"mywaylease"}],
			 "battery":{"capacity":"77","remainingCapacityPercentage":"96","certificateUrl":"/api/cert"},
			 "dealer":{"name":"D","city":"Aarschot"}}}}`)
		default:
			io.WriteString(w, `{"errors":[{"message":"nope"}]}`)
		}
	}))
}

func testService(url string) *Service {
	c := NewClient()
	c.Endpoint = url
	c.MinInterval = 0
	return &Service{C: c}
}

func TestSearch(t *testing.T) {
	var hits int32
	srv := fakeAPI(t, &hits)
	defer srv.Close()
	s := testService(srv.URL)

	p := SearchParams{Make: "volkswagen", Model: "ID.Polo", Fuel: "elektrisch", Postcode: "1000", Sort: "distance"}
	res, err := s.Search(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if res.Returned != 1 || res.Cars[0].ID != "a" {
		t.Fatalf("cars = %+v", res.Cars)
	}
	c := res.Cars[0]
	if c.URL != "https://www.myway.be/nl/x/a/" || c.FirstRegistration != "03/2026" || c.Title != "Volkswagen ID.Polo" {
		t.Errorf("summary = %+v", c)
	}
	if c.WarrantyYears == nil || *c.WarrantyYears != 2 {
		t.Errorf("summary warranty = %v", c.WarrantyYears)
	}
	if c.BatteryKWh == nil || *c.BatteryKWh != 52 || c.BatterySource != "version text" {
		t.Errorf("battery = %v %s", c.BatteryKWh, c.BatterySource)
	}
	if c.DistanceKm == nil || *c.DistanceKm < 20 || *c.DistanceKm > 22 {
		t.Errorf("distance = %v", c.DistanceKm)
	}

	before := atomic.LoadInt32(&hits)
	if _, err := s.Search(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&hits) != before {
		t.Error("second identical search should be served from cache")
	}
}

func TestSearchValidation(t *testing.T) {
	s := testService("http://127.0.0.1:1")
	for _, p := range []SearchParams{{Fuel: "steam"}, {Sort: "random"}, {Sort: "distance"}, {RadiusKm: 10}, {Postcode: "25"}} {
		if _, err := s.Search(context.Background(), p); err == nil {
			t.Errorf("%+v should fail", p)
		}
	}
}

func TestCar(t *testing.T) {
	var hits int32
	srv := fakeAPI(t, &hits)
	defer srv.Close()
	d, err := testService(srv.URL).Car(context.Background(), CarParams{Car: "50740efe-8d43-4661-a71a-73feb9971f5b"})
	if err != nil {
		t.Fatal(err)
	}
	if !d.HeatPump.Present || !d.TowHitch.Present || d.Camera360.Present {
		t.Errorf("flags = %+v %+v %+v", d.HeatPump, d.TowHitch, d.Camera360)
	}
	if d.SellerComment != "Wagen met warmtepomp" || len(d.Images) != 1 || len(d.Labels) != 3 {
		t.Errorf("details = %+v", d)
	}
	if d.Battery == nil || d.Battery.StateOfHealthPercent != "96" || d.Battery.CertificateURL != "https://www.myway.be/api/cert" {
		t.Errorf("battery = %+v", d.Battery)
	}
	if d.WarrantyYears == nil || *d.WarrantyYears != 2 {
		t.Errorf("warranty = %v", d.WarrantyYears)
	}
	want := []ExtraWarranty{{Label: "3 jaar extra garantie", Years: 3}, {Label: "2 jaar weCare verlengde garantie", Years: 2}}
	if len(d.ExtraWarranty) != len(want) || d.ExtraWarranty[0] != want[0] || d.ExtraWarranty[1] != want[1] {
		t.Errorf("extra warranty = %+v", d.ExtraWarranty)
	}
	if d.Labels[0] != "3 jaar extra garantie" {
		t.Errorf("labels should use the localized description: %v", d.Labels)
	}
}

func TestGraphQLErrorAndThrottle(t *testing.T) {
	var hits int32
	srv := fakeAPI(t, &hits)
	defer srv.Close()
	c := NewClient()
	c.Endpoint = srv.URL
	c.MinInterval = 200 * time.Millisecond
	c.CacheTTL = 0
	var out any
	if err := c.Query(context.Background(), "{ unknown }", nil, &out); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("err = %v", err)
	}
	start := time.Now()
	_ = c.Query(context.Background(), "{ unknown }", nil, &out)
	if time.Since(start) < 150*time.Millisecond {
		t.Error("throttle not applied")
	}
}

func TestQueryMatches(t *testing.T) {
	n := vehicleNode{Make: "VOLKSWAGEN", Model: "ID.3", Version: "77 kWh Pro S 5pl.", Dealer: dealerRef{Name: "D'Ieteren Mobility Center Boortmeerbeek", City: "Boortmeerbeek"}}
	for _, q := range []string{"pro s", "ID3", "id.3 77kwh", "boortmeerbeek", "VOLKSWAGEN pro"} {
		if !queryMatches(queryTokens(q), n) {
			t.Errorf("%q should match", q)
		}
	}
	for _, q := range []string{"gtx", "id.3 aarschot"} {
		if queryMatches(queryTokens(q), n) {
			t.Errorf("%q should not match", q)
		}
	}
	if len(queryTokens("  ")) != 0 {
		t.Error("blank query should have no tokens")
	}
}

func TestSearchQuery(t *testing.T) {
	var hits int32
	srv := fakeAPI(t, &hits)
	defer srv.Close()
	res, err := testService(srv.URL).Search(context.Background(), SearchParams{Make: "volkswagen", Model: "ID.Polo", Fuel: "electric", Postcode: "1000", Query: "life"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Returned != 1 || res.Cars[0].ID != "a" || res.TotalMatchingOnSite != 1 {
		t.Fatalf("res = %+v", res)
	}
	res, err = testService(srv.URL).Search(context.Background(), SearchParams{Make: "volkswagen", Model: "ID.Polo", Fuel: "electric", Postcode: "1000", Query: "gtx"})
	if err != nil || res.Returned != 0 {
		t.Fatalf("res = %+v, %v", res, err)
	}
}

func TestSearchScanCap(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		io.WriteString(w, `{"data":{"vehiclesV3":{"totalCount":99999,"edges":[{"node":{"reference":"r`+strconv.Itoa(int(n))+`","model":"X","version":"other","dealer":{"name":"D"}}}],"pageInfo":{"hasNextPage":true,"endCursor":"c`+strconv.Itoa(int(n))+`"}}}}`)
	}))
	defer srv.Close()
	res, err := testService(srv.URL).Search(context.Background(), SearchParams{Query: "nomatch"})
	if err != nil {
		t.Fatal(err)
	}
	if int(atomic.LoadInt32(&calls)) != maxScanPages {
		t.Errorf("scanned %d pages, want %d", calls, maxScanPages)
	}
	if !res.Truncated || len(res.Notes) == 0 {
		t.Errorf("scan cap should set truncated and a note: %+v", res)
	}
}

func TestDetectFlagsFromText(t *testing.T) {
	tow, cam := detectFlags("", "", []Equipment{{Key: "EXTRA", Value: "Afneembare trekhaak"}, {Key: "EXTRA", Value: "Area View"}})
	if !tow.Present || !cam.Present || tow.Source != "equipment: Afneembare trekhaak" {
		t.Errorf("equipment text: %+v %+v", tow, cam)
	}
	tow, cam = detectFlags("Pro 360 camera", "Met trekhaak", nil)
	if tow.Source != "seller comment text" || cam.Source != "version text" {
		t.Errorf("version/comment text: %+v %+v", tow, cam)
	}
}

func TestDecodeMaybeString(t *testing.T) {
	var out []string
	for raw, want := range map[string]int{`null`: 0, `""`: 0, `"[\"a\"]"`: 1, `["a","b"]`: 2} {
		out = nil
		if err := decodeMaybeString(json.RawMessage(raw), &out); err != nil || len(out) != want {
			t.Errorf("%s: %v, %v", raw, out, err)
		}
	}
	if err := decodeMaybeString(json.RawMessage(`"not json"`), &out); err == nil {
		t.Error("a string without JSON inside should fail")
	}
}
