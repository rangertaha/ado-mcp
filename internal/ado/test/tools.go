// SPDX-License-Identifier: MIT

package test

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register adds the Test Plans toolset to the server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "test_list_plans", Title: "List test plans",
		Description: "List the test plans in a project."}, svc.listPlans)
	server.Register(s, server.ToolDef{Name: "test_get_plan", Title: "Get test plan",
		Description: "Get a single test plan by ID."}, svc.getPlan)
	server.Register(s, server.ToolDef{Name: "test_list_suites", Title: "List test suites",
		Description: "List the test suites in a test plan. Returns a continuationToken to fetch the next page when more suites exist."}, svc.listSuites)
	server.Register(s, server.ToolDef{Name: "test_list_cases", Title: "List test cases",
		Description: "List the test cases in a test suite. Returns a continuationToken to fetch the next page when more test cases exist."}, svc.listTestCases)
	server.Register(s, server.ToolDef{Name: "test_list_runs", Title: "List test runs",
		Description: "List the test runs in a project, optionally restricted to a test plan and filtered by automated status, with paging via top/skip (the API caps at 100 results per call)."}, svc.listRuns)
	server.Register(s, server.ToolDef{Name: "test_get_run", Title: "Get test run",
		Description: "Get a single test run by ID."}, svc.getRun)
	server.Register(s, server.ToolDef{Name: "test_list_results", Title: "List test results",
		Description: "List the results for a test run, with paging via top/skip and optional details to include (e.g. Iterations, WorkItems)."}, svc.listResults)
	server.Register(s, server.ToolDef{Name: "test_create_run", Title: "Create test run",
		Description: "Create a new manual test run for a test plan.", Write: true}, svc.createRun)
	server.Register(s, server.ToolDef{Name: "test_update_run", Title: "Update test run",
		Description: "Update the state of a test run (e.g. InProgress, Completed, Aborted).", Write: true, Idempotent: true}, svc.updateRun)
	server.Register(s, server.ToolDef{Name: "test_add_results", Title: "Add test results",
		Description: "Add test results to a test run.", Write: true}, svc.addResults)
	server.Register(s, server.ToolDef{Name: "test_add_suite_cases", Title: "Add suite test cases",
		Description: "Add existing test case work items to a test suite.", Write: true, Idempotent: true}, svc.addSuiteCases)
	server.Register(s, server.ToolDef{Name: "test_remove_suite_cases", Title: "Remove suite test cases",
		Description: "Remove test cases from a test suite.", Write: true, Destructive: true, Idempotent: true}, svc.removeSuiteCases)
	server.Register(s, server.ToolDef{Name: "test_list_points", Title: "List test points",
		Description: "List the test points (one per test case + configuration combination) in a suite."}, svc.listPoints)
	server.Register(s, server.ToolDef{Name: "test_update_points", Title: "Update test points",
		Description: "Update the outcome of one or more test points (e.g. mark as Passed, Failed, Blocked).", Write: true, Idempotent: true}, svc.updatePoints)
	server.Register(s, server.ToolDef{Name: "test_list_configurations", Title: "List test configurations",
		Description: "List the test configurations in a project. Returns a continuationToken to fetch the next page when more configurations exist."}, svc.listConfigurations)
	server.Register(s, server.ToolDef{Name: "test_get_configuration", Title: "Get test configuration",
		Description: "Get a single test configuration by ID."}, svc.getConfiguration)
	server.Register(s, server.ToolDef{Name: "test_create_configuration", Title: "Create test configuration",
		Description: "Create a test configuration.", Write: true}, svc.createConfiguration)
	server.Register(s, server.ToolDef{Name: "test_update_configuration", Title: "Update test configuration",
		Description: "Update a test configuration.", Write: true, Idempotent: true}, svc.updateConfiguration)
	server.Register(s, server.ToolDef{Name: "test_delete_configuration", Title: "Delete test configuration",
		Description: "Delete a test configuration.", Write: true, Destructive: true, Idempotent: true}, svc.deleteConfiguration)
}

// ListPlansInput selects a project.
type ListPlansInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
}

