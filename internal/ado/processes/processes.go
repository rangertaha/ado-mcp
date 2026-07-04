// SPDX-License-Identifier: MIT

// Package processes exposes the Azure DevOps Work Item Tracking process
// customization service: organization processes and their work item types,
// fields, states, and behaviors.
package processes

import (
	"context"
	"fmt"
	"net/url"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "processes"

// apiVersion is the API version required by the process customization write
// endpoints (create/delete process, add work item types, add fields, manage
// behaviors) -- confirmed as plain "7.1" (not a preview suffix) against
// Microsoft's REST API docs for Processes/Behaviors Create.
const apiVersion = "7.1"

// service wraps the Azure DevOps clients for process operations.
type service struct {
	c *ado.Clients
}

// --- Domain types ---

// Process is an organization work item tracking process.
type Process struct {
	TypeID              string `json:"typeId"`
	Name                string `json:"name"`
	ReferenceName       string `json:"referenceName,omitempty"`
	Description         string `json:"description,omitempty"`
	IsEnabled           bool   `json:"isEnabled,omitempty"`
	IsDefault           bool   `json:"isDefault,omitempty"`
	ParentProcessTypeID string `json:"parentProcessTypeId,omitempty"`
}

// ProcessWorkItemType is a work item type defined within a process.
type ProcessWorkItemType struct {
	ReferenceName string `json:"referenceName"`
	Name          string `json:"name"`
	Description   string `json:"description,omitempty"`
	Color         string `json:"color,omitempty"`
	Icon          string `json:"icon,omitempty"`
	IsDisabled    bool   `json:"isDisabled,omitempty"`
	Customization string `json:"customization,omitempty"`
}

// ProcessField is a field on a process work item type.
type ProcessField struct {
	ReferenceName string `json:"referenceName"`
	Name          string `json:"name"`
	Type          string `json:"type,omitempty"`
	Required      bool   `json:"required,omitempty"`
	ReadOnly      bool   `json:"readOnly,omitempty"`
}

// ProcessState is a workflow state of a process work item type.
type ProcessState struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Color         string `json:"color,omitempty"`
	StateCategory string `json:"stateCategory,omitempty"`
	Order         int    `json:"order,omitempty"`
}

// Behavior is a behavior defined within a process.
type Behavior struct {
	ReferenceName string `json:"referenceName"`
	Name          string `json:"name"`
	Description   string `json:"description,omitempty"`
	Rank          int    `json:"rank,omitempty"`
	Color         string `json:"color,omitempty"`
}

// --- Operations ---

