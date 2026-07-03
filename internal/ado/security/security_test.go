// SPDX-License-Identifier: MIT

package security

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// security uses the primary organization host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

// --- ListNamespaces ---

// The real "Security Namespaces - Query" endpoint takes the namespace ID as
// a URL path segment (.../securitynamespaces/{id}), not a query parameter --
// confirmed against Microsoft's REST API docs. A query parameter would be
// silently ignored by the real API, returning every namespace instead of
// just the one requested.
func TestListNamespaces_ForwardsNamespaceIDWhenSet(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/securitynamespaces/ns-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Has("namespaceId") {
			t.Errorf("namespaceId must not be sent as a query param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"namespaceId":"ns-1","name":"Git Repositories","displayName":"Git"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListNamespaces(context.Background(), "ns-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].NamespaceID != "ns-1" || out[0].DisplayName != "Git" {
		t.Errorf("got %+v", out)
	}
}

func TestListNamespaces_OmitsNamespaceIDWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/securitynamespaces" {
			t.Errorf("expected the bare (unscoped) path, got %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"namespaceId":"ns-1","name":"A"},{"namespaceId":"ns-2","name":"B"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListNamespaces(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Name != "A" || out[1].Name != "B" {
		t.Errorf("got %+v", out)
	}
}

func TestListNamespaces_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"namespace not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	out, err := svc.ListNamespaces(context.Background(), "bogus")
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
	if apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
	if apiErr.Message != "namespace not found" {
		t.Errorf("Message = %q", apiErr.Message)
	}
}

// --- ListAccessControlLists ---

func TestListAccessControlLists_ForwardsAllFiltersWhenSet(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/accesscontrollists/ns-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("token") != "repoV2/proj-1" {
			t.Errorf("token = %q", q.Get("token"))
		}
		if q.Get("includeExtendedInfo") != "true" {
			t.Errorf("includeExtendedInfo = %q", q.Get("includeExtendedInfo"))
		}
		if q.Get("descriptors") != "desc-1,desc-2" {
			t.Errorf("descriptors = %q", q.Get("descriptors"))
		}
		if q.Get("recurse") != "true" {
			t.Errorf("recurse = %q", q.Get("recurse"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"inheritPermissions":true,"token":"repoV2/proj-1"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListAccessControlLists(context.Background(), "ns-1", "repoV2/proj-1", true, "desc-1,desc-2", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || !out[0].InheritPermissions || out[0].Token != "repoV2/proj-1" {
		t.Errorf("got %+v", out)
	}
}

func TestListAccessControlLists_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/accesscontrollists/ns-1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		for _, k := range []string{"token", "includeExtendedInfo", "descriptors", "recurse"} {
			if q.Has(k) {
				t.Errorf("expected %q to be absent, query = %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, err := svc.ListAccessControlLists(context.Background(), "ns-1", "", false, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
}

func TestListAccessControlLists_EscapesNamespaceIDInPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/accesscontrollists/ns with space" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListAccessControlLists(context.Background(), "ns with space", "", false, "", false); err != nil {
		t.Fatal(err)
	}
}

func TestListAccessControlLists_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"bad token"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	out, err := svc.ListAccessControlLists(context.Background(), "ns-1", "bad", false, "", false)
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
	if apiErr.StatusCode != http.StatusBadRequest {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- SetAccessControlEntries ---

func TestSetAccessControlEntries_PassesBodyUnmodified(t *testing.T) {
	var gotBody map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/accesscontrolentries/ns-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &gotBody); err != nil {
			t.Fatalf("unmarshal request body: %v", err)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"descriptor":"desc-1","allow":1,"deny":0}]}`))
	})
	defer srv.Close()

	body := map[string]any{
		"token": "repoV2/proj-1",
		"merge": true,
		"accessControlEntries": []any{
			map[string]any{"descriptor": "desc-1", "allow": float64(1), "deny": float64(0)},
		},
	}
	out, err := svc.SetAccessControlEntries(context.Background(), "ns-1", body)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Errorf("got %+v", out)
	}

	// The request body must be exactly what was passed in, unmodified.
	wantJSON, _ := json.Marshal(body)
	gotJSON, _ := json.Marshal(gotBody)
	var wantNorm, gotNorm any
	_ = json.Unmarshal(wantJSON, &wantNorm)
	_ = json.Unmarshal(gotJSON, &gotNorm)
	wantBytes, _ := json.Marshal(wantNorm)
	gotBytes, _ := json.Marshal(gotNorm)
	if string(wantBytes) != string(gotBytes) {
		t.Errorf("body mismatch:\n want=%s\n got=%s", wantBytes, gotBytes)
	}
}

func TestSetAccessControlEntries_EscapesNamespaceIDInPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/accesscontrolentries/ns with space" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.SetAccessControlEntries(context.Background(), "ns with space", map[string]any{"token": "t"}); err != nil {
		t.Fatal(err)
	}
}

func TestSetAccessControlEntries_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid entry"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	out, err := svc.SetAccessControlEntries(context.Background(), "ns-1", map[string]any{"token": "t"})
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
	if apiErr.StatusCode != http.StatusBadRequest {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
	if apiErr.Message != "invalid entry" {
		t.Errorf("Message = %q", apiErr.Message)
	}
}

// --- RemoveAccessControlLists ---

func TestRemoveAccessControlLists_ForwardsTokensWhenSet(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/accesscontrollists/ns-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("tokens"); got != "repoV2/proj-1,repoV2/proj-2" {
			t.Errorf("tokens = %q", got)
		}
		if r.URL.Query().Has("recurse") {
			t.Errorf("expected recurse to be absent when false, query = %q", r.URL.RawQuery)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.RemoveAccessControlLists(context.Background(), "ns-1", "repoV2/proj-1,repoV2/proj-2", false); err != nil {
		t.Fatal(err)
	}
}

// recurse is a real, documented parameter (confirmed against Microsoft's
// REST API docs): "if true and this is a hierarchical namespace, also
// remove child ACLs of the specified tokens."
func TestRemoveAccessControlLists_ForwardsRecurse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("recurse"); got != "true" {
			t.Errorf("recurse = %q, want true", got)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.RemoveAccessControlLists(context.Background(), "ns-1", "tok-1", true); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveAccessControlLists_OmitsTokensWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("tokens") {
			t.Errorf("expected tokens to be absent, query = %q", r.URL.RawQuery)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.RemoveAccessControlLists(context.Background(), "ns-1", "", false); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveAccessControlLists_EscapesNamespaceIDInPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/accesscontrollists/ns with space" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.RemoveAccessControlLists(context.Background(), "ns with space", "", false); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveAccessControlLists_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"cannot remove"}`, http.StatusForbidden)
	})
	defer srv.Close()

	err := svc.RemoveAccessControlLists(context.Background(), "ns-1", "tok-1", false)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusForbidden {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
	if apiErr.Message != "cannot remove" {
		t.Errorf("Message = %q", apiErr.Message)
	}
}
