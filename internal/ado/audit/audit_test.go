// SPDX-License-Identifier: MIT

package audit

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// audit uses the Audit host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Audit: c}}, srv
}

func TestQueryLog_ForwardsAllFiltersWhenSet(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/audit/auditlog" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("startTime") != "2024-01-01T00:00:00Z" {
			t.Errorf("startTime = %q", q.Get("startTime"))
		}
		if q.Get("endTime") != "2024-02-01T00:00:00Z" {
			t.Errorf("endTime = %q", q.Get("endTime"))
		}
		if q.Get("batchSize") != "50" {
			t.Errorf("batchSize = %q", q.Get("batchSize"))
		}
		if q.Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		_, _ = w.Write([]byte(`{"decoratedAuditLogEntries":[{"id":"e1","actionId":"Project.Created"}],"continuationToken":"tok-2","hasMore":true}`))
	})
	defer srv.Close()

	out, token, err := svc.QueryLog(context.Background(), "2024-01-01T00:00:00Z", "2024-02-01T00:00:00Z", 50, "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "e1" || out[0].ActionID != "Project.Created" {
		t.Errorf("got %+v", out)
	}
	if token != "tok-2" {
		t.Errorf("continuation token = %q, want %q", token, "tok-2")
	}
}

func TestQueryLog_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, k := range []string{"startTime", "endTime", "batchSize", "continuationToken"} {
			if q.Has(k) {
				t.Errorf("expected %q to be absent, query = %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"decoratedAuditLogEntries":[],"hasMore":false}`))
	})
	defer srv.Close()

	out, token, err := svc.QueryLog(context.Background(), "", "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
	if token != "" {
		t.Errorf("continuation token = %q, want empty (hasMore is false)", token)
	}
}

func TestQueryLog_OnlyStartTimeSet(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("startTime") != "2024-01-01T00:00:00Z" {
			t.Errorf("startTime = %q", q.Get("startTime"))
		}
		for _, k := range []string{"endTime", "batchSize", "continuationToken"} {
			if q.Has(k) {
				t.Errorf("expected %q to be absent, query = %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"decoratedAuditLogEntries":[],"hasMore":false}`))
	})
	defer srv.Close()

	if _, _, err := svc.QueryLog(context.Background(), "2024-01-01T00:00:00Z", "", 0, ""); err != nil {
		t.Fatal(err)
	}
}

func TestQueryLog_DecodesMultipleEntries(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"decoratedAuditLogEntries":[
			{"id":"e1","actorDisplayName":"Alice","area":"Project","category":"Create"},
			{"id":"e2","actorDisplayName":"Bob","area":"Git","category":"Delete"}
		],"hasMore":false}`))
	})
	defer srv.Close()

	out, _, err := svc.QueryLog(context.Background(), "", "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("got %+v", out)
	}
	if out[0].ID != "e1" || out[0].ActorDisplayName != "Alice" || out[0].Category != "Create" {
		t.Errorf("entry 0 = %+v", out[0])
	}
	if out[1].ID != "e2" || out[1].ActorDisplayName != "Bob" || out[1].Category != "Delete" {
		t.Errorf("entry 1 = %+v", out[1])
	}
}

func TestQueryLog_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"insufficient permissions"}`, http.StatusForbidden)
	})
	defer srv.Close()

	out, _, err := svc.QueryLog(context.Background(), "", "", 0, "")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusForbidden {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
	if apiErr.Message != "insufficient permissions" {
		t.Errorf("Message = %q", apiErr.Message)
	}
}
