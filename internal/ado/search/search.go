// SPDX-License-Identifier: MIT

// Package search exposes the Azure DevOps Search service: full-text search
// across code, work items, and wiki pages. All operations are POST requests
// against the almsearch.dev.azure.com host and are read-only.
package search

import (
	"context"
	"strings"

	"github.com/rangertaha/ado-mcp/internal/ado"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "search"

// service wraps the Azure DevOps clients for Search operations.
type service struct {
	c *ado.Clients
}

// --- Domain types ---

// orderByClause sorts search results by a single field.
type orderByClause struct {
	Field     string `json:"field"`
	SortOrder string `json:"sortOrder"`
}

// searchRequest is the request body shared by all search endpoints.
type searchRequest struct {
	SearchText    string              `json:"searchText"`
	Top           int                 `json:"$top"`
	Skip          int                 `json:"$skip"`
	Filters       map[string][]string `json:"filters,omitempty"`
	OrderBy       []orderByClause     `json:"$orderBy,omitempty"`
	IncludeFacets bool                `json:"includeFacets,omitempty"`
}

// splitCSV splits a comma-separated string into a trimmed, non-empty slice of
// values, so callers can scope a search to several projects/repositories/etc.
// at once (Azure DevOps Search treats multiple values for one filter as OR).
func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// newRequest builds a search request body, defaulting top to 50, merging in
// the given filters (each comma-separated for multiple values, OR'd by
// Azure DevOps Search; empty values are skipped), and optionally sorting by
// orderByField (descending when orderByDescending is set) and/or requesting
// facet counts.
//
// The caller supplies the project filter under its own filters entry rather
// than as a separate parameter, because the correct filter key differs by
// endpoint: code and wiki search use "Project", but work item search uses
// "System.TeamProject" — a bug found by review where a shared "Project" key
// silently broke project-scoping for search_work_items.
func newRequest(searchText string, top, skip int, filters map[string]string, orderByField string, orderByDescending, includeFacets bool) searchRequest {
	if top <= 0 {
		top = 50
	}
	req := searchRequest{SearchText: searchText, Top: top, Skip: skip, IncludeFacets: includeFacets}
	f := map[string][]string{}
	for k, v := range filters {
		if vs := splitCSV(v); len(vs) > 0 {
			f[k] = vs
		}
	}
	if len(f) > 0 {
		req.Filters = f
	}
	if orderByField != "" {
		sortOrder := "ASC"
		if orderByDescending {
			sortOrder = "DESC"
		}
		req.OrderBy = []orderByClause{{Field: orderByField, SortOrder: sortOrder}}
	}
	return req
}

// CodeSearchResponse is the envelope returned by the code search endpoint.
type CodeSearchResponse struct {
	Count   int `json:"count"`
	Results any `json:"results"`
}

// WorkItemSearchResponse is the envelope returned by the work item search endpoint.
type WorkItemSearchResponse struct {
	Count   int `json:"count"`
	Results any `json:"results"`
}

// WikiSearchResponse is the envelope returned by the wiki search endpoint.
type WikiSearchResponse struct {
	Count   int `json:"count"`
	Results any `json:"results"`
}

// --- Search operations ---
//
// All three operations use api-version 7.1, not a preview suffix, confirmed
// against Microsoft's REST API docs.

// SearchCode performs a full-text search across source code. project,
// repository, path, and branch are optional and each accepts a
// comma-separated list to search across several at once (omitted entirely,
// a search spans every project/repository in the organization); top
// optionally limits the number of results (default 50); skip pages past
// that many results. orderByField optionally sorts results (e.g. "filename"
// or "path"), descending when orderByDescending is set; includeFacets
// optionally adds faceted result counts (e.g. by project, repository, or
// path).
func (s *service) SearchCode(ctx context.Context, searchText, project, repository, path, branch string, top, skip int, orderByField string, orderByDescending, includeFacets bool) (*CodeSearchResponse, error) {
	body := newRequest(searchText, top, skip, map[string]string{
		"Project":    project,
		"Repository": repository,
		"Path":       path,
		"Branch":     branch,
	}, orderByField, orderByDescending, includeFacets)
	var out CodeSearchResponse
	if err := s.c.Search.PostJSONVersion(ctx, "/_apis/search/codesearchresults", body, &out, "7.1"); err != nil {
		return nil, err
	}
	return &out, nil
}

// SearchWorkItems performs a full-text search across work items. project,
// workItemType, state, assignedTo, and areaPath are optional and each
// accepts a comma-separated list to search across several at once (omitted
// entirely, a search spans every project in the organization); top
// optionally limits the number of results (default 50); skip pages past
// that many results. orderByField optionally sorts results (e.g.
// "system.id" or "system.changeddate"), descending when orderByDescending is
// set; includeFacets optionally adds faceted result counts.
func (s *service) SearchWorkItems(ctx context.Context, searchText, project, workItemType, state, assignedTo, areaPath string, top, skip int, orderByField string, orderByDescending, includeFacets bool) (*WorkItemSearchResponse, error) {
	body := newRequest(searchText, top, skip, map[string]string{
		"System.TeamProject":  project,
		"System.WorkItemType": workItemType,
		"System.State":        state,
		"System.AssignedTo":   assignedTo,
		"System.AreaPath":     areaPath,
	}, orderByField, orderByDescending, includeFacets)
	var out WorkItemSearchResponse
	if err := s.c.Search.PostJSONVersion(ctx, "/_apis/search/workitemsearchresults", body, &out, "7.1"); err != nil {
		return nil, err
	}
	return &out, nil
}

// SearchWiki performs a full-text search across wiki pages. project and wiki
// are optional and each accepts a comma-separated list to search across
// several at once (omitted entirely, a search spans every project/wiki in
// the organization); top optionally limits the number of results (default
// 50); skip pages past that many results. orderByField optionally sorts
// results (e.g. "path"), descending when orderByDescending is set;
// includeFacets optionally adds faceted result counts (e.g. by project or
// wiki).
func (s *service) SearchWiki(ctx context.Context, searchText, project, wiki string, top, skip int, orderByField string, orderByDescending, includeFacets bool) (*WikiSearchResponse, error) {
	body := newRequest(searchText, top, skip, map[string]string{
		"Project": project,
		"Wiki":    wiki,
	}, orderByField, orderByDescending, includeFacets)
	var out WikiSearchResponse
	if err := s.c.Search.PostJSONVersion(ctx, "/_apis/search/wikisearchresults", body, &out, "7.1"); err != nil {
		return nil, err
	}
	return &out, nil
}
