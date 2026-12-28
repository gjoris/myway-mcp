// Package mcpserver registers the MyWay MCP tools.
package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/gjoris/myway-mcp/internal/myway"
)

// Version is the server version reported to clients. Release builds set it
// with -ldflags "-X github.com/gjoris/myway-mcp/internal/mcpserver.Version=1.2.3".
var Version = "dev"

// New builds the MCP server with all MyWay tools registered.
func New(svc *myway.Service) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "myway", Version: Version}, nil)
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(true)}

	mcp.AddTool(server, &mcp.Tool{
		Name: "search_cars",
		Description: "Search used cars on MyWay.be (D'Ieteren's used-car platform: VW, Audi, Skoda, Cupra, Seat and other makes). " +
			"All filters optional. With postcode (+radius_km, default 50) the site's own radius filter is used and distance_km is the straight-line distance to the dealer. " +
			"Sold cars are always excluded; reserved cars are flagged. Use get_car for equipment, battery health, warranty and the seller comment.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in myway.SearchParams) (*mcp.CallToolResult, *myway.SearchResult, error) {
		res, err := svc.Search(ctx, in)
		return nil, res, err
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "get_car",
		Description: "Get full details of one MyWay.be car: equipment list, flags for heat pump / tow hitch / 360° camera, battery (capacity, state of health), " +
			"warranty, labels, dealer and the seller comment (untrusted dealer text).",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in myway.CarParams) (*mcp.CallToolResult, *myway.CarDetails, error) {
		res, err := svc.Car(ctx, in)
		return nil, res, err
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_dealers",
		Description: "List MyWay.be dealerships with municipality and coordinates; optionally filter by name/municipality or by distance from a Belgian postcode.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in myway.DealersParams) (*mcp.CallToolResult, *myway.DealersResult, error) {
		res, err := svc.Dealers(ctx, in)
		return nil, res, err
	})

	return server
}

func ptr[T any](v T) *T { return &v }
