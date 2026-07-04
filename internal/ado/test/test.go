// SPDX-License-Identifier: MIT

// Package test provides read-only access to Azure DevOps Test Plans,
// test suites, test cases, test runs, and test results.
package test

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name for the Test Plans area.
const Name = "test"

// service holds the Azure DevOps clients used by the Test Plans area.
type service struct{ c *ado.Clients }

// TestPlan represents an Azure DevOps test plan.
type TestPlan struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	AreaPath  string `json:"areaPath,omitempty"`
	Iteration string `json:"iteration,omitempty"`
	State     string `json:"state,omitempty"`
}

// TestSuite represents a test suite within a test plan.
type TestSuite struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	SuiteType   string `json:"suiteType,omitempty"`
	ParentSuite any    `json:"parentSuite,omitempty"`
}

// TestCase represents a test case within a test suite, as returned by the
// Test Plan API's "Suite Test Case - Get Test Case List" (used by
// ListTestCases). The work item shape varies, so it is kept as an opaque
// value.
type TestCase struct {
	WorkItem any `json:"workItem,omitempty"`
}

// SuiteTestCase represents a test case as returned by the (older) Test API's
// "Test Suites - Add" (used by AddSuiteCases) -- a distinct response shape
// from TestCase/ListTestCases despite the conceptual overlap: the work item
// reference here is under "testCase", not "workItem" (confirmed against
// Microsoft's REST API docs, including a live example response).
type SuiteTestCase struct {
	TestCase         any `json:"testCase,omitempty"`
	PointAssignments any `json:"pointAssignments,omitempty"`
}

// TestRun represents a test run.
type TestRun struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	State         string `json:"state,omitempty"`
	StartedDate   string `json:"startedDate,omitempty"`
	CompletedDate string `json:"completedDate,omitempty"`
}

// TestResult represents a single result within a test run.
type TestResult struct {
	ID            int    `json:"id"`
	Outcome       string `json:"outcome,omitempty"`
	TestCaseTitle string `json:"testCaseTitle,omitempty"`
	DurationInMs  any    `json:"durationInMs,omitempty"`
}

// TestPoint represents a test point: a test case and configuration
// combination within a test suite.
type TestPoint struct {
	ID            int    `json:"id"`
	State         string `json:"state,omitempty"`
	ResultState   string `json:"resultState,omitempty"`
	Outcome       string `json:"outcome,omitempty"`
	TestCase      any    `json:"testCase,omitempty"`
	Configuration any    `json:"configuration,omitempty"`
	Tester        any    `json:"tester,omitempty"`
}

// TestConfigurationValue is a single name/value pair within a test
// configuration, e.g. {"name": "Browser", "value": "Chrome"}.
type TestConfigurationValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// TestConfiguration represents a test configuration in a project.
type TestConfiguration struct {
	ID          int                      `json:"id"`
	Name        string                   `json:"name"`
	Description string                   `json:"description,omitempty"`
	State       string                   `json:"state,omitempty"`
	Values      []TestConfigurationValue `json:"values,omitempty"`
}

// idList escapes each element of a comma-separated ID list individually,
// preserving the literal commas the API expects between them.
func idList(ids string) string {
	parts := strings.Split(ids, ",")
	for i, p := range parts {
		parts[i] = url.PathEscape(strings.TrimSpace(p))
	}
	return strings.Join(parts, ",")
}

// configValues converts a simple name->value map into the array-of-pairs
// shape the Test Configurations API expects. Keys are sorted for
// deterministic output.
func configValues(values map[string]string) []TestConfigurationValue {
	if len(values) == 0 {
		return nil
	}
	names := make([]string, 0, len(values))
	for k := range values {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]TestConfigurationValue, 0, len(names))
	for _, name := range names {
		out = append(out, TestConfigurationValue{Name: name, Value: values[name]})
	}
	return out
}

