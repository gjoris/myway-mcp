package main_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/cucumber/godog"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gjoris/myway-mcp/internal/mcpserver"
	"github.com/gjoris/myway-mcp/internal/myway"
)

// TestFeatures runs the Gherkin scenarios in features/ against the real MCP
// server, wired to a fake MyWay GraphQL API that serves testdata/api.
func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{
		ScenarioInitializer: initScenario,
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"features"},
			Strict:   true,
			TestingT: t,
		},
	}
	if suite.Run() != 0 {
		t.Fatal("feature scenarios failed")
	}
}

// fakeAPI imitates the parts of www.myway.be/graphql the server uses.
type fakeAPI struct {
	mu       sync.Mutex
	requests []map[string]any // variables of each request, plus "_kind"
	status   int
	gqlError string
	pageSize int
}

func loadFixture(name string, out any) {
	b, err := os.ReadFile("testdata/api/" + name)
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		panic(fmt.Sprintf("%s: %v", name, err))
	}
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	body, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(body, &req)
	vars := req.Variables
	if vars == nil {
		vars = map[string]any{}
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	kind := "unknown"
	switch {
	case strings.Contains(req.Query, "cities("):
		kind = "cities"
	case strings.Contains(req.Query, "vehiclesFilter"):
		kind = "filters"
	case strings.Contains(req.Query, "vehiclesV3"):
		kind = "vehicles"
	case strings.Contains(req.Query, "vehicle("):
		kind = "vehicle"
	case strings.Contains(req.Query, "dealerships"):
		kind = "dealerships"
	}
	vars["_kind"] = kind
	f.requests = append(f.requests, vars)

	if f.status != 0 {
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte("service unavailable"))
		return
	}
	if f.gqlError != "" {
		writeJSON(w, map[string]any{"errors": []map[string]string{{"message": f.gqlError}}})
		return
	}
	var data any
	switch kind {
	case "cities":
		var all []map[string]any
		loadFixture("cities.json", &all)
		hits := []map[string]any{}
		for _, c := range all {
			if strings.HasPrefix(c["postalCode"].(string), fmt.Sprint(vars["search"])) {
				hits = append(hits, c)
			}
		}
		data = map[string]any{"cities": hits}
	case "filters":
		var fl any
		loadFixture("filters.json", &fl)
		data = map[string]any{"vehiclesFilter": fl}
	case "vehicles":
		data = map[string]any{"vehiclesV3": f.vehicles(vars)}
	case "vehicle":
		var all map[string]any
		loadFixture("vehicle-details.json", &all)
		data = map[string]any{"vehicle": all[fmt.Sprint(vars["reference"])]}
	case "dealerships":
		var all any
		loadFixture("dealerships.json", &all)
		data = map[string]any{"dealerships": all}
	default:
		writeJSON(w, map[string]any{"errors": []map[string]string{{"message": "unknown query"}}})
		return
	}
	writeJSON(w, map[string]any{"data": data})
}

