// SPDX-License-Identifier: MIT

// Package distributedtask exposes the Azure DevOps Distributed Task service:
// pipeline resources such as variable groups, environments, agent pools and
// secure files, including listing, fetching and creating selected resources.
package distributedtask

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "distributedtask"

// service wraps the Azure DevOps clients for Distributed Task operations.
type service struct {
	c *ado.Clients
}

// --- Domain types ---

// VariableGroup is a named collection of pipeline variables.
type VariableGroup struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type,omitempty"`
	Variables   any    `json:"variables,omitempty"`
}

// Environment is a pipeline deployment environment.
type Environment struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// AgentPool is an organization-level pool of build/release agents.
type AgentPool struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	IsHosted bool   `json:"isHosted,omitempty"`
	PoolType string `json:"poolType,omitempty"`
}

// SecureFile is a secure file stored for use by pipelines.
type SecureFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DeploymentGroup is a classic-release-era collection of deployment target
// machines within a project.
type DeploymentGroup struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Machines    any    `json:"machines,omitempty"`
}

// DeploymentMachine is a target machine registered in a deployment group.
type DeploymentMachine struct {
	ID    int      `json:"id"`
	Agent any      `json:"agent,omitempty"`
	Tags  []string `json:"tags,omitempty"`
}

// --- Operations ---

