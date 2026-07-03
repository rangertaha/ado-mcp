// SPDX-License-Identifier: MIT

package distributedtask

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the distributed task tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{
		Name:        "dtask_list_variable_groups",
		Title:       "List variable groups",
		Description: "List the variable groups within a project, optionally filtered by group name and/or action filter (e.g. \"manage\").",
	}, svc.listVariableGroups)

	server.Register(s, server.ToolDef{
		Name:        "dtask_get_variable_group",
		Title:       "Get variable group",
		Description: "Get a single variable group by its ID.",
	}, svc.getVariableGroup)

	server.Register(s, server.ToolDef{
		Name:        "dtask_create_variable_group",
		Title:       "Create variable group",
		Description: "Create a variable group within a project from a raw body.",
		Write:       true,
	}, svc.createVariableGroup)

	server.Register(s, server.ToolDef{
		Name:        "dtask_list_environments",
		Title:       "List environments",
		Description: "List the deployment environments within a project. Returns a continuationToken to fetch the next page when more environments exist.",
	}, svc.listEnvironments)

	server.Register(s, server.ToolDef{
		Name:        "dtask_get_environment",
		Title:       "Get environment",
		Description: "Get a single deployment environment by its ID.",
	}, svc.getEnvironment)

	server.Register(s, server.ToolDef{
		Name:        "dtask_create_environment",
		Title:       "Create environment",
		Description: "Create a deployment environment within a project.",
		Write:       true,
	}, svc.createEnvironment)

	server.Register(s, server.ToolDef{
		Name:        "dtask_list_agent_pools",
		Title:       "List agent pools",
		Description: "List the organization-level agent pools, optionally filtered by pool name and/or pool type (e.g. \"automation\" or \"deployment\").",
	}, svc.listAgentPools)

	server.Register(s, server.ToolDef{
		Name:        "dtask_list_secure_files",
		Title:       "List secure files",
		Description: "List the secure files within a project, optionally filtered by a name pattern (supports wildcards).",
	}, svc.listSecureFiles)

	server.Register(s, server.ToolDef{
		Name:        "dtask_list_deployment_groups",
		Title:       "List deployment groups",
		Description: "List the deployment groups within a project, optionally filtered by name. Returns a continuationToken to fetch the next page when more deployment groups exist.",
	}, svc.listDeploymentGroups)

	server.Register(s, server.ToolDef{
		Name:        "dtask_get_deployment_group",
		Title:       "Get deployment group",
		Description: "Get a single deployment group by its ID, optionally including its target machines.",
	}, svc.getDeploymentGroup)

	server.Register(s, server.ToolDef{
		Name:        "dtask_create_deployment_group",
		Title:       "Create deployment group",
		Description: "Create a deployment group within a project.",
		Write:       true,
	}, svc.createDeploymentGroup)

	server.Register(s, server.ToolDef{
		Name:        "dtask_delete_deployment_group",
		Title:       "Delete deployment group",
		Description: "Delete a deployment group by its ID.",
		Write:       true,
		Destructive: true,
		Idempotent:  true,
	}, svc.deleteDeploymentGroup)

	server.Register(s, server.ToolDef{
		Name:        "dtask_list_deployment_group_targets",
		Title:       "List deployment group targets",
		Description: "List the target machines registered in a deployment group. Returns a continuationToken to fetch the next page when more targets exist.",
	}, svc.listDeploymentGroupTargets)
}

// ListVariableGroupsInput selects the project whose variable groups are listed.
type ListVariableGroupsInput struct {
	Project      string `json:"project" jsonschema:"project name or ID"`
	GroupName    string `json:"groupName,omitempty" jsonschema:"filter to variable groups with this name (optional)"`
	ActionFilter string `json:"actionFilter,omitempty" jsonschema:"filter by the permitted action, e.g. manage (optional)"`
}

func (s *service) listVariableGroups(ctx context.Context, _ *mcp.CallToolRequest, in ListVariableGroupsInput) (*mcp.CallToolResult, server.ListResult[VariableGroup], error) {
	out, err := s.ListVariableGroups(ctx, in.Project, in.GroupName, in.ActionFilter)
	return nil, server.List(out), err
}

// GetVariableGroupInput identifies a single variable group.
type GetVariableGroupInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	GroupID int    `json:"groupId" jsonschema:"the variable group ID"`
}

func (s *service) getVariableGroup(ctx context.Context, _ *mcp.CallToolRequest, in GetVariableGroupInput) (*mcp.CallToolResult, *VariableGroup, error) {
	out, err := s.GetVariableGroup(ctx, in.Project, in.GroupID)
	return nil, out, err
}

// CreateVariableGroupInput carries the project and raw variable group body.
type CreateVariableGroupInput struct {
	Project string         `json:"project" jsonschema:"project name or ID"`
	Body    map[string]any `json:"body" jsonschema:"the variable group definition body"`
}

func (s *service) createVariableGroup(ctx context.Context, _ *mcp.CallToolRequest, in CreateVariableGroupInput) (*mcp.CallToolResult, *VariableGroup, error) {
	out, err := s.CreateVariableGroup(ctx, in.Project, in.Body)
	return nil, out, err
}

