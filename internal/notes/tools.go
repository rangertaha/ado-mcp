// SPDX-License-Identifier: MIT

package notes

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/server"
	"github.com/rangertaha/ado-mcp/internal/sevenpace"
)

// Name is the toolset name used for enable/disable filtering.
const Name = "notes"

// today returns the current date as YYYY-MM-DD.
func today() string { return time.Now().Format("2006-01-02") }

// RegisterTools adds the notes toolset, backed by the SQLite store. It is a
// no-op when store is nil (database unavailable). sp is optional: when
// non-nil, the notes_push_sevenpace/notes_pull_sevenpace sync tools are also
// registered (see sevenpace_sync.go).
func RegisterTools(s *server.Server, store *Store, sp *sevenpace.Client) {
	if store == nil {
		return
	}
	s.NoteToolset(Name)
	h := &handlers{store: store}

	server.Register(s, server.ToolDef{
		Name:        "notes_add",
		Title:       "Add note",
		Description: "Record a new note: a session or event against a project, environment, service, version, repo, branch, and/or users, with a summary, optional body, and an optional start/stop time range. Date defaults to today.",
		Write:       true,
	}, h.add)

	server.Register(s, server.ToolDef{
		Name:        "notes_list",
		Title:       "List notes",
		Description: "List notes, newest first. Filter by an exact date or date range, by project/env/service/version/repo/branch/user, and/or by a free-text search over summary and body.",
	}, h.list)

	server.Register(s, server.ToolDef{
		Name:        "notes_get",
		Title:       "Get note",
		Description: "Get a single note by ID.",
	}, h.get)

	server.Register(s, server.ToolDef{
		Name:        "notes_update",
		Title:       "Update note",
		Description: "Update fields of a note. Omitted fields are left unchanged.",
		Write:       true,
		Idempotent:  true,
	}, h.update)

	server.Register(s, server.ToolDef{
		Name:        "notes_delete",
		Title:       "Delete note",
		Description: "Delete a note by ID.",
		Write:       true,
		Destructive: true,
		Idempotent:  true,
	}, h.delete)

	server.Register(s, server.ToolDef{
		Name:        "notes_summary",
		Title:       "Summarize notes",
		Description: "Aggregate notes over a date (or date range): total notes and minutes/hours (from notes with both start and stop set), plus per-day and per-project breakdowns.",
	}, h.summary)

	server.Register(s, server.ToolDef{
		Name:        "notes_list_values",
		Title:       "List distinct field values",
		Description: "List the distinct values already used for one field (project, env, service, version, repo, branch, or users) across all notes, sorted alphabetically. Useful for suggesting existing values instead of asking cold.",
	}, h.listValues)

	server.Register(s, server.ToolDef{
		Name:        "notes_get_config",
		Title:       "Get notes config value",
		Description: "Get a stored notes config value by key (e.g. a remembered default like \"default_project\"). Returns an empty value if unset.",
	}, h.getConfig)

	server.Register(s, server.ToolDef{
		Name:        "notes_set_config",
		Title:       "Set notes config value",
		Description: "Set (creating or overwriting) a notes config key/value pair, e.g. to remember a default project or service for future notes.",
		Write:       true,
		Idempotent:  true,
	}, h.setConfig)

	server.Register(s, server.ToolDef{
		Name:        "notes_list_config",
		Title:       "List notes config",
		Description: "List every stored notes config key/value pair.",
	}, h.listConfig)

	registerSevenPaceSync(s, h, sp)
}

type handlers struct {
	store *Store
	sp    *sevenpace.Client
}

// --- Inputs ---

// AddInput records a new note.
type AddInput struct {
	Summary string `json:"summary" jsonschema:"short summary of the session or event"`
	Date    string `json:"date,omitempty" jsonschema:"date YYYY-MM-DD (defaults to today)"`
	Start   string `json:"start,omitempty" jsonschema:"session start time, RFC3339 (e.g. 2026-01-01T09:00:00Z) (optional)"`
	Stop    string `json:"stop,omitempty" jsonschema:"session stop time, RFC3339 (optional)"`
	Body    string `json:"body,omitempty" jsonschema:"full note body, e.g. Markdown (optional)"`
	Project string `json:"project,omitempty" jsonschema:"project (optional)"`
	Env     string `json:"env,omitempty" jsonschema:"environment, e.g. staging or production (optional)"`
	Service string `json:"service,omitempty" jsonschema:"service or component name (optional)"`
	Version string `json:"version,omitempty" jsonschema:"version or build identifier (optional)"`
	Repo    string `json:"repo,omitempty" jsonschema:"source repository (optional)"`
	Branch  string `json:"branch,omitempty" jsonschema:"branch name (optional)"`
	Users   string `json:"users,omitempty" jsonschema:"comma-separated list of users involved (optional)"`
}

