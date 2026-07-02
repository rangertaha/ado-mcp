// SPDX-License-Identifier: MIT

package processes

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/server"
)

// Register wires the processes tools into the MCP server.
func Register(s *server.Server, c *ado.Clients) {
	s.NoteToolset(Name)
	svc := &service{c: c}

	server.Register(s, server.ToolDef{
		Name:        "processes_list",
		Title:       "List processes",
		Description: "List the work item tracking processes in the organization.",
	}, svc.list)

	server.Register(s, server.ToolDef{
		Name:        "processes_get",
		Title:       "Get process",
		Description: "Get a single process by its process type ID.",
	}, svc.get)

	server.Register(s, server.ToolDef{
		Name:        "processes_list_work_item_types",
		Title:       "List work item types",
		Description: "List the work item types defined within a process, optionally expanding additional details (e.g. states).",
	}, svc.listWorkItemTypes)

	server.Register(s, server.ToolDef{
		Name:        "processes_list_fields",
		Title:       "List fields",
		Description: "List the fields of a work item type within a process.",
	}, svc.listFields)

	server.Register(s, server.ToolDef{
		Name:        "processes_list_states",
		Title:       "List states",
		Description: "List the workflow states of a work item type within a process.",
	}, svc.listStates)

	server.Register(s, server.ToolDef{
		Name:        "processes_list_behaviors",
		Title:       "List behaviors",
		Description: "List the behaviors defined within a process.",
	}, svc.listBehaviors)

	server.Register(s, server.ToolDef{
		Name:        "processes_create",
		Title:       "Create process",
		Description: "Create a new inherited process from a parent process (e.g. Agile, Scrum, CMMI, Basic).",
		Write:       true,
	}, svc.create)

	server.Register(s, server.ToolDef{
		Name:        "processes_delete",
		Title:       "Delete process",
		Description: "Delete a process by its process type ID.",
		Write:       true,
		Destructive: true,
		Idempotent:  true,
	}, svc.delete)

	server.Register(s, server.ToolDef{
		Name:        "processes_add_field",
		Title:       "Add field",
		Description: "Add a field to a work item type within a process.",
		Write:       true,
	}, svc.addField)

	server.Register(s, server.ToolDef{
		Name:        "processes_add_work_item_type",
		Title:       "Add work item type",
		Description: "Add a new work item type to a process.",
		Write:       true,
	}, svc.addWorkItemType)

	server.Register(s, server.ToolDef{
		Name:        "processes_create_behavior",
		Title:       "Create behavior",
		Description: "Add a behavior to a process.",
		Write:       true,
	}, svc.createBehavior)

	server.Register(s, server.ToolDef{
		Name:        "processes_delete_behavior",
		Title:       "Delete behavior",
		Description: "Remove a behavior from a process.",
		Write:       true,
		Destructive: true,
		Idempotent:  true,
	}, svc.deleteBehavior)
}

// ListInput takes no arguments.
type ListInput struct{}

func (s *service) list(ctx context.Context, _ *mcp.CallToolRequest, _ ListInput) (*mcp.CallToolResult, server.ListResult[Process], error) {
	out, err := s.List(ctx)
	return nil, server.List(out), err
}

// GetInput identifies a single process.
type GetInput struct {
	ProcessTypeID string `json:"processTypeId" jsonschema:"the process type ID"`
}

func (s *service) get(ctx context.Context, _ *mcp.CallToolRequest, in GetInput) (*mcp.CallToolResult, *Process, error) {
	out, err := s.Get(ctx, in.ProcessTypeID)
	return nil, out, err
}

// ListWorkItemTypesInput identifies the process whose work item types are listed.
type ListWorkItemTypesInput struct {
	ProcessTypeID string `json:"processTypeId" jsonschema:"the process type ID"`
	Expand        string `json:"expand,omitempty" jsonschema:"additional details to expand, e.g. states (optional)"`
}

func (s *service) listWorkItemTypes(ctx context.Context, _ *mcp.CallToolRequest, in ListWorkItemTypesInput) (*mcp.CallToolResult, server.ListResult[ProcessWorkItemType], error) {
	out, err := s.ListWorkItemTypes(ctx, in.ProcessTypeID, in.Expand)
	return nil, server.List(out), err
}

// ListFieldsInput identifies the work item type whose fields are listed.
type ListFieldsInput struct {
	ProcessTypeID string `json:"processTypeId" jsonschema:"the process type ID"`
	WitRefName    string `json:"witRefName" jsonschema:"the work item type reference name"`
}

func (s *service) listFields(ctx context.Context, _ *mcp.CallToolRequest, in ListFieldsInput) (*mcp.CallToolResult, server.ListResult[ProcessField], error) {
	out, err := s.ListFields(ctx, in.ProcessTypeID, in.WitRefName)
	return nil, server.List(out), err
}

// ListStatesInput identifies the work item type whose states are listed.
type ListStatesInput struct {
	ProcessTypeID string `json:"processTypeId" jsonschema:"the process type ID"`
	WitRefName    string `json:"witRefName" jsonschema:"the work item type reference name"`
}

func (s *service) listStates(ctx context.Context, _ *mcp.CallToolRequest, in ListStatesInput) (*mcp.CallToolResult, server.ListResult[ProcessState], error) {
	out, err := s.ListStates(ctx, in.ProcessTypeID, in.WitRefName)
	return nil, server.List(out), err
}

