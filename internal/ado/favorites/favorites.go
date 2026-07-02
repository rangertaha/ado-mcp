// SPDX-License-Identifier: MIT

// Package favorites exposes the Azure DevOps Favorites service: listing,
// creating, and deleting a caller's favorites (e.g. saved queries,
// dashboards, work items).
//
// The Favorites API is organization-scoped only (there is no project-scoped
// variant — confirmed against a live organization: a project-scoped path
// 404s) and requires the "7.1-preview.1" api-version (7.1 without -preview
// is rejected). A favorite's own artifactScope field indicates whether it
// belongs to a project or the organization, not the request URL. Responses
// are decoded loosely (map[string]any) rather than into strict structs since
// this is a lightly documented API.
package favorites

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "favorites"

// apiVersion is required for the Favorites API; plain "7.1" is rejected.
const apiVersion = "7.1-preview.1"

// service wraps the Azure DevOps clients for Favorites operations.
type service struct {
	c *ado.Clients
}

// basePath is the organization-level favorites collection path.
const basePath = "/_apis/favorite/favorites"

// List returns the caller's favorites, optionally filtered by a
// comma-separated list of artifact types (e.g.
// "Microsoft.TeamFoundation.WorkItemTracking.WorkItemQuery" for a saved
// query, "Microsoft.TeamFoundation.Dashboards.Dashboard" for a dashboard).
func (s *service) List(ctx context.Context, artifactTypes string) ([]any, error) {
	q := url.Values{}
	if artifactTypes != "" {
		q.Set("artifactTypes", artifactTypes)
	}
	var out client.List[any]
	if err := s.c.Org.GetJSONVersion(ctx, basePath, q, &out, apiVersion); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// Create creates a favorite for the caller from a raw body, per the ADO
// favorite schema:
//
//	{"artifactId": ..., "artifactType": ..., "artifactName": ...,
//	 "artifactScope": {"type": "Project"|"Organization", "id": scopeId}}
func (s *service) Create(ctx context.Context, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := s.c.Org.PostJSONVersion(ctx, basePath, body, &out, apiVersion); err != nil {
		return nil, err
	}
	return out, nil
}

// Delete removes a favorite by its ID.
func (s *service) Delete(ctx context.Context, favoriteID string) error {
	path := fmt.Sprintf("%s/%s", basePath, url.PathEscape(favoriteID))
	_, err := s.c.Org.Do(ctx, client.Request{Method: http.MethodDelete, Path: path, APIVersion: apiVersion})
	return err
}
