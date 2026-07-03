// SPDX-License-Identifier: MIT

package pipelines

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register adds the Pipelines/Build toolset to the server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "pipelines_list", Title: "List pipelines",
		Description: "List the pipelines in a project. Returns a continuationToken to fetch the next page when more pipelines exist."}, svc.listPipelines)
	server.Register(s, server.ToolDef{Name: "pipelines_get", Title: "Get pipeline",
		Description: "Get a pipeline by ID."}, svc.getPipeline)
	server.Register(s, server.ToolDef{Name: "pipelines_list_runs", Title: "List pipeline runs",
		Description: "List the runs of a pipeline."}, svc.listRuns)
	server.Register(s, server.ToolDef{Name: "pipelines_get_run", Title: "Get pipeline run",
		Description: "Get a single pipeline run by ID."}, svc.getRun)
	server.Register(s, server.ToolDef{Name: "pipelines_list_builds", Title: "List builds",
		Description: "List builds in a project, optionally filtered by build definition, requester identity, time range, status, result, reason, branch, or query order. Returns a continuationToken to fetch the next page when more builds exist."}, svc.listBuilds)
	server.Register(s, server.ToolDef{Name: "pipelines_get_build", Title: "Get build",
		Description: "Get a single build by ID."}, svc.getBuild)
	server.Register(s, server.ToolDef{Name: "pipelines_get_build_log", Title: "Get build log",
		Description: "Get the text of a specific build log."}, svc.getBuildLog)
	server.Register(s, server.ToolDef{Name: "pipelines_list_definitions", Title: "List build definitions",
		Description: "List the build definitions in a project, optionally filtered by name (supports wildcards) or folder path. Returns a continuationToken to fetch the next page when more definitions exist."}, svc.listDefinitions)
	server.Register(s, server.ToolDef{Name: "pipelines_get_definition", Title: "Get build definition",
		Description: "Get a single build definition by ID, as a raw object (definitions have a large, variable schema)."}, svc.getDefinition)
	server.Register(s, server.ToolDef{Name: "pipelines_list_artifacts", Title: "List build artifacts",
		Description: "List the artifacts produced by a build."}, svc.listArtifacts)
	server.Register(s, server.ToolDef{Name: "pipelines_list_build_tags", Title: "List build tags",
		Description: "List the tags on a build."}, svc.listBuildTags)
	server.Register(s, server.ToolDef{Name: "pipelines_list_build_logs", Title: "List build logs",
		Description: "List the logs produced by a build."}, svc.listBuildLogs)
	server.Register(s, server.ToolDef{Name: "pipelines_get_build_timeline", Title: "Get build timeline",
		Description: "Get the execution timeline of a build."}, svc.getBuildTimeline)
	server.Register(s, server.ToolDef{Name: "pipelines_get_build_changes", Title: "Get build changes",
		Description: "Get the source changes associated with a build."}, svc.getBuildChanges)

	// --- Write tools ---
	server.Register(s, server.ToolDef{Name: "pipelines_run", Title: "Run pipeline",
		Description: "Queue a new run of a pipeline, optionally on a specific branch.", Write: true}, svc.runPipeline)
	server.Register(s, server.ToolDef{Name: "pipelines_cancel_build", Title: "Cancel build",
		Description: "Request cancellation of an in-progress build.", Write: true, Idempotent: true}, svc.cancelBuild)
	server.Register(s, server.ToolDef{Name: "pipelines_create_definition", Title: "Create build definition",
		Description: "Create a build definition within a project from a raw definition body.", Write: true}, svc.createDefinition)
	server.Register(s, server.ToolDef{Name: "pipelines_update_definition", Title: "Update build definition",
		Description: "Update an existing build definition from a raw definition body.", Write: true, Idempotent: true}, svc.updateDefinition)
	server.Register(s, server.ToolDef{Name: "pipelines_delete_definition", Title: "Delete build definition",
		Description: "Delete a build definition by ID.", Write: true, Destructive: true, Idempotent: true}, svc.deleteDefinition)
	server.Register(s, server.ToolDef{Name: "pipelines_add_build_tag", Title: "Add build tag",
		Description: "Add a tag to a build.", Write: true, Idempotent: true}, svc.addBuildTag)
	server.Register(s, server.ToolDef{Name: "pipelines_remove_build_tag", Title: "Remove build tag",
		Description: "Remove a tag from a build.", Write: true, Destructive: true, Idempotent: true}, svc.removeBuildTag)
}

// --- Tool input types ---

// ProjectInput identifies a project.
type ProjectInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
}

// ListPipelinesInput pages pipelines.
type ListPipelinesInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	Top               int    `json:"top,omitempty" jsonschema:"maximum number of pipelines (optional)"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"token from a previous call's response, to fetch the next page (optional)"`
}

// PipelineInput identifies a pipeline.
type PipelineInput struct {
	Project    string `json:"project" jsonschema:"project name or ID"`
	PipelineID int    `json:"pipelineId" jsonschema:"pipeline ID"`
}

// RunInput identifies a pipeline run.
type RunInput struct {
	Project    string `json:"project" jsonschema:"project name or ID"`
	PipelineID int    `json:"pipelineId" jsonschema:"pipeline ID"`
	RunID      int    `json:"runId" jsonschema:"run ID"`
}

