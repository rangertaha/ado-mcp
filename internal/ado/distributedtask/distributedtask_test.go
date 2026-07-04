// SPDX-License-Identifier: MIT

package distributedtask

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// distributedtask uses the primary organization host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

// --- ListVariableGroups ---

func TestListVariableGroups_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/distributedtask/variablegroups" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("groupName") != "group-1" || q.Get("actionFilter") != "manage" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"group-1"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListVariableGroups(context.Background(), "proj", "group-1", "manage")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 1 || out[0].Name != "group-1" {
		t.Errorf("got %+v", out)
	}
}

func TestListVariableGroups_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("groupName") || q.Has("actionFilter") {
			t.Errorf("query = %q, want no filters", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListVariableGroups(context.Background(), "proj", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListVariableGroups_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, err := svc.ListVariableGroups(context.Background(), "proj", "", ""); err == nil {
		t.Fatal("expected error")
	}
}

// --- GetVariableGroup ---

func TestGetVariableGroup_Path(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/distributedtask/variablegroups/42" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":42,"name":"group-42","description":"d"}`))
	})
	defer srv.Close()

	out, err := svc.GetVariableGroup(context.Background(), "proj", 42)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 42 || out.Name != "group-42" || out.Description != "d" {
		t.Errorf("got %+v", out)
	}
}

func TestGetVariableGroup_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, err := svc.GetVariableGroup(context.Background(), "proj", 999); err == nil {
		t.Fatal("expected error")
	}
}

// --- CreateVariableGroup ---

// CreateVariableGroup's "Variablegroups - Add" endpoint is organization-scoped
// (no project path segment), confirmed against Microsoft's REST API docs, and
// project scoping happens via variableGroupProjectReferences in the body.
func TestCreateVariableGroup_PassesRawBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/distributedtask/variablegroups" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":7,"name":"group-7"}`))
	})
	defer srv.Close()

	in := map[string]any{
		"name":      "group-7",
		"type":      "Vsts",
		"variables": map[string]any{"key": map[string]any{"value": "val"}},
	}
	out, err := svc.CreateVariableGroup(context.Background(), "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 7 || out.Name != "group-7" {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "group-7" || body["type"] != "Vsts" {
		t.Errorf("body = %v", body)
	}
	vars, ok := body["variables"].(map[string]any)
	if !ok {
		t.Fatalf("variables not passed through: %v", body)
	}
	key, ok := vars["key"].(map[string]any)
	if !ok || key["value"] != "val" {
		t.Errorf("nested variables not passed through: %v", vars)
	}
	refs, ok := body["variableGroupProjectReferences"].([]any)
	if !ok || len(refs) != 1 {
		t.Fatalf("variableGroupProjectReferences not populated from project: %v", body["variableGroupProjectReferences"])
	}
	ref, ok := refs[0].(map[string]any)
	if !ok {
		t.Fatalf("variableGroupProjectReferences[0] = %v", refs[0])
	}
	projRef, ok := ref["projectReference"].(map[string]any)
	if !ok || projRef["name"] != "proj" {
		t.Errorf("projectReference = %v, want name %q", ref["projectReference"], "proj")
	}
	if ref["name"] != "group-7" {
		t.Errorf("variableGroupProjectReferences[0].name = %v, want %q", ref["name"], "group-7")
	}
}

func TestCreateVariableGroup_DoesNotOverrideExplicitProjectReferences(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":7,"name":"group-7"}`))
	})
	defer srv.Close()

	explicit := []map[string]any{{"projectReference": map[string]any{"name": "other-proj"}}}
	in := map[string]any{"name": "group-7", "variableGroupProjectReferences": explicit}
	if _, err := svc.CreateVariableGroup(context.Background(), "proj", in); err != nil {
		t.Fatal(err)
	}
	refs, ok := body["variableGroupProjectReferences"].([]any)
	if !ok || len(refs) != 1 {
		t.Fatalf("variableGroupProjectReferences = %v", body["variableGroupProjectReferences"])
	}
	ref := refs[0].(map[string]any)
	projRef := ref["projectReference"].(map[string]any)
	if projRef["name"] != "other-proj" {
		t.Errorf("caller-supplied variableGroupProjectReferences was overridden: %v", ref)
	}
}

