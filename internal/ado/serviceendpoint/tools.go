// SPDX-License-Identifier: MIT

package serviceendpoint

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the service endpoint tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "serviceendpoint_list", Title: "List service endpoints",
		Description: "List the service endpoints (service connections) in a project, optionally filtered by type or authorization scheme, and optionally including failed endpoints or extended details."}, svc.list)
	server.Register(s, server.ToolDef{Name: "serviceendpoint_get", Title: "Get service endpoint",
		Description: "Get a single service endpoint by ID within a project."}, svc.get)
	server.Register(s, server.ToolDef{Name: "serviceendpoint_list_types", Title: "List service endpoint types",
		Description: "List the available service endpoint types."}, svc.listTypes)
	server.Register(s, server.ToolDef{Name: "serviceendpoint_create", Title: "Create service endpoint",
		Description: "Create a service endpoint (service connection) in a project from a raw body (name, type, url, authorization, etc., per Azure DevOps' documented schema), which must include serviceEndpointProjectReferences for the target project.",
		Write:       true}, svc.create)
	server.Register(s, server.ToolDef{Name: "serviceendpoint_update", Title: "Update service endpoint",
		Description: "Update an existing service endpoint from a raw body.",
		Write:       true, Idempotent: true}, svc.update)
	server.Register(s, server.ToolDef{Name: "serviceendpoint_delete", Title: "Delete service endpoint",
		Description: "Delete a service endpoint, removing it from the projects identified by a comma-separated list of project IDs.",
		Write:       true, Destructive: true, Idempotent: true}, svc.delete)
}

// EmptyInput is used by tools that take no arguments.
type EmptyInput struct{}

// ListInput identifies the project whose service endpoints to list.
type ListInput struct {
	Project        string `json:"project" jsonschema:"the project ID or name"`
	Type           string `json:"type,omitempty" jsonschema:"filter by service endpoint type, e.g. github, azurerm (optional)"`
	AuthSchemes    string `json:"authSchemes,omitempty" jsonschema:"filter by authorization scheme (optional)"`
	IncludeFailed  bool   `json:"includeFailed,omitempty" jsonschema:"include failed service endpoints (optional)"`
	IncludeDetails bool   `json:"includeDetails,omitempty" jsonschema:"include extended details for each service endpoint (optional)"`
}

// GetInput identifies a service endpoint to retrieve.
type GetInput struct {
	Project    string `json:"project" jsonschema:"the project ID or name"`
	EndpointID string `json:"endpointId" jsonschema:"the service endpoint ID"`
}

// CreateInput carries the project and raw service endpoint body to create.
type CreateInput struct {
	Project string         `json:"project" jsonschema:"the project ID or name"`
	Body    map[string]any `json:"body" jsonschema:"the service endpoint definition body (name, type, url, authorization, serviceEndpointProjectReferences, etc.), per Azure DevOps' documented schema"`
}

// UpdateInput carries the project, endpoint ID, and raw body to update.
type UpdateInput struct {
	Project    string         `json:"project" jsonschema:"the project ID or name"`
	EndpointID string         `json:"endpointId" jsonschema:"the service endpoint ID"`
	Body       map[string]any `json:"body" jsonschema:"the service endpoint definition body"`
}

// DeleteInput identifies a service endpoint to delete and the projects to remove it from.
type DeleteInput struct {
	EndpointID string `json:"endpointId" jsonschema:"the service endpoint ID"`
	ProjectIDs string `json:"projectIds" jsonschema:"comma-separated project IDs (GUIDs) to remove the service endpoint from"`
}

func (s *service) list(ctx context.Context, _ *mcp.CallToolRequest, in ListInput) (*mcp.CallToolResult, server.ListResult[ServiceEndpoint], error) {
	out, err := s.ListEndpoints(ctx, in.Project, in.Type, in.AuthSchemes, in.IncludeFailed, in.IncludeDetails)
	return nil, server.List(out), err
}

func (s *service) get(ctx context.Context, _ *mcp.CallToolRequest, in GetInput) (*mcp.CallToolResult, *ServiceEndpoint, error) {
	out, err := s.GetEndpoint(ctx, in.Project, in.EndpointID)
	return nil, out, err
}

func (s *service) listTypes(ctx context.Context, _ *mcp.CallToolRequest, _ EmptyInput) (*mcp.CallToolResult, server.ListResult[ServiceEndpointType], error) {
	out, err := s.ListTypes(ctx)
	return nil, server.List(out), err
}

func (s *service) create(ctx context.Context, _ *mcp.CallToolRequest, in CreateInput) (*mcp.CallToolResult, *ServiceEndpoint, error) {
	out, err := s.CreateEndpoint(ctx, in.Project, in.Body)
	return nil, out, err
}

func (s *service) update(ctx context.Context, _ *mcp.CallToolRequest, in UpdateInput) (*mcp.CallToolResult, *ServiceEndpoint, error) {
	out, err := s.UpdateEndpoint(ctx, in.Project, in.EndpointID, in.Body)
	return nil, out, err
}

func (s *service) delete(ctx context.Context, _ *mcp.CallToolRequest, in DeleteInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.DeleteEndpoint(ctx, in.EndpointID, in.ProjectIDs); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}