// RunPipelineInput queues a pipeline run.
type RunPipelineInput struct {
	Project    string `json:"project" jsonschema:"project name or ID"`
	PipelineID int    `json:"pipelineId" jsonschema:"pipeline ID"`
	Branch     string `json:"branch,omitempty" jsonschema:"branch to run on (optional, defaults to the default branch)"`
}

// ListBuildsInput filters builds.
type ListBuildsInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	DefinitionID      int    `json:"definitionId,omitempty" jsonschema:"restrict to a build definition (optional)"`
	Top               int    `json:"top,omitempty" jsonschema:"maximum number of builds (optional)"`
	RequestedFor      string `json:"requestedFor,omitempty" jsonschema:"filter to builds requested by this identity ID (optional; use identities_read to look up an ID by name/email)"`
	MinTime           string `json:"minTime,omitempty" jsonschema:"minimum queue time, ISO 8601 date (optional)"`
	MaxTime           string `json:"maxTime,omitempty" jsonschema:"maximum queue time, ISO 8601 date (optional)"`
	StatusFilter      string `json:"statusFilter,omitempty" jsonschema:"build status filter, e.g. completed, inProgress (optional)"`
	ResultFilter      string `json:"resultFilter,omitempty" jsonschema:"build result filter, e.g. succeeded, failed (optional)"`
	ReasonFilter      string `json:"reasonFilter,omitempty" jsonschema:"build reason filter, e.g. manual, individualCI, schedule (optional)"`
	BranchName        string `json:"branchName,omitempty" jsonschema:"restrict to builds for this branch, e.g. refs/heads/main (optional)"`
	QueryOrder        string `json:"queryOrder,omitempty" jsonschema:"order of the returned builds, e.g. queueTimeDescending (optional)"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"continuation token from a previous response, used to fetch the next page (optional)"`
}

// BuildInput identifies a build.
type BuildInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	BuildID int    `json:"buildId" jsonschema:"build ID"`
}

// BuildLogInput identifies a build log.
type BuildLogInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	BuildID int    `json:"buildId" jsonschema:"build ID"`
	LogID   int    `json:"logId" jsonschema:"log ID"`
}

// BuildLogOutput wraps build log text (structured output must be an object).
type BuildLogOutput struct {
	Log string `json:"log" jsonschema:"the build log text"`
}

// ListDefinitionsInput filters build definitions.
type ListDefinitionsInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	Name              string `json:"name,omitempty" jsonschema:"filter by definition name, supports wildcards e.g. MyBuild* (optional)"`
	Path              string `json:"path,omitempty" jsonschema:"filter by definition folder path, e.g. \\MyFolder (optional)"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"token from a previous call's response, to fetch the next page (optional)"`
}

// DefinitionInput identifies a build definition.
type DefinitionInput struct {
	Project      string `json:"project" jsonschema:"project name or ID"`
	DefinitionID int    `json:"definitionId" jsonschema:"build definition ID"`
}

// CreateDefinitionInput carries the project and raw build definition body to create.
type CreateDefinitionInput struct {
	Project string         `json:"project" jsonschema:"project name or ID"`
	Body    map[string]any `json:"body" jsonschema:"the full build definition JSON to create"`
}

// UpdateDefinitionInput carries the project, definition ID, and raw body to update a build definition.
type UpdateDefinitionInput struct {
	Project      string         `json:"project" jsonschema:"project name or ID"`
	DefinitionID int            `json:"definitionId" jsonschema:"build definition ID"`
	Body         map[string]any `json:"body" jsonschema:"the full, updated build definition JSON; Azure DevOps requires this to include the definition's current id and revision, so GET the definition first, leave its revision as returned, and pass the whole object back with your changes applied"`
}

// BuildTagInput identifies a tag on a build.
type BuildTagInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	BuildID int    `json:"buildId" jsonschema:"build ID"`
	Tag     string `json:"tag" jsonschema:"the tag"`
}

// --- Tool handlers ---

