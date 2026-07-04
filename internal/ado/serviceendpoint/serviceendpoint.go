// SPDX-License-Identifier: MIT

// Package serviceendpoint exposes Azure DevOps service endpoints (service
// connections): listing, getting, creating, updating, and deleting them,
// plus the available endpoint types.
package serviceendpoint

import (
	"context"
	"fmt"
	"net/url"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name for the service endpoint area.
const Name = "serviceendpoint"

// service holds the Azure DevOps host clients used by this area.
type service struct{ c *ado.Clients }

// ServiceEndpoint represents an Azure DevOps service endpoint (service
// connection) used by pipelines and other features to authenticate to
// external services.
type ServiceEndpoint struct {
	ID          string `json:"id"`
	Name        string `json:"name,omitempty"`
	Type        string `json:"type,omitempty"`
	URL         string `json:"url,omitempty"`
	Description string `json:"description,omitempty"`
	IsShared    bool   `json:"isShared,omitempty"`
	IsReady     bool   `json:"isReady,omitempty"`
}

// ServiceEndpointType describes a kind of service endpoint that can be created.
type ServiceEndpointType struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	Description string `json:"description,omitempty"`
}

// ListEndpoints returns the service endpoints defined in the given project,
// optionally filtered by endpoint type or authorization scheme, and
// optionally including failed endpoints or extended details.
func (s *service) ListEndpoints(ctx context.Context, project, endpointType, authSchemes string, includeFailed, includeDetails bool) ([]ServiceEndpoint, error) {
	q := url.Values{}
	if endpointType != "" {
		q.Set("type", endpointType)
	}
	if authSchemes != "" {
		q.Set("authSchemes", authSchemes)
	}
	if includeFailed {
		q.Set("includeFailed", "true")
	}
	if includeDetails {
		q.Set("includeDetails", "true")
	}
	var out client.List[ServiceEndpoint]
	path := fmt.Sprintf("/%s/_apis/serviceendpoint/endpoints", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetEndpoint returns a single service endpoint by its ID within a project.
func (s *service) GetEndpoint(ctx context.Context, project, endpointID string) (*ServiceEndpoint, error) {
	var out ServiceEndpoint
	path := fmt.Sprintf("/%s/_apis/serviceendpoint/endpoints/%s", url.PathEscape(project), url.PathEscape(endpointID))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateEndpoint creates a service endpoint from a raw body. The body must
// include serviceEndpointProjectReferences for the target project, per Azure
// DevOps' documented schema. Unlike Get/ListEndpoints, the real "Endpoints -
// Create" endpoint is organization-scoped with no project path segment --
// confirmed against Microsoft's REST API docs, whose URI Parameters table
// lists only organization/api-version.
func (s *service) CreateEndpoint(ctx context.Context, body map[string]any) (*ServiceEndpoint, error) {
	var out ServiceEndpoint
	if err := s.c.Org.PostJSON(ctx, "/_apis/serviceendpoint/endpoints", nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateEndpoint updates an existing service endpoint from a raw body. Like
// CreateEndpoint, the real "Endpoints - Update Service Endpoint" endpoint is
// organization-scoped with no project path segment -- confirmed against
// Microsoft's REST API docs.
func (s *service) UpdateEndpoint(ctx context.Context, endpointID string, body map[string]any) (*ServiceEndpoint, error) {
	var out ServiceEndpoint
	path := fmt.Sprintf("/_apis/serviceendpoint/endpoints/%s", url.PathEscape(endpointID))
	if err := s.c.Org.PutJSON(ctx, path, nil, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteEndpoint deletes a service endpoint, removing it from the projects
// identified by the given comma-separated project IDs.
func (s *service) DeleteEndpoint(ctx context.Context, endpointID, projectIDs string) error {
	q := url.Values{}
	q.Set("projectIds", projectIDs)
	path := fmt.Sprintf("/_apis/serviceendpoint/endpoints/%s", url.PathEscape(endpointID))
	return s.c.Org.Delete(ctx, path, q, nil)
}

// ListTypes returns the available service endpoint types.
func (s *service) ListTypes(ctx context.Context) ([]ServiceEndpointType, error) {
	var out client.List[ServiceEndpointType]
	if err := s.c.Org.GetJSON(ctx, "/_apis/serviceendpoint/types", nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}