// ListPlans lists the test plans in a project.
func (s *service) ListPlans(ctx context.Context, project string) ([]TestPlan, error) {
	var out client.List[TestPlan]
	path := fmt.Sprintf("/%s/_apis/testplan/plans", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetPlan gets a single test plan by ID.
func (s *service) GetPlan(ctx context.Context, project string, planID int) (*TestPlan, error) {
	var out TestPlan
	path := fmt.Sprintf("/%s/_apis/testplan/plans/%d", url.PathEscape(project), planID)
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListSuites lists a page of the test suites in a test plan, plus the
// continuation token to fetch the next page (empty when there is none).
// Azure DevOps returns that next-page token on the X-MS-ContinuationToken
// response header, not the body, so this uses Do directly (the GetJSON
// helpers discard headers) -- confirmed against Microsoft's REST API docs.
func (s *service) ListSuites(ctx context.Context, project string, planID int, continuationToken string) ([]TestSuite, string, error) {
	q := url.Values{}
	if continuationToken != "" {
		q.Set("continuationToken", continuationToken)
	}
	var out client.List[TestSuite]
	path := fmt.Sprintf("/%s/_apis/testplan/Plans/%d/suites", url.PathEscape(project), planID)
	resp, err := s.c.Org.Do(ctx, client.Request{Method: "GET", Path: path, Query: q, Out: &out})
	if err != nil {
		return nil, "", err
	}
	return out.Value, resp.ContinuationToken, nil
}

// ListTestCases lists a page of the test cases in a test suite, plus the
// continuation token to fetch the next page (empty when there is none). See
// ListSuites for why this uses Do directly.
func (s *service) ListTestCases(ctx context.Context, project string, planID, suiteID int, continuationToken string) ([]TestCase, string, error) {
	q := url.Values{}
	if continuationToken != "" {
		q.Set("continuationToken", continuationToken)
	}
	var out client.List[TestCase]
	path := fmt.Sprintf("/%s/_apis/testplan/Plans/%d/Suites/%d/TestCase", url.PathEscape(project), planID, suiteID)
	resp, err := s.c.Org.Do(ctx, client.Request{Method: "GET", Path: path, Query: q, Out: &out})
	if err != nil {
		return nil, "", err
	}
	return out.Value, resp.ContinuationToken, nil
}

// ListRuns lists the test runs in a project, optionally restricted to a test
// plan and filtered by automated status.
//
// The real "Test Runs - List" endpoint's documented query parameters are
// automated, buildUri, includeRunDetails, owner, planId, tmiRunId, $skip,
// and $top (confirmed against Microsoft's REST API docs) — state is the only
// one that isn't supported. An earlier pass had removed $top/$skip too,
// based on the mistaken premise that neither was real; without them, this
// endpoint (documented as capping at 100 results per call) silently
// truncated for any project with more test runs than that.
func (s *service) ListRuns(ctx context.Context, project string, planID, top, skip int, includeRunDetails, automated bool) ([]TestRun, error) {
	q := url.Values{}
	if planID > 0 {
		q.Set("planId", strconv.Itoa(planID))
	}
	if top > 0 {
		q.Set("$top", strconv.Itoa(top))
	}
	if skip > 0 {
		q.Set("$skip", strconv.Itoa(skip))
	}
	if includeRunDetails {
		q.Set("includeRunDetails", "true")
	}
	if automated {
		q.Set("automated", "true")
	}
	var out client.List[TestRun]
	path := fmt.Sprintf("/%s/_apis/test/runs", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetRun gets a single test run by ID.
func (s *service) GetRun(ctx context.Context, project string, runID int) (*TestRun, error) {
	var out TestRun
	path := fmt.Sprintf("/%s/_apis/test/runs/%d", url.PathEscape(project), runID)
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateRun creates a new manual test run for a test plan.
func (s *service) CreateRun(ctx context.Context, project, name string, planID int) (*TestRun, error) {
	body := map[string]any{
		"name": name,
		// plan.id is a string per the RunCreateModel's ShallowReference type
		// (docs' own sample sends "id": "1"), not a JSON number, confirmed
		// against Microsoft's REST API docs.
		"plan":      map[string]any{"id": strconv.Itoa(planID)},
		"automated": false,
	}
	var out TestRun
	path := fmt.Sprintf("/%s/_apis/test/runs", url.PathEscape(project))
	if err := s.c.Org.PostJSON(ctx, path, nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateRun updates the state of a test run (e.g. "InProgress", "Completed", "Aborted").
func (s *service) UpdateRun(ctx context.Context, project string, runID int, state string) (*TestRun, error) {
	body := map[string]any{"state": state}
	var out TestRun
	path := fmt.Sprintf("/%s/_apis/test/runs/%d", url.PathEscape(project), runID)
	if err := s.c.Org.PatchJSON(ctx, path, nil, body, &out, ""); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddResults adds test results to a test run. The results are passed through as-is.
func (s *service) AddResults(ctx context.Context, project string, runID int, results []any) ([]any, error) {
	var out client.List[any]
	path := fmt.Sprintf("/%s/_apis/test/Runs/%d/results", url.PathEscape(project), runID)
	if err := s.c.Org.PostJSON(ctx, path, nil, results, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// ListResults lists the results for a test run, with paging via top/skip and
// optional additional details to include (e.g. "Iterations,WorkItems").
func (s *service) ListResults(ctx context.Context, project string, runID, skip, top int, detailsToInclude string) ([]TestResult, error) {
	q := url.Values{}
	if skip > 0 {
		q.Set("$skip", strconv.Itoa(skip))
	}
	if top > 0 {
		q.Set("$top", strconv.Itoa(top))
	}
	if detailsToInclude != "" {
		q.Set("detailsToInclude", detailsToInclude)
	}
	var out client.List[TestResult]
	path := fmt.Sprintf("/%s/_apis/test/Runs/%d/results", url.PathEscape(project), runID)
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// AddSuiteCases adds existing test case work items to a test suite.
// testCaseIDs is a comma-separated list of work item IDs.
func (s *service) AddSuiteCases(ctx context.Context, project string, planID, suiteID int, testCaseIDs string) ([]SuiteTestCase, error) {
	var out client.List[SuiteTestCase]
	path := fmt.Sprintf("/%s/_apis/test/Plans/%d/Suites/%d/testcases/%s", url.PathEscape(project), planID, suiteID, idList(testCaseIDs))
	if err := s.c.Org.PostJSON(ctx, path, nil, nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// RemoveSuiteCases removes test cases from a suite. testCaseIDs is a
// comma-separated list of work item IDs.
func (s *service) RemoveSuiteCases(ctx context.Context, project string, planID, suiteID int, testCaseIDs string) error {
	path := fmt.Sprintf("/%s/_apis/test/Plans/%d/Suites/%d/testcases/%s", url.PathEscape(project), planID, suiteID, idList(testCaseIDs))
	return s.c.Org.Delete(ctx, path, nil, nil)
}

// ListPoints lists the test points (one per test case + configuration
// combination) in a suite, optionally filtered by test case and paged via
// top/skip.
func (s *service) ListPoints(ctx context.Context, project string, planID, suiteID int, testCaseID string, top, skip int) ([]TestPoint, error) {
	q := url.Values{}
	if testCaseID != "" {
		q.Set("testCaseId", testCaseID)
	}
	if top > 0 {
		q.Set("$top", strconv.Itoa(top))
	}
	if skip > 0 {
		q.Set("$skip", strconv.Itoa(skip))
	}
	var out client.List[TestPoint]
	path := fmt.Sprintf("/%s/_apis/test/Plans/%d/Suites/%d/points", url.PathEscape(project), planID, suiteID)
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// UpdatePoints updates the outcome of one or more test points. pointIDs is a
// comma-separated list of test point IDs; outcome may be empty to leave it
// unchanged.
func (s *service) UpdatePoints(ctx context.Context, project string, planID, suiteID int, pointIDs, outcome string) ([]TestPoint, error) {
	body := map[string]any{}
	if outcome != "" {
		body["outcome"] = outcome
	}
	var out client.List[TestPoint]
	path := fmt.Sprintf("/%s/_apis/test/Plans/%d/Suites/%d/points/%s", url.PathEscape(project), planID, suiteID, idList(pointIDs))
	if err := s.c.Org.PatchJSON(ctx, path, nil, body, &out, ""); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// ListConfigurations lists a page of the test configurations in a project,
// plus the continuation token to fetch the next page (empty when there is
// none). The real endpoint has no $top/$skip at all -- its only paging
// parameter is continuationToken, and the next-page token comes back on the
// X-MS-ContinuationToken response header, not the body (confirmed against
// Microsoft's REST API docs). $top/$skip were previously sent but silently
// ignored by the server, and the header token was never captured, so this
// never actually paged past the first batch.
func (s *service) ListConfigurations(ctx context.Context, project, continuationToken string) ([]TestConfiguration, string, error) {
	q := url.Values{}
	if continuationToken != "" {
		q.Set("continuationToken", continuationToken)
	}
	var out client.List[TestConfiguration]
	path := fmt.Sprintf("/%s/_apis/testplan/configurations", url.PathEscape(project))
	resp, err := s.c.Org.Do(ctx, client.Request{Method: "GET", Path: path, Query: q, Out: &out})
	if err != nil {
		return nil, "", err
	}
	return out.Value, resp.ContinuationToken, nil
}

// GetConfiguration gets a single test configuration by ID.
func (s *service) GetConfiguration(ctx context.Context, project string, configurationID int) (*TestConfiguration, error) {
	var out TestConfiguration
	path := fmt.Sprintf("/%s/_apis/testplan/configurations/%d", url.PathEscape(project), configurationID)
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateConfiguration creates a test configuration. values is a simple
// name->value map (e.g. {"Browser": "Chrome"}) converted to the array shape
// the API expects.
func (s *service) CreateConfiguration(ctx context.Context, project, name, description string, values map[string]string) (*TestConfiguration, error) {
	body := map[string]any{"name": name}
	if description != "" {
		body["description"] = description
	}
	if v := configValues(values); v != nil {
		body["values"] = v
	}
	var out TestConfiguration
	path := fmt.Sprintf("/%s/_apis/testplan/configurations", url.PathEscape(project))
	if err := s.c.Org.PostJSON(ctx, path, nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateConfiguration updates a test configuration. Only non-empty fields are
// included in the request body.
func (s *service) UpdateConfiguration(ctx context.Context, project string, configurationID int, name, description string, values map[string]string) (*TestConfiguration, error) {
	body := map[string]any{}
	if name != "" {
		body["name"] = name
	}
	if description != "" {
		body["description"] = description
	}
	if v := configValues(values); v != nil {
		body["values"] = v
	}
	var out TestConfiguration
	path := fmt.Sprintf("/%s/_apis/testplan/configurations/%d", url.PathEscape(project), configurationID)
	if err := s.c.Org.PatchJSON(ctx, path, nil, body, &out, ""); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteConfiguration deletes a test configuration.
func (s *service) DeleteConfiguration(ctx context.Context, project string, configurationID int) error {
	path := fmt.Sprintf("/%s/_apis/testplan/configurations/%d", url.PathEscape(project), configurationID)
	return s.c.Org.Delete(ctx, path, nil, nil)
}
