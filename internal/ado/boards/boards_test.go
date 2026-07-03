// SPDX-License-Identifier: MIT

package boards

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

// Boards endpoints are team-scoped: /{project}/{team}/_apis/work/...
func TestListBacklogs_TeamScopedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/proj/teamA/_apis/work/backlogs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"Epics","name":"Epics","rank":1},{"id":"Stories","name":"Stories","rank":2}]}`))
	})
	defer srv.Close()

	out, err := svc.ListBacklogs(context.Background(), "proj", "teamA")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].ID != "Epics" || out[1].Rank != 2 {
		t.Errorf("got %+v", out)
	}
}

func TestListBacklogs_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, err := svc.ListBacklogs(context.Background(), "proj", "teamA"); err == nil {
		t.Fatal("expected error")
	}
}

func TestListBacklogWorkItems_Path(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/teamA/_apis/work/backlogs/Stories/workItems" {
			t.Errorf("path = %q", r.URL.Path)
		}
		// Real Azure DevOps shape: a plain object with "workItems", not a
		// value/count collection envelope.
		_, _ = w.Write([]byte(`{"workItems":[{"target":{"id":1}},{"target":{"id":2}}]}`))
	})
	defer srv.Close()

	out, err := svc.ListBacklogWorkItems(context.Background(), "proj", "teamA", "Stories")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Errorf("got %+v", out)
	}
	if out[0].Target == nil || out[0].Target.ID != 1 || out[1].Target == nil || out[1].Target.ID != 2 {
		t.Errorf("target IDs not decoded: %+v", out)
	}
}

func TestListIterations_NoTimeframe_OmitsParam(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/teamA/_apis/work/teamsettings/iterations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if _, ok := r.URL.Query()["$timeframe"]; ok {
			t.Errorf("expected no $timeframe param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"it1","name":"Sprint 1","path":"proj\\Sprint 1"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListIterations(context.Background(), "proj", "teamA", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "it1" || out[0].Name != "Sprint 1" || out[0].Path != "proj\\Sprint 1" {
		t.Errorf("got %+v", out)
	}
}

// ListIterations forwards whatever timeframe value it is given verbatim as
// the $timeframe query param. This test only verifies the forwarding
// mechanics; it does not assert on ADO's server-side behavior for any
// particular value (ADO is documented to only actually honor "current").
func TestListIterations_ForwardsTimeframe(t *testing.T) {
	for _, tf := range []string{"current", "past", "future"} {
		t.Run(tf, func(t *testing.T) {
			svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query().Get("$timeframe"); got != tf {
					t.Errorf("$timeframe = %q, want %q", got, tf)
				}
				_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
			})
			defer srv.Close()

			if _, err := svc.ListIterations(context.Background(), "proj", "teamA", tf); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestListIterations_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad timeframe"}`))
	})
	defer srv.Close()

	if _, err := svc.ListIterations(context.Background(), "proj", "teamA", "bogus"); err == nil {
		t.Fatal("expected error")
	}
}

func TestGetIterationCapacity_PathAndDecode(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/teamA/_apis/work/teamsettings/iterations/it1/capacities" {
			t.Errorf("path = %q", r.URL.Path)
		}
		// Real Azure DevOps shape: a single TeamCapacity object (teamMembers +
		// totals), not a value/count collection envelope.
		_, _ = w.Write([]byte(`{"teamMembers":[{"teamMember":{"id":"u1"},"activities":[{"name":"Development"}]}],"totalCapacityPerDay":6,"totalDaysOff":2}`))
	})
	defer srv.Close()

	out, err := svc.GetIterationCapacity(context.Background(), "proj", "teamA", "it1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out.TeamMembers) != 1 || out.TeamMembers[0].TeamMember == nil || out.TeamMembers[0].Activities == nil {
		t.Errorf("teamMembers not decoded: %+v", out)
	}
	if out.TotalCapacityPerDay != 6 || out.TotalDaysOff != 2 {
		t.Errorf("totals not decoded: %+v", out)
	}
}

func TestGetIterationCapacity_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, err := svc.GetIterationCapacity(context.Background(), "proj", "teamA", "it1"); err == nil {
		t.Fatal("expected error")
	}
}

func TestListBoards_Path(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/teamA/_apis/work/boards" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"b1","name":"Stories","url":"https://example/b1"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListBoards(context.Background(), "proj", "teamA")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "b1" || out[0].Name != "Stories" || out[0].URL != "https://example/b1" {
		t.Errorf("got %+v", out)
	}
}

func TestGetBoardColumns(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/teamA/_apis/work/boards/Stories/columns" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"c1","name":"Doing","columnType":"inProgress","itemLimit":5}]}`))
	})
	defer srv.Close()

	out, err := svc.GetBoardColumns(context.Background(), "proj", "teamA", "Stories")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "Doing" || out[0].ItemLimit != 5 {
		t.Errorf("got %+v", out)
	}
}

func TestGetBoardColumns_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"forbidden"}`))
	})
	defer srv.Close()

	if _, err := svc.GetBoardColumns(context.Background(), "proj", "teamA", "Stories"); err == nil {
		t.Fatal("expected error")
	}
}

func TestGetBoardRows(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/teamA/_apis/work/boards/Stories/rows" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"r1","name":"Swimlane 1"}]}`))
	})
	defer srv.Close()

	out, err := svc.GetBoardRows(context.Background(), "proj", "teamA", "Stories")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "r1" || out[0].Name != "Swimlane 1" {
		t.Errorf("got %+v", out)
	}
}

func TestListBoardCharts(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/teamA/_apis/work/boards/Stories/charts" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"Cumulative Flow Diagram","url":"https://example/chart"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListBoardCharts(context.Background(), "proj", "teamA", "Stories")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "Cumulative Flow Diagram" || out[0].URL != "https://example/chart" {
		t.Errorf("got %+v", out)
	}
}

func TestListBoardCharts_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, err := svc.ListBoardCharts(context.Background(), "proj", "teamA", "Stories"); err == nil {
		t.Fatal("expected error")
	}
}
