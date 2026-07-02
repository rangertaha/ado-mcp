// SPDX-License-Identifier: MIT

package memberentitlement

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// memberentitlement uses the VSAEX host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{VSAEX: c}}, srv
}

// --- ListUsers ---

// TestListUsers_QueryOnlyFilterAndContinuationToken is a regression test: the
// 7.1-preview.3 userentitlements endpoint does not support $top/$skip. Make
// sure they are never sent, and that only $filter/continuationToken appear.
func TestListUsers_QueryOnlyFilterAndContinuationToken(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/userentitlements" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$filter") != "name eq foo" {
			t.Errorf("$filter = %q", q.Get("$filter"))
		}
		if q.Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		if q.Has("$top") || q.Has("top") {
			t.Errorf("query must not contain $top/top, got %q", r.URL.RawQuery)
		}
		if q.Has("$skip") || q.Has("skip") {
			t.Errorf("query must not contain $skip/skip, got %q", r.URL.RawQuery)
		}
		for k := range q {
			if k != "$filter" && k != "continuationToken" && k != "api-version" {
				t.Errorf("unexpected query param %q in %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"members":[],"totalCount":0}`))
	})
	defer srv.Close()

	if _, err := svc.ListUsers(context.Background(), "name eq foo", "tok-1"); err != nil {
		t.Fatal(err)
	}
}

// TestListUsers_NoParams verifies that when filter and continuationToken are
// both empty, neither is sent (only the client's default api-version param
// may be present).
func TestListUsers_NoParams(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("$filter") || q.Has("continuationToken") || q.Has("$top") || q.Has("$skip") {
			t.Errorf("expected no filter/paging params, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"members":[],"totalCount":0}`))
	})
	defer srv.Close()

	if _, err := svc.ListUsers(context.Background(), "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListUsers_DecodesMembers(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"members":[{"id":"u1","lastAccessedDate":"2024-01-01"}],"totalCount":1}`))
	})
	defer srv.Close()

	out, err := svc.ListUsers(context.Background(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if out.TotalCount != 1 || len(out.Members) != 1 || out.Members[0].ID != "u1" {
		t.Errorf("got %+v", out)
	}
}

func TestListUsers_ErrorResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, err := svc.ListUsers(context.Background(), "", ""); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- GetUser ---

func TestGetUser_PathAndDecode(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/userentitlements/user-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"user-1","dateCreated":"2024-01-01"}`))
	})
	defer srv.Close()

	out, err := svc.GetUser(context.Background(), "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "user-1" || out.DateCreated != "2024-01-01" {
		t.Errorf("got %+v", out)
	}
}

func TestGetUser_PathEscaping(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		// The slash in the user id must be escaped into a single path segment
		// (RawPath carries the escaped form; EscapedPath renders it back out).
		if !strings.Contains(r.URL.EscapedPath(), "user%2Fweird") {
			t.Errorf("expected escaped path segment, got %q", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`{"id":"user/weird"}`))
	})
	defer srv.Close()

	out, err := svc.GetUser(context.Background(), "user/weird")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "user/weird" {
		t.Errorf("id = %q", out.ID)
	}
}

func TestGetUser_ErrorResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, err := svc.GetUser(context.Background(), "missing"); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- ListGroups ---

// TestListGroups_EmptyQueryString is a regression test: the real
// groupentitlements endpoint takes zero query parameters in any documented
// version, so the request must always carry an empty query string (aside
// from the client's default api-version, which is not app-level).
func TestListGroups_EmptyQueryString(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/groupentitlements" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		for k := range q {
			if k != "api-version" {
				t.Errorf("expected empty query, found param %q in %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`[]`))
	})
	defer srv.Close()

	if _, err := svc.ListGroups(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestListGroups_BareArrayResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"g1"},{"id":"g2"}]`))
	})
	defer srv.Close()

	out, err := svc.ListGroups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].ID != "g1" || out[1].ID != "g2" {
		t.Errorf("got %+v", out)
	}
}

func TestListGroups_MembersEnvelope(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"members":[{"id":"g1"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListGroups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "g1" {
		t.Errorf("got %+v", out)
	}
}

func TestListGroups_ValueEnvelope(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"value":[{"id":"g1"},{"id":"g2"},{"id":"g3"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListGroups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 3 || out[2].ID != "g3" {
		t.Errorf("got %+v", out)
	}
}

func TestListGroups_EmptyEnvelope(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	})
	defer srv.Close()

	out, err := svc.ListGroups(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
}

func TestListGroups_ErrorResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"message":"unavailable"}`))
	})
	defer srv.Close()

	if _, err := svc.ListGroups(context.Background()); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestListGroups_MalformedResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		// Not a JSON array or object at all.
		_, _ = w.Write([]byte(`"not-an-object"`))
	})
	defer srv.Close()

	if _, err := svc.ListGroups(context.Background()); err == nil {
		t.Fatal("expected decode error, got nil")
	}
}
