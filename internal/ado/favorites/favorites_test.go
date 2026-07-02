// SPDX-License-Identifier: MIT

package favorites

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// The Favorites API is organization-scoped only: a project-scoped path 404s
// against a live organization (a real bug this project hit), and it requires
// the "7.1-preview.1" api-version specifically ("7.1" is rejected). The
// client below is deliberately given a default api-version of plain "7.1" so
// these tests fail if the service ever stops pinning its own version.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

func TestList_OrgScopedNoProjectAndPinnedAPIVersion(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/favorite/favorites" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if strings.Contains(r.URL.Path, "proj") {
			t.Errorf("path must not contain a project segment: %s", r.URL.Path)
		}
		if v := r.URL.Query().Get("api-version"); v != "7.1-preview.1" {
			t.Errorf("api-version = %q, want 7.1-preview.1", v)
		}
		if got := r.URL.Query().Get("artifactTypes"); got != "Microsoft.TeamFoundation.Dashboards.Dashboard" {
			t.Errorf("artifactTypes = %q", got)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"f1","artifactType":"Dashboard"}]}`))
	})
	defer srv.Close()

	out, err := svc.List(context.Background(), "Microsoft.TeamFoundation.Dashboards.Dashboard")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("got %d favorites, want 1", len(out))
	}
	fav, ok := out[0].(map[string]any)
	if !ok || fav["id"] != "f1" {
		t.Errorf("favorite = %+v", out[0])
	}
}

func TestList_NoFilterOmitsArtifactTypes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if _, present := r.URL.Query()["artifactTypes"]; present {
			t.Errorf("artifactTypes should be absent, got %q", r.URL.Query().Get("artifactTypes"))
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, err := svc.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %d favorites, want 0", len(out))
	}
}

func TestList_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.List(context.Background(), ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestCreate_PostsOrgScopedWithRawBodyAndAPIVersion(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/favorite/favorites" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if strings.Contains(r.URL.Path, "proj") {
			t.Errorf("path must not contain a project segment: %s", r.URL.Path)
		}
		if v := r.URL.Query().Get("api-version"); v != "7.1-preview.1" {
			t.Errorf("api-version = %q, want 7.1-preview.1", v)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"f2","artifactId":"123"}`))
	})
	defer srv.Close()

	in := map[string]any{
		"artifactId":   "123",
		"artifactType": "Microsoft.TeamFoundation.WorkItemTracking.WorkItemQuery",
		"artifactName": "My Query",
		"artifactScope": map[string]any{
			"type": "Organization",
		},
	}
	out, err := svc.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if out["id"] != "f2" {
		t.Errorf("out = %+v", out)
	}
	if body["artifactId"] != "123" || body["artifactName"] != "My Query" {
		t.Errorf("posted body = %+v", body)
	}
	scope, ok := body["artifactScope"].(map[string]any)
	if !ok || scope["type"] != "Organization" {
		t.Errorf("artifactScope = %+v", body["artifactScope"])
	}
}

func TestCreate_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	if _, err := svc.Create(context.Background(), map[string]any{"artifactId": "x"}); err == nil {
		t.Fatal("expected error")
	}
}

func TestDelete_OrgScopedPathWithIDAndAPIVersion(t *testing.T) {
	var sawDelete bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		sawDelete = true
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/favorite/favorites/f1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if strings.Contains(r.URL.Path, "proj") {
			t.Errorf("path must not contain a project segment: %s", r.URL.Path)
		}
		if v := r.URL.Query().Get("api-version"); v != "7.1-preview.1" {
			t.Errorf("api-version = %q, want 7.1-preview.1", v)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.Delete(context.Background(), "f1"); err != nil {
		t.Fatal(err)
	}
	if !sawDelete {
		t.Fatal("expected a DELETE request")
	}
}

func TestDelete_PathEscapesID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/_apis/favorite/favorites/f%2F1" {
			t.Errorf("path = %q", r.URL.EscapedPath())
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.Delete(context.Background(), "f/1"); err != nil {
		t.Fatal(err)
	}
}

func TestDelete_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if err := svc.Delete(context.Background(), "missing"); err == nil {
		t.Fatal("expected error")
	}
}

// --- Handler-layer tests ---
//
// These re-verify, at the MCP handler layer (Input struct -> handler ->
// structured output), the two properties that matter most for this package:
// every request is organization-scoped only (no project segment anywhere in
// the path) and every request pins the "7.1-preview.1" api-version override
// rather than falling back to the client's default.

func TestHandler_list_OrgScopedPinnedVersionForwardsFilterAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/favorite/favorites" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if strings.Contains(r.URL.Path, "proj") {
			t.Errorf("path must not contain a project segment: %s", r.URL.Path)
		}
		if v := r.URL.Query().Get("api-version"); v != apiVersion {
			t.Errorf("api-version = %q, want %q", v, apiVersion)
		}
		if got := r.URL.Query().Get("artifactTypes"); got != "Microsoft.TeamFoundation.WorkItemTracking.WorkItemQuery" {
			t.Errorf("artifactTypes = %q", got)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"handler-fav-1"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.list(context.Background(), nil, ListInput{ArtifactTypes: "Microsoft.TeamFoundation.WorkItemTracking.WorkItemQuery"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 {
		t.Errorf("ListResult = %+v", out)
	}
	fav, ok := out.Items[0].(map[string]any)
	if !ok || fav["id"] != "handler-fav-1" {
		t.Errorf("item = %+v", out.Items[0])
	}
}

func TestHandler_list_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	_, _, err := svc.list(context.Background(), nil, ListInput{})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_create_OrgScopedPinnedVersionPostsBodyVerbatim(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/favorite/favorites" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if strings.Contains(r.URL.Path, "proj") {
			t.Errorf("path must not contain a project segment: %s", r.URL.Path)
		}
		if v := r.URL.Query().Get("api-version"); v != apiVersion {
			t.Errorf("api-version = %q, want %q", v, apiVersion)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"handler-fav-2","artifactId":"456"}`))
	})
	defer srv.Close()

	in := CreateInput{Body: map[string]any{
		"artifactId":   "456",
		"artifactType": "Microsoft.TeamFoundation.Dashboards.Dashboard",
		"artifactName": "Handler Dashboard",
	}}
	_, out, err := svc.create(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out["id"] != "handler-fav-2" {
		t.Errorf("out = %+v", out)
	}
	if body["artifactId"] != "456" || body["artifactName"] != "Handler Dashboard" {
		t.Errorf("posted body = %+v", body)
	}
}

func TestHandler_create_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	_, _, err := svc.create(context.Background(), nil, CreateInput{Body: map[string]any{"artifactId": "x"}})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_delete_OrgScopedPinnedVersionSendsDeleteAndReturnsEmptyStruct(t *testing.T) {
	var sawDelete bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		sawDelete = true
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/favorite/favorites/handler-fav-3" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if strings.Contains(r.URL.Path, "proj") {
			t.Errorf("path must not contain a project segment: %s", r.URL.Path)
		}
		if v := r.URL.Query().Get("api-version"); v != apiVersion {
			t.Errorf("api-version = %q, want %q", v, apiVersion)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.delete(context.Background(), nil, DeleteInput{FavoriteID: "handler-fav-3"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
	if !sawDelete {
		t.Error("expected a DELETE request")
	}
}

func TestHandler_delete_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	_, out, err := svc.delete(context.Background(), nil, DeleteInput{FavoriteID: "missing"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}