// ListInput filters notes.
type ListInput struct {
	Date    string `json:"date,omitempty" jsonschema:"exact date YYYY-MM-DD"`
	From    string `json:"from,omitempty" jsonschema:"inclusive start date YYYY-MM-DD"`
	To      string `json:"to,omitempty" jsonschema:"inclusive end date YYYY-MM-DD"`
	Project string `json:"project,omitempty" jsonschema:"exact project match (optional)"`
	Env     string `json:"env,omitempty" jsonschema:"exact environment match (optional)"`
	Service string `json:"service,omitempty" jsonschema:"exact service match (optional)"`
	Version string `json:"version,omitempty" jsonschema:"exact version match (optional)"`
	Repo    string `json:"repo,omitempty" jsonschema:"exact repo match (optional)"`
	Branch  string `json:"branch,omitempty" jsonschema:"exact branch match (optional)"`
	User    string `json:"user,omitempty" jsonschema:"restrict to notes whose users list contains this identity (optional)"`
	Search  string `json:"search,omitempty" jsonschema:"free-text substring match over summary and body (optional)"`
	Limit   int    `json:"limit,omitempty" jsonschema:"maximum notes (default 200)"`
}

// IDInput identifies a note.
type IDInput struct {
	ID uint `json:"id" jsonschema:"note ID"`
}

// SummaryInput scopes a notes summary.
type SummaryInput struct {
	Date string `json:"date,omitempty" jsonschema:"exact date YYYY-MM-DD"`
	From string `json:"from,omitempty" jsonschema:"inclusive start date YYYY-MM-DD"`
	To   string `json:"to,omitempty" jsonschema:"inclusive end date YYYY-MM-DD"`
}

// UpdateInput changes fields of a note. Pointer fields are applied only when
// provided, so callers can update a single field without clearing others.
type UpdateInput struct {
	ID      uint    `json:"id" jsonschema:"note ID"`
	Summary *string `json:"summary,omitempty" jsonschema:"new summary"`
	Date    *string `json:"date,omitempty" jsonschema:"new date YYYY-MM-DD"`
	Start   *string `json:"start,omitempty" jsonschema:"new start time, RFC3339"`
	Stop    *string `json:"stop,omitempty" jsonschema:"new stop time, RFC3339"`
	Body    *string `json:"body,omitempty" jsonschema:"new body"`
	Project *string `json:"project,omitempty" jsonschema:"new project"`
	Env     *string `json:"env,omitempty" jsonschema:"new environment"`
	Service *string `json:"service,omitempty" jsonschema:"new service"`
	Version *string `json:"version,omitempty" jsonschema:"new version"`
	Repo    *string `json:"repo,omitempty" jsonschema:"new repo"`
	Branch  *string `json:"branch,omitempty" jsonschema:"new branch"`
	Users   *string `json:"users,omitempty" jsonschema:"new comma-separated users list"`
}

// ListValuesInput selects which field's distinct values to list.
type ListValuesInput struct {
	Field string `json:"field" jsonschema:"one of: project, env, service, version, repo, branch, users"`
}

// ConfigKeyInput identifies a config key.
type ConfigKeyInput struct {
	Key string `json:"key" jsonschema:"config key"`
}

// SetConfigInput sets a config key/value pair.
type SetConfigInput struct {
	Key   string `json:"key" jsonschema:"config key, e.g. default_project"`
	Value string `json:"value" jsonschema:"config value"`
}

// ConfigValueOutput wraps a single config value.
type ConfigValueOutput struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// --- Handlers ---

