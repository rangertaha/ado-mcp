// SPDX-License-Identifier: MIT

// Package policy exposes the Azure DevOps Policy service: project-scoped
// policy configurations (such as branch policies) and the policy types
// available to configure, including creating new configurations.
package policy

import (
	"context"
	"fmt"
	"net/url"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "policy"

// service wraps the Azure DevOps clients for Policy operations.
type service struct {
	c *ado.Clients
}

// --- Domain types ---

// PolicyConfiguration is a configured policy instance within a project.
type PolicyConfiguration struct {
	ID         int    `json:"id"`
	Type       any    `json:"type,omitempty"`
	IsEnabled  bool   `json:"isEnabled"`
	IsBlocking bool   `json:"isBlocking"`
	Settings   any    `json:"settings,omitempty"`
	URL        string `json:"url,omitempty"`
}

// PolicyType describes a kind of policy that can be configured.
type PolicyType struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName,omitempty"`
	Description string `json:"description,omitempty"`
}

// PolicyEvaluationRecord is the pass/fail result of a single policy
// configuration evaluated against an artifact (e.g. a pull request).
type PolicyEvaluationRecord struct {
	EvaluationID  string              `json:"evaluationId,omitempty"`
	ArtifactID    string              `json:"artifactId,omitempty"`
	Configuration PolicyConfiguration `json:"configuration"`
	Status        string              `json:"status,omitempty"`
	StartedDate   string              `json:"startedDate,omitempty"`
	CompletedDate string              `json:"completedDate,omitempty"`
	Context       any                 `json:"context,omitempty"`
}

// --- Operations ---

// ListConfigurations returns the policy configurations for a project,
// optionally filtered by policy type ID.
//
// The real "Policy Configurations - List" endpoint's only documented query
// parameters are $top, continuationToken, policyType, and scope —
// repositoryId and refName are not supported on this endpoint (repo/ref
// scoped policy lookup requires the separate
// /_apis/git/policy/configurations endpoint, not implemented here);
// removed rather than left as dead, silently-ignored params (confirmed
// live: both had zero effect on the returned results).
// ListConfigurations lists a page of the policy configurations in a project,
// optionally filtered by policy type, plus the continuation token to fetch
// the next page (empty when there is none). Azure DevOps returns that
// next-page token on the X-MS-ContinuationToken response header, not the
// body, so this uses Do directly (the GetJSON helpers discard headers) --
// confirmed against Microsoft's REST API docs.
func (s *service) ListConfigurations(ctx context.Context, project, policyType, continuationToken string) ([]PolicyConfiguration, string, error) {
	q := url.Values{}
	if policyType != "" {
		q.Set("policyType", policyType)
	}
	if continuationToken != "" {
		q.Set("continuationToken", continuationToken)
	}
	var out client.List[PolicyConfiguration]
	path := fmt.Sprintf("/%s/_apis/policy/configurations", url.PathEscape(project))
	resp, err := s.c.Org.Do(ctx, client.Request{Method: "GET", Path: path, Query: q, Out: &out})
	if err != nil {
		return nil, "", err
	}
	return out.Value, resp.ContinuationToken, nil
}

// GetConfiguration returns a single policy configuration by its ID.
func (s *service) GetConfiguration(ctx context.Context, project string, configurationID int) (*PolicyConfiguration, error) {
	var out PolicyConfiguration
	path := fmt.Sprintf("/%s/_apis/policy/configurations/%d", url.PathEscape(project), configurationID)
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListTypes returns the policy types available within a project.
func (s *service) ListTypes(ctx context.Context, project string) ([]PolicyType, error) {
	var out client.List[PolicyType]
	path := fmt.Sprintf("/%s/_apis/policy/types", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// CreateConfiguration creates a new policy configuration within a project.
func (s *service) CreateConfiguration(ctx context.Context, project string, body map[string]any) (*PolicyConfiguration, error) {
	var out PolicyConfiguration
	path := fmt.Sprintf("/%s/_apis/policy/configurations", url.PathEscape(project))
	if err := s.c.Org.PostJSON(ctx, path, nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateConfiguration updates an existing policy configuration within a project.
func (s *service) UpdateConfiguration(ctx context.Context, project string, configurationID int, body map[string]any) (*PolicyConfiguration, error) {
	var out PolicyConfiguration
	path := fmt.Sprintf("/%s/_apis/policy/configurations/%d", url.PathEscape(project), configurationID)
	if err := s.c.Org.PutJSON(ctx, path, nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteConfiguration deletes a policy configuration by its ID.
func (s *service) DeleteConfiguration(ctx context.Context, project string, configurationID int) error {
	path := fmt.Sprintf("/%s/_apis/policy/configurations/%d", url.PathEscape(project), configurationID)
	return s.c.Org.Delete(ctx, path, nil, nil)
}

// ListEvaluations returns the policy evaluation results for a pull request,
// identified by the documented artifact ID format
// vstfs:///CodeReview/CodeReviewId/{projectId}/{pullRequestId}.
func (s *service) ListEvaluations(ctx context.Context, project, projectID string, pullRequestID int) ([]PolicyEvaluationRecord, error) {
	artifactID := fmt.Sprintf("vstfs:///CodeReview/CodeReviewId/%s/%d", projectID, pullRequestID)
	q := url.Values{}
	q.Set("artifactId", artifactID)
	var out client.List[PolicyEvaluationRecord]
	path := fmt.Sprintf("/%s/_apis/policy/evaluations", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}
