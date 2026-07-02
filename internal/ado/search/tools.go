// SPDX-License-Identifier: MIT

package search

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the search tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{Name: "search_code", Title: "Search code",
		Description: "Full-text search across source code in the organization, optionally scoped to one or more projects, repositories, paths, or branches (comma-separated for multiple), sorted, faceted, and paged with top/skip."}, svc.searchCode)
	server.Register(s, server.ToolDef{Name: "search_work_items", Title: "Search work items",
		Description: "Full-text search across work items in the organization, optionally scoped to one or more projects and filtered by work item type, state, assigned-to identity, or area path (comma-separated for multiple), sorted, faceted, and paged with top/skip."}, svc.searchWorkItems)
	server.Register(s, server.ToolDef{Name: "search_wiki", Title: "Search wiki",
		Description: "Full-text search across wiki pages in the organization, optionally scoped to one or more projects or wikis (comma-separated for multiple), sorted, faceted, and paged with top/skip."}, svc.searchWiki)
}

// --- Tool input types ---

// SearchWikiInput is the input for the search_wiki tool.
type SearchWikiInput struct {
	SearchText        string `json:"searchText" jsonschema:"the text to search for"`
	Project           string `json:"project,omitempty" jsonschema:"project(s) to scope the search to: a name, or a comma-separated list to search several at once (optional; omit to search every project)"`
	Wiki              string `json:"wiki,omitempty" jsonschema:"wiki(s) to scope the search to: a name, or a comma-separated list to search several at once (optional)"`
	Top               int    `json:"top,omitempty" jsonschema:"maximum number of results to return (optional, default 50)"`
	Skip              int    `json:"skip,omitempty" jsonschema:"number of results to skip, for paging (optional)"`
	OrderByField      string `json:"orderByField,omitempty" jsonschema:"sort results by this field, e.g. path (optional)"`
	OrderByDescending bool   `json:"orderByDescending,omitempty" jsonschema:"sort descending instead of ascending (optional)"`
	IncludeFacets     bool   `json:"includeFacets,omitempty" jsonschema:"include faceted result counts, e.g. by project or wiki (optional)"`
}

// SearchCodeInput is the input for the search_code tool.
type SearchCodeInput struct {
	SearchText        string `json:"searchText" jsonschema:"the text to search for"`
	Project           string `json:"project,omitempty" jsonschema:"project(s) to scope the search to: a name, or a comma-separated list to search several at once (optional; omit to search every project)"`
	Repository        string `json:"repository,omitempty" jsonschema:"repository/repositories to scope the search to: a name, or a comma-separated list to search several at once (optional; omit to search every repository)"`
	Path              string `json:"path,omitempty" jsonschema:"restrict to files under this path, or a comma-separated list of paths (optional)"`
	Branch            string `json:"branch,omitempty" jsonschema:"restrict to this branch, or a comma-separated list of branches (optional)"`
	Top               int    `json:"top,omitempty" jsonschema:"maximum number of results to return (optional, default 50)"`
	Skip              int    `json:"skip,omitempty" jsonschema:"number of results to skip, for paging (optional)"`
	OrderByField      string `json:"orderByField,omitempty" jsonschema:"sort results by this field, e.g. filename or path (optional)"`
	OrderByDescending bool   `json:"orderByDescending,omitempty" jsonschema:"sort descending instead of ascending (optional)"`
	IncludeFacets     bool   `json:"includeFacets,omitempty" jsonschema:"include faceted result counts, e.g. by project, repository, or path (optional)"`
}

// SearchWorkItemsInput is the input for the search_work_items tool.
type SearchWorkItemsInput struct {
	SearchText        string `json:"searchText" jsonschema:"the text to search for"`
	Project           string `json:"project,omitempty" jsonschema:"project(s) to scope the search to: a name, or a comma-separated list to search several at once (optional; omit to search every project)"`
	WorkItemType      string `json:"workItemType,omitempty" jsonschema:"restrict to this work item type (e.g. Bug or Task), or a comma-separated list of types (optional)"`
	State             string `json:"state,omitempty" jsonschema:"restrict to this work item state (e.g. Active), or a comma-separated list of states (optional)"`
	AssignedTo        string `json:"assignedTo,omitempty" jsonschema:"restrict to work items assigned to this identity, or a comma-separated list of identities (optional)"`
	AreaPath          string `json:"areaPath,omitempty" jsonschema:"restrict to work items under this area path, or a comma-separated list of area paths (optional)"`
	Top               int    `json:"top,omitempty" jsonschema:"maximum number of results to return (optional, default 50)"`
	Skip              int    `json:"skip,omitempty" jsonschema:"number of results to skip, for paging (optional)"`
	OrderByField      string `json:"orderByField,omitempty" jsonschema:"sort results by this field, e.g. system.id or system.changeddate (optional)"`
	OrderByDescending bool   `json:"orderByDescending,omitempty" jsonschema:"sort descending instead of ascending (optional)"`
	IncludeFacets     bool   `json:"includeFacets,omitempty" jsonschema:"include faceted result counts, e.g. by project or work item type (optional)"`
}

// --- Tool handlers ---

func (s *service) searchCode(ctx context.Context, _ *mcp.CallToolRequest, in SearchCodeInput) (*mcp.CallToolResult, *CodeSearchResponse, error) {
	out, err := s.SearchCode(ctx, in.SearchText, in.Project, in.Repository, in.Path, in.Branch, in.Top, in.Skip, in.OrderByField, in.OrderByDescending, in.IncludeFacets)
	return nil, out, err
}

func (s *service) searchWorkItems(ctx context.Context, _ *mcp.CallToolRequest, in SearchWorkItemsInput) (*mcp.CallToolResult, *WorkItemSearchResponse, error) {
	out, err := s.SearchWorkItems(ctx, in.SearchText, in.Project, in.WorkItemType, in.State, in.AssignedTo, in.AreaPath, in.Top, in.Skip, in.OrderByField, in.OrderByDescending, in.IncludeFacets)
	return nil, out, err
}

func (s *service) searchWiki(ctx context.Context, _ *mcp.CallToolRequest, in SearchWikiInput) (*mcp.CallToolResult, *WikiSearchResponse, error) {
	out, err := s.SearchWiki(ctx, in.SearchText, in.Project, in.Wiki, in.Top, in.Skip, in.OrderByField, in.OrderByDescending, in.IncludeFacets)
	return nil, out, err
}