func (s *service) listPlans(ctx context.Context, _ *mcp.CallToolRequest, in ListPlansInput) (*mcp.CallToolResult, server.ListResult[TestPlan], error) {
	out, err := s.ListPlans(ctx, in.Project)
	return nil, server.List(out), err
}

// GetPlanInput identifies a test plan.
type GetPlanInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	PlanID  int    `json:"planId" jsonschema:"the test plan ID"`
}

func (s *service) getPlan(ctx context.Context, _ *mcp.CallToolRequest, in GetPlanInput) (*mcp.CallToolResult, *TestPlan, error) {
	out, err := s.GetPlan(ctx, in.Project, in.PlanID)
	return nil, out, err
}

// ListSuitesInput identifies a test plan whose suites are listed.
type ListSuitesInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	PlanID            int    `json:"planId" jsonschema:"the test plan ID"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"token from a previous call's response, to fetch the next page (optional)"`
}

func (s *service) listSuites(ctx context.Context, _ *mcp.CallToolRequest, in ListSuitesInput) (*mcp.CallToolResult, server.PagedListResult[TestSuite], error) {
	out, token, err := s.ListSuites(ctx, in.Project, in.PlanID, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}

// ListTestCasesInput identifies a test suite whose test cases are listed.
type ListTestCasesInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	PlanID            int    `json:"planId" jsonschema:"the test plan ID"`
	SuiteID           int    `json:"suiteId" jsonschema:"the test suite ID"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"token from a previous call's response, to fetch the next page (optional)"`
}

func (s *service) listTestCases(ctx context.Context, _ *mcp.CallToolRequest, in ListTestCasesInput) (*mcp.CallToolResult, server.PagedListResult[TestCase], error) {
	out, token, err := s.ListTestCases(ctx, in.Project, in.PlanID, in.SuiteID, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}

// ListRunsInput selects a project and optionally filters the test runs.
type ListRunsInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	PlanID            int    `json:"planId,omitempty" jsonschema:"restrict to test runs for this test plan ID (optional)"`
	Top               int    `json:"top,omitempty" jsonschema:"maximum number of test runs to return (optional; the API caps at 100 per call)"`
	Skip              int    `json:"skip,omitempty" jsonschema:"number of test runs to skip, for paging (optional)"`
	IncludeRunDetails bool   `json:"includeRunDetails,omitempty" jsonschema:"include additional run details (optional)"`
	Automated         bool   `json:"automated,omitempty" jsonschema:"restrict to automated test runs (optional)"`
}

func (s *service) listRuns(ctx context.Context, _ *mcp.CallToolRequest, in ListRunsInput) (*mcp.CallToolResult, server.ListResult[TestRun], error) {
	out, err := s.ListRuns(ctx, in.Project, in.PlanID, in.Top, in.Skip, in.IncludeRunDetails, in.Automated)
	return nil, server.List(out), err
}

// GetRunInput identifies a test run.
type GetRunInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	RunID   int    `json:"runId" jsonschema:"the test run ID"`
}

func (s *service) getRun(ctx context.Context, _ *mcp.CallToolRequest, in GetRunInput) (*mcp.CallToolResult, *TestRun, error) {
	out, err := s.GetRun(ctx, in.Project, in.RunID)
	return nil, out, err
}

// ListResultsInput identifies a test run whose results are listed.
type ListResultsInput struct {
	Project          string `json:"project" jsonschema:"project name or ID"`
	RunID            int    `json:"runId" jsonschema:"the test run ID"`
	Skip             int    `json:"skip,omitempty" jsonschema:"number of results to skip, for paging (optional)"`
	Top              int    `json:"top,omitempty" jsonschema:"maximum number of results (optional)"`
	DetailsToInclude string `json:"detailsToInclude,omitempty" jsonschema:"additional details to include, e.g. Iterations, WorkItems (optional)"`
}

func (s *service) listResults(ctx context.Context, _ *mcp.CallToolRequest, in ListResultsInput) (*mcp.CallToolResult, server.ListResult[TestResult], error) {
	out, err := s.ListResults(ctx, in.Project, in.RunID, in.Skip, in.Top, in.DetailsToInclude)
	return nil, server.List(out), err
}

