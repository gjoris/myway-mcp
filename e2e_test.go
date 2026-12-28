package main_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestLiveStdio builds the server, talks to it over stdio and queries the
// real MyWay API. Run with: MYWAY_LIVE=1 go test -run TestLiveStdio -v .
// Set MYWAY_STRICT_STOCK=1 to also require ID.3/ID.Polo stock near Brussels.
func TestLiveStdio(t *testing.T) {
	if os.Getenv("MYWAY_LIVE") == "" {
		t.Skip("set MYWAY_LIVE=1 to hit www.myway.be")
	}
	bin := t.TempDir() + "/myway-mcp"
	if out, err := exec.Command("go", "build", "-o", bin, "./cmd/myway-mcp").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	client := mcp.NewClient(&mcp.Implementation{Name: "e2e", Version: "0"}, nil)
	sess, err := client.Connect(ctx, &mcp.CommandTransport{Command: exec.Command(bin)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	tools, err := sess.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tl := range tools.Tools {
		names[tl.Name] = true
	}
	for _, n := range []string{"search_cars", "get_car", "list_dealers"} {
		if !names[n] {
			t.Fatalf("tool %s missing", n)
		}
	}

	call := func(name string, args map[string]any, out any) {
		t.Helper()
		res, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError {
			t.Fatalf("%s error: %v", name, res.Content)
		}
		b, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatal(err)
		}
	}

	type searchOut struct {
		Total int `json:"total_matching_on_site"`
		Cars  []struct {
			ID, URL, Title, Dealer, Municipality string
			Price                                float64  `json:"price_eur"`
			DistanceKm                           *float64 `json:"distance_km"`
		} `json:"cars"`
	}

	// Schema checks: these fail when the site's API changes, not when stock
	// changes.
	var national searchOut
	call("search_cars", map[string]any{"fuel": "electric", "max_results": 1}, &national)
	if national.Total < 100 {
		t.Errorf("only %d EVs nationally; fuel filter or totalCount broken?", national.Total)
	}

	var sr searchOut
	call("search_cars", map[string]any{"fuel": "electric", "postcode": "1000", "radius_km": 50, "max_results": 1000}, &sr)
	if len(sr.Cars) < 20 {
		t.Fatalf("only %d EVs within 50 km of 1000", len(sr.Cars))
	}
	if sr.Total >= national.Total {
		t.Errorf("radius filter not applied: %d near 1000 vs %d nationally", sr.Total, national.Total)
	}
	counts := map[string]int{}
	for _, c := range sr.Cars {
		if c.ID == "" || !strings.HasPrefix(c.URL, "https://www.myway.be/nl/") || c.Price <= 0 || c.Dealer == "" || c.Municipality == "" {
			t.Errorf("incomplete car: %+v", c)
		}
		if c.DistanceKm == nil {
			t.Errorf("%s has no distance (dealer coordinates missing?)", c.URL)
		} else if *c.DistanceKm > 60 {
			t.Errorf("%s is %.1f km away", c.URL, *c.DistanceKm)
		}
		if strings.Contains(c.Dealer, "Aarschot") || strings.Contains(c.Dealer, "Boortmeerbeek") {
			counts[c.Title]++
		}
	}
	t.Logf("EVs: %d nationally, %d within 50 km of 1000; at Aarschot/Boortmeerbeek: %v", national.Total, sr.Total, counts)
	// Stock check: only enforced on request, since stock changes daily.
	if os.Getenv("MYWAY_STRICT_STOCK") != "" && (counts["Volkswagen ID.Polo"] < 2 || counts["Volkswagen ID.3"] < 2) {
		t.Errorf("expected several ID.Polo and ID.3 at Aarschot/Boortmeerbeek, got %v", counts)
	}

	// Client-side free-text query.
	var q searchOut
	call("search_cars", map[string]any{"fuel": "electric", "make": "Volkswagen", "query": "id3", "max_results": 50}, &q)
	if len(q.Cars) == 0 {
		t.Error("query \"id3\" found no Volkswagen EVs")
	}
	for _, c := range q.Cars {
		if !strings.Contains(c.Title, "ID.3") {
			t.Errorf("query id3 returned %q", c.Title)
		}
	}

	// Model refinement within a family (ID.Polo lives in family "polo").
	var polo searchOut
	call("search_cars", map[string]any{"make": "Volkswagen", "model": "ID.Polo", "max_results": 50}, &polo)
	for _, c := range polo.Cars {
		if c.Title != "Volkswagen ID.Polo" {
			t.Errorf("model refinement leaked %q", c.Title)
		}
	}

	var car struct {
		ID       string
		Title    string
		HeatPump struct{ Status string } `json:"heat_pump"`
		Equip    []any                   `json:"equipment"`
	}
	call("get_car", map[string]any{"car": sr.Cars[0].URL}, &car)
	if car.ID != sr.Cars[0].ID {
		t.Errorf("get_car id = %q, want %q", car.ID, sr.Cars[0].ID)
	}
	if len(car.Equip) == 0 {
		t.Errorf("get_car %s returned no equipment", car.ID)
	}
	t.Logf("get_car %s: %d equipment lines, heat pump %s", car.Title, len(car.Equip), car.HeatPump.Status)

	var dl struct {
		Count int `json:"count"`
	}
	call("list_dealers", map[string]any{}, &dl)
	if dl.Count < 200 {
		t.Errorf("only %d dealers", dl.Count)
	}
	t.Logf("dealers: %d", dl.Count)
}