func TestCreateVariableGroup_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"invalid"}`))
	})
	defer srv.Close()

	if _, err := svc.CreateVariableGroup(context.Background(), "proj", map[string]any{"name": "x"}); err == nil {
		t.Fatal("expected error")
	}
}

// --- ListEnvironments ---

// ListEnvironments's continuation token is returned via the
// X-MS-ContinuationToken response header, not the body, confirmed against
// Microsoft's REST API docs.
func TestListEnvironments_Path(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/distributedtask/environments" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q, want %q", r.URL.Query().Get("continuationToken"), "tok-1")
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":1,"name":"dev"},{"id":2,"name":"prod"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListEnvironments(context.Background(), "proj", "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Name != "dev" || out[1].Name != "prod" {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListEnvironments_OmitsContinuationTokenWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("continuationToken") {
			t.Errorf("expected no continuationToken param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListEnvironments(context.Background(), "proj", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListEnvironments_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.ListEnvironments(context.Background(), "proj", ""); err == nil {
		t.Fatal("expected error")
	}
}

// --- GetEnvironment ---

func TestGetEnvironment_Path(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/distributedtask/environments/5" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":5,"name":"staging"}`))
	})
	defer srv.Close()

	out, err := svc.GetEnvironment(context.Background(), "proj", 5)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 5 || out.Name != "staging" {
		t.Errorf("got %+v", out)
	}
}

func TestGetEnvironment_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	defer srv.Close()

	if _, err := svc.GetEnvironment(context.Background(), "proj", 999); err == nil {
		t.Fatal("expected error")
	}
}

// --- CreateEnvironment ---

func TestCreateEnvironment_PostsNameAndDescription(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/distributedtask/environments" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":9,"name":"env-9","description":"created"}`))
	})
	defer srv.Close()

	out, err := svc.CreateEnvironment(context.Background(), "proj", "env-9", "created")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 9 || out.Name != "env-9" || out.Description != "created" {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "env-9" || body["description"] != "created" {
		t.Errorf("body = %v", body)
	}
}

func TestCreateEnvironment_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	defer srv.Close()

	if _, err := svc.CreateEnvironment(context.Background(), "proj", "env", "desc"); err == nil {
		t.Fatal("expected error")
	}
}

// --- ListAgentPools ---

func TestListAgentPools_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/distributedtask/pools" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("poolName") != "default" || q.Get("poolType") != "automation" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"default","isHosted":false,"poolType":"automation"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListAgentPools(context.Background(), "default", "automation")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "default" || out[0].PoolType != "automation" {
		t.Errorf("got %+v", out)
	}
}

func TestListAgentPools_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("poolName") || q.Has("poolType") {
			t.Errorf("query = %q, want no filters", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListAgentPools(context.Background(), "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListAgentPools_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.ListAgentPools(context.Background(), "", ""); err == nil {
		t.Fatal("expected error")
	}
}

// --- ListSecureFiles ---

func TestListSecureFiles_ForwardsFilter(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/distributedtask/securefiles" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("namePattern") != "*.pfx" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"abc","name":"cert.pfx"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListSecureFiles(context.Background(), "proj", "*.pfx")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "cert.pfx" {
		t.Errorf("got %+v", out)
	}
}

func TestListSecureFiles_OmitsUnsetFilter(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("namePattern") {
			t.Errorf("query = %q, want no namePattern", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListSecureFiles(context.Background(), "proj", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListSecureFiles_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.ListSecureFiles(context.Background(), "proj", ""); err == nil {
		t.Fatal("expected error")
	}
}

// --- ListDeploymentGroups ---

// ListDeploymentGroups's continuation token is returned via the
// X-MS-ContinuationToken response header, not the body, confirmed against
// Microsoft's REST API docs.
func TestListDeploymentGroups_ForwardsFilter(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/distributedtask/deploymentgroups" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("name") != "dg-1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if r.URL.Query().Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q, want %q", r.URL.Query().Get("continuationToken"), "tok-1")
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"dg-1"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListDeploymentGroups(context.Background(), "proj", "dg-1", "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "dg-1" {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListDeploymentGroups_OmitsUnsetFilter(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("name") {
			t.Errorf("query = %q, want no name filter", r.URL.RawQuery)
		}
		if r.URL.Query().Has("continuationToken") {
			t.Errorf("expected no continuationToken param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListDeploymentGroups(context.Background(), "proj", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListDeploymentGroups_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.ListDeploymentGroups(context.Background(), "proj", "", ""); err == nil {
		t.Fatal("expected error")
	}
}

// --- GetDeploymentGroup ---
//
// Regression coverage: a prior implementation set the query parameter as
// "expands" (plural), then a later "fix" changed it to "expand" -- still
// wrong. The real Azure DevOps parameter is "$expand" (confirmed against
// Microsoft's REST API docs). Any of the wrong keys means the server never
// receives the expand instruction and machines are silently omitted.

func TestGetDeploymentGroup_IncludeTargetsSetsExpandMachines(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/distributedtask/deploymentgroups/3" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		// CRITICAL regression assertion: the key must be "$expand", not the
		// previously-tried "expand" or "expands".
		if q.Get("$expand") != "machines" {
			t.Errorf("$expand query = %q, want %q", q.Get("$expand"), "machines")
		}
		if q.Has("expand") || q.Has("expands") {
			t.Errorf("query incorrectly contains a non-$-prefixed expand key: %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"id":3,"name":"dg-3","machines":[{"id":1}]}`))
	})
	defer srv.Close()

	out, err := svc.GetDeploymentGroup(context.Background(), "proj", 3, true)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 3 || out.Machines == nil {
		t.Errorf("got %+v", out)
	}
}

