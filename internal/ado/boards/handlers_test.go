// SPDX-License-Identifier: MIT

package boards

import (
	"context"
	"net/http"
	"testing"
)

// These tests exercise the MCP tool handler layer: Input struct -> HTTP
// request -> service -> structured output (including ListResult wrapping).
// Every field on each Input struct is given a distinct value and asserted
// against the outgoing request, so a field that is defined but never wired
// through to the service call would be caught here.

func TestHandler_listBacklogs_WiresFieldsAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/team1/_apis/work/backlogs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"Epics","name":"Epics","rank":1}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listBacklogs(context.Background(), nil, ListBacklogsInput{Project: "proj1", Team: "team1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "Epics" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listBacklogs_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, _, err := svc.listBacklogs(context.Background(), nil, ListBacklogsInput{Project: "proj1", Team: "team1"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listBacklogWorkItems_WiresFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/team1/_apis/work/backlogs/Stories/workItems" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"workItems":[{"target":{"id":1}}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listBacklogWorkItems(context.Background(), nil, ListBacklogWorkItemsInput{
		Project: "proj1", Team: "team1", BacklogID: "Stories",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listIterations_WiresTimeframe(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/team1/_apis/work/teamsettings/iterations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("$timeframe"); got != "current" {
			t.Errorf("$timeframe = %q, want %q", got, "current")
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"it1","name":"Sprint 1"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listIterations(context.Background(), nil, ListIterationsInput{
		Project: "proj1", Team: "team1", Timeframe: "current",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].ID != "it1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listIterations_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad timeframe"}`))
	})
	defer srv.Close()

	if _, _, err := svc.listIterations(context.Background(), nil, ListIterationsInput{
		Project: "proj1", Team: "team1", Timeframe: "bogus",
	}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getIterationCapacity_WiresFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/team1/_apis/work/teamsettings/iterations/it1/capacities" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"teamMembers":[{"teamMember":{"id":"u1"}}],"totalCapacityPerDay":4,"totalDaysOff":1}`))
	})
	defer srv.Close()

	_, out, err := svc.getIterationCapacity(context.Background(), nil, GetIterationCapacityInput{
		Project: "proj1", Team: "team1", IterationID: "it1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.TeamMembers) != 1 || out.TeamMembers[0].TeamMember == nil {
		t.Errorf("got %+v", out)
	}
	if out.TotalCapacityPerDay != 4 || out.TotalDaysOff != 1 {
		t.Errorf("totals not decoded: %+v", out)
	}
}

func TestHandler_listBoards_WiresFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/team1/_apis/work/boards" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"b1","name":"Stories"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listBoards(context.Background(), nil, ListBoardsInput{Project: "proj1", Team: "team1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].ID != "b1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getBoardColumns_WiresFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/team1/_apis/work/boards/Stories/columns" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"c1","name":"Doing"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.getBoardColumns(context.Background(), nil, GetBoardColumnsInput{
		Project: "proj1", Team: "team1", Board: "Stories",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].Name != "Doing" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getBoardColumns_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"forbidden"}`))
	})
	defer srv.Close()

	if _, _, err := svc.getBoardColumns(context.Background(), nil, GetBoardColumnsInput{
		Project: "proj1", Team: "team1", Board: "Stories",
	}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getBoardRows_WiresFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/team1/_apis/work/boards/Stories/rows" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"r1","name":"Swimlane 1"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.getBoardRows(context.Background(), nil, GetBoardRowsInput{
		Project: "proj1", Team: "team1", Board: "Stories",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].Name != "Swimlane 1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listBoardCharts_WiresFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/team1/_apis/work/boards/Stories/charts" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"Cumulative Flow Diagram"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listBoardCharts(context.Background(), nil, ListBoardChartsInput{
		Project: "proj1", Team: "team1", Board: "Stories",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].Name != "Cumulative Flow Diagram" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listBoardCharts_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, _, err := svc.listBoardCharts(context.Background(), nil, ListBoardChartsInput{
		Project: "proj1", Team: "team1", Board: "Stories",
	}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