// ListEnvironmentsInput selects the project whose environments are listed.
type ListEnvironmentsInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"token from a previous call's response, to fetch the next page (optional)"`
}

func (s *service) listEnvironments(ctx context.Context, _ *mcp.CallToolRequest, in ListEnvironmentsInput) (*mcp.CallToolResult, server.PagedListResult[Environment], error) {
	out, token, err := s.ListEnvironments(ctx, in.Project, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}

// GetEnvironmentInput identifies a single deployment environment.
type GetEnvironmentInput struct {
	Project       string `json:"project" jsonschema:"project name or ID"`
	EnvironmentID int    `json:"environmentId" jsonschema:"the environment ID"`
}

func (s *service) getEnvironment(ctx context.Context, _ *mcp.CallToolRequest, in GetEnvironmentInput) (*mcp.CallToolResult, *Environment, error) {
	out, err := s.GetEnvironment(ctx, in.Project, in.EnvironmentID)
	return nil, out, err
}

// CreateEnvironmentInput names the environment to create within a project.
type CreateEnvironmentInput struct {
	Project     string `json:"project" jsonschema:"project name or ID"`
	Name        string `json:"name" jsonschema:"the name of the environment"`
	Description string `json:"description,omitempty" jsonschema:"an optional description for the environment"`
}

func (s *service) createEnvironment(ctx context.Context, _ *mcp.CallToolRequest, in CreateEnvironmentInput) (*mcp.CallToolResult, *Environment, error) {
	out, err := s.CreateEnvironment(ctx, in.Project, in.Name, in.Description)
	return nil, out, err
}

// ListAgentPoolsInput optionally filters agent pools.
type ListAgentPoolsInput struct {
	PoolName string `json:"poolName,omitempty" jsonschema:"filter to the agent pool with this name (optional)"`
	PoolType string `json:"poolType,omitempty" jsonschema:"filter by pool type, e.g. automation or deployment (optional)"`
}

func (s *service) listAgentPools(ctx context.Context, _ *mcp.CallToolRequest, in ListAgentPoolsInput) (*mcp.CallToolResult, server.ListResult[AgentPool], error) {
	out, err := s.ListAgentPools(ctx, in.PoolName, in.PoolType)
	return nil, server.List(out), err
}

// ListSecureFilesInput selects the project whose secure files are listed.
type ListSecureFilesInput struct {
	Project     string `json:"project" jsonschema:"project name or ID"`
	NamePattern string `json:"namePattern,omitempty" jsonschema:"filter to secure files matching this name pattern, supports wildcards (optional)"`
}

func (s *service) listSecureFiles(ctx context.Context, _ *mcp.CallToolRequest, in ListSecureFilesInput) (*mcp.CallToolResult, server.ListResult[SecureFile], error) {
	out, err := s.ListSecureFiles(ctx, in.Project, in.NamePattern)
	return nil, server.List(out), err
}

// ListDeploymentGroupsInput selects the project whose deployment groups are listed.
type ListDeploymentGroupsInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	Name              string `json:"name,omitempty" jsonschema:"filter to the deployment group with this name (optional)"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"token from a previous call's response, to fetch the next page (optional)"`
}

func (s *service) listDeploymentGroups(ctx context.Context, _ *mcp.CallToolRequest, in ListDeploymentGroupsInput) (*mcp.CallToolResult, server.PagedListResult[DeploymentGroup], error) {
	out, token, err := s.ListDeploymentGroups(ctx, in.Project, in.Name, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}

// GetDeploymentGroupInput identifies a single deployment group.
type GetDeploymentGroupInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	DeploymentGroupID int    `json:"deploymentGroupId" jsonschema:"the deployment group ID"`
	IncludeTargets    bool   `json:"includeTargets,omitempty" jsonschema:"include the deployment group's target machines (optional)"`
}

func (s *service) getDeploymentGroup(ctx context.Context, _ *mcp.CallToolRequest, in GetDeploymentGroupInput) (*mcp.CallToolResult, *DeploymentGroup, error) {
	out, err := s.GetDeploymentGroup(ctx, in.Project, in.DeploymentGroupID, in.IncludeTargets)
	return nil, out, err
}

// CreateDeploymentGroupInput names the deployment group to create within a project.
type CreateDeploymentGroupInput struct {
	Project     string `json:"project" jsonschema:"project name or ID"`
	Name        string `json:"name" jsonschema:"the name of the deployment group"`
	Description string `json:"description,omitempty" jsonschema:"an optional description for the deployment group"`
}

func (s *service) createDeploymentGroup(ctx context.Context, _ *mcp.CallToolRequest, in CreateDeploymentGroupInput) (*mcp.CallToolResult, *DeploymentGroup, error) {
	out, err := s.CreateDeploymentGroup(ctx, in.Project, in.Name, in.Description)
	return nil, out, err
}

// DeleteDeploymentGroupInput identifies the deployment group to delete.
type DeleteDeploymentGroupInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	DeploymentGroupID int    `json:"deploymentGroupId" jsonschema:"the deployment group ID"`
}

func (s *service) deleteDeploymentGroup(ctx context.Context, _ *mcp.CallToolRequest, in DeleteDeploymentGroupInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.DeleteDeploymentGroup(ctx, in.Project, in.DeploymentGroupID); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}

// ListDeploymentGroupTargetsInput selects the deployment group whose targets are listed.
type ListDeploymentGroupTargetsInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	DeploymentGroupID int    `json:"deploymentGroupId" jsonschema:"the deployment group ID"`
	Top               int    `json:"top,omitempty" jsonschema:"maximum number of targets to return (optional)"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"continuation token from a previous response, used to fetch the next page (optional)"`
}

func (s *service) listDeploymentGroupTargets(ctx context.Context, _ *mcp.CallToolRequest, in ListDeploymentGroupTargetsInput) (*mcp.CallToolResult, server.PagedListResult[DeploymentMachine], error) {
	out, token, err := s.ListDeploymentGroupTargets(ctx, in.Project, in.DeploymentGroupID, in.Top, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}
