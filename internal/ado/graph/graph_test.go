// SPDX-License-Identifier: MIT

package graph

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// graph reaches the Graph/Identity host, wired through ado.Clients.VSSPS.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{VSSPS: c}}, srv
}

func TestListUsers_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/graph/users" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("subjectTypes") != "aad,vsts" {
			t.Errorf("subjectTypes = %q", q.Get("subjectTypes"))
		}
		if q.Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		if q.Get("api-version") != apiVersion {
			t.Errorf("api-version = %q, want %q", q.Get("api-version"), apiVersion)
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"subjectKind":"user","displayName":"Jane Doe","descriptor":"aad.abc"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListUsers(context.Background(), "aad,vsts", "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].DisplayName != "Jane Doe" || out[0].Descriptor != "aad.abc" {
		t.Errorf("got %+v", out)
	}
	// The next-page token comes back on the response header, not the JSON
	// body -- without capturing it, pagination silently truncates after the
	// first page.
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListUsers_NoFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("subjectTypes") || q.Has("continuationToken") {
			t.Errorf("unexpected filter keys in query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListUsers(context.Background(), "", "")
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

func TestListUsers_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListUsers(context.Background(), "", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestListGroups_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/graph/groups" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("subjectTypes") != "vssgp" {
			t.Errorf("subjectTypes = %q", q.Get("subjectTypes"))
		}
		if q.Get("continuationToken") != "tok-2" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next-2")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"subjectKind":"group","displayName":"Contributors","descriptor":"vssgp.xyz"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListGroups(context.Background(), "vssgp", "tok-2")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].DisplayName != "Contributors" {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next-2" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next-2")
	}
}

func TestListGroups_NoFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("subjectTypes") || q.Has("continuationToken") {
			t.Errorf("unexpected filter keys in query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListGroups(context.Background(), "", "")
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

func TestListGroups_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListGroups(context.Background(), "", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestListMemberships_PathAndDirection(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/graph/Memberships/aad.abc/def" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("direction") != "up" {
			t.Errorf("direction = %q", r.URL.Query().Get("direction"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"containerDescriptor":"vssgp.container","memberDescriptor":"aad.abc/def"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListMemberships(context.Background(), "aad.abc/def", "up")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ContainerDescriptor != "vssgp.container" {
		t.Errorf("got %+v", out)
	}
}

func TestListMemberships_NoDirection(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("direction") {
			t.Errorf("unexpected direction key in query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListMemberships(context.Background(), "aad.abc", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListMemberships_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, err := svc.ListMemberships(context.Background(), "aad.abc", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestAddMembership_PutsToPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/graph/memberships/aad.member/vssgp.container" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"containerDescriptor":"vssgp.container","memberDescriptor":"aad.member"}`))
	})
	defer srv.Close()

	out, err := svc.AddMembership(context.Background(), "aad.member", "vssgp.container")
	if err != nil {
		t.Fatal(err)
	}
	if out.ContainerDescriptor != "vssgp.container" || out.MemberDescriptor != "aad.member" {
		t.Errorf("got %+v", out)
	}
}

func TestAddMembership_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"already a member"}`))
	})
	defer srv.Close()

	if _, err := svc.AddMembership(context.Background(), "aad.member", "vssgp.container"); err == nil {
		t.Fatal("expected error")
	}
}

func TestRemoveMembership_DeletesPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/graph/memberships/aad.member/vssgp.container" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.RemoveMembership(context.Background(), "aad.member", "vssgp.container"); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveMembership_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if err := svc.RemoveMembership(context.Background(), "aad.member", "vssgp.container"); err == nil {
		t.Fatal("expected error")
	}
}

func TestGetDescriptor_Path(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/graph/descriptors/S-1-9-abc" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"value":"aad.resolved"}`))
	})
	defer srv.Close()

	out, err := svc.GetDescriptor(context.Background(), "S-1-9-abc")
	if err != nil {
		t.Fatal(err)
	}
	if out.Value != "aad.resolved" {
		t.Errorf("got %+v", out)
	}
}

func TestGetDescriptor_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, err := svc.GetDescriptor(context.Background(), "S-1-9-abc"); err == nil {
		t.Fatal("expected error")
	}
}