// ListVariableGroups returns the variable groups within a project, optionally
// filtered by name and/or an action filter (e.g. "manage").
func (s *service) ListVariableGroups(ctx context.Context, project, groupName, actionFilter string) ([]VariableGroup, error) {
	q := url.Values{}
	if groupName != "" {
		q.Set("groupName", groupName)
	}
	if actionFilter != "" {
		q.Set("actionFilter", actionFilter)
	}
	var out client.List[VariableGroup]
	path := fmt.Sprintf("/%s/_apis/distributedtask/variablegroups", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetVariableGroup returns a single variable group by its ID within a project.
func (s *service) GetVariableGroup(ctx context.Context, project string, groupID int) (*VariableGroup, error) {
	var out VariableGroup
	path := fmt.Sprintf("/%s/_apis/distributedtask/variablegroups/%s",
		url.PathEscape(project), url.PathEscape(strconv.Itoa(groupID)))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateVariableGroup creates a variable group within a project from a raw
// body. Unlike ListVariableGroups/GetVariableGroup, the real "Variablegroups
// - Add" endpoint is organization-scoped with no project path segment --
// confirmed against Microsoft's REST API docs, whose URI Parameters table
// lists only organization/api-version. Project scoping instead happens via
// the body's variableGroupProjectReferences field, so this populates it from
// project when the caller hasn't already supplied one.
func (s *service) CreateVariableGroup(ctx context.Context, project string, body map[string]any) (*VariableGroup, error) {
	if _, ok := body["variableGroupProjectReferences"]; !ok && project != "" {
		ref := map[string]any{"projectReference": map[string]any{"name": project}}
		if name, ok := body["name"].(string); ok {
			ref["name"] = name
		}
		body["variableGroupProjectReferences"] = []map[string]any{ref}
	}
	var out VariableGroup
	if err := s.c.Org.PostJSON(ctx, "/_apis/distributedtask/variablegroups", nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListEnvironments returns the deployment environments within a project.
func (s *service) ListEnvironments(ctx context.Context, project, continuationToken string) ([]Environment, string, error) {
	q := url.Values{}
	if continuationToken != "" {
		q.Set("continuationToken", continuationToken)
	}
	var out client.List[Environment]
	path := fmt.Sprintf("/%s/_apis/distributedtask/environments", url.PathEscape(project))
	resp, err := s.c.Org.Do(ctx, client.Request{Method: "GET", Path: path, Query: q, Out: &out})
	if err != nil {
		return nil, "", err
	}
	return out.Value, resp.ContinuationToken, nil
}

// GetEnvironment returns a single deployment environment by its ID within a project.
func (s *service) GetEnvironment(ctx context.Context, project string, environmentID int) (*Environment, error) {
	var out Environment
	path := fmt.Sprintf("/%s/_apis/distributedtask/environments/%s",
		url.PathEscape(project), url.PathEscape(strconv.Itoa(environmentID)))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateEnvironment creates a deployment environment within a project.
func (s *service) CreateEnvironment(ctx context.Context, project, name, description string) (*Environment, error) {
	var out Environment
	path := fmt.Sprintf("/%s/_apis/distributedtask/environments", url.PathEscape(project))
	body := map[string]string{"name": name, "description": description}
	if err := s.c.Org.PostJSON(ctx, path, nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListAgentPools returns the organization-level agent pools, optionally
// filtered by pool name and/or pool type (e.g. "automation" or "deployment").
func (s *service) ListAgentPools(ctx context.Context, poolName, poolType string) ([]AgentPool, error) {
	q := url.Values{}
	if poolName != "" {
		q.Set("poolName", poolName)
	}
	if poolType != "" {
		q.Set("poolType", poolType)
	}
	var out client.List[AgentPool]
	if err := s.c.Org.GetJSON(ctx, "/_apis/distributedtask/pools", q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// ListSecureFiles returns the secure files within a project, optionally
// filtered by a name pattern (supports wildcards).
func (s *service) ListSecureFiles(ctx context.Context, project, namePattern string) ([]SecureFile, error) {
	q := url.Values{}
	if namePattern != "" {
		q.Set("namePattern", namePattern)
	}
	var out client.List[SecureFile]
	path := fmt.Sprintf("/%s/_apis/distributedtask/securefiles", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// ListDeploymentGroups returns the deployment groups within a project,
// optionally filtered by name.
func (s *service) ListDeploymentGroups(ctx context.Context, project, name, continuationToken string) ([]DeploymentGroup, string, error) {
	q := url.Values{}
	if name != "" {
		q.Set("name", name)
	}
	if continuationToken != "" {
		q.Set("continuationToken", continuationToken)
	}
	var out client.List[DeploymentGroup]
	path := fmt.Sprintf("/%s/_apis/distributedtask/deploymentgroups", url.PathEscape(project))
	resp, err := s.c.Org.Do(ctx, client.Request{Method: "GET", Path: path, Query: q, Out: &out})
	if err != nil {
		return nil, "", err
	}
	return out.Value, resp.ContinuationToken, nil
}

// GetDeploymentGroup returns a single deployment group by its ID within a
// project, optionally including its target machines.
func (s *service) GetDeploymentGroup(ctx context.Context, project string, deploymentGroupID int, includeTargets bool) (*DeploymentGroup, error) {
	q := url.Values{}
	if includeTargets {
		q.Set("$expand", "machines")
	}
	var out DeploymentGroup
	path := fmt.Sprintf("/%s/_apis/distributedtask/deploymentgroups/%s",
		url.PathEscape(project), url.PathEscape(strconv.Itoa(deploymentGroupID)))
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateDeploymentGroup creates a deployment group within a project.
func (s *service) CreateDeploymentGroup(ctx context.Context, project, name, description string) (*DeploymentGroup, error) {
	var out DeploymentGroup
	path := fmt.Sprintf("/%s/_apis/distributedtask/deploymentgroups", url.PathEscape(project))
	body := map[string]string{"name": name, "description": description}
	if err := s.c.Org.PostJSON(ctx, path, nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteDeploymentGroup deletes a deployment group by its ID within a project.
func (s *service) DeleteDeploymentGroup(ctx context.Context, project string, deploymentGroupID int) error {
	path := fmt.Sprintf("/%s/_apis/distributedtask/deploymentgroups/%s",
		url.PathEscape(project), url.PathEscape(strconv.Itoa(deploymentGroupID)))
	return s.c.Org.Delete(ctx, path, nil, nil)
}

// ListDeploymentGroupTargets returns a page of the target machines registered
// in a deployment group, optionally paged with top/continuationToken, plus
// the continuation token to fetch the next page (empty when there is none).
// Azure DevOps returns that next-page token on the X-MS-ContinuationToken
// response header, not the body, so this uses Do directly (the GetJSON
// helpers discard headers) -- confirmed against Microsoft's REST API docs.
func (s *service) ListDeploymentGroupTargets(ctx context.Context, project string, deploymentGroupID, top int, continuationToken string) ([]DeploymentMachine, string, error) {
	q := url.Values{}
	if top > 0 {
		q.Set("$top", strconv.Itoa(top))
	}
	if continuationToken != "" {
		q.Set("continuationToken", continuationToken)
	}
	var out client.List[DeploymentMachine]
	path := fmt.Sprintf("/%s/_apis/distributedtask/deploymentgroups/%s/targets",
		url.PathEscape(project), url.PathEscape(strconv.Itoa(deploymentGroupID)))
	resp, err := s.c.Org.Do(ctx, client.Request{Method: "GET", Path: path, Query: q, Out: &out})
	if err != nil {
		return nil, "", err
	}
	return out.Value, resp.ContinuationToken, nil
}
