// SPDX-License-Identifier: MIT

package core

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register adds the Core toolset to the server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{
		Name:        "core_list_projects",
		Title:       "List projects",
		Description: "List the team projects in the Azure DevOps organization, optionally filtered by state (e.g. wellFormed) and paged with top/skip.",
	}, svc.listProjects)

	server.Register(s, server.ToolDef{
		Name:        "core_get_project",
		Title:       "Get project",
		Description: "Get a single Azure DevOps project by name or ID.",
	}, svc.getProject)

	server.Register(s, server.ToolDef{
		Name:        "core_list_teams",
		Title:       "List teams",
		Description: "List the teams within a project, optionally restricted to teams the caller is a member of, and paged with top/skip.",
	}, svc.listTeams)

	server.Register(s, server.ToolDef{
		Name:        "core_get_team",
		Title:       "Get team",
		Description: "Get a single team within a project by name or ID.",
	}, svc.getTeam)

	server.Register(s, server.ToolDef{
		Name:        "core_list_team_members",
		Title:       "List team members",
		Description: "List the members of a team within a project, paged with top/skip.",
	}, svc.listTeamMembers)

	server.Register(s, server.ToolDef{
		Name:        "core_list_processes",
		Title:       "List processes",
		Description: "List the process templates (e.g. Agile, Scrum, CMMI) available to the organization.",
	}, svc.listProcesses)

	server.Register(s, server.ToolDef{
		Name:        "core_get_team_settings",
		Title:       "Get team settings",
		Description: "Get a team's settings: backlog visibilities, bugs behavior, working days, default iteration, etc.",
	}, svc.getTeamSettings)

	server.Register(s, server.ToolDef{
		Name:        "core_update_team_settings",
		Title:       "Update team settings",
		Description: "Update a team's settings from a raw body.",
		Write:       true,
		Idempotent:  true,
	}, svc.updateTeamSettings)

	server.Register(s, server.ToolDef{
		Name:        "core_get_team_field_values",
		Title:       "Get team field values",
		Description: "Get a team's area-path field values: the default area path and included sub-paths.",
	}, svc.getTeamFieldValues)

	server.Register(s, server.ToolDef{
		Name:        "core_update_team_field_values",
		Title:       "Update team field values",
		Description: "Update a team's area-path field values from a raw body, e.g. {\"defaultValue\": \"...\", \"values\": [{\"value\": \"...\", \"includeChildren\": true}]}.",
		Write:       true,
		Idempotent:  true,
	}, svc.updateTeamFieldValues)

	server.Register(s, server.ToolDef{
		Name:        "core_add_team_iteration",
		Title:       "Add team iteration",
		Description: "Assign an existing classification node (iteration) to a team. iterationID is the classification node's GUID, obtainable via wit_list_classification_nodes.",
		Write:       true,
		Idempotent:  true,
	}, svc.addTeamIteration)

	server.Register(s, server.ToolDef{
		Name:        "core_remove_team_iteration",
		Title:       "Remove team iteration",
		Description: "Unassign an iteration from a team.",
		Write:       true,
		Destructive: true,
		Idempotent:  true,
	}, svc.removeTeamIteration)

	server.Register(s, server.ToolDef{
		Name:        "core_create_project",
		Title:       "Create project",
		Description: "Create a new team project. This is a long-running operation: the response is the raw operation reference; poll it with the operations_get tool to know when the project is ready.",
		Write:       true,
	}, svc.createProject)

	server.Register(s, server.ToolDef{
		Name:        "core_update_project",
		Title:       "Update project",
		Description: "Update an existing project (e.g. rename, change description or visibility) from a raw body. This is a long-running operation: the response is the raw operation reference; poll it with the operations_get tool to know when the update completes.",
		Write:       true,
		Idempotent:  true,
	}, svc.updateProject)

	server.Register(s, server.ToolDef{
		Name:        "core_delete_project",
		Title:       "Delete project",
		Description: "Delete a project by ID. This is a long-running operation: the response is the raw operation reference; poll it with the operations_get tool to know when the deletion completes.",
		Write:       true,
		Destructive: true,
	}, svc.deleteProject)
}

// --- Tool input types (schemas are inferred from these structs) ---

// ListProjectsInput controls paging over projects.
type ListProjectsInput struct {
	Top         int    `json:"top,omitempty" jsonschema:"maximum number of projects to return (optional)"`
	Skip        int    `json:"skip,omitempty" jsonschema:"number of projects to skip for paging (optional)"`
	StateFilter string `json:"stateFilter,omitempty" jsonschema:"filter projects by state, e.g. wellFormed (optional)"`
}

// ProjectInput identifies a single project.
type ProjectInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
}

// ListTeamsInput identifies a project whose teams are listed, with optional
// filtering and paging.
type ListTeamsInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	Mine    bool   `json:"mine,omitempty" jsonschema:"only return teams the caller is a member of (optional)"`
	Top     int    `json:"top,omitempty" jsonschema:"maximum number of teams to return (optional)"`
	Skip    int    `json:"skip,omitempty" jsonschema:"number of teams to skip for paging (optional)"`
}

// TeamInput identifies a team within a project.
type TeamInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	Team    string `json:"team" jsonschema:"team name or ID"`
}

// ListTeamMembersInput identifies a team within a project, with optional paging.
type ListTeamMembersInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	Team    string `json:"team" jsonschema:"team name or ID"`
	Top     int    `json:"top,omitempty" jsonschema:"maximum number of members to return (optional)"`
	Skip    int    `json:"skip,omitempty" jsonschema:"number of members to skip for paging (optional)"`
}

// EmptyInput is used by tools that take no arguments.
type EmptyInput struct{}

