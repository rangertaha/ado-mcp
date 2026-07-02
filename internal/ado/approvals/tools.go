// SPDX-License-Identifier: MIT

package approvals

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the approvals tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "approvals_get", Title: "Get approval",
		Description: "Get a pipeline run approval by its identifier."}, svc.get)

	server.Register(s, server.ToolDef{Name: "approvals_list_check_configurations", Title: "List check configurations",
		Description: "List the check configurations defined on a protected resource (by resource type and id)."}, svc.listCheckConfigurations)

	server.Register(s, server.ToolDef{Name: "approvals_update", Title: "Update approval",
		Description: "Approve or reject a pending pipeline run approval.",
		Write:       true, Idempotent: true}, svc.update)

	server.Register(s, server.ToolDef{Name: "approvals_get_check_configuration", Title: "Get check configuration",
		Description: "Get a single check configuration by ID."}, svc.getCheckConfiguration)

	server.Register(s, server.ToolDef{Name: "approvals_create_check_configuration", Title: "Create check configuration",
		Description: "Create a check configuration on a protected resource from a raw body (type, settings, resource {type, id}, timeout, etc., per Azure DevOps' documented schema, which differs by check type: approval, branch control, business hours, REST API invocation, etc.).",
		Write:       true}, svc.createCheckConfiguration)

	server.Register(s, server.ToolDef{Name: "approvals_update_check_configuration", Title: "Update check configuration",
		Description: "Update a check configuration from a raw body.",
		Write:       true, Idempotent: true}, svc.updateCheckConfiguration)

	server.Register(s, server.ToolDef{Name: "approvals_delete_check_configuration", Title: "Delete check configuration",
		Description: "Delete a check configuration.",
		Write:       true, Destructive: true, Idempotent: true}, svc.deleteCheckConfiguration)
}

// --- Tool input types ---

// GetInput identifies the approval to retrieve.
type GetInput struct {
	Project    string `json:"project" jsonschema:"project ID or name"`
	ApprovalID string `json:"approvalId" jsonschema:"the approval identifier"`
}

// ListCheckConfigurationsInput identifies the protected resource whose check
// configurations are listed.
type ListCheckConfigurationsInput struct {
	Project      string `json:"project" jsonschema:"project ID or name"`
	ResourceType string `json:"resourceType" jsonschema:"the protected resource type (for example endpoint, environment, or variablegroup)"`
	ResourceID   string `json:"resourceId" jsonschema:"the protected resource identifier"`
}

// UpdateInput approves or rejects an approval.
type UpdateInput struct {
	Project    string `json:"project" jsonschema:"project ID or name"`
	ApprovalID string `json:"approvalId" jsonschema:"the approval identifier"`
	Status     string `json:"status" jsonschema:"the new approval status: approved or rejected"`
	Comment    string `json:"comment,omitempty" jsonschema:"an optional comment to record with the decision"`
}

// GetCheckConfigurationInput identifies the check configuration to retrieve.
type GetCheckConfigurationInput struct {
	Project              string `json:"project" jsonschema:"project ID or name"`
	CheckConfigurationID int    `json:"checkConfigurationId" jsonschema:"the check configuration identifier"`
}

// CreateCheckConfigurationInput carries the project and raw check
// configuration body to create.
type CreateCheckConfigurationInput struct {
	Project string         `json:"project" jsonschema:"project ID or name"`
	Body    map[string]any `json:"body" jsonschema:"the check configuration body (type, settings, resource {type, id}, timeout, etc.), per Azure DevOps' documented schema for the check type"`
}

// UpdateCheckConfigurationInput carries the project, check configuration ID,
// and raw body to update.
type UpdateCheckConfigurationInput struct {
	Project              string         `json:"project" jsonschema:"project ID or name"`
	CheckConfigurationID int            `json:"checkConfigurationId" jsonschema:"the check configuration identifier"`
	Body                 map[string]any `json:"body" jsonschema:"the check configuration body"`
}

// DeleteCheckConfigurationInput identifies the check configuration to delete.
type DeleteCheckConfigurationInput struct {
	Project              string `json:"project" jsonschema:"project ID or name"`
	CheckConfigurationID int    `json:"checkConfigurationId" jsonschema:"the check configuration identifier"`
}

// --- Tool handlers ---

func (s *service) get(ctx context.Context, _ *mcp.CallToolRequest, in GetInput) (*mcp.CallToolResult, *Approval, error) {
	out, err := s.Get(ctx, in.Project, in.ApprovalID)
	return nil, out, err
}

func (s *service) listCheckConfigurations(ctx context.Context, _ *mcp.CallToolRequest, in ListCheckConfigurationsInput) (*mcp.CallToolResult, server.ListResult[CheckConfiguration], error) {
	out, err := s.ListCheckConfigurations(ctx, in.Project, in.ResourceType, in.ResourceID)
	return nil, server.List(out), err
}

func (s *service) update(ctx context.Context, _ *mcp.CallToolRequest, in UpdateInput) (*mcp.CallToolResult, server.ListResult[any], error) {
	out, err := s.Update(ctx, in.Project, in.ApprovalID, in.Status, in.Comment)
	return nil, server.List(out), err
}

func (s *service) getCheckConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in GetCheckConfigurationInput) (*mcp.CallToolResult, *CheckConfiguration, error) {
	out, err := s.GetCheckConfiguration(ctx, in.Project, in.CheckConfigurationID)
	return nil, out, err
}

func (s *service) createCheckConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in CreateCheckConfigurationInput) (*mcp.CallToolResult, *CheckConfiguration, error) {
	out, err := s.CreateCheckConfiguration(ctx, in.Project, in.Body)
	return nil, out, err
}

func (s *service) updateCheckConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in UpdateCheckConfigurationInput) (*mcp.CallToolResult, *CheckConfiguration, error) {
	out, err := s.UpdateCheckConfiguration(ctx, in.Project, in.CheckConfigurationID, in.Body)
	return nil, out, err
}

func (s *service) deleteCheckConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in DeleteCheckConfigurationInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.DeleteCheckConfiguration(ctx, in.Project, in.CheckConfigurationID); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}
