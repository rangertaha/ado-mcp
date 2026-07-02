// SPDX-License-Identifier: MIT

package sevenpace

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newTestClient(t *testing.T, h http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := NewClient(srv.URL, srv.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	return c, srv
}

func TestListWorkLogs_UnwrapsODataValueAndSendsBearer(t *testing.T) {
	var auth string
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if r.URL.Path != "/"+entityWorkLogsOnly {
			t.Errorf("path = %q, want /%s", r.URL.Path, entityWorkLogsOnly)
		}
		q := r.URL.Query()
		if q.Get("$filter") != "Timestamp ge 2026-01-01T00:00:00Z" || q.Get("$top") != "5" {
			t.Errorf("odata options = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"value":[{"Id":"w1","Length":3600},{"Id":"w2","Length":1800}]}`))
	})
	defer srv.Close()

	logs, err := c.ListWorkLogs(context.Background(), "Timestamp ge 2026-01-01T00:00:00Z", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != 2 || logs[0]["Id"] != "w1" {
		t.Errorf("logs = %+v", logs)
	}
	if auth != "Bearer tok" {
		t.Errorf("auth = %q, want Bearer tok", auth)
	}
}

func TestListWorkItems_UsesWorkItemsEntity(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+entityWorkItems {
			t.Errorf("path = %q, want /%s", r.URL.Path, entityWorkItems)
		}
		_, _ = w.Write([]byte(`{"value":[{"System_Id":42}]}`))
	})
	defer srv.Close()

	items, err := c.ListWorkItems(context.Background(), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Errorf("items = %+v", items)
	}
}

func TestListWorkLogsWithWorkItems_UsesWorkLogsWorkItemsEntity(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+entityWorkLogsWorkItems {
			t.Errorf("path = %q, want /%s", r.URL.Path, entityWorkLogsWorkItems)
		}
		q := r.URL.Query()
		if q.Get("$filter") != "Length gt 0" {
			t.Errorf("odata options = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"value":[{"Id":"w1","WorkItem":{"Id":42}}]}`))
	})
	defer srv.Close()

	out, err := c.ListWorkLogsWithWorkItems(context.Background(), "Length gt 0", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0]["Id"] != "w1" {
		t.Errorf("out = %+v", out)
	}
}

func TestListWorkLogsWithWorkItems_PropagatesError(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, err := c.ListWorkLogsWithWorkItems(context.Background(), "", 0); err == nil {
		t.Fatal("expected error")
	}
}

func TestListBudgets_UsesBudgetsEntityAndTop(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+entityBudgets {
			t.Errorf("path = %q, want /%s", r.URL.Path, entityBudgets)
		}
		if r.URL.Query().Get("$top") != "2" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"value":[{"Id":"b1"},{"Id":"b2"}]}`))
	})
	defer srv.Close()

	out, err := c.ListBudgets(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Errorf("out = %+v", out)
	}
}

func TestListBudgets_PropagatesError(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, err := c.ListBudgets(context.Background(), 0); err == nil {
		t.Fatal("expected error")
	}
}

func TestQueryRaw_ReturnsBodyVerbatim(t *testing.T) {
	c, srv := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/$metadata" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"$Version":"4.0"}`))
	})
	defer srv.Close()

	body, err := c.QueryRaw(context.Background(), "$metadata", nil)
	if err != nil {
		t.Fatal(err)
	}
	if body != `{"$Version":"4.0"}` {
		t.Errorf("body = %q", body)
	}
}
