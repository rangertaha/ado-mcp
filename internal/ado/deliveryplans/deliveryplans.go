// SPDX-License-Identifier: MIT

// Package deliveryplans exposes the Azure DevOps Delivery Plans service:
// cross-team epic/roadmap timeline plans defined at the project level. It
// operates on the primary organization host.
//
// Scope note: only listing plan summaries and fetching a single plan's
// metadata are implemented. The endpoint that returns the fully rendered
// plan data/timeline (the epics-across-teams grid content) is deliberately
// left out, since its exact response shape is not well documented publicly
// and guessing at it risks shipping a broken tool.
package deliveryplans

import (
	"context"
	"fmt"
	"net/url"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "deliveryplans"

// service wraps the Azure DevOps clients for Delivery Plans operations.
type service struct {
	c *ado.Clients
}

// --- Domain types ---

// Plan is a summary of a delivery plan as returned by the list endpoint.
type Plan struct {
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type,omitempty"`
	URL         string `json:"url,omitempty"`
}

// --- Delivery Plans operations ---

// ListPlans lists the delivery plans defined in a project.
//
// The real endpoint's response is a {"count":...,"value":[...]} envelope
// (confirmed live against the real plans endpoint, which contradicts the
// docs' plain-array example response).
func (s *service) ListPlans(ctx context.Context, project string) ([]Plan, error) {
	var out client.List[Plan]
	path := fmt.Sprintf("/%s/_apis/work/plans", url.PathEscape(project))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetPlan returns a single delivery plan's metadata by ID. The response
// schema has several optional fields that aren't worth hardcoding, so it is
// returned as a loosely-typed map.
func (s *service) GetPlan(ctx context.Context, project, id string) (map[string]any, error) {
	var out map[string]any
	path := fmt.Sprintf("/%s/_apis/work/plans/%s", url.PathEscape(project), url.PathEscape(id))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
