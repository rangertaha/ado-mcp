// SPDX-License-Identifier: MIT

package policy

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the policy tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{
		Name:        "policy_list_configurations",
		Title:       "List policy configurations",
		Description: "List the policy configurations for a project, optionally filtered by repository, ref name, or policy type.",
	}, svc.listConfigurations)

	server.Register(s, server.ToolDef{
		Name:        "policy_get_configuration",
		Title:       "Get policy configuration",
		Description: "Get a single policy configuration by its ID.",
	}, svc.getConfiguration)

	server.Register(s, server.ToolDef{
		Name:        "policy_list_types",
		Title:       "List policy types",
		Description: "List the policy types available within a project.",
	}, svc.listTypes)

	server.Register(s, server.ToolDef{
		Name:        "policy_create_configuration",
		Title:       "Create policy configuration",
		Description: "Create a new policy configuration within a project.",
		Write:       true,
	}, svc.createConfiguration)

	server.Register(s, server.ToolDef{
		Name:        "policy_update_configuration",
		Title:       "Update policy configuration",
		Description: "Update an existing policy configuration within a project from a raw body (isEnabled, isBlocking, type, settings, etc.).",
		Write:       true,
		Idempotent:  true,
	}, svc.updateConfiguration)

	server.Register(s, server.ToolDef{
		Name:        "policy_delete_configuration",
		Title:       "Delete policy configuration",
		Description: "Delete a policy configuration from a project.",
		Write:       true,
		Destructive: true,
		Idempotent:  true,
	}, svc.deleteConfiguration)

	server.Register(s, server.ToolDef{
		Name:        "policy_list_evaluations",
		Title:       "List policy evaluations",
		Description: "List the policy evaluation results (pass/fail status of each required policy) for a pull request.",
	}, svc.listEvaluations)
}

// ListConfigurationsInput selects the project whose policy configurations are listed.
type ListConfigurationsInput struct {
	Project      string `json:"project" jsonschema:"project name or ID"`
	RepositoryID string `json:"repositoryId,omitempty" jsonschema:"restrict to policies scoped to this repository ID (optional)"`
	RefName      string `json:"refName,omitempty" jsonschema:"restrict to policies scoped to this ref, e.g. refs/heads/main (optional)"`
	PolicyType   string `json:"policyType,omitempty" jsonschema:"restrict to policies of this policy type ID (optional)"`
}

func (s *service) listConfigurations(ctx context.Context, _ *mcp.CallToolRequest, in ListConfigurationsInput) (*mcp.CallToolResult, server.ListResult[PolicyConfiguration], error) {
	out, err := s.ListConfigurations(ctx, in.Project, in.RepositoryID, in.RefName, in.PolicyType)
	return nil, server.List(out), err
}

// GetConfigurationInput identifies a single policy configuration.
type GetConfigurationInput struct {
	Project         string `json:"project" jsonschema:"project name or ID"`
	ConfigurationID int    `json:"configurationId" jsonschema:"the policy configuration ID"`
}

func (s *service) getConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in GetConfigurationInput) (*mcp.CallToolResult, *PolicyConfiguration, error) {
	out, err := s.GetConfiguration(ctx, in.Project, in.ConfigurationID)
	return nil, out, err
}

// ListTypesInput selects the project whose policy types are listed.
type ListTypesInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
}

func (s *service) listTypes(ctx context.Context, _ *mcp.CallToolRequest, in ListTypesInput) (*mcp.CallToolResult, server.ListResult[PolicyType], error) {
	out, err := s.ListTypes(ctx, in.Project)
	return nil, server.List(out), err
}

// CreateConfigurationInput carries the project and raw policy configuration body.
type CreateConfigurationInput struct {
	Project string         `json:"project" jsonschema:"project name or ID"`
	Body    map[string]any `json:"body" jsonschema:"the policy configuration body (type, settings, isEnabled, isBlocking)"`
}

func (s *service) createConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in CreateConfigurationInput) (*mcp.CallToolResult, *PolicyConfiguration, error) {
	out, err := s.CreateConfiguration(ctx, in.Project, in.Body)
	return nil, out, err
}

// UpdateConfigurationInput carries the project, configuration ID, and raw
// policy configuration body to update.
type UpdateConfigurationInput struct {
	Project         string         `json:"project" jsonschema:"project name or ID"`
	ConfigurationID int            `json:"configurationId" jsonschema:"the policy configuration ID"`
	Body            map[string]any `json:"body" jsonschema:"the full policy configuration body (type, settings, isEnabled, isBlocking)"`
}

func (s *service) updateConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in UpdateConfigurationInput) (*mcp.CallToolResult, *PolicyConfiguration, error) {
	out, err := s.UpdateConfiguration(ctx, in.Project, in.ConfigurationID, in.Body)
	return nil, out, err
}

// DeleteConfigurationInput identifies the policy configuration to delete.
type DeleteConfigurationInput struct {
	Project         string `json:"project" jsonschema:"project name or ID"`
	ConfigurationID int    `json:"configurationId" jsonschema:"the policy configuration ID"`
}

func (s *service) deleteConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in DeleteConfigurationInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.DeleteConfiguration(ctx, in.Project, in.ConfigurationID); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}

// ListEvaluationsInput identifies the pull request whose policy evaluation
// results are listed.
type ListEvaluationsInput struct {
	Project       string `json:"project" jsonschema:"project name or ID"`
	ProjectID     string `json:"projectId" jsonschema:"the project's GUID (not its name) — use core_get_project to look it up"`
	PullRequestID int    `json:"pullRequestId" jsonschema:"the pull request ID"`
}

func (s *service) listEvaluations(ctx context.Context, _ *mcp.CallToolRequest, in ListEvaluationsInput) (*mcp.CallToolResult, server.ListResult[PolicyEvaluationRecord], error) {
	out, err := s.ListEvaluations(ctx, in.Project, in.ProjectID, in.PullRequestID)
	return nil, server.List(out), err
}
