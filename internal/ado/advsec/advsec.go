// SPDX-License-Identifier: MIT

// Package advsec exposes the Azure DevOps Advanced Security service:
// querying code scanning alerts (code, secret and dependency) for a
// repository within a project.
package advsec

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "advsec"

// apiVersion is the preview API version required by the Advanced Security
// alert endpoints. Confirmed against Microsoft's REST API docs: this alert
// family was introduced at 7.2-preview.1 (there is no 7.1 version of it at
// all), not the 7.1-preview.1 used by most other preview endpoints in this
// codebase.
const apiVersion = "7.2-preview.1"

// service wraps the Azure DevOps clients for Advanced Security operations.
type service struct {
	c *ado.Clients
}

// --- Domain types ---

// Alert is a single Advanced Security alert raised against a repository.
type Alert struct {
	AlertID       int    `json:"alertId"`
	Title         string `json:"title,omitempty"`
	AlertType     string `json:"alertType,omitempty"`
	State         string `json:"state,omitempty"`
	Severity      string `json:"severity,omitempty"`
	RepositoryURL string `json:"repositoryUrl,omitempty"`
	FirstSeenDate string `json:"firstSeenDate,omitempty"`
	FixedDate     string `json:"fixedDate,omitempty"`
}

// --- Advanced Security operations ---

// ListAlerts lists a page of Advanced Security alerts for a repository, plus
// the continuation token to fetch the next page (empty when there is none).
// alertType optionally filters by alert type (code, secret or dependency),
// states and severities are optional comma-separated filters, ref optionally
// restricts results to a git ref, onlyDefaultBranch optionally restricts
// results to the default branch, continuationToken optionally resumes a
// previous paged query, and top optionally limits the number of alerts
// returned.
//
// The real endpoint's response is a plain JSON array of Alert (not a
// {"value":[...]} envelope), and its next-page token comes back on the
// X-MS-ContinuationToken response header rather than in the body -- both
// confirmed against Microsoft's REST API docs. Do is called directly (rather
// than the GetJSON helpers, which discard headers and require an object
// response) to decode the array and capture that header.
func (s *service) ListAlerts(ctx context.Context, project, repository, alertType, states, severities, ref string, onlyDefaultBranch bool, continuationToken string, top int) ([]Alert, string, error) {
	q := url.Values{}
	if alertType != "" {
		q.Set("criteria.alertType", alertType)
	}
	if states != "" {
		q.Set("criteria.states", states)
	}
	if severities != "" {
		q.Set("criteria.severities", severities)
	}
	if ref != "" {
		q.Set("criteria.ref", ref)
	}
	if onlyDefaultBranch {
		q.Set("criteria.onlyDefaultBranch", "true")
	}
	if continuationToken != "" {
		q.Set("continuationToken", continuationToken)
	}
	if top > 0 {
		q.Set("top", strconv.Itoa(top))
	}
	path := fmt.Sprintf("/%s/_apis/alert/repositories/%s/alerts",
		url.PathEscape(project), url.PathEscape(repository))
	var out []Alert
	resp, err := s.c.AdvSec.Do(ctx, client.Request{Method: "GET", Path: path, Query: q, APIVersion: apiVersion, Out: &out})
	if err != nil {
		return nil, "", err
	}
	return out, resp.ContinuationToken, nil
}

// GetAlert returns a single Advanced Security alert by its numeric ID.
func (s *service) GetAlert(ctx context.Context, project, repository string, alertID int) (*Alert, error) {
	path := fmt.Sprintf("/%s/_apis/alert/repositories/%s/alerts/%d",
		url.PathEscape(project), url.PathEscape(repository), alertID)
	var out Alert
	if err := s.c.AdvSec.GetJSONVersion(ctx, path, nil, &out, apiVersion); err != nil {
		return nil, err
	}
	return &out, nil
}
