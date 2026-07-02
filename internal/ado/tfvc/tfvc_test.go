// SPDX-License-Identifier: MIT

package tfvc

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// tfvc endpoints are org-scoped (no project segment in the path).
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

func TestListChangesets_NoFilters_OmitsAllParams(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/tfvc/changesets" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		for _, key := range []string{
			"searchCriteria.itemPath", "searchCriteria.author",
			"searchCriteria.fromDate", "searchCriteria.toDate",
			"searchCriteria.version", "searchCriteria.versionType",
			"$top", "$skip",
		} {
			if _, ok := q[key]; ok {
				t.Errorf("expected no %s param, got %q", key, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListChangesets(context.Background(), "", "", "", "", "", "", 0, 0); err != nil {
		t.Fatal(err)
	}
}

func TestListChangesets_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/tfvc/changesets" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("searchCriteria.itemPath") != "$/proj/file.txt" {
			t.Errorf("searchCriteria.itemPath = %q", q.Get("searchCriteria.itemPath"))
		}
		if q.Get("searchCriteria.author") != "jdoe" {
			t.Errorf("searchCriteria.author = %q", q.Get("searchCriteria.author"))
		}
		if q.Get("searchCriteria.fromDate") != "2024-01-01" {
			t.Errorf("searchCriteria.fromDate = %q", q.Get("searchCriteria.fromDate"))
		}
		if q.Get("searchCriteria.toDate") != "2024-02-01" {
			t.Errorf("searchCriteria.toDate = %q", q.Get("searchCriteria.toDate"))
		}
		if q.Get("searchCriteria.version") != "42" {
			t.Errorf("searchCriteria.version = %q", q.Get("searchCriteria.version"))
		}
		if q.Get("searchCriteria.versionType") != "changeset" {
			t.Errorf("searchCriteria.versionType = %q", q.Get("searchCriteria.versionType"))
		}
		if q.Get("$top") != "10" {
			t.Errorf("$top = %q", q.Get("$top"))
		}
		if q.Get("$skip") != "5" {
			t.Errorf("$skip = %q", q.Get("$skip"))
		}
		// Lock in the removal of the dead followRenames/includeLinks params.
		if strings.Contains(r.URL.RawQuery, "followRenames") || strings.Contains(r.URL.RawQuery, "includeLinks") {
			t.Errorf("query must not contain followRenames or includeLinks, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"changesetId":42,"comment":"fix","createdDate":"2024-01-15T00:00:00Z"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListChangesets(context.Background(), "$/proj/file.txt", "jdoe", "2024-01-01", "2024-02-01", "42", "changeset", 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ChangesetID != 42 || out[0].Comment != "fix" {
		t.Errorf("got %+v", out)
	}
}

// Regression test: followRenames and includeLinks were removed from
// ListChangesets because they don't exist on the "Changesets - Get
// Changesets" endpoint's searchCriteria. This asserts the query never
// contains those keys regardless of which real filters are set.
func TestListChangesets_NeverSendsDeadParams(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		raw := r.URL.RawQuery
		if strings.Contains(raw, "searchCriteria.followRenames") {
			t.Errorf("query must not contain searchCriteria.followRenames, got %q", raw)
		}
		if strings.Contains(raw, "followRenames") {
			t.Errorf("query must not contain followRenames at all, got %q", raw)
		}
		if strings.Contains(raw, "includeLinks") {
			t.Errorf("query must not contain includeLinks, got %q", raw)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListChangesets(context.Background(), "$/proj", "jdoe", "2024-01-01", "2024-02-01", "42", "changeset", 10, 5); err != nil {
		t.Fatal(err)
	}
}

func TestListChangesets_TopSkipZero_Omitted(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if _, ok := q["$top"]; ok {
			t.Errorf("expected no $top param when top=0, got %q", r.URL.RawQuery)
		}
		if _, ok := q["$skip"]; ok {
			t.Errorf("expected no $skip param when skip=0, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListChangesets(context.Background(), "", "", "", "", "", "", 0, 0); err != nil {
		t.Fatal(err)
	}
}

func TestListChangesets_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad request"}`))
	})
	defer srv.Close()

	if _, err := svc.ListChangesets(context.Background(), "", "", "", "", "", "", 0, 0); err == nil {
		t.Fatal("expected error")
	}
}

func TestGetChangeset_PathAndDecode(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/tfvc/changesets/123" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"changesetId":123,"comment":"initial commit","createdDate":"2024-03-01T00:00:00Z","url":"https://example/cs/123"}`))
	})
	defer srv.Close()

	out, err := svc.GetChangeset(context.Background(), 123)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ChangesetID != 123 || out.Comment != "initial commit" || out.URL != "https://example/cs/123" {
		t.Errorf("got %+v", out)
	}
}

func TestGetChangeset_PathEscapesID(t *testing.T) {
	const id = 987654
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		want := "/_apis/tfvc/changesets/" + strconv.Itoa(id)
		if r.URL.Path != want {
			t.Errorf("path = %q, want %q", r.URL.Path, want)
		}
		_, _ = w.Write([]byte(`{"changesetId":987654}`))
	})
	defer srv.Close()

	out, err := svc.GetChangeset(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if out.ChangesetID != id {
		t.Errorf("changesetId = %d", out.ChangesetID)
	}
}

func TestGetChangeset_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"changeset not found"}`))
	})
	defer srv.Close()

	if _, err := svc.GetChangeset(context.Background(), 999); err == nil {
		t.Fatal("expected error")
	}
}

func TestListBranches_PathAndQuery(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/tfvc/branches" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("includeChildren") != "true" {
			t.Errorf("includeChildren = %q", r.URL.Query().Get("includeChildren"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"path":"$/proj","description":"main branch","createdDate":"2020-01-01T00:00:00Z"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListBranches(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Path != "$/proj" || out[0].Description != "main branch" {
		t.Errorf("got %+v", out)
	}
}

func TestListBranches_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, err := svc.ListBranches(context.Background()); err == nil {
		t.Fatal("expected error")
	}
}

func TestGetItem_PathAndQuery(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/tfvc/items" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("path") != "$/proj/file.txt" {
			t.Errorf("path param = %q", q.Get("path"))
		}
		if q.Get("includeContent") != "true" {
			t.Errorf("includeContent = %q", q.Get("includeContent"))
		}
		_, _ = w.Write([]byte(`{"path":"$/proj/file.txt","content":"hello world","version":7,"isFolder":false,"url":"https://example/item"}`))
	})
	defer srv.Close()

	out, err := svc.GetItem(context.Background(), "$/proj/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Path != "$/proj/file.txt" || out.Content != "hello world" || out.Version != 7 || out.IsFolder {
		t.Errorf("got %+v", out)
	}
}

func TestGetItem_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"item not found"}`))
	})
	defer srv.Close()

	if _, err := svc.GetItem(context.Background(), "$/proj/missing.txt"); err == nil {
		t.Fatal("expected error")
	}
}
