// SPDX-License-Identifier: MIT

package repostats

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// WorkItemStatsForQuery must use the default WIQL when none is given, then
// batch-fetch and tally the matching work items by type, state, and assignee.
func TestWorkItemStatsForQuery_DefaultQueryAndTally(t *testing.T) {
	var gotWIQL string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/proj/_apis/wit/wiql":
			var body map[string]string
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &body)
			gotWIQL = body["query"]
			_, _ = w.Write([]byte(`{"workItems":[{"id":1},{"id":2}]}`))
		case r.URL.Path == "/_apis/wit/workitems":
			if r.URL.Query().Get("ids") != "1,2" {
				t.Errorf("ids = %q", r.URL.Query().Get("ids"))
			}
			_, _ = w.Write([]byte(`{"count":2,"value":[
				{"fields":{"System.WorkItemType":"Bug","System.State":"Active","System.AssignedTo":{"displayName":"Ada"}}},
				{"fields":{"System.WorkItemType":"Task","System.State":"Closed"}}
			]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	defer srv.Close()

	st, err := svc.WorkItemStatsForQuery(context.Background(), "proj", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if gotWIQL == "" || gotWIQL != "SELECT [System.Id] FROM WorkItems WHERE [System.TeamProject] = @project ORDER BY [System.ChangedDate] DESC" {
		t.Errorf("wiql = %q", gotWIQL)
	}
	if st.ItemsScanned != 2 {
		t.Errorf("ItemsScanned = %d, want 2", st.ItemsScanned)
	}
	if st.ByType["Bug"] != 1 || st.ByType["Task"] != 1 {
		t.Errorf("ByType = %v", st.ByType)
	}
	if st.ByState["Active"] != 1 || st.ByState["Closed"] != 1 {
		t.Errorf("ByState = %v", st.ByState)
	}
	if st.ByAssignee["Ada"] != 1 || st.ByAssignee["(unassigned)"] != 1 {
		t.Errorf("ByAssignee = %v", st.ByAssignee)
	}
}

// WorkItemStatsForQuery must forward a custom WIQL query verbatim.
func TestWorkItemStatsForQuery_ForwardsCustomQuery(t *testing.T) {
	const custom = "SELECT [System.Id] FROM WorkItems WHERE [System.State] = 'Active'"
	var gotWIQL string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proj/_apis/wit/wiql":
			var body map[string]string
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &body)
			gotWIQL = body["query"]
			_, _ = w.Write([]byte(`{"workItems":[]}`))
		case "/_apis/wit/workitems":
			_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
		}
	})
	defer srv.Close()

	if _, err := svc.WorkItemStatsForQuery(context.Background(), "proj", custom, 0); err != nil {
		t.Fatal(err)
	}
	if gotWIQL != custom {
		t.Errorf("wiql = %q, want %q", gotWIQL, custom)
	}
}

// WorkItemStatsForQuery must cap the returned IDs at maxItems and flag the
// result truncated when the WIQL query returns more than that.
func TestWorkItemStatsForQuery_TruncatesWhenOverMax(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proj/_apis/wit/wiql":
			if r.URL.Query().Get("$top") != "2" {
				t.Errorf("$top = %q, want 2 (maxItems+1)", r.URL.Query().Get("$top"))
			}
			_, _ = w.Write([]byte(`{"workItems":[{"id":1},{"id":2}]}`))
		case "/_apis/wit/workitems":
			if r.URL.Query().Get("ids") != "1" {
				t.Errorf("ids = %q, want just 1 (capped to maxItems)", r.URL.Query().Get("ids"))
			}
			_, _ = w.Write([]byte(`{"count":1,"value":[{"fields":{"System.WorkItemType":"Bug"}}]}`))
		}
	})
	defer srv.Close()

	st, err := svc.WorkItemStatsForQuery(context.Background(), "proj", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Truncated {
		t.Error("expected Truncated=true")
	}
	if st.ItemsScanned != 1 {
		t.Errorf("ItemsScanned = %d, want 1", st.ItemsScanned)
	}
}

func TestWorkItemStatsForQuery_WIQLError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.WorkItemStatsForQuery(context.Background(), "proj", "", 0); err == nil {
		t.Fatal("expected error")
	}
}

func TestWorkItemStatsForQuery_BatchFetchError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proj/_apis/wit/wiql":
			_, _ = w.Write([]byte(`{"workItems":[{"id":1}]}`))
		case "/_apis/wit/workitems":
			http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
		}
	})
	defer srv.Close()

	if _, err := svc.WorkItemStatsForQuery(context.Background(), "proj", "", 0); err == nil {
		t.Fatal("expected error")
	}
}