// vehicles filters the fixture like the real API and pages it.
func (f *fakeAPI) vehicles(vars map[string]any) map[string]any {
	var all []map[string]any
	loadFixture("vehicles.json", &all)
	match := func(v map[string]any, varName, field string) bool {
		want, ok := vars[varName]
		return !ok || v[field] == want
	}
	var hits []map[string]any
	for _, v := range all {
		if match(v, "fuels", "fuelKey") && match(v, "makeFamilies", "makeKey") && match(v, "modelFamilies", "modelFamilyKey") {
			hits = append(hits, v)
		}
	}
	start := 0
	if a, ok := vars["after"].(string); ok {
		start, _ = strconv.Atoi(a)
	}
	end := min(start+f.pageSize, len(hits))
	edges := []map[string]any{}
	for _, v := range hits[start:end] {
		edges = append(edges, map[string]any{"node": v})
	}
	var cursor any
	if end < len(hits) {
		cursor = strconv.Itoa(end)
	}
	return map[string]any{
		"totalCount": len(hits),
		"edges":      edges,
		"pageInfo":   map[string]any{"hasNextPage": end < len(hits), "endCursor": cursor},
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// world is the per-scenario state.
type world struct {
	api     *fakeAPI
	srv     *httptest.Server
	session *mcp.ClientSession
	result  map[string]any
	errText string
}

func initScenario(sc *godog.ScenarioContext) {
	w := &world{}
	sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		w.api = &fakeAPI{pageSize: 2}
		w.srv = httptest.NewServer(w.api)
		c := myway.NewClient()
		c.Endpoint = w.srv.URL
		c.MinInterval = 0
		st, ct := mcp.NewInMemoryTransports()
		server := mcpserver.New(&myway.Service{C: c})
		if _, err := server.Connect(ctx, st, nil); err != nil {
			return ctx, err
		}
		client := mcp.NewClient(&mcp.Implementation{Name: "bdd", Version: "0"}, nil)
		s, err := client.Connect(ctx, ct, nil)
		w.session = s
		return ctx, err
	})
	sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		_ = w.session.Close()
		w.srv.Close()
		return ctx, nil
	})

	sc.Step(`^the MyWay API answers every request with HTTP (\d+)$`, func(code int) { w.api.status = code })
	sc.Step(`^the MyWay API answers with the GraphQL error "([^"]*)"$`, func(msg string) { w.api.gqlError = msg })
	sc.Step(`^I call "([^"]*)" with:$`, w.callWith)
	sc.Step(`^I call "([^"]*)"$`, func(tool string) error { return w.call(tool, map[string]any{}) })
	sc.Step(`^I call "([^"]*)" twice with:$`, func(tool string, doc *godog.DocString) error {
		if err := w.callWith(tool, doc); err != nil {
			return err
		}
		return w.callWith(tool, doc)
	})
	sc.Step(`^the tools "([^"]*)" are listed$`, w.toolsListed)
	sc.Step(`^the server is "([^"]*)" version "([^"]*)"$`, w.serverIs)
	sc.Step(`^the call succeeds$`, w.succeeds)
	sc.Step(`^the call fails with "([^"]*)"$`, w.failsWith)
	sc.Step(`^"([^"]*)" is "([^"]*)"$`, w.pathIs)
	sc.Step(`^"([^"]*)" contains "([^"]*)"$`, w.pathContains)
	sc.Step(`^"([^"]*)" has (\d+) items?$`, w.pathCount)
	sc.Step(`^"([^"]*)" is absent$`, w.pathAbsent)
	sc.Step(`^the cars are:$`, w.carsAre)
	sc.Step(`^the API received (\d+) requests?$`, w.requestCount)
	sc.Step(`^the last "([^"]*)" request had "([^"]*)" = "(.*)"$`, w.lastRequestHad)
	sc.Step(`^the last "([^"]*)" request had no "([^"]*)"$`, w.lastRequestLacks)
}

func (w *world) callWith(tool string, doc *godog.DocString) error {
	var args map[string]any
	if err := json.Unmarshal([]byte(doc.Content), &args); err != nil {
		return fmt.Errorf("arguments are not JSON: %w", err)
	}
	return w.call(tool, args)
}

func (w *world) call(tool string, args map[string]any) error {
	w.result, w.errText = nil, ""
	res, err := w.session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return err
	}
	if res.IsError {
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				w.errText += tc.Text
			}
		}
		if w.errText == "" {
			w.errText = "(tool error without text)"
		}
		return nil
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, &w.result)
}

func (w *world) toolsListed(names string) error {
	res, err := w.session.ListTools(context.Background(), nil)
	if err != nil {
		return err
	}
	got := map[string]bool{}
	for _, t := range res.Tools {
		got[t.Name] = t.Annotations != nil && t.Annotations.ReadOnlyHint
	}
	for _, n := range strings.Split(names, ", ") {
		if readOnly, ok := got[n]; !ok || !readOnly {
			return fmt.Errorf("tool %s missing or not read-only (listed: %v)", n, got)
		}
	}
	return nil
}

func (w *world) serverIs(name, version string) error {
	info := w.session.InitializeResult().ServerInfo
	if info.Name != name || info.Version != version {
		return fmt.Errorf("server is %s %s, want %s %s", info.Name, info.Version, name, version)
	}
	return nil
}

