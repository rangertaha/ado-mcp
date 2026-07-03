// SPDX-License-Identifier: MIT

package notes

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rangertaha/ado-mcp/internal/server"
	"github.com/rangertaha/ado-mcp/internal/sevenpace"
)

// registerSevenPaceSync adds the notes<->7pace sync tools when sp is
// configured. It is a no-op when sp is nil (7pace not configured).
func registerSevenPaceSync(s *server.Server, h *handlers, sp *sevenpace.Client) {
	if sp == nil {
		return
	}
	h.sp = sp

	server.Register(s, server.ToolDef{
		Name:        "notes_push_sevenpace",
		Title:       "Push note to 7pace",
		Description: "Send a note's date/start/stop/summary (only -- not body, project, or other fields) to 7pace as a new worklog. The note must have both start and stop set. Uses the same best-effort write integration as sevenpace_create_worklog.",
		Write:       true,
	}, h.pushSevenPace)

	server.Register(s, server.ToolDef{
		Name:        "notes_pull_sevenpace",
		Title:       "Pull worklogs from 7pace",
		Description: "Fetch 7pace worklogs (optionally filtered with an OData $filter) and create one note per worklog (date/start/stop/summary). Field names read from 7pace are best-effort: the Reporting API's worklog schema documents Timestamp/Length/User/ActivityType fields but not a comment field explicitly, so several candidate names are tried.",
		Write:       true,
	}, h.pullSevenPace)
}

// PushSevenPaceInput identifies a note to push to 7pace.
type PushSevenPaceInput struct {
	ID         uint `json:"id" jsonschema:"note ID to push"`
	WorkItemID int  `json:"workItemId,omitempty" jsonschema:"linked Azure DevOps work item ID (optional; some 7pace configurations require one)"`
}

// PushSevenPaceOutput reports the result of pushing a note to 7pace.
type PushSevenPaceOutput struct {
	NoteID  uint             `json:"noteId"`
	WorkLog sevenpace.Record `json:"workLog" jsonschema:"the created 7pace worklog record"`
}

func (h *handlers) pushSevenPace(ctx context.Context, _ *mcp.CallToolRequest, in PushSevenPaceInput) (*mcp.CallToolResult, *PushSevenPaceOutput, error) {
	n, err := h.store.Get(in.ID)
	if err != nil {
		return nil, nil, err
	}
	if n.Start == nil || n.Stop == nil {
		return nil, nil, fmt.Errorf("note %d has no start/stop time range set; cannot push to 7pace", in.ID)
	}
	length := int(n.Stop.Sub(*n.Start).Seconds())
	if length <= 0 {
		return nil, nil, fmt.Errorf("note %d has a non-positive duration (stop must be after start); refusing to push to 7pace", in.ID)
	}
	wl, err := h.sp.CreateWorkLog(ctx, *n.Start, length, n.Summary, in.WorkItemID)
	if err != nil {
		return nil, nil, err
	}
	return nil, &PushSevenPaceOutput{NoteID: in.ID, WorkLog: wl}, nil
}

// PullSevenPaceInput scopes a 7pace worklog pull.
type PullSevenPaceInput struct {
	Filter string `json:"filter,omitempty" jsonschema:"optional OData $filter, e.g. \"Timestamp ge 2026-01-01T00:00:00Z\""`
	Top    int    `json:"top,omitempty" jsonschema:"maximum number of worklogs to pull (optional)"`
}

// PullSevenPaceOutput reports the notes created from a 7pace pull.
type PullSevenPaceOutput struct {
	Pulled  int      `json:"pulled" jsonschema:"number of worklogs fetched from 7pace"`
	Created []Note   `json:"created" jsonschema:"the notes created from those worklogs"`
	Skipped int      `json:"skipped" jsonschema:"worklogs that could not be mapped to a note, e.g. an unparseable timestamp"`
	Errors  []string `json:"errors,omitempty" jsonschema:"errors saving individual worklogs as notes; re-running the same filter would recreate the ones already listed under created, so retry only if this is empty or after addressing the underlying issue"`
}

func (h *handlers) pullSevenPace(ctx context.Context, _ *mcp.CallToolRequest, in PullSevenPaceInput) (*mcp.CallToolResult, *PullSevenPaceOutput, error) {
	records, err := h.sp.ListWorkLogs(ctx, in.Filter, in.Top)
	if err != nil {
		return nil, nil, err
	}
	out := &PullSevenPaceOutput{Pulled: len(records)}
	for _, r := range records {
		start, ok := parseSevenPaceTimestamp(r)
		if !ok {
			out.Skipped++
			continue
		}
		stop := start.Add(time.Duration(sevenPaceLengthSeconds(r)) * time.Second)
		summary := firstNonEmptyString(r, "Comment", "Note", "Notes", "Description", "Text")
		if summary == "" {
			summary = "(from 7pace)"
		}
		n, err := h.store.Add(&Note{
			Date:    start.Format("2006-01-02"),
			Start:   &start,
			Stop:    &stop,
			Summary: summary,
		})
		if err != nil {
			// Keep going instead of aborting: an all-or-nothing failure would
			// discard which worklogs were already saved, and a naive retry
			// with the same filter would recreate those as duplicates (there
			// is no 7pace record ID stored to dedupe against).
			out.Errors = append(out.Errors, fmt.Sprintf("%s: %v", summary, err))
			continue
		}
		out.Created = append(out.Created, *n)
	}
	return nil, out, nil
}

// parseSevenPaceTimestamp extracts and parses a worklog's start time. The
// exact field name/format are best-effort (the Reporting API's Record type
// documents a "Timestamp" field, but its precise layout isn't verified
// against a live account).
func parseSevenPaceTimestamp(r sevenpace.Record) (time.Time, bool) {
	s := firstNonEmptyString(r, "Timestamp", "timestamp")
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// sevenPaceLengthSeconds extracts a worklog's duration in seconds. 7pace's
// "Length" field is assumed to be numeric seconds; best-effort.
func sevenPaceLengthSeconds(r sevenpace.Record) int {
	switch v := r["Length"].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		var f float64
		_, _ = fmt.Sscanf(v, "%f", &f)
		return int(f)
	default:
		return 0
	}
}

// firstNonEmptyString returns the first non-empty string value found under
// any of the given keys in r.
func firstNonEmptyString(r sevenpace.Record, keys ...string) string {
	for _, k := range keys {
		if s, ok := r[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}
