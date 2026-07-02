// SPDX-License-Identifier: MIT

package sevenpace

import (
	"context"
	"net/http"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/server"
)

func TestRegister_AddsToolsAndToolset(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"value":[]}`))
	})
	defer srv.Close()

	s := server.New("test", "v0", false)
	Register(s, c)

	if got := s.ToolCount(); got != 5 {
		t.Errorf("ToolCount = %d, want 5", got)
	}
	ts := s.Toolsets()
	if len(ts) != 1 || ts[0] != Name {
		t.Errorf("Toolsets = %v, want [%s]", ts, Name)
	}
}

func TestListWorkLogsHandler(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+entityWorkLogsOnly {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"value":[{"Id":"w1"}]}`))
	})
	defer srv.Close()

	_, out, err := c.listWorkLogs(context.Background(), nil, FilterInput{Filter: "Id eq 1", Top: 1})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0]["Id"] != "w1" {
		t.Errorf("out = %+v", out)
	}
}

func TestListWorkLogsHandler_PropagatesError(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	_, _, err := c.listWorkLogs(context.Background(), nil, FilterInput{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListWorkLogWorkItemsHandler(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+entityWorkLogsWorkItems {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"value":[{"Id":"w1","WorkItem":{"Id":1}}]}`))
	})
	defer srv.Close()

	_, out, err := c.listWorkLogWorkItems(context.Background(), nil, FilterInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 {
		t.Errorf("out = %+v", out)
	}
}

func TestListWorkLogWorkItemsHandler_PropagatesError(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	defer srv.Close()

	_, _, err := c.listWorkLogWorkItems(context.Background(), nil, FilterInput{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListWorkItemsHandler(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+entityWorkItems {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"value":[{"System_Id":42}]}`))
	})
	defer srv.Close()

	_, out, err := c.listWorkItems(context.Background(), nil, FilterInput{Filter: "System_Id eq 42"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 {
		t.Errorf("out = %+v", out)
	}
}

func TestListWorkItemsHandler_PropagatesError(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	_, _, err := c.listWorkItems(context.Background(), nil, FilterInput{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListBudgetsHandler(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+entityBudgets {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"value":[{"Id":"b1"}]}`))
	})
	defer srv.Close()

	_, out, err := c.listBudgets(context.Background(), nil, TopInput{Top: 1})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 {
		t.Errorf("out = %+v", out)
	}
}

func TestListBudgetsHandler_PropagatesError(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	_, _, err := c.listBudgets(context.Background(), nil, TopInput{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestQueryHandler_ForwardsAllODataOptions(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/workLogsOnly" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$filter") != "Id eq 1" || q.Get("$select") != "Id,Length" || q.Get("$orderby") != "Id" || q.Get("$top") != "3" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"value":[]}`))
	})
	defer srv.Close()

	_, out, err := c.query(context.Background(), nil, QueryInput{
		Path:    "workLogsOnly",
		Filter:  "Id eq 1",
		Select:  "Id,Length",
		OrderBy: "Id",
		Top:     3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Body != `{"value":[]}` {
		t.Errorf("body = %q", out.Body)
	}
}

func TestQueryHandler_PropagatesError(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"ServiceAccountNotSet"}`))
	})
	defer srv.Close()

	_, out, err := c.query(context.Background(), nil, QueryInput{Path: "workLogsOnly"})
	if err == nil {
		t.Fatal("expected error")
	}
	if out != nil {
		t.Errorf("out = %+v, want nil on error", out)
	}
}