func (s *service) listPipelines(ctx context.Context, _ *mcp.CallToolRequest, in ListPipelinesInput) (*mcp.CallToolResult, server.PagedListResult[Pipeline], error) {
	out, token, err := s.ListPipelines(ctx, in.Project, in.Top, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}

func (s *service) getPipeline(ctx context.Context, _ *mcp.CallToolRequest, in PipelineInput) (*mcp.CallToolResult, *Pipeline, error) {
	out, err := s.GetPipeline(ctx, in.Project, in.PipelineID)
	return nil, out, err
}

func (s *service) listRuns(ctx context.Context, _ *mcp.CallToolRequest, in PipelineInput) (*mcp.CallToolResult, server.ListResult[Run], error) {
	out, err := s.ListRuns(ctx, in.Project, in.PipelineID)
	return nil, server.List(out), err
}

func (s *service) getRun(ctx context.Context, _ *mcp.CallToolRequest, in RunInput) (*mcp.CallToolResult, *Run, error) {
	out, err := s.GetRun(ctx, in.Project, in.PipelineID, in.RunID)
	return nil, out, err
}

func (s *service) listBuilds(ctx context.Context, _ *mcp.CallToolRequest, in ListBuildsInput) (*mcp.CallToolResult, server.PagedListResult[Build], error) {
	out, token, err := s.ListBuilds(ctx, in.Project, in.DefinitionID, in.Top, in.RequestedFor, in.MinTime, in.MaxTime, in.StatusFilter, in.ResultFilter, in.ReasonFilter, in.BranchName, in.QueryOrder, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}

func (s *service) getBuild(ctx context.Context, _ *mcp.CallToolRequest, in BuildInput) (*mcp.CallToolResult, *Build, error) {
	out, err := s.GetBuild(ctx, in.Project, in.BuildID)
	return nil, out, err
}

func (s *service) getBuildLog(ctx context.Context, _ *mcp.CallToolRequest, in BuildLogInput) (*mcp.CallToolResult, *BuildLogOutput, error) {
	out, err := s.GetBuildLog(ctx, in.Project, in.BuildID, in.LogID)
	if err != nil {
		return nil, nil, err
	}
	return nil, &BuildLogOutput{Log: out}, nil
}

func (s *service) listDefinitions(ctx context.Context, _ *mcp.CallToolRequest, in ListDefinitionsInput) (*mcp.CallToolResult, server.PagedListResult[Definition], error) {
	out, token, err := s.ListDefinitions(ctx, in.Project, in.Name, in.Path, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}

func (s *service) getDefinition(ctx context.Context, _ *mcp.CallToolRequest, in DefinitionInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.GetDefinition(ctx, in.Project, in.DefinitionID)
	return nil, out, err
}

func (s *service) listArtifacts(ctx context.Context, _ *mcp.CallToolRequest, in BuildInput) (*mcp.CallToolResult, server.ListResult[Artifact], error) {
	out, err := s.ListArtifacts(ctx, in.Project, in.BuildID)
	return nil, server.List(out), err
}

func (s *service) listBuildTags(ctx context.Context, _ *mcp.CallToolRequest, in BuildInput) (*mcp.CallToolResult, server.ListResult[string], error) {
	out, err := s.ListBuildTags(ctx, in.Project, in.BuildID)
	return nil, server.List(out), err
}

func (s *service) runPipeline(ctx context.Context, _ *mcp.CallToolRequest, in RunPipelineInput) (*mcp.CallToolResult, *Run, error) {
	out, err := s.RunPipeline(ctx, in.Project, in.PipelineID, in.Branch)
	return nil, out, err
}

func (s *service) listBuildLogs(ctx context.Context, _ *mcp.CallToolRequest, in BuildInput) (*mcp.CallToolResult, server.ListResult[BuildLog], error) {
	out, err := s.ListBuildLogs(ctx, in.Project, in.BuildID)
	return nil, server.List(out), err
}

func (s *service) getBuildTimeline(ctx context.Context, _ *mcp.CallToolRequest, in BuildInput) (*mcp.CallToolResult, *Timeline, error) {
	out, err := s.GetBuildTimeline(ctx, in.Project, in.BuildID)
	return nil, out, err
}

func (s *service) getBuildChanges(ctx context.Context, _ *mcp.CallToolRequest, in BuildInput) (*mcp.CallToolResult, server.ListResult[Change], error) {
	out, err := s.GetBuildChanges(ctx, in.Project, in.BuildID)
	return nil, server.List(out), err
}

func (s *service) cancelBuild(ctx context.Context, _ *mcp.CallToolRequest, in BuildInput) (*mcp.CallToolResult, *Build, error) {
	out, err := s.CancelBuild(ctx, in.Project, in.BuildID)
	return nil, out, err
}

func (s *service) createDefinition(ctx context.Context, _ *mcp.CallToolRequest, in CreateDefinitionInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.CreateDefinition(ctx, in.Project, in.Body)
	return nil, out, err
}

func (s *service) updateDefinition(ctx context.Context, _ *mcp.CallToolRequest, in UpdateDefinitionInput) (*mcp.CallToolResult, map[string]any, error) {
	out, err := s.UpdateDefinition(ctx, in.Project, in.DefinitionID, in.Body)
	return nil, out, err
}

func (s *service) deleteDefinition(ctx context.Context, _ *mcp.CallToolRequest, in DefinitionInput) (*mcp.CallToolResult, *struct{}, error) {
	err := s.DeleteDefinition(ctx, in.Project, in.DefinitionID)
	return nil, &struct{}{}, err
}

func (s *service) addBuildTag(ctx context.Context, _ *mcp.CallToolRequest, in BuildTagInput) (*mcp.CallToolResult, server.ListResult[string], error) {
	out, err := s.AddBuildTag(ctx, in.Project, in.BuildID, in.Tag)
	return nil, server.List(out), err
}

func (s *service) removeBuildTag(ctx context.Context, _ *mcp.CallToolRequest, in BuildTagInput) (*mcp.CallToolResult, server.ListResult[string], error) {
	out, err := s.RemoveBuildTag(ctx, in.Project, in.BuildID, in.Tag)
	return nil, server.List(out), err
}