// ListBehaviorsInput identifies the process whose behaviors are listed.
type ListBehaviorsInput struct {
	ProcessTypeID string `json:"processTypeId" jsonschema:"the process type ID"`
}

func (s *service) listBehaviors(ctx context.Context, _ *mcp.CallToolRequest, in ListBehaviorsInput) (*mcp.CallToolResult, server.ListResult[Behavior], error) {
	out, err := s.ListBehaviors(ctx, in.ProcessTypeID)
	return nil, server.List(out), err
}

// CreateInput describes a new inherited process.
type CreateInput struct {
	Name                string         `json:"name" jsonschema:"the process name"`
	Description         string         `json:"description,omitempty" jsonschema:"the process description (optional)"`
	ParentProcessTypeID string         `json:"parentProcessTypeId" jsonschema:"the process type ID to inherit from (e.g. Agile, Scrum, CMMI, or Basic's ID; see processes_list)"`
	Extra               map[string]any `json:"extra,omitempty" jsonschema:"additional fields to merge into the request body (optional)"`
}

func (s *service) create(ctx context.Context, _ *mcp.CallToolRequest, in CreateInput) (*mcp.CallToolResult, *Process, error) {
	out, err := s.Create(ctx, in.Name, in.Description, in.ParentProcessTypeID, in.Extra)
	return nil, out, err
}

// DeleteInput identifies the process to delete.
type DeleteInput struct {
	ProcessTypeID string `json:"processTypeId" jsonschema:"the process type ID"`
}

func (s *service) delete(ctx context.Context, _ *mcp.CallToolRequest, in DeleteInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.Delete(ctx, in.ProcessTypeID); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}

// AddFieldInput identifies the field to add to a work item type within a process.
type AddFieldInput struct {
	ProcessID    string         `json:"processId" jsonschema:"the process ID"`
	WitRefName   string         `json:"witRefName" jsonschema:"the work item type reference name"`
	FieldRefName string         `json:"fieldRefName" jsonschema:"the field reference name"`
	Required     bool           `json:"required,omitempty" jsonschema:"whether the field is required (optional, default false)"`
	Extra        map[string]any `json:"extra,omitempty" jsonschema:"additional fields to merge into the request body (optional)"`
}

func (s *service) addField(ctx context.Context, _ *mcp.CallToolRequest, in AddFieldInput) (*mcp.CallToolResult, *ProcessField, error) {
	out, err := s.AddField(ctx, in.ProcessID, in.WitRefName, in.FieldRefName, in.Required, in.Extra)
	return nil, out, err
}

// AddWorkItemTypeInput describes a new work item type to add to a process.
type AddWorkItemTypeInput struct {
	ProcessID    string         `json:"processId" jsonschema:"the process ID"`
	Name         string         `json:"name" jsonschema:"the work item type name"`
	Description  string         `json:"description,omitempty" jsonschema:"the work item type description (optional)"`
	Color        string         `json:"color,omitempty" jsonschema:"the work item type color, as a hex string without the leading '#' (optional)"`
	Icon         string         `json:"icon,omitempty" jsonschema:"the work item type icon identifier (optional)"`
	InheritsFrom string         `json:"inheritsFrom,omitempty" jsonschema:"the reference name of the work item type this one inherits from (optional)"`
	Extra        map[string]any `json:"extra,omitempty" jsonschema:"additional fields to merge into the request body (optional)"`
}

func (s *service) addWorkItemType(ctx context.Context, _ *mcp.CallToolRequest, in AddWorkItemTypeInput) (*mcp.CallToolResult, *ProcessWorkItemType, error) {
	out, err := s.AddWorkItemType(ctx, in.ProcessID, in.Name, in.Description, in.Color, in.Icon, in.InheritsFrom, in.Extra)
	return nil, out, err
}

// CreateBehaviorInput describes a new behavior to add to a process.
type CreateBehaviorInput struct {
	ProcessID    string         `json:"processId" jsonschema:"the process ID"`
	Name         string         `json:"name" jsonschema:"the behavior name"`
	Color        string         `json:"color,omitempty" jsonschema:"the behavior color, as a hex string without the leading '#' (optional)"`
	InheritsFrom string         `json:"inheritsFrom,omitempty" jsonschema:"the reference name of the behavior this one inherits from (optional)"`
	Extra        map[string]any `json:"extra,omitempty" jsonschema:"additional fields to merge into the request body (optional)"`
}

func (s *service) createBehavior(ctx context.Context, _ *mcp.CallToolRequest, in CreateBehaviorInput) (*mcp.CallToolResult, *Behavior, error) {
	out, err := s.CreateBehavior(ctx, in.ProcessID, in.Name, in.Color, in.InheritsFrom, in.Extra)
	return nil, out, err
}

// DeleteBehaviorInput identifies the behavior to remove from a process.
type DeleteBehaviorInput struct {
	ProcessID       string `json:"processId" jsonschema:"the process ID"`
	BehaviorRefName string `json:"behaviorRefName" jsonschema:"the behavior reference name"`
}

func (s *service) deleteBehavior(ctx context.Context, _ *mcp.CallToolRequest, in DeleteBehaviorInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := s.DeleteBehavior(ctx, in.ProcessID, in.BehaviorRefName); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}
