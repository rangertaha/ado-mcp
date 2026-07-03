// SPDX-License-Identifier: MIT

package release

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register adds the Release Management toolset to the server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "release_list_definitions", Title: "List release definitions",
		Description: "List the release definitions in a project. Returns a continuationToken to fetch the next page when more definitions exist."}, svc.listDefinitions)
	server.Register(s, server.ToolDef{Name: "release_list_releases", Title: "List releases",
		Description: "List releases in a project, optionally filtered by release definition, creator, created-time range, status, environment status, source branch, search text, tag, or query order. Returns a continuationToken to fetch the next page when more releases exist."}, svc.listReleases)
	server.Register(s, server.ToolDef{Name: "release_get_release", Title: "Get release",
		Description: "Get a single release by ID."}, svc.getRelease)
	server.Register(s, server.ToolDef{Name: "release_list_deployments", Title: "List deployments",
		Description: "List deployments in a project, optionally filtered by release definition, creator, started-time range, deployment status, operation status, or source branch. Returns a continuationToken to fetch the next page when more deployments exist."}, svc.listDeployments)
	server.Register(s, server.ToolDef{Name: "release_list_approvals", Title: "List approvals",
		Description: "List release approvals in a project, optionally filtered by status or assignee."}, svc.listApprovals)

	// --- Write tools ---
	server.Register(s, server.ToolDef{Name: "release_create_release", Title: "Create release",
		Description: "Create a new release from a release definition.", Write: true}, svc.createRelease)
	server.Register(s, server.ToolDef{Name: "release_update_approval", Title: "Update approval",
		Description: "Approve or reject a release approval.", Write: true, Idempotent: true}, svc.updateApproval)
	server.Register(s, server.ToolDef{Name: "release_list_manual_interventions", Title: "List manual interventions",
		Description: "List the manual interventions for a release."}, svc.listManualInterventions)
	server.Register(s, server.ToolDef{Name: "release_update_manual_intervention", Title: "Update manual intervention",
		Description: "Approve or reject a manual intervention in a release.", Write: true, Idempotent: true}, svc.updateManualIntervention)
	server.Register(s, server.ToolDef{Name: "release_deploy_environment", Title: "Deploy environment",
		Description: "Start a deployment of a release to an environment.", Write: true}, svc.deployEnvironment)
	server.Register(s, server.ToolDef{Name: "release_get_definition", Title: "Get release definition",
		Description: "Get a single release definition by ID."}, svc.getDefinition)
	server.Register(s, server.ToolDef{Name: "release_create_definition", Title: "Create release definition",
		Description: "Create a release definition in a project from a raw body.", Write: true}, svc.createDefinition)
	server.Register(s, server.ToolDef{Name: "release_update_definition", Title: "Update release definition",
		Description: "Update an existing release definition. Azure DevOps updates release definitions via PUT to the definitions collection, not a per-ID route: the body must be the full definition object, including its current id and revision. GET the definition first (release_get_definition), modify the returned object, and pass it back whole.", Write: true, Idempotent: true}, svc.updateDefinition)
	server.Register(s, server.ToolDef{Name: "release_delete_definition", Title: "Delete release definition",
		Description: "Delete a release definition by ID.", Write: true, Destructive: true, Idempotent: true}, svc.deleteDefinition)
}

// --- Tool input types ---

