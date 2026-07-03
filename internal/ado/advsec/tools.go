// SPDX-License-Identifier: MIT

package advsec

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the Advanced Security tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "advsec_list_alerts", Title: "List security alerts",
		Description: "List Azure DevOps Advanced Security alerts for a repository, optionally filtered by alert type (code, secret or dependency), state, severity, git ref, or restricted to the default branch. Returns a continuationToken to fetch the next page when more alerts exist."}, svc.listAlerts)

	server.Register(s, server.ToolDef{Name: "advsec_get_alert", Title: "Get security alert",
		Description: "Get a single Azure DevOps Advanced Security alert by its numeric ID."}, svc.getAlert)
}

// --- Tool input types ---

// ListAlertsInput selects the repository and optional filters for listing
// Advanced Security alerts.
type ListAlertsInput struct {
	Project           string `json:"project" jsonschema:"the project name or ID"`
	Repository        string `json:"repository" jsonschema:"the repository name or ID"`
	AlertType         string `json:"alertType,omitempty" jsonschema:"filter by alert type: code, secret or dependency (optional)"`
	States            string `json:"states,omitempty" jsonschema:"comma-separated list of alert states to filter by, e.g. active,dismissed (optional)"`
	Severities        string `json:"severities,omitempty" jsonschema:"comma-separated list of severities to filter by, e.g. critical,high (optional)"`
	Ref               string `json:"ref,omitempty" jsonschema:"restrict results to this git ref (optional)"`
	OnlyDefaultBranch bool   `json:"onlyDefaultBranch,omitempty" jsonschema:"restrict results to the repository's default branch (optional)"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"continuation token from a previous call, for paging (optional)"`
	Top               int    `json:"top,omitempty" jsonschema:"maximum number of alerts to return (optional)"`
}

// GetAlertInput identifies a single Advanced Security alert.
type GetAlertInput struct {
	Project    string `json:"project" jsonschema:"the project name or ID"`
	Repository string `json:"repository" jsonschema:"the repository name or ID"`
	AlertID    int    `json:"alertId" jsonschema:"the numeric alert ID"`
}

// --- Tool handlers ---

func (s *service) listAlerts(ctx context.Context, _ *mcp.CallToolRequest, in ListAlertsInput) (*mcp.CallToolResult, server.PagedListResult[Alert], error) {
	out, token, err := s.ListAlerts(ctx, in.Project, in.Repository, in.AlertType, in.States, in.Severities, in.Ref, in.OnlyDefaultBranch, in.ContinuationToken, in.Top)
	return nil, server.PagedList(out, token), err
}

func (s *service) getAlert(ctx context.Context, _ *mcp.CallToolRequest, in GetAlertInput) (*mcp.CallToolResult, *Alert, error) {
	out, err := s.GetAlert(ctx, in.Project, in.Repository, in.AlertID)
	return nil, out, err
}