// CreateRunInput specifies the test run to create.
type CreateRunInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	Name    string `json:"name" jsonschema:"the name of the test run"`
	PlanID  int    `json:"planId" jsonschema:"the test plan ID the run belongs to"`
}

func (s *service) createRun(ctx context.Context, _ *mcp.CallToolRequest, in CreateRunInput) (*mcp.CallToolResult, *TestRun, error) {
	out, err := s.CreateRun(ctx, in.Project, in.Name, in.PlanID)
	return nil, out, err
}

// UpdateRunInput specifies the test run and its new state.
type UpdateRunInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	RunID   int    `json:"runId" jsonschema:"the test run ID"`
	State   string `json:"state" jsonschema:"the new state (e.g. InProgress, Completed, Aborted)"`
}

func (s *service) updateRun(ctx context.Context, _ *mcp.CallToolRequest, in UpdateRunInput) (*mcp.CallToolResult, *TestRun, error) {
	out, err := s.UpdateRun(ctx, in.Project, in.RunID, in.State)
	return nil, out, err
}

// AddResultsInput specifies the test run and the results to add.
type AddResultsInput struct {
	Project string `json:"project" jsonschema:"project name or ID"`
	RunID   int    `json:"runId" jsonschema:"the test run ID"`
	Results []any  `json:"results" jsonschema:"the test results to add (array of result objects)"`
}

func (s *service) addResults(ctx context.Context, _ *mcp.CallToolRequest, in AddResultsInput) (*mcp.CallToolResult, server.ListResult[any], error) {
	out, err := s.AddResults(ctx, in.Project, in.RunID, in.Results)
	return nil, server.List(out), err
}

// AddSuiteCasesInput identifies a test suite and the test cases to add to it.
type AddSuiteCasesInput struct {
	Project     string `json:"project" jsonschema:"project name or ID"`
	PlanID      int    `json:"planId" jsonschema:"the test plan ID"`
	SuiteID     int    `json:"suiteId" jsonschema:"the test suite ID"`
	TestCaseIDs string `json:"testCaseIds" jsonschema:"comma-separated list of test case work item IDs to add"`
}

func (s *service) addSuiteCases(ctx context.Context, _ *mcp.CallToolRequest, in AddSuiteCasesInput) (*mcp.CallToolResult, server.ListResult[SuiteTestCase], error) {
	out, err := s.AddSuiteCases(ctx, in.Project, in.PlanID, in.SuiteID, in.TestCaseIDs)
	return nil, server.List(out), err
}

// RemoveSuiteCasesInput identifies a test suite and the test cases to remove
// from it.
type RemoveSuiteCasesInput struct {
	Project     string `json:"project" jsonschema:"project name or ID"`
	PlanID      int    `json:"planId" jsonschema:"the test plan ID"`
	SuiteID     int    `json:"suiteId" jsonschema:"the test suite ID"`
	TestCaseIDs string `json:"testCaseIds" jsonschema:"comma-separated list of test case work item IDs to remove"`
}

func (s *service) removeSuiteCases(ctx context.Context, _ *mcp.CallToolRequest, in RemoveSuiteCasesInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.RemoveSuiteCases(ctx, in.Project, in.PlanID, in.SuiteID, in.TestCaseIDs); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}

// ListPointsInput identifies a test suite whose test points are listed, with
// optional filtering and paging.
type ListPointsInput struct {
	Project    string `json:"project" jsonschema:"project name or ID"`
	PlanID     int    `json:"planId" jsonschema:"the test plan ID"`
	SuiteID    int    `json:"suiteId" jsonschema:"the test suite ID"`
	TestCaseID string `json:"testCaseId,omitempty" jsonschema:"restrict to test points for this test case work item ID (optional)"`
	Top        int    `json:"top,omitempty" jsonschema:"maximum number of test points (optional)"`
	Skip       int    `json:"skip,omitempty" jsonschema:"number of test points to skip, for paging (optional)"`
}

func (s *service) listPoints(ctx context.Context, _ *mcp.CallToolRequest, in ListPointsInput) (*mcp.CallToolResult, server.ListResult[TestPoint], error) {
	out, err := s.ListPoints(ctx, in.Project, in.PlanID, in.SuiteID, in.TestCaseID, in.Top, in.Skip)
	return nil, server.List(out), err
}

