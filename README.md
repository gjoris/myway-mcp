# myway-mcp

Read-only MCP server (stdio) for [MyWay.be](https://www.myway.be), D'Ieteren's
used-car platform (VW, Audi, Skoda, Cupra, Seat and other makes sold by its
dealer network). It talks to the same GraphQL API the MyWay website uses.

[![ci](https://github.com/gjoris/myway-mcp/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/gjoris/myway-mcp/actions/workflows/ci.yml?query=branch%3Amain)
[![live API check](https://github.com/gjoris/myway-mcp/actions/workflows/live-check.yml/badge.svg?branch=main)](https://github.com/gjoris/myway-mcp/actions/workflows/live-check.yml?query=branch%3Amain)
[![coverage](https://img.shields.io/badge/coverage-100%25-brightgreen)](scripts/coverage.sh)
[![release](https://img.shields.io/github/v/release/gjoris/myway-mcp)](https://github.com/gjoris/myway-mcp/releases/latest)
[![Go version](https://img.shields.io/github/go-mod/go-version/gjoris/myway-mcp)](go.mod)
[![license](https://img.shields.io/github/license/gjoris/myway-mcp)](LICENSE)

Not affiliated with D'Ieteren or MyWay. Use it for personal searches and keep
the built-in throttle.

## Tools

| Tool | What it does |
|------|--------------|
| `search_cars` | Filters: `make`, `model`, `fuel`, `price_min`/`price_max`, `year_min`, `mileage_max`, `postcode` + `radius_km` (default 50, max 310), `query` (free text, see below), `exclude_reserved`, `sort` (`price`, `-price`, `mileage`, `year`, `-year`, `distance`), `max_results` (default 100, max 1000). Returns per car: id, URL, title, version, price, km, first registration, battery kWh (site field, else parsed from the version text), WLTP range, power, reserved flag, `availability` date, dealer, municipality, straight-line `distance_km` and `warranty_years`. Sold cars are always dropped. |
| `get_car` | By id or listing URL: full equipment list, `heat_pump` / `tow_hitch` / `camera_360` flags (with the source of the match), battery (capacity, state of health, certificate URL), `warranty_years`, `extra_warranty` labels, Car-Pass link, dealer contact, first images and the seller comment. |
| `list_dealers` | All ±282 dealership entries with address, municipality, coordinates and stock count; optional name/municipality filter and distance from a postcode. |

Fuel keys: `electric`, `gasoline`, `diesel`, `hybrid_gasoline`, `hybrid_diesel`
(aliases such as `elektrisch`, `ev`, `benzine` work too).

## Install

Download a binary for your platform from the
[latest release](https://github.com/gjoris/myway-mcp/releases/latest), or
install with Go:

```bash
go install github.com/gjoris/myway-mcp/cmd/myway-mcp@latest
```

Register it with Claude Code (or any MCP client that speaks stdio):

```bash
claude mcp add --scope user myway -- ~/go/bin/myway-mcp
```

Release binaries report their version to the client; `go install` builds
report `dev`.

Optional environment variables:

- `MYWAY_LANG` — `nl` (default) or `fr`; language of URLs and equipment text.
- `MYWAY_MIN_INTERVAL` — minimum time between API requests (default `1.1s`, at least `1s`).
- `MYWAY_CACHE_TTL` — response cache lifetime (default `10m`).

## Behaviour

- Requests are serialised with at least 1 s between them and cached in memory
  for 10 minutes. A 50 km EV search around one postcode takes about 6 requests.
- A plain browser User-Agent is sent; no personal data, no cookies, no login.
- Responses are size-limited and decoded as JSON into fixed structs; nothing
  from the site is executed. Seller comments and equipment text are dealer
  input and should be treated as untrusted.

## Development

Behaviour is specified in Gherkin (`features/`) and driven with
[godog](https://github.com/cucumber/godog) against a fake API; unit tests
cover the rest. Coverage is held at 100% of statements:

```bash
scripts/coverage.sh                             # unit + BDD tests, 100% gate
MYWAY_LIVE=1 go test -run TestLiveStdio -v .    # real API over stdio
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the TDD/BDD rules, commit style
and how releases are made (tag `vX.Y.Z`, GoReleaser publishes the binaries).

The live test checks the API's shape: EVs nationally and within 50 km of
1000 Brussel, complete fields and distances, the ID.Polo model refinement,
`get_car` equipment and the dealer list. Set `MYWAY_STRICT_STOCK=1` to also
require several VW ID.3s and ID.Polos at D'Ieteren Mobility Center
Aarschot/Boortmeerbeek (stock changes, so this is off by default).

The [live API check](.github/workflows/live-check.yml) workflow runs this
test every Monday, on demand and on pull requests that touch the queries.
When a scheduled or manual run fails, it opens an `api-check` issue, or adds
a comment to the one that is already open.

## Fragile parts

- **Undocumented API.** The GraphQL queries were copied from the frontend
  JavaScript (query names `Vehicles` → `vehiclesV3`, `Vehicle`, `Dealerships`,
  `VehiclesFilter` and the anonymous `cities` lookup) on 2026-12-28.
  Introspection is disabled, so a frontend release can rename or remove fields
  without notice. Errors then surface as "GraphQL error (the site's schema may
  have changed)". Fix by re-reading the queries from the site's JS bundles.
- **Radius filter format.** `zipRadius` is `cityId|radiusKm|postcode|name`,
  with the city id from the `cities` query. The site offers 10–310 km.
- **Model filter is per family.** The API filters on model families: `polo`
  includes both the petrol Polo and the ID.Polo. Exact models are refined
  client-side on the model name, which needs all pages of that family.
- **Distance** is computed here (haversine between the postcode's and the
  dealer's coordinates); the site's own inclusion rule may differ slightly.
- **Flags are heuristics.** MyWay has no heat-pump equipment key. `heat_pump`
  comes from listing text first (equipment, version, seller comment; a
  negation such as "zonder warmtepomp" gives `no`), then from a model table:
  `standard` for Audi Q6/SQ6 e-tron (2024+), Q8/SQ8 e-tron (2023+), e-tron
  (2020–2022), e-tron GT (2021+), A6/S6 e-tron (2025+) and the VW e-Transporter
  (2025+), each with its source. For models where it is an option (VW ID.*,
  Audi Q4/A2, Skoda Enyaq/Elroq/Epiq/Peaq, Cupra Born/Tavascan/Raval) the flag
  stays `not mentioned` with a note. The table was researched on 2026-12-28 from
  price lists and press releases; A6 e-tron and e-Transporter rely on German
  or Dutch lists. `not mentioned` does not mean absent. `TOWBAR PREPARATION`
  is reported as `prepared`, not `yes`.
- **`battery_kwh` in search** is often parsed from the version text (gross
  capacity); `get_car` has the dealer-entered battery data when present.
- **`availability`** is an undocumented date field (expected availability).
- **Warranty.** `warranty_years` is the API's `warranty` number; the site
  renders it as "N jaar garantie" (checked in the frontend code on
  2026-12-28; values seen: 1–7). Extended-warranty labels (`act-Ny-warranty`,
  `2y-we-care-extended-warranty`) are listed separately in `extra_warranty`.
  They are not part of `warranty_years`: a car labelled "3 jaar extra
  garantie" can have `warranty_years` 2. Whether the extra years come on top
  of the base warranty is not stated in the API.
- **Free text.** The site's own `search` parameter errors server-side
  (Algolia, 2026-12-28), so `query` is matched here against make, model,
  version, dealer and municipality only; seller comments and equipment are
  not searched. Client-side filters (`query`, an exact model, `sort=distance`)
  scan at most 3,000 cars (30 requests, about 35 s); beyond that the result
  is marked `truncated` with a note. Add filters to stay below it.

## License

[MIT](LICENSE)