func (w *world) succeeds() error {
	if w.errText != "" {
		return fmt.Errorf("call failed: %s", w.errText)
	}
	return nil
}

func (w *world) failsWith(substr string) error {
	if w.errText == "" {
		return fmt.Errorf("call succeeded, expected an error containing %q", substr)
	}
	if !strings.Contains(w.errText, substr) {
		return fmt.Errorf("error %q does not contain %q", w.errText, substr)
	}
	return nil
}

// lookup follows a dotted path such as "cars.0.title" through the result.
func (w *world) lookup(path string) (any, bool) {
	var cur any = w.result
	for _, part := range strings.Split(path, ".") {
		switch v := cur.(type) {
		case map[string]any:
			next, ok := v[part]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(v) {
				return nil, false
			}
			cur = v[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

func render(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func (w *world) pathIs(path, want string) error {
	v, ok := w.lookup(path)
	if !ok {
		return fmt.Errorf("%s is absent in %s", path, render(w.result))
	}
	if got := render(v); got != want {
		return fmt.Errorf("%s = %q, want %q", path, got, want)
	}
	return nil
}

func (w *world) pathContains(path, want string) error {
	v, ok := w.lookup(path)
	if !ok {
		return fmt.Errorf("%s is absent", path)
	}
	if !strings.Contains(render(v), want) {
		return fmt.Errorf("%s = %q does not contain %q", path, render(v), want)
	}
	return nil
}

func (w *world) pathCount(path string, n int) error {
	v, ok := w.lookup(path)
	if !ok {
		if n == 0 {
			return nil
		}
		return fmt.Errorf("%s is absent", path)
	}
	list, ok := v.([]any)
	if !ok {
		return fmt.Errorf("%s is not a list: %s", path, render(v))
	}
	if len(list) != n {
		return fmt.Errorf("%s has %d items, want %d: %s", path, len(list), n, render(list))
	}
	return nil
}

func (w *world) pathAbsent(path string) error {
	if v, ok := w.lookup(path); ok {
		return fmt.Errorf("%s should be absent, is %s", path, render(v))
	}
	return nil
}

// carsAre compares the listed columns of every returned car, in order.
func (w *world) carsAre(table *godog.Table) error {
	if err := w.pathCount("cars", len(table.Rows)-1); err != nil {
		return err
	}
	head := table.Rows[0].Cells
	for i, row := range table.Rows[1:] {
		for j, cell := range row.Cells {
			path := fmt.Sprintf("cars.%d.%s", i, head[j].Value)
			if cell.Value == "" {
				if err := w.pathAbsent(path); err != nil {
					return err
				}
				continue
			}
			if err := w.pathIs(path, cell.Value); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *world) requestCount(n int) error {
	w.api.mu.Lock()
	defer w.api.mu.Unlock()
	if len(w.api.requests) != n {
		return fmt.Errorf("API received %d requests, want %d: %v", len(w.api.requests), n, w.api.requests)
	}
	return nil
}

func (w *world) lastRequest(kind string) (map[string]any, error) {
	w.api.mu.Lock()
	defer w.api.mu.Unlock()
	for i := len(w.api.requests) - 1; i >= 0; i-- {
		if w.api.requests[i]["_kind"] == kind {
			return w.api.requests[i], nil
		}
	}
	return nil, fmt.Errorf("no %s request was made", kind)
}

func (w *world) lastRequestHad(kind, name, want string) error {
	r, err := w.lastRequest(kind)
	if err != nil {
		return err
	}
	v, ok := r[name]
	if !ok {
		return fmt.Errorf("%s request has no %s: %v", kind, name, r)
	}
	if got := render(v); got != want {
		return fmt.Errorf("%s request %s = %s, want %s", kind, name, got, want)
	}
	return nil
}

func (w *world) lastRequestLacks(kind, name string) error {
	r, err := w.lastRequest(kind)
	if err != nil {
		return err
	}
	if v, ok := r[name]; ok {
		return fmt.Errorf("%s request should not have %s, has %s", kind, name, render(v))
	}
	return nil
}
