// SPDX-License-Identifier: MIT

package serviceendpoint

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// serviceendpoint uses the Org host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

func TestListEndpoints_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/serviceendpoint/endpoints" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("type") != "github" {
			t.Errorf("type = %q", q.Get("type"))
		}
		if q.Get("authSchemes") != "Token" {
			t.Errorf("authSchemes = %q", q.Get("authSchemes"))
		}
		if q.Get("includeFailed") != "true" {
			t.Errorf("includeFailed = %q", q.Get("includeFailed"))
		}
		if q.Get("includeDetails") != "true" {
			t.Errorf("includeDetails = %q", q.Get("includeDetails"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"e1","name":"GitHub","type":"github"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListEndpoints(context.Background(), "proj", "github", "Token", true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "e1" || out[0].Name != "GitHub" || out[0].Type != "github" {
		t.Errorf("got %+v", out)
	}
}

func TestListEndpoints_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, k := range []string{"type", "authSchemes", "includeFailed", "includeDetails"} {
			if q.Has(k) {
				t.Errorf("expected %q to be absent, query = %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, err := svc.ListEndpoints(context.Background(), "proj", "", "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
}

func TestGetEndpoint(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/serviceendpoint/endpoints/e1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"e1","name":"GitHub","type":"github","url":"https://github.com","isShared":true,"isReady":true}`))
	})
	defer srv.Close()

	out, err := svc.GetEndpoint(context.Background(), "proj", "e1")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "e1" || out.Name != "GitHub" || out.Type != "github" || out.URL != "https://github.com" || !out.IsShared || !out.IsReady {
		t.Errorf("got %+v", out)
	}
}

func TestGetEndpoint_NotFound(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"endpoint not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	out, err := svc.GetEndpoint(context.Background(), "proj", "missing")
	if err == nil {
		t.Fatal("expected error")
	}
	if out != nil {
		t.Errorf("expected nil result, got %+v", out)
	}
	if !strings.Contains(err.Error(), "endpoint not found") {
		t.Errorf("error = %v", err)
	}
}

func TestListTypes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/serviceendpoint/types" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"name":"github","displayName":"GitHub"},{"name":"azurerm","displayName":"Azure Resource Manager"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Name != "github" || out[1].DisplayName != "Azure Resource Manager" {
		t.Errorf("got %+v", out)
	}
}

// CreateEndpoint's "Endpoints - Create" is organization-scoped (no project
// path segment), confirmed against Microsoft's REST API docs; project
// scoping happens via serviceEndpointProjectReferences in the body.
func TestCreateEndpoint_OrgScopedPathAndRawBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/serviceendpoint/endpoints" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if strings.Contains(r.URL.Path, "endpoints/") {
			t.Errorf("create path should not include an endpoint id segment: %q", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"e2","name":"New Endpoint","type":"github"}`))
	})
	defer srv.Close()

	reqBody := map[string]any{
		"name": "New Endpoint",
		"type": "github",
		"serviceEndpointProjectReferences": []map[string]any{
			{"projectReference": map[string]any{"id": "proj-id"}},
		},
	}
	out, err := svc.CreateEndpoint(context.Background(), reqBody)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "e2" || out.Name != "New Endpoint" {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "New Endpoint" || body["type"] != "github" {
		t.Errorf("body = %v", body)
	}
	if _, ok := body["serviceEndpointProjectReferences"]; !ok {
		t.Errorf("body missing serviceEndpointProjectReferences: %v", body)
	}
}

// UpdateEndpoint's "Endpoints - Update Service Endpoint" is likewise
// organization-scoped, confirmed against Microsoft's REST API docs.
func TestUpdateEndpoint_OrgScopedPathAndRawBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/_apis/serviceendpoint/endpoints/e1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"e1","name":"Renamed","type":"github"}`))
	})
	defer srv.Close()

	out, err := svc.UpdateEndpoint(context.Background(), "e1", map[string]any{"name": "Renamed"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "Renamed" {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "Renamed" {
		t.Errorf("body = %v", body)
	}
}

// TestDeleteEndpoint_IsOrgScopedNotProjectScoped is the critical contrast test:
// unlike Create/Update, Delete has NO project segment in its path and instead
// carries the target project(s) via the projectIds query parameter.
func TestDeleteEndpoint_IsOrgScopedNotProjectScoped(t *testing.T) {
	var gotMethod, gotPath, gotQuery string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	err := svc.DeleteEndpoint(context.Background(), "e1", "proj-id-1,proj-id-2")
	if err != nil {
		t.Fatal(err)
	}

	if gotMethod != http.MethodDelete {
		t.Errorf("method = %q, want DELETE", gotMethod)
	}
	if gotPath != "/_apis/serviceendpoint/endpoints/e1" {
		t.Errorf("path = %q, want no project segment", gotPath)
	}
	if strings.Contains(gotPath, "/proj") {
		t.Errorf("path %q unexpectedly appears project-scoped", gotPath)
	}
	q, err := url.ParseQuery(gotQuery)
	if err != nil {
		t.Fatal(err)
	}
	if q.Get("projectIds") != "proj-id-1,proj-id-2" {
		t.Errorf("projectIds = %q, query = %q", q.Get("projectIds"), gotQuery)
	}
}

// Create, Update, and Delete are all organization-scoped -- none puts a
// project segment in the path (project scoping for Create/Update happens via
// serviceEndpointProjectReferences in the body instead), confirmed against
// Microsoft's REST API docs.
func TestCreateUpdateDeleteEndpoint_AreAllOrgScoped(t *testing.T) {
	var createPath, updatePath, deletePath string

	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			createPath = r.URL.Path
		case http.MethodPut:
			updatePath = r.URL.Path
		case http.MethodDelete:
			deletePath = r.URL.Path
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write([]byte(`{"id":"e1"}`))
	})
	defer srv.Close()

	if _, err := svc.CreateEndpoint(context.Background(), map[string]any{"name": "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateEndpoint(context.Background(), "e1", map[string]any{"name": "y"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteEndpoint(context.Background(), "e1", "proj-id"); err != nil {
		t.Fatal(err)
	}

	for name, path := range map[string]string{"create": createPath, "update": updatePath, "delete": deletePath} {
		if strings.Contains(path, "/proj") {
			t.Errorf("%s path = %q unexpectedly appears project-scoped", name, path)
		}
	}
}

func TestDeleteEndpoint_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"cannot delete endpoint in use"}`, http.StatusConflict)
	})
	defer srv.Close()

	err := svc.DeleteEndpoint(context.Background(), "e1", "proj-id")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "cannot delete endpoint in use") {
		t.Errorf("error = %v", err)
	}
}