// parseTime parses an RFC3339 timestamp, returning nil for an empty string.
func parseTime(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (h *handlers) add(_ context.Context, _ *mcp.CallToolRequest, in AddInput) (*mcp.CallToolResult, *Note, error) {
	date := in.Date
	if date == "" {
		date = today()
	}
	start, err := parseTime(in.Start)
	if err != nil {
		return nil, nil, err
	}
	stop, err := parseTime(in.Stop)
	if err != nil {
		return nil, nil, err
	}
	out, err := h.store.Add(&Note{
		Date:    date,
		Start:   start,
		Stop:    stop,
		Summary: in.Summary,
		Body:    in.Body,
		Project: in.Project,
		Env:     in.Env,
		Service: in.Service,
		Version: in.Version,
		Repo:    in.Repo,
		Branch:  in.Branch,
		Users:   in.Users,
	})
	return nil, out, err
}

func (h *handlers) list(_ context.Context, _ *mcp.CallToolRequest, in ListInput) (*mcp.CallToolResult, server.ListResult[Note], error) {
	out, err := h.store.List(ListFilter(in))
	return nil, server.List(out), err
}

func (h *handlers) get(_ context.Context, _ *mcp.CallToolRequest, in IDInput) (*mcp.CallToolResult, *Note, error) {
	out, err := h.store.Get(in.ID)
	return nil, out, err
}

func (h *handlers) update(_ context.Context, _ *mcp.CallToolRequest, in UpdateInput) (*mcp.CallToolResult, *Note, error) {
	changes := map[string]any{}
	if in.Summary != nil {
		changes["summary"] = *in.Summary
	}
	if in.Date != nil {
		changes["date"] = *in.Date
	}
	if in.Start != nil {
		t, err := parseTime(*in.Start)
		if err != nil {
			return nil, nil, err
		}
		changes["start"] = t
	}
	if in.Stop != nil {
		t, err := parseTime(*in.Stop)
		if err != nil {
			return nil, nil, err
		}
		changes["stop"] = t
	}
	if in.Body != nil {
		changes["body"] = *in.Body
	}
	if in.Project != nil {
		changes["project"] = *in.Project
	}
	if in.Env != nil {
		changes["env"] = *in.Env
	}
	if in.Service != nil {
		changes["service"] = *in.Service
	}
	if in.Version != nil {
		changes["version"] = *in.Version
	}
	if in.Repo != nil {
		changes["repo"] = *in.Repo
	}
	if in.Branch != nil {
		changes["branch"] = *in.Branch
	}
	if in.Users != nil {
		changes["users"] = *in.Users
	}
	out, err := h.store.Update(in.ID, changes)
	return nil, out, err
}

func (h *handlers) delete(_ context.Context, _ *mcp.CallToolRequest, in IDInput) (*mcp.CallToolResult, *struct{}, error) {
	if err := h.store.Delete(in.ID); err != nil {
		return nil, nil, err
	}
	return nil, &struct{}{}, nil
}

func (h *handlers) summary(_ context.Context, _ *mcp.CallToolRequest, in SummaryInput) (*mcp.CallToolResult, *Summary, error) {
	out, err := h.store.Summarize(ListFilter{Date: in.Date, From: in.From, To: in.To})
	return nil, out, err
}

func (h *handlers) listValues(_ context.Context, _ *mcp.CallToolRequest, in ListValuesInput) (*mcp.CallToolResult, server.ListResult[string], error) {
	out, err := h.store.ListValues(in.Field)
	return nil, server.List(out), err
}

func (h *handlers) getConfig(_ context.Context, _ *mcp.CallToolRequest, in ConfigKeyInput) (*mcp.CallToolResult, *ConfigValueOutput, error) {
	v, err := h.store.GetConfig(in.Key)
	if err != nil {
		return nil, nil, err
	}
	return nil, &ConfigValueOutput{Key: in.Key, Value: v}, nil
}

func (h *handlers) setConfig(_ context.Context, _ *mcp.CallToolRequest, in SetConfigInput) (*mcp.CallToolResult, *ConfigValueOutput, error) {
	if err := h.store.SetConfig(in.Key, in.Value); err != nil {
		return nil, nil, err
	}
	return nil, &ConfigValueOutput{Key: in.Key, Value: in.Value}, nil
}

func (h *handlers) listConfig(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, server.ListResult[Config], error) {
	out, err := h.store.ListConfig()
	return nil, server.List(out), err
}
