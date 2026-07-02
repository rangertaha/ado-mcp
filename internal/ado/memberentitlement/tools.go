// SPDX-License-Identifier: MIT

package memberentitlement

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the member entitlement tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "entitlement_list_users", Title: "List user entitlements",
		Description: "List user access-level entitlements (licensing) for the organization, optionally filtered ($filter), paged (top/skip), or continued via a continuation token."}, svc.listUsers)
	server.Register(s, server.ToolDef{Name: "entitlement_get_user", Title: "Get user entitlement",
		Description: "Get the access-level entitlement for a single user by entitlement id."}, svc.getUser)
	server.Register(s, server.ToolDef{Name: "entitlement_list_groups", Title: "List group entitlements",
		Description: "List group entitlements (licensing rules) for the organization, optionally filtered ($filter) or paged (top/skip)."}, svc.listGroups)
}

// --- Tool input types ---

// EmptyInput is used by tools that take no arguments.
type EmptyInput struct{}

// GetUserInput identifies the user entitlement to retrieve.
type GetUserInput struct {
	UserID string `json:"userId" jsonschema:"the user entitlement id"`
}

// ListUsersInput filters and pages user entitlements.
type ListUsersInput struct {
	Filter            string `json:"filter,omitempty" jsonschema:"OData filter expression (optional)"`
	Top               int    `json:"top,omitempty" jsonschema:"maximum number of user entitlements to return (optional)"`
	Skip              int    `json:"skip,omitempty" jsonschema:"number of user entitlements to skip, for paging (optional)"`
	ContinuationToken string `json:"continuationToken,omitempty" jsonschema:"continuation token from a previous response, for paging (optional)"`
}

// ListGroupsInput filters and pages group entitlements.
type ListGroupsInput struct {
	Filter string `json:"filter,omitempty" jsonschema:"OData filter expression (optional)"`
	Top    int    `json:"top,omitempty" jsonschema:"maximum number of group entitlements to return (optional)"`
	Skip   int    `json:"skip,omitempty" jsonschema:"number of group entitlements to skip, for paging (optional)"`
}

// --- Tool handlers ---

func (s *service) listUsers(ctx context.Context, _ *mcp.CallToolRequest, in ListUsersInput) (*mcp.CallToolResult, *UserEntitlementList, error) {
	out, err := s.ListUsers(ctx, in.Filter, in.Top, in.Skip, in.ContinuationToken)
	return nil, out, err
}

func (s *service) getUser(ctx context.Context, _ *mcp.CallToolRequest, in GetUserInput) (*mcp.CallToolResult, *UserEntitlement, error) {
	out, err := s.GetUser(ctx, in.UserID)
	return nil, out, err
}

func (s *service) listGroups(ctx context.Context, _ *mcp.CallToolRequest, in ListGroupsInput) (*mcp.CallToolResult, server.ListResult[GroupEntitlement], error) {
	out, err := s.ListGroups(ctx, in.Filter, in.Top, in.Skip)
	return nil, server.List(out), err
}
