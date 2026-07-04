// SPDX-License-Identifier: MIT

package audit

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the audit tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "audit_query_log", Title: "Query audit log",
		Description: "Query the organization-level Azure DevOps audit log. Returns a single page of decorated audit log entries; more pages may exist. Pass continuationToken to page past the first batch."}, svc.queryLog)
}

// --- Tool input types ---

// QueryLogInput filters the audit log query.
type QueryLogInput struct {
	StartTime         string `json:"startTime,omitempty" jsonschema:"start of the time range as an ISO-8601 timestamp (optional)"`
	EndTime           string `json:"endTime,omitempty" jsonschema:"end of the time range as an ISO-8601 timestamp (optional)"`
	BatchSize         int    `json:"batchSize,omitempty" jsonschema:"maximum number of entries to return in the page (optional)"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"continuation token from a previous page's result, used to fetch the next page (optional)"`
}

// --- Tool handlers ---

func (s *service) queryLog(ctx context.Context, _ *mcp.CallToolRequest, in QueryLogInput) (*mcp.CallToolResult, server.PagedListResult[AuditLogEntry], error) {
	out, token, err := s.QueryLog(ctx, in.StartTime, in.EndTime, in.BatchSize, in.ContinuationToken)
	return nil, server.PagedList(out, token), err
}
