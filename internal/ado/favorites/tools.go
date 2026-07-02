// SPDX-License-Identifier: MIT

package favorites

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the favorites tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "favorites_list", Title: "List favorites",
		Description: "List the caller's favorites (organization-wide), optionally filtered by a comma-separated list of artifact types (e.g. 'Microsoft.TeamFoundation.WorkItemTracking.WorkItemQuery' for a saved query, 'Microsoft.TeamFoundation.Dashboards.Dashboard' for a dashboard)."}, svc.list)
	server.Register(s, server.ToolDef{Name: "favorites_create", Title: "Create favorite",
		Description: "Create a favorite for the caller, from a raw body ({artifactId, artifactType, artifactName, artifactScope: {type, id}}) per the ADO favorite schema.", Write: true}, svc.create)
	server.Register(s, server.ToolDef{Name: "favorites_delete", Title: "Delete favorite",
		Description: "Remove one of the caller's favorites by its ID.", Write: true, Destructive: true, Idempotent: true}, svc.delete)
}

// --- Tool input types ---

// ListInput filters the caller's favorites.
type ListInput struct {
	ArtifactTypes string `json:"artifactTypes,omitempty" jsonschema:"a comma-separated list of artifact types to filter by, e.g. 'Microsoft.TeamFoundation.WorkItemTracking.WorkItemQuery' or 'Microsoft.TeamFoundation.Dashboards.Dashboard' (optional)"`
}

// CreateInput carries the raw favorite body to create.
type CreateInput struct {
	Body map[string]any `json:"body" jsonschema:"the favorite definition (artifactId, artifactType, artifactName, artifactScope), per the ADO favorite schema"`
}

// DeleteInput identifies a favorite to remove.
type DeleteInput struct {
	FavoriteID string `json:"favoriteId" jsonschema:"the favorite's ID"`
}

// --- Tool handlers ---

func (s *service) list(ctx context.Context, _ *mcp.CallToolRequest, in ListInput) (*mcp.CallToolResult, server.ListResult[any], error) {
	out, err := s.List(ctx, in.ArtifactTypes)
	return nil, server.List(out), err
}

func (s *service) create(ctx context.Context, _ *mcp.CallToolRequest, in CreateInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.Create(ctx, in.Body)
	return nil, out, err
}

func (s *service) delete(ctx context.Context, _ *mcp.CallToolRequest, in DeleteInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.Delete(ctx, in.FavoriteID); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}
