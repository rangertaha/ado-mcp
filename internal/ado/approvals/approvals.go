// SPDX-License-Identifier: MIT

// Package approvals exposes Azure DevOps pipeline run approvals and checks:
// retrieving approvals, listing check configurations for protected resources,
// and approving or rejecting pending approvals.
package approvals

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "approvals"

// checksAPIVersion is the preview API version required by the check
// configuration endpoints (confirmed against Microsoft's REST API docs).
// approvalsAPIVersion is the plain (non-preview) version required by the
// plain approvals endpoints (Get/Update) -- these were previously sharing
// checksAPIVersion, which sent the wrong api-version to Get/Update.
const (
	checksAPIVersion    = "7.1-preview.1"
	approvalsAPIVersion = "7.1"
)

// service wraps the Azure DevOps clients for approvals operations.
type service struct {
	c *ado.Clients
}

// --- Domain types ---

// Approval is a pipeline run approval, including its current status and the
// approval steps.
type Approval struct {
	ID                   string `json:"id"`
	Status               string `json:"status,omitempty"`
	Steps                any    `json:"steps,omitempty"`
	BlockedApprovers     any    `json:"blockedApprovers,omitempty"`
	Instructions         string `json:"instructions,omitempty"`
	MinRequiredApprovers int    `json:"minRequiredApprovers,omitempty"`
}

// CheckConfiguration is a check configured on a protected resource (such as a
// service connection, environment, or variable group).
type CheckConfiguration struct {
	ID       int `json:"id"`
	Type     any `json:"type,omitempty"`
	Resource any `json:"resource,omitempty"`
	Settings any `json:"settings,omitempty"`
}

// approvalUpdate is one element of the array body sent to update approvals.
type approvalUpdate struct {
	ApprovalID string `json:"approvalId"`
	Status     string `json:"status"`
	Comment    string `json:"comment,omitempty"`
}

// --- Approvals operations ---

// Get retrieves a single approval by its identifier.
func (s *service) Get(ctx context.Context, project, approvalID string) (*Approval, error) {
	path := fmt.Sprintf("/%s/_apis/pipelines/approvals/%s",
		url.PathEscape(project), url.PathEscape(approvalID))
	var out Approval
	if err := s.c.Org.GetJSONVersion(ctx, path, nil, &out, approvalsAPIVersion); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListCheckConfigurations lists the check configurations defined on the
// protected resource identified by resourceType and resourceID.
func (s *service) ListCheckConfigurations(ctx context.Context, project, resourceType, resourceID string) ([]CheckConfiguration, error) {
	path := fmt.Sprintf("/%s/_apis/pipelines/checks/configurations", url.PathEscape(project))
	q := url.Values{}
	q.Set("resourceType", resourceType)
	q.Set("resourceId", resourceID)
	var out client.List[CheckConfiguration]
	if err := s.c.Org.GetJSONVersion(ctx, path, q, &out, checksAPIVersion); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// Update approves or rejects a pending approval. status must be "approved" or
// "rejected"; comment is optional. It returns the updated approval records.
func (s *service) Update(ctx context.Context, project, approvalID, status, comment string) ([]any, error) {
	path := fmt.Sprintf("/%s/_apis/pipelines/approvals", url.PathEscape(project))
	body := []approvalUpdate{{ApprovalID: approvalID, Status: status, Comment: comment}}
	var out client.List[any]
	if _, err := s.c.Org.Do(ctx, client.Request{
		Method:     "PATCH",
		Path:       path,
		Body:       body,
		APIVersion: approvalsAPIVersion,
		Out:        &out,
	}); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// GetCheckConfiguration retrieves a single check configuration by its ID.
func (s *service) GetCheckConfiguration(ctx context.Context, project string, checkConfigurationID int) (*CheckConfiguration, error) {
	path := fmt.Sprintf("/%s/_apis/pipelines/checks/configurations/%s",
		url.PathEscape(project), url.PathEscape(strconv.Itoa(checkConfigurationID)))
	var out CheckConfiguration
	if err := s.c.Org.GetJSONVersion(ctx, path, nil, &out, checksAPIVersion); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateCheckConfiguration creates a check configuration on a protected
// resource from a raw body (type, settings, resource, timeout, etc., per
// Azure DevOps's documented schema for each check type).
func (s *service) CreateCheckConfiguration(ctx context.Context, project string, body map[string]any) (*CheckConfiguration, error) {
	path := fmt.Sprintf("/%s/_apis/pipelines/checks/configurations", url.PathEscape(project))
	var out CheckConfiguration
	if err := s.c.Org.PostJSONVersion(ctx, path, body, &out, checksAPIVersion); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateCheckConfiguration updates a check configuration from a raw body.
func (s *service) UpdateCheckConfiguration(ctx context.Context, project string, checkConfigurationID int, body map[string]any) (*CheckConfiguration, error) {
	path := fmt.Sprintf("/%s/_apis/pipelines/checks/configurations/%s",
		url.PathEscape(project), url.PathEscape(strconv.Itoa(checkConfigurationID)))
	var out CheckConfiguration
	if _, err := s.c.Org.Do(ctx, client.Request{
		Method:     "PATCH",
		Path:       path,
		Body:       body,
		APIVersion: checksAPIVersion,
		Out:        &out,
	}); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteCheckConfiguration deletes a check configuration.
func (s *service) DeleteCheckConfiguration(ctx context.Context, project string, checkConfigurationID int) error {
	path := fmt.Sprintf("/%s/_apis/pipelines/checks/configurations/%s",
		url.PathEscape(project), url.PathEscape(strconv.Itoa(checkConfigurationID)))
	_, err := s.c.Org.Do(ctx, client.Request{
		Method:     "DELETE",
		Path:       path,
		APIVersion: checksAPIVersion,
	})
	return err
}
