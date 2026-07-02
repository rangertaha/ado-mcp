// SPDX-License-Identifier: MIT

// Package core exposes the Azure DevOps Core service: projects, teams, team
// members and processes.
package core

import (
	"context"
	"fmt"
	"net/url"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "core"

// service wraps the Azure DevOps clients for Core operations.
type service struct {
	c *ado.Clients
}

// --- Domain types (trimmed to the fields useful to an LLM client) ---

// Project is an Azure DevOps team project.
type Project struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	URL         string `json:"url,omitempty"`
	State       string `json:"state,omitempty"`
	Revision    int    `json:"revision,omitempty"`
	Visibility  string `json:"visibility,omitempty"`
	LastUpdate  string `json:"lastUpdateTime,omitempty"`
}

// Team is a team within a project.
type Team struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	URL         string `json:"url,omitempty"`
}

// Member is a member of a team.
type Member struct {
	ID          string `json:"id,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	UniqueName  string `json:"uniqueName,omitempty"`
	Descriptor  string `json:"descriptor,omitempty"`
}

// teamMember is the wire shape returned by the team members endpoint.
type teamMember struct {
	Identity Member `json:"identity"`
}

// Process is an inherited/process template.
type Process struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type,omitempty"`
}

// --- Operations ---

// ListProjects returns the projects in the organization, optionally filtered
// by state (e.g. "wellFormed").
func (s *service) ListProjects(ctx context.Context, top int, skip int, stateFilter string) ([]Project, error) {
	q := url.Values{}
	if top > 0 {
		q.Set("$top", fmt.Sprintf("%d", top))
	}
	if skip > 0 {
		q.Set("$skip", fmt.Sprintf("%d", skip))
	}
	if stateFilter != "" {
		q.Set("stateFilter", stateFilter)
	}
	var out client.List[Project]
	if err := s.c.Org.GetJSON(ctx, "/_apis/projects", q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetProject returns a single project by name or ID.
func (s *service) GetProject(ctx context.Context, nameOrID string) (*Project, error) {
	var p Project
	path := fmt.Sprintf("/_apis/projects/%s", url.PathEscape(nameOrID))
	if err := s.c.Org.GetJSON(ctx, path, nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// ListTeams returns the teams in a project, optionally restricted to teams the
// caller is a member of, and paged via top/skip.
func (s *service) ListTeams(ctx context.Context, project string, mine bool, top, skip int) ([]Team, error) {
	q := url.Values{}
	if mine {
		q.Set("$mine", "true")
	}
	if top > 0 {
		q.Set("$top", fmt.Sprintf("%d", top))
	}
	if skip > 0 {
		q.Set("$skip", fmt.Sprintf("%d", skip))
	}
	var out client.List[Team]
	path := fmt.Sprintf("/_apis/projects/%s/teams", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetTeam returns a single team within a project by name or ID.
func (s *service) GetTeam(ctx context.Context, project, team string) (*Team, error) {
	var t Team
	path := fmt.Sprintf("/_apis/projects/%s/teams/%s", url.PathEscape(project), url.PathEscape(team))
	if err := s.c.Org.GetJSON(ctx, path, nil, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// ListTeamMembers returns the members of a team, paged via top/skip.
func (s *service) ListTeamMembers(ctx context.Context, project, team string, top, skip int) ([]Member, error) {
	q := url.Values{}
	if top > 0 {
		q.Set("$top", fmt.Sprintf("%d", top))
	}
	if skip > 0 {
		q.Set("$skip", fmt.Sprintf("%d", skip))
	}
	var out client.List[teamMember]
	path := fmt.Sprintf("/_apis/projects/%s/teams/%s/members", url.PathEscape(project), url.PathEscape(team))
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	members := make([]Member, 0, len(out.Value))
	for _, m := range out.Value {
		members = append(members, m.Identity)
	}
	return members, nil
}

// ListProcesses returns the process templates available to the organization.
func (s *service) ListProcesses(ctx context.Context) ([]Process, error) {
	var out client.List[Process]
	if err := s.c.Org.GetJSON(ctx, "/_apis/process/processes", nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetTeamSettings returns a team's settings (backlog visibilities, bugs
// behavior, working days, default iteration, etc.). The result has a large,
// variable schema, so it is returned as a raw map.
func (s *service) GetTeamSettings(ctx context.Context, project, team string) (map[string]any, error) {
	var out map[string]any
	path := fmt.Sprintf("/%s/%s/_apis/work/teamsettings", url.PathEscape(project), url.PathEscape(team))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateTeamSettings updates a team's settings from a raw body.
func (s *service) UpdateTeamSettings(ctx context.Context, project, team string, body map[string]any) (map[string]any, error) {
	var out map[string]any
	path := fmt.Sprintf("/%s/%s/_apis/work/teamsettings", url.PathEscape(project), url.PathEscape(team))
	if err := s.c.Org.PatchJSON(ctx, path, nil, body, &out, ""); err != nil {
		return nil, err
	}
	return out, nil
}

// GetTeamFieldValues returns a team's area-path field values (default area
// path and included sub-paths). The result has a variable schema, so it is
// returned as a raw map.
func (s *service) GetTeamFieldValues(ctx context.Context, project, team string) (map[string]any, error) {
	var out map[string]any
	path := fmt.Sprintf("/%s/%s/_apis/work/teamsettings/teamfieldvalues", url.PathEscape(project), url.PathEscape(team))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateTeamFieldValues updates a team's area-path field values from a raw
// body, e.g. {"defaultValue": "...", "values": [{"value": "...",
// "includeChildren": true}]}.
func (s *service) UpdateTeamFieldValues(ctx context.Context, project, team string, body map[string]any) (map[string]any, error) {
	var out map[string]any
	path := fmt.Sprintf("/%s/%s/_apis/work/teamsettings/teamfieldvalues", url.PathEscape(project), url.PathEscape(team))
	if err := s.c.Org.PatchJSON(ctx, path, nil, body, &out, ""); err != nil {
		return nil, err
	}
	return out, nil
}

// AddTeamIteration assigns an existing classification node (iteration),
// identified by its GUID, to a team.
func (s *service) AddTeamIteration(ctx context.Context, project, team, iterationID string) (map[string]any, error) {
	var out map[string]any
	path := fmt.Sprintf("/%s/%s/_apis/work/teamsettings/iterations", url.PathEscape(project), url.PathEscape(team))
	body := map[string]any{"id": iterationID}
	if err := s.c.Org.PostJSON(ctx, path, nil, body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// RemoveTeamIteration unassigns an iteration from a team.
func (s *service) RemoveTeamIteration(ctx context.Context, project, team, iterationID string) error {
	path := fmt.Sprintf("/%s/%s/_apis/work/teamsettings/iterations/%s",
		url.PathEscape(project), url.PathEscape(team), url.PathEscape(iterationID))
	return s.c.Org.Delete(ctx, path, nil, nil)
}

// CreateProject creates a new team project. This is a long-running
// operation: the result is the raw operation reference returned by Azure
// DevOps, so poll it with the operations_get tool to know when it completes.
func (s *service) CreateProject(ctx context.Context, name, description, processTemplateID, sourceControlType string) (map[string]any, error) {
	if sourceControlType == "" {
		sourceControlType = "Git"
	}
	body := map[string]any{
		"name": name,
		"capabilities": map[string]any{
			"versioncontrol":  map[string]any{"sourceControlType": sourceControlType},
			"processTemplate": map[string]any{"templateTypeId": processTemplateID},
		},
	}
	if description != "" {
		body["description"] = description
	}
	var out map[string]any
	if err := s.c.Org.PostJSON(ctx, "/_apis/projects", nil, body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateProject updates an existing project (e.g. rename, change description
// or visibility) from a raw body. This is a long-running operation: the
// result is the raw operation reference, so poll it with the operations_get
// tool to know when it completes.
func (s *service) UpdateProject(ctx context.Context, projectID string, body map[string]any) (map[string]any, error) {
	var out map[string]any
	path := fmt.Sprintf("/_apis/projects/%s", url.PathEscape(projectID))
	if err := s.c.Org.PatchJSON(ctx, path, nil, body, &out, ""); err != nil {
		return nil, err
	}
	return out, nil
}

// DeleteProject deletes a project by ID. This is a long-running operation:
// the result is the raw operation reference, so poll it with the
// operations_get tool to know when it completes.
func (s *service) DeleteProject(ctx context.Context, projectID string) (map[string]any, error) {
	var out map[string]any
	path := fmt.Sprintf("/_apis/projects/%s", url.PathEscape(projectID))
	if err := s.c.Org.Delete(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