// ProjectInput identifies a project, and optionally pages release definitions.
type ProjectInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"continuation token from a previous response, used to fetch the next page (optional)"`
}

// ListReleasesInput filters releases.
type ListReleasesInput struct {
	Project                 string `json:"project" jsonschema:"project name or ID"`
	DefinitionID            int    `json:"definitionId,omitempty" jsonschema:"restrict to a release definition (optional)"`
	Top                     int    `json:"top,omitempty" jsonschema:"maximum number of releases (optional)"`
	CreatedBy               string `json:"createdBy,omitempty" jsonschema:"filter to releases created by this identity ID (optional; use identities_read to look up an ID by name/email)"`
	MinCreatedTime          string `json:"minCreatedTime,omitempty" jsonschema:"only releases created on or after this ISO 8601 date (optional)"`
	MaxCreatedTime          string `json:"maxCreatedTime,omitempty" jsonschema:"only releases created on or before this ISO 8601 date (optional)"`
	StatusFilter            string `json:"statusFilter,omitempty" jsonschema:"filter by release status, e.g. active, draft, abandoned (optional)"`
	EnvironmentStatusFilter int    `json:"environmentStatusFilter,omitempty" jsonschema:"filter by environment status (optional)"`
	SourceBranchFilter      string `json:"sourceBranchFilter,omitempty" jsonschema:"filter by source branch (optional)"`
	SearchText              string `json:"searchText,omitempty" jsonschema:"filter by release name search text (optional)"`
	TagFilter               string `json:"tagFilter,omitempty" jsonschema:"filter by release tag (optional)"`
	QueryOrder              string `json:"queryOrder,omitempty" jsonschema:"sort order for results, e.g. ascending or descending (optional)"`
	ContinuationToken       string `json:"continuationToken,omitempty" jsonschema:"continuation token from a previous response, used to fetch the next page (optional)"`
}

// ReleaseInput identifies a release.
type ReleaseInput struct {
	Project   string `json:"project" jsonschema:"project name or ID"`
	ReleaseID int    `json:"releaseId" jsonschema:"release ID"`
}

// CreateReleaseInput creates a release.
type CreateReleaseInput struct {
	Project      string `json:"project" jsonschema:"project name or ID"`
	DefinitionID int    `json:"definitionId" jsonschema:"release definition ID to create the release from"`
	Description  string `json:"description,omitempty" jsonschema:"description for the new release (optional)"`
}

// ListDeploymentsInput filters deployments.
type ListDeploymentsInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	DefinitionID      int    `json:"definitionId,omitempty" jsonschema:"restrict to a release definition (optional)"`
	Top               int    `json:"top,omitempty" jsonschema:"maximum number of deployments (optional)"`
	CreatedBy         string `json:"createdBy,omitempty" jsonschema:"filter to deployments created by this identity ID (optional; use identities_read to look up an ID by name/email)"`
	MinStartedTime    string `json:"minStartedTime,omitempty" jsonschema:"only deployments started on or after this ISO 8601 date (optional)"`
	MaxStartedTime    string `json:"maxStartedTime,omitempty" jsonschema:"only deployments started on or before this ISO 8601 date (optional)"`
	DeploymentStatus  string `json:"deploymentStatus,omitempty" jsonschema:"filter by deployment status, e.g. succeeded, failed (optional)"`
	OperationStatus   string `json:"operationStatus,omitempty" jsonschema:"filter by deployment operation status (optional)"`
	SourceBranch      string `json:"sourceBranch,omitempty" jsonschema:"filter by source branch (optional)"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"continuation token from a previous response, used to fetch the next page (optional)"`
}

// ListApprovalsInput filters approvals.
type ListApprovalsInput struct {
	Project          string `json:"project" jsonschema:"project name or ID"`
	StatusFilter     string `json:"statusFilter,omitempty" jsonschema:"filter by approval status, e.g. pending (optional)"`
	AssignedToFilter string `json:"assignedToFilter,omitempty" jsonschema:"filter to approvals assigned to this identity ID (optional; use identities_read to look up an ID by name/email)"`
}

// UpdateApprovalInput approves or rejects an approval.
type UpdateApprovalInput struct {
	Project    string `json:"project" jsonschema:"project name or ID"`
	ApprovalID int    `json:"approvalId" jsonschema:"approval ID"`
	Status     string `json:"status" jsonschema:"new status: approved or rejected"`
	Comments   string `json:"comments,omitempty" jsonschema:"comments for the approval decision (optional)"`
}

// ListManualInterventionsInput identifies a release.
type ListManualInterventionsInput struct {
	Project   string `json:"project" jsonschema:"project name or ID"`
	ReleaseID int    `json:"releaseId" jsonschema:"release ID"`
}

// UpdateManualInterventionInput approves or rejects a manual intervention.
type UpdateManualInterventionInput struct {
	Project        string `json:"project" jsonschema:"project name or ID"`
	ReleaseID      int    `json:"releaseId" jsonschema:"release ID"`
	InterventionID int    `json:"interventionId" jsonschema:"manual intervention ID"`
	Status         string `json:"status" jsonschema:"new status: approved or rejected"`
	Comment        string `json:"comment,omitempty" jsonschema:"comment for the intervention decision (optional)"`
}

// DeployEnvironmentInput identifies a release environment to deploy.
type DeployEnvironmentInput struct {
	Project       string `json:"project" jsonschema:"project name or ID"`
	ReleaseID     int    `json:"releaseId" jsonschema:"release ID"`
	EnvironmentID int    `json:"environmentId" jsonschema:"release environment ID"`
}

// DefinitionInput identifies a release definition.
type DefinitionInput struct {
	Project      string `json:"project" jsonschema:"project name or ID"`
	DefinitionID int    `json:"definitionId" jsonschema:"release definition ID"`
}

// CreateDefinitionInput creates a release definition from a raw body.
type CreateDefinitionInput struct {
	Project string         `json:"project" jsonschema:"project name or ID"`
	Body    map[string]any `json:"body" jsonschema:"the release definition body"`
}

// UpdateDefinitionInput updates a release definition from a raw body.
type UpdateDefinitionInput struct {
	Project string         `json:"project" jsonschema:"project name or ID"`
	Body    map[string]any `json:"body" jsonschema:"the full release definition object, including its current id and revision; GET the definition first (release_get_definition) and pass the whole object back"`
}

// --- Tool handlers ---

func (s *service) listDefinitions(ctx context.Context, _ *mcp.CallToolRequest, in ProjectInput) (*mcp.CallToolResult, server.PagedListResult[ReleaseDefinition], error) {
	out, token, err := s.ListDefinitions(ctx, in.Project, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}

func (s *service) listReleases(ctx context.Context, _ *mcp.CallToolRequest, in ListReleasesInput) (*mcp.CallToolResult, server.PagedListResult[Release], error) {
	out, token, err := s.ListReleases(ctx, in.Project, in.DefinitionID, in.Top, in.CreatedBy, in.MinCreatedTime, in.MaxCreatedTime, in.StatusFilter, in.EnvironmentStatusFilter, in.SourceBranchFilter, in.SearchText, in.TagFilter, in.QueryOrder, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}

func (s *service) getRelease(ctx context.Context, _ *mcp.CallToolRequest, in ReleaseInput) (*mcp.CallToolResult, *Release, error) {
	out, err := s.GetRelease(ctx, in.Project, in.ReleaseID)
	return nil, out, err
}

func (s *service) listDeployments(ctx context.Context, _ *mcp.CallToolRequest, in ListDeploymentsInput) (*mcp.CallToolResult, server.PagedListResult[Deployment], error) {
	out, token, err := s.ListDeployments(ctx, in.Project, in.DefinitionID, in.Top, in.CreatedBy, in.MinStartedTime, in.MaxStartedTime, in.DeploymentStatus, in.OperationStatus, in.SourceBranch, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}

func (s *service) listApprovals(ctx context.Context, _ *mcp.CallToolRequest, in ListApprovalsInput) (*mcp.CallToolResult, server.ListResult[Approval], error) {
	out, err := s.ListApprovals(ctx, in.Project, in.StatusFilter, in.AssignedToFilter)
	return nil, server.List(out), err
}

func (s *service) createRelease(ctx context.Context, _ *mcp.CallToolRequest, in CreateReleaseInput) (*mcp.CallToolResult, *Release, error) {
	out, err := s.CreateRelease(ctx, in.Project, in.DefinitionID, in.Description)
	return nil, out, err
}

func (s *service) updateApproval(ctx context.Context, _ *mcp.CallToolRequest, in UpdateApprovalInput) (*mcp.CallToolResult, *Approval, error) {
	out, err := s.UpdateApproval(ctx, in.Project, in.ApprovalID, in.Status, in.Comments)
	return nil, out, err
}

func (s *service) listManualInterventions(ctx context.Context, _ *mcp.CallToolRequest, in ListManualInterventionsInput) (*mcp.CallToolResult, server.ListResult[ManualIntervention], error) {
	out, err := s.ListManualInterventions(ctx, in.Project, in.ReleaseID)
	return nil, server.List(out), err
}

func (s *service) updateManualIntervention(ctx context.Context, _ *mcp.CallToolRequest, in UpdateManualInterventionInput) (*mcp.CallToolResult, *ManualIntervention, error) {
	out, err := s.UpdateManualIntervention(ctx, in.Project, in.ReleaseID, in.InterventionID, in.Status, in.Comment)
	return nil, out, err
}

func (s *service) deployEnvironment(ctx context.Context, _ *mcp.CallToolRequest, in DeployEnvironmentInput) (*mcp.CallToolResult, *ReleaseEnvironment, error) {
	out, err := s.DeployEnvironment(ctx, in.Project, in.ReleaseID, in.EnvironmentID)
	return nil, out, err
}

func (s *service) getDefinition(ctx context.Context, _ *mcp.CallToolRequest, in DefinitionInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.GetDefinition(ctx, in.Project, in.DefinitionID)
	return nil, out, err
}

func (s *service) createDefinition(ctx context.Context, _ *mcp.CallToolRequest, in CreateDefinitionInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.CreateDefinition(ctx, in.Project, in.Body)
	return nil, out, err
}

func (s *service) updateDefinition(ctx context.Context, _ *mcp.CallToolRequest, in UpdateDefinitionInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.UpdateDefinition(ctx, in.Project, in.Body)
	return nil, out, err
}

func (s *service) deleteDefinition(ctx context.Context, _ *mcp.CallToolRequest, in DefinitionInput) (*mcp.CallToolResult, *struct{}, error) {
	err := s.DeleteDefinition(ctx, in.Project, in.DefinitionID)
	if err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}