// List returns the work item tracking processes in the organization.
func (s *service) List(ctx context.Context) ([]Process, error) {
	var out client.List[Process]
	if err := s.c.Org.GetJSON(ctx, "/_apis/work/processes", nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// Get returns a single process by its process type ID.
func (s *service) Get(ctx context.Context, processTypeID string) (*Process, error) {
	var out Process
	path := fmt.Sprintf("/_apis/work/processes/%s", url.PathEscape(processTypeID))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ListWorkItemTypes returns the work item types defined within a process,
// optionally expanding additional details (e.g. "states").
func (s *service) ListWorkItemTypes(ctx context.Context, processTypeID, expand string) ([]ProcessWorkItemType, error) {
	q := url.Values{}
	if expand != "" {
		q.Set("$expand", expand)
	}
	var out client.List[ProcessWorkItemType]
	path := fmt.Sprintf("/_apis/work/processes/%s/workitemtypes", url.PathEscape(processTypeID))
	if err := s.c.Org.GetJSON(ctx, path, q, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// ListFields returns the fields of a work item type within a process.
func (s *service) ListFields(ctx context.Context, processTypeID, witRefName string) ([]ProcessField, error) {
	var out client.List[ProcessField]
	path := fmt.Sprintf("/_apis/work/processes/%s/workItemTypes/%s/fields",
		url.PathEscape(processTypeID), url.PathEscape(witRefName))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// ListStates returns the workflow states of a work item type within a process.
func (s *service) ListStates(ctx context.Context, processTypeID, witRefName string) ([]ProcessState, error) {
	var out client.List[ProcessState]
	path := fmt.Sprintf("/_apis/work/processes/%s/workItemTypes/%s/states",
		url.PathEscape(processTypeID), url.PathEscape(witRefName))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// ListBehaviors returns the behaviors defined within a process.
func (s *service) ListBehaviors(ctx context.Context, processTypeID string) ([]Behavior, error) {
	var out client.List[Behavior]
	path := fmt.Sprintf("/_apis/work/processes/%s/behaviors", url.PathEscape(processTypeID))
	if err := s.c.Org.GetJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Value, nil
}

// Create creates a new inherited process from a parent process (e.g. Agile,
// Scrum, CMMI, Basic; obtain the parent's process type ID via List). extra
// carries any additional fields the caller wants merged into the request body.
func (s *service) Create(ctx context.Context, name, description, parentProcessTypeID string, extra map[string]any) (*Process, error) {
	body := map[string]any{
		"name":                name,
		"description":         description,
		"parentProcessTypeId": parentProcessTypeID,
	}
	for k, v := range extra {
		body[k] = v
	}
	var out Process
	if err := s.c.Org.PostJSONVersion(ctx, "/_apis/work/processes", body, &out, apiVersion); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete removes a process by its process type ID.
func (s *service) Delete(ctx context.Context, processTypeID string) error {
	path := fmt.Sprintf("/_apis/work/processes/%s", url.PathEscape(processTypeID))
	_, err := s.c.Org.Do(ctx, client.Request{
		Method:     "DELETE",
		Path:       path,
		APIVersion: apiVersion,
	})
	return err
}

// AddField adds a field to a work item type within a process. extra carries
// any additional fields the caller wants merged into the request body.
func (s *service) AddField(ctx context.Context, processID, witRefName, fieldRefName string, required bool, extra map[string]any) (*ProcessField, error) {
	body := map[string]any{
		"referenceName": fieldRefName,
		"required":      required,
	}
	for k, v := range extra {
		body[k] = v
	}
	var out ProcessField
	path := fmt.Sprintf("/_apis/work/processes/%s/workItemTypes/%s/fields",
		url.PathEscape(processID), url.PathEscape(witRefName))
	if err := s.c.Org.PostJSONVersion(ctx, path, body, &out, apiVersion); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddWorkItemType adds a new work item type to a process. description, color,
// icon, and inheritsFrom are only included in the request body when
// non-empty. extra carries any additional fields the caller wants merged in.
func (s *service) AddWorkItemType(ctx context.Context, processID, name, description, color, icon, inheritsFrom string, extra map[string]any) (*ProcessWorkItemType, error) {
	body := map[string]any{
		"name":       name,
		"isDisabled": false,
	}
	if description != "" {
		body["description"] = description
	}
	if color != "" {
		body["color"] = color
	}
	if icon != "" {
		body["icon"] = icon
	}
	if inheritsFrom != "" {
		body["inheritsFrom"] = inheritsFrom
	}
	for k, v := range extra {
		body[k] = v
	}
	var out ProcessWorkItemType
	path := fmt.Sprintf("/_apis/work/processes/%s/workItemTypes", url.PathEscape(processID))
	if err := s.c.Org.PostJSONVersion(ctx, path, body, &out, apiVersion); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateBehavior adds a behavior to a process. color is only included when
// non-empty; inheritsFrom, when non-empty, is sent as the parent behavior's
// ID in the "inherits" field. extra carries any additional fields the caller
// wants merged into the request body.
func (s *service) CreateBehavior(ctx context.Context, processID, name, color, inheritsFrom string, extra map[string]any) (*Behavior, error) {
	body := map[string]any{
		"name": name,
	}
	if color != "" {
		body["color"] = color
	}
	if inheritsFrom != "" {
		// The create request's "inherits" is the parent behavior's ID as a
		// plain string (e.g. "System.PortfolioBacklogBehavior") -- confirmed
		// against Microsoft's REST API docs. The nested
		// {"behaviorRefName": ...} object is the *response* shape
		// (ProcessBehaviorReference), not the request shape.
		body["inherits"] = inheritsFrom
	}
	for k, v := range extra {
		body[k] = v
	}
	var out Behavior
	path := fmt.Sprintf("/_apis/work/processes/%s/behaviors", url.PathEscape(processID))
	if err := s.c.Org.PostJSONVersion(ctx, path, body, &out, apiVersion); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteBehavior removes a behavior from a process.
func (s *service) DeleteBehavior(ctx context.Context, processID, behaviorRefName string) error {
	path := fmt.Sprintf("/_apis/work/processes/%s/behaviors/%s",
		url.PathEscape(processID), url.PathEscape(behaviorRefName))
	_, err := s.c.Org.Do(ctx, client.Request{
		Method:     "DELETE",
		Path:       path,
		APIVersion: apiVersion,
	})
	return err
}