// UpdateTeamSettingsInput identifies a team and carries the raw settings body.
type UpdateTeamSettingsInput struct {
	Project string         `json:"project" jsonschema:"project name or ID"`
	Team    string         `json:"team" jsonschema:"team name or ID"`
	Body    map[string]any `json:"body" jsonschema:"the team settings fields to update"`
}

// UpdateTeamFieldValuesInput identifies a team and carries the raw team field
// values body.
type UpdateTeamFieldValuesInput struct {
	Project string         `json:"project" jsonschema:"project name or ID"`
	Team    string         `json:"team" jsonschema:"team name or ID"`
	Body    map[string]any `json:"body" jsonschema:"the team field values definition, e.g. {defaultValue: string, values: [{value: string, includeChildren: bool}]}"`
}

// TeamIterationInput identifies a team and an iteration (classification
// node) by its GUID.
type TeamIterationInput struct {
	Project     string `json:"project" jsonschema:"project name or ID"`
	Team        string `json:"team" jsonschema:"team name or ID"`
	IterationID string `json:"iterationId" jsonschema:"the classification node GUID for the iteration"`
}

// CreateProjectInput describes a new team project to create.
type CreateProjectInput struct {
	Name              string `json:"name" jsonschema:"the name of the new project"`
	Description       string `json:"description,omitempty" jsonschema:"an optional description for the project"`
	ProcessTemplateID string `json:"processTemplateID" jsonschema:"the process template's GUID, obtainable via core_list_processes"`
	SourceControlType string `json:"sourceControlType,omitempty" jsonschema:"the version control type, e.g. Git or Tfvc (optional, defaults to Git)"`
}

// UpdateProjectInput identifies a project and carries the raw update body.
type UpdateProjectInput struct {
	ProjectID string         `json:"projectId" jsonschema:"the project ID"`
	Body      map[string]any `json:"body" jsonschema:"the project fields to update, e.g. {name, description, visibility}"`
}

// DeleteProjectInput identifies a project to delete.
type DeleteProjectInput struct {
	ProjectID string `json:"projectId" jsonschema:"the project ID"`
}

// --- Tool handlers ---

func (s *service) listProjects(ctx context.Context, _ *mcp.CallToolRequest, in ListProjectsInput) (*mcp.CallToolResult, server.ListResult[Project], error) {
	out, err := s.ListProjects(ctx, in.Top, in.Skip, in.StateFilter)
	return nil, server.List(out), err
}

func (s *service) getProject(ctx context.Context, _ *mcp.CallToolRequest, in ProjectInput) (*mcp.CallToolResult, *Project, error) {
	out, err := s.GetProject(ctx, in.Project)
	return nil, out, err
}

func (s *service) getTeam(ctx context.Context, _ *mcp.CallToolRequest, in TeamInput) (*mcp.CallToolResult, *Team, error) {
	out, err := s.GetTeam(ctx, in.Project, in.Team)
	return nil, out, err
}

func (s *service) listTeams(ctx context.Context, _ *mcp.CallToolRequest, in ListTeamsInput) (*mcp.CallToolResult, server.ListResult[Team], error) {
	out, err := s.ListTeams(ctx, in.Project, in.Mine, in.Top, in.Skip)
	return nil, server.List(out), err
}

func (s *service) listTeamMembers(ctx context.Context, _ *mcp.CallToolRequest, in ListTeamMembersInput) (*mcp.CallToolResult, server.ListResult[Member], error) {
	out, err := s.ListTeamMembers(ctx, in.Project, in.Team, in.Top, in.Skip)
	return nil, server.List(out), err
}

func (s *service) listProcesses(ctx context.Context, _ *mcp.CallToolRequest, _ EmptyInput) (*mcp.CallToolResult, server.ListResult[Process], error) {
	out, err := s.ListProcesses(ctx)
	return nil, server.List(out), err
}

func (s *service) getTeamSettings(ctx context.Context, _ *mcp.CallToolRequest, in TeamInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.GetTeamSettings(ctx, in.Project, in.Team)
	return nil, out, err
}

func (s *service) updateTeamSettings(ctx context.Context, _ *mcp.CallToolRequest, in UpdateTeamSettingsInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.UpdateTeamSettings(ctx, in.Project, in.Team, in.Body)
	return nil, out, err
}

func (s *service) getTeamFieldValues(ctx context.Context, _ *mcp.CallToolRequest, in TeamInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.GetTeamFieldValues(ctx, in.Project, in.Team)
	return nil, out, err
}

func (s *service) updateTeamFieldValues(ctx context.Context, _ *mcp.CallToolRequest, in UpdateTeamFieldValuesInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.UpdateTeamFieldValues(ctx, in.Project, in.Team, in.Body)
	return nil, out, err
}

func (s *service) addTeamIteration(ctx context.Context, _ *mcp.CallToolRequest, in TeamIterationInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.AddTeamIteration(ctx, in.Project, in.Team, in.IterationID)
	return nil, out, err
}

func (s *service) removeTeamIteration(ctx context.Context, _ *mcp.CallToolRequest, in TeamIterationInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.RemoveTeamIteration(ctx, in.Project, in.Team, in.IterationID); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}

func (s *service) createProject(ctx context.Context, _ *mcp.CallToolRequest, in CreateProjectInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.CreateProject(ctx, in.Name, in.Description, in.ProcessTemplateID, in.SourceControlType)
	return nil, out, err
}

func (s *service) updateProject(ctx context.Context, _ *mcp.CallToolRequest, in UpdateProjectInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.UpdateProject(ctx, in.ProjectID, in.Body)
	return nil, out, err
}

func (s *service) deleteProject(ctx context.Context, _ *mcp.CallToolRequest, in DeleteProjectInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.DeleteProject(ctx, in.ProjectID)
	return nil, out, err
}
