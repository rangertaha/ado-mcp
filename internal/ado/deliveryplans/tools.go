// SPDX-License-Identifier: MIT

package deliveryplans

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the delivery plans tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "deliveryplans_list", Title: "List delivery plans",
		Description: "List the delivery plans defined in a project."}, svc.listPlans)

	server.Register(s, server.ToolDef{Name: "deliveryplans_get", Title: "Get delivery plan",
		Description: "Get a single delivery plan's metadata by ID."}, svc.getPlan)
}

// --- Tool input types ---

// ListPlansInput selects the project whose delivery plans are listed.
type ListPlansInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
}

// GetPlanInput selects the project and delivery plan to fetch.
type GetPlanInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	ID      string `json:"id" jsonschema:"delivery plan ID"`
}

// --- Tool handlers ---

func (s *service) listPlans(ctx context.Context, _ *mcp.CallToolRequest, in ListPlansInput) (*mcp.CallToolResult, server.ListResult[Plan], error) {
	out, err := s.ListPlans(ctx, in.Project)
	return nil, server.List(out), err
}

func (s *service) getPlan(ctx context.Context, _ *mcp.CallToolRequest, in GetPlanInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.GetPlan(ctx, in.Project, in.ID)
	return nil, out, err
}