// TestGetDeploymentGroup_WrongKeyWouldFail documents, in executable form, that
// an assertion pinned to either of the old buggy keys does not describe
// actual behavior: the service never sets them, so asserting their presence
// would fail. This guards against either regression being silently
// reintroduced.
func TestGetDeploymentGroup_WrongKeyWouldFail(t *testing.T) {
	var gotQuery url.Values
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		_, _ = w.Write([]byte(`{"id":3,"name":"dg-3"}`))
	})
	defer srv.Close()

	if _, err := svc.GetDeploymentGroup(context.Background(), "proj", 3, true); err != nil {
		t.Fatal(err)
	}
	// Assertions pinned to either old buggy key must NOT hold: the service
	// never sets "expands" or unprefixed "expand".
	if gotQuery.Get("expands") == "machines" {
		t.Fatalf("query used buggy plural key: %q", gotQuery.Encode())
	}
	if gotQuery.Get("expand") == "machines" {
		t.Fatalf("query used buggy unprefixed key: %q", gotQuery.Encode())
	}
	if gotQuery.Get("$expand") != "machines" {
		t.Errorf("$expand query = %q, want %q", gotQuery.Get("$expand"), "machines")
	}
}

func TestGetDeploymentGroup_NoExpandWhenNotRequested(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("$expand") || q.Has("expand") || q.Has("expands") {
			t.Errorf("query = %q, want no expand param", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"id":3,"name":"dg-3"}`))
	})
	defer srv.Close()

	if _, err := svc.GetDeploymentGroup(context.Background(), "proj", 3, false); err != nil {
		t.Fatal(err)
	}
}

func TestGetDeploymentGroup_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	defer srv.Close()

	if _, err := svc.GetDeploymentGroup(context.Background(), "proj", 999, false); err == nil {
		t.Fatal("expected error")
	}
}

// --- CreateDeploymentGroup ---

func TestCreateDeploymentGroup_PostsNameAndDescription(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/distributedtask/deploymentgroups" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":8,"name":"dg-8","description":"created"}`))
	})
	defer srv.Close()

	out, err := svc.CreateDeploymentGroup(context.Background(), "proj", "dg-8", "created")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 8 || out.Name != "dg-8" || out.Description != "created" {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "dg-8" || body["description"] != "created" {
		t.Errorf("body = %v", body)
	}
}

func TestCreateDeploymentGroup_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	defer srv.Close()

	if _, err := svc.CreateDeploymentGroup(context.Background(), "proj", "dg", "desc"); err == nil {
		t.Fatal("expected error")
	}
}

// --- DeleteDeploymentGroup ---

func TestDeleteDeploymentGroup_Path(t *testing.T) {
	called := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/_apis/distributedtask/deploymentgroups/6" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeleteDeploymentGroup(context.Background(), "proj", 6); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("expected DELETE request")
	}
}

func TestDeleteDeploymentGroup_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if err := svc.DeleteDeploymentGroup(context.Background(), "proj", 999); err == nil {
		t.Fatal("expected error")
	}
}

// --- ListDeploymentGroupTargets ---

func TestListDeploymentGroupTargets_ForwardsPaging(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/distributedtask/deploymentgroups/4/targets" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "50" || q.Get("continuationToken") != "tok-1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"tags":["web"]}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListDeploymentGroupTargets(context.Background(), "proj", 4, 50, "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 1 || len(out[0].Tags) != 1 || out[0].Tags[0] != "web" {
		t.Errorf("got %+v", out)
	}
	// The next-page token comes back on the response header, not the JSON
	// body -- without capturing it, pagination silently truncates after the
	// first page.
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListDeploymentGroupTargets_OmitsUnsetPaging(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("$top") || q.Has("continuationToken") {
			t.Errorf("query = %q, want no paging params", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListDeploymentGroupTargets(context.Background(), "proj", 4, 0, "")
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

func TestListDeploymentGroupTargets_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.ListDeploymentGroupTargets(context.Background(), "proj", 4, 0, ""); err == nil {
		t.Fatal("expected error")
	}
}
