// SPDX-License-Identifier: MIT

package advsec

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// advsec uses the Advanced Security host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{AdvSec: c}}, srv
}

func TestListAlerts_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/alert/repositories/repo/alerts" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("api-version"); got != "7.2-preview.1" {
			t.Errorf("api-version = %q", got)
		}
		q := r.URL.Query()
		if q.Get("criteria.alertType") != "code" {
			t.Errorf("criteria.alertType = %q", q.Get("criteria.alertType"))
		}
		if q.Get("criteria.states") != "active" {
			t.Errorf("criteria.states = %q", q.Get("criteria.states"))
		}
		if q.Get("criteria.severities") != "high" {
			t.Errorf("criteria.severities = %q", q.Get("criteria.severities"))
		}
		if q.Get("criteria.ref") != "refs/heads/main" {
			t.Errorf("criteria.ref = %q", q.Get("criteria.ref"))
		}
		if q.Get("criteria.onlyDefaultBranch") != "true" {
			t.Errorf("criteria.onlyDefaultBranch = %q", q.Get("criteria.onlyDefaultBranch"))
		}
		if q.Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		if q.Get("top") != "5" {
			t.Errorf("top = %q", q.Get("top"))
		}
		// Real Azure DevOps shape: a plain top-level array, not a
		// {"count","value"} envelope. The next-page token comes back on the
		// X-MS-ContinuationToken response header.
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`[{"alertId":1,"title":"a","alertType":"code","state":"active","severity":"high"}]`))
	})
	defer srv.Close()

	out, token, err := svc.ListAlerts(context.Background(), "proj", "repo", "code", "active", "high", "refs/heads/main", true, "tok-1", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].AlertID != 1 || out[0].Title != "a" || out[0].AlertType != "code" || out[0].State != "active" || out[0].Severity != "high" {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListAlerts_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, key := range []string{
			"criteria.alertType", "criteria.states", "criteria.severities",
			"criteria.ref", "criteria.onlyDefaultBranch", "continuationToken", "top",
		} {
			if q.Get(key) != "" {
				t.Errorf("expected %q to be absent, got %q", key, q.Get(key))
			}
		}
		_, _ = w.Write([]byte(`[]`))
	})
	defer srv.Close()

	out, token, err := svc.ListAlerts(context.Background(), "proj", "repo", "", "", "", "", false, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
	if token != "" {
		t.Errorf("continuation token = %q, want empty (no more pages)", token)
	}
}

func TestListAlerts_ErrorPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	out, _, err := svc.ListAlerts(context.Background(), "proj", "repo", "", "", "", "", false, "", 0)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil output, got %+v", out)
	}
}

func TestGetAlert_DecodesResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/alert/repositories/repo/alerts/42" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("api-version"); got != "7.2-preview.1" {
			t.Errorf("api-version = %q", got)
		}
		_, _ = w.Write([]byte(`{"alertId":42,"title":"secret leak","alertType":"secret","state":"fixed","severity":"critical","repositoryUrl":"https://example/repo","firstSeenDate":"2024-01-01","fixedDate":"2024-02-01"}`))
	})
	defer srv.Close()

	out, err := svc.GetAlert(context.Background(), "proj", "repo", 42)
	if err != nil {
		t.Fatal(err)
	}
	if out.AlertID != 42 || out.Title != "secret leak" || out.AlertType != "secret" || out.State != "fixed" ||
		out.Severity != "critical" || out.RepositoryURL != "https://example/repo" ||
		out.FirstSeenDate != "2024-01-01" || out.FixedDate != "2024-02-01" {
		t.Errorf("got %+v", out)
	}
}

func TestGetAlert_ErrorPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	out, err := svc.GetAlert(context.Background(), "proj", "repo", 999)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil output, got %+v", out)
	}
}