// UpdatePointsInput identifies one or more test points and their new outcome.
type UpdatePointsInput struct {
	Project  string `json:"project" jsonschema:"project name or ID"`
	PlanID   int    `json:"planId" jsonschema:"the test plan ID"`
	SuiteID  int    `json:"suiteId" jsonschema:"the test suite ID"`
	PointIDs string `json:"pointIds" jsonschema:"comma-separated list of test point IDs to update"`
	Outcome  string `json:"outcome,omitempty" jsonschema:"the new outcome, e.g. Passed, Failed, Blocked (optional)"`
}

func (s *service) updatePoints(ctx context.Context, _ *mcp.CallToolRequest, in UpdatePointsInput) (*mcp.CallToolResult, server.ListResult[TestPoint], error) {
	out, err := s.UpdatePoints(ctx, in.Project, in.PlanID, in.SuiteID, in.PointIDs, in.Outcome)
	return nil, server.List(out), err
}

// ListConfigurationsInput selects a project and optionally pages the test
// configurations.
type ListConfigurationsInput struct {
	Project           string `json:"project" jsonschema:"project name or ID"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"continuation token from a previous response, used to fetch the next page (optional)"`
}

func (s *service) listConfigurations(ctx context.Context, _ *mcp.CallToolRequest, in ListConfigurationsInput) (*mcp.CallToolResult, server.PagedListResult[TestConfiguration], error) {
	out, token, err := s.ListConfigurations(ctx, in.Project, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}

// GetConfigurationInput identifies a test configuration.
type GetConfigurationInput struct {
	Project         string `json:"project" jsonschema:"project name or ID"`
	ConfigurationID int    `json:"configurationId" jsonschema:"the test configuration ID"`
}

func (s *service) getConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in GetConfigurationInput) (*mcp.CallToolResult, *TestConfiguration, error) {
	out, err := s.GetConfiguration(ctx, in.Project, in.ConfigurationID)
	return nil, out, err
}

// CreateConfigurationInput specifies the test configuration to create. Values
// is a simple name->value map, e.g. {"Browser": "Chrome"}.
type CreateConfigurationInput struct {
	Project     string            `json:"project" jsonschema:"project name or ID"`
	Name        string            `json:"name" jsonschema:"the name of the test configuration"`
	Description string            `json:"description,omitempty" jsonschema:"a description of the test configuration (optional)"`
	Values      map[string]string `json:"values,omitempty" jsonschema:"configuration variable name/value pairs, e.g. {\"Browser\": \"Chrome\"} (optional)"`
}

func (s *service) createConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in CreateConfigurationInput) (*mcp.CallToolResult, *TestConfiguration, error) {
	out, err := s.CreateConfiguration(ctx, in.Project, in.Name, in.Description, in.Values)
	return nil, out, err
}

// UpdateConfigurationInput specifies the test configuration and the fields to
// change. Only non-empty fields are sent.
type UpdateConfigurationInput struct {
	Project         string            `json:"project" jsonschema:"project name or ID"`
	ConfigurationID int               `json:"configurationId" jsonschema:"the test configuration ID"`
	Name            string            `json:"name,omitempty" jsonschema:"the new name of the test configuration (optional)"`
	Description     string            `json:"description,omitempty" jsonschema:"the new description of the test configuration (optional)"`
	Values          map[string]string `json:"values,omitempty" jsonschema:"the new configuration variable name/value pairs (optional)"`
}

func (s *service) updateConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in UpdateConfigurationInput) (*mcp.CallToolResult, *TestConfiguration, error) {
	out, err := s.UpdateConfiguration(ctx, in.Project, in.ConfigurationID, in.Name, in.Description, in.Values)
	return nil, out, err
}

// DeleteConfigurationInput identifies the test configuration to delete.
type DeleteConfigurationInput struct {
	Project         string `json:"project" jsonschema:"project name or ID"`
	ConfigurationID int    `json:"configurationId" jsonschema:"the test configuration ID"`
}

func (s *service) deleteConfiguration(ctx context.Context, _ *mcp.CallToolRequest, in DeleteConfigurationInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.DeleteConfiguration(ctx, in.Project, in.ConfigurationID); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}
