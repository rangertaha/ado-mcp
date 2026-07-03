// SPDX-License-Identifier: MIT

package release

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

// release uses the VSRM host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{VSRM: c}}, srv
}

func TestListReleases_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/release/releases" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("definitionId") != "9" || q.Get("$top") != "3" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("createdBy") != "user-1" || q.Get("minCreatedTime") != "2024-01-01" || q.Get("maxCreatedTime") != "2024-02-01" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("statusFilter") != "active" || q.Get("environmentStatusFilter") != "4" || q.Get("sourceBranchFilter") != "refs/heads/main" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("searchText") != "hotfix" || q.Get("tagFilter") != "prod" || q.Get("queryOrder") != "descending" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":11,"name":"Release-11","status":"active"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListReleases(context.Background(), "proj", 9, 3, "user-1", "2024-01-01", "2024-02-01", "active", 4, "refs/heads/main", "hotfix", "prod", "descending", "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 11 || out[0].Status != "active" {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestCreateRelease_PostsDefinitionAndDescription(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/release/releases" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":12,"name":"Release-12"}`))
	})
	defer srv.Close()

	out, err := svc.CreateRelease(context.Background(), "proj", 9, "ship it")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 12 {
		t.Errorf("id = %d", out.ID)
	}
	// definitionId is JSON-decoded as a float64.
	if body["definitionId"].(float64) != 9 || body["description"] != "ship it" {
		t.Errorf("body = %v", body)
	}
}

func TestUpdateApproval_PatchesStatus(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj/_apis/release/approvals/55" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":55,"status":"approved"}`))
	})
	defer srv.Close()

	out, err := svc.UpdateApproval(context.Background(), "proj", 55, "approved", "ok")
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "approved" {
		t.Errorf("status = %q", out.Status)
	}
	if body["status"] != "approved" || body["comments"] != "ok" {
		t.Errorf("body = %v", body)
	}
}

func TestListReleases_OmitsFiltersWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, key := range []string{
			"definitionId", "$top", "createdBy", "minCreatedTime", "maxCreatedTime",
			"statusFilter", "environmentStatusFilter", "sourceBranchFilter",
			"searchText", "tagFilter", "queryOrder", "continuationToken",
		} {
			if q.Get(key) != "" {
				t.Errorf("expected %q to be absent, query = %q", key, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListReleases(context.Background(), "proj", 0, 0, "", "", "", "", 0, "", "", "", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListReleases_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListReleases(context.Background(), "proj", 0, 0, "", "", "", "", 0, "", "", "", "", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestListDefinitions(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/release/definitions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q", r.URL.Query().Get("continuationToken"))
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"Prod-Release"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListDefinitions(context.Background(), "proj", "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 1 || out[0].Name != "Prod-Release" {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestGetRelease(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/release/releases/11" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":11,"name":"Release-11","status":"active"}`))
	})
	defer srv.Close()

	out, err := svc.GetRelease(context.Background(), "proj", 11)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 11 || out.Status != "active" {
		t.Errorf("got %+v", out)
	}
}

func TestListDeployments_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/release/deployments" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("definitionId") != "9" || q.Get("$top") != "5" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("createdBy") != "user-1" || q.Get("minStartedTime") != "2024-01-01" || q.Get("maxStartedTime") != "2024-02-01" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("deploymentStatus") != "succeeded" || q.Get("operationStatus") != "queued" || q.Get("sourceBranch") != "refs/heads/main" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":33,"deploymentStatus":"succeeded"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListDeployments(context.Background(), "proj", 9, 5, "user-1", "2024-01-01", "2024-02-01", "succeeded", "queued", "refs/heads/main", "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 33 {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListDeployments_OmitsFiltersWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, key := range []string{
			"definitionId", "$top", "createdBy", "minStartedTime", "maxStartedTime",
			"deploymentStatus", "operationStatus", "sourceBranch", "continuationToken",
		} {
			if q.Get(key) != "" {
				t.Errorf("expected %q to be absent, query = %q", key, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListDeployments(context.Background(), "proj", 0, 0, "", "", "", "", "", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListDeployments_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListDeployments(context.Background(), "proj", 0, 0, "", "", "", "", "", "", ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestListApprovals_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/release/approvals" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("statusFilter") != "pending" || q.Get("assignedToFilter") != "user-2" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":66,"status":"pending"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListApprovals(context.Background(), "proj", "pending", "user-2")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 66 {
		t.Errorf("got %+v", out)
	}
}

func TestListApprovals_OmitsFiltersWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("statusFilter") != "" || q.Get("assignedToFilter") != "" {
			t.Errorf("expected filters absent, query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListApprovals(context.Background(), "proj", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListManualInterventions(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/release/releases/11/manualinterventions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"mi-1","status":"pending"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListManualInterventions(context.Background(), "proj", 11)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Status != "pending" {
		t.Errorf("got %+v", out)
	}
}

func TestUpdateManualIntervention_PatchesStatusAndComment(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj/_apis/release/releases/11/manualinterventions/2" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":2,"status":"approved"}`))
	})
	defer srv.Close()

	out, err := svc.UpdateManualIntervention(context.Background(), "proj", 11, 2, "approved", "go ahead")
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "approved" {
		t.Errorf("status = %q", out.Status)
	}
	if body["status"] != "approved" || body["comment"] != "go ahead" {
		t.Errorf("body = %v", body)
	}
}

func TestDeployEnvironment_PatchesStatus(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj/_apis/release/releases/11/environments/4" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":4,"status":"inProgress"}`))
	})
	defer srv.Close()

	out, err := svc.DeployEnvironment(context.Background(), "proj", 11, 4)
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "inProgress" {
		t.Errorf("status = %q", out.Status)
	}
	if body["status"] != "inProgress" {
		t.Errorf("body = %v", body)
	}
}

func TestGetDefinition_ReturnsRawMap(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/release/definitions/4" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":4,"name":"Prod-Release","revision":2}`))
	})
	defer srv.Close()

	out, err := svc.GetDefinition(context.Background(), "proj", 4)
	if err != nil {
		t.Fatal(err)
	}
	if out["id"].(float64) != 4 || out["name"] != "Prod-Release" {
		t.Errorf("got %+v", out)
	}
}

func TestCreateDefinition_PostsBodyUnmodified(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/release/definitions" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":10,"name":"New-Release"}`))
	})
	defer srv.Close()

	in := map[string]any{"name": "New-Release", "environments": []any{}}
	out, err := svc.CreateDefinition(context.Background(), "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	if out["id"].(float64) != 10 {
		t.Errorf("out = %+v", out)
	}
	if body["name"] != "New-Release" {
		t.Errorf("body = %v", body)
	}
	if _, ok := body["environments"]; !ok {
		t.Errorf("body missing environments key: %v", body)
	}
}

// UpdateDefinition is unusual: Azure DevOps updates release definitions via
// PUT to the definitions *collection* endpoint, not a per-ID route. This test
// specifically asserts no id segment is appended to the path.
func TestUpdateDefinition_PutsToCollectionWithoutIDSegment(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/proj/_apis/release/definitions" {
			t.Errorf("path = %q, want collection path with no id segment", r.URL.Path)
		}
		if strings.Contains(strings.TrimPrefix(r.URL.Path, "/proj/_apis/release/definitions"), "/") {
			t.Errorf("path contains an unexpected extra segment: %q", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":4,"name":"Prod-Release","revision":3}`))
	})
	defer srv.Close()

	in := map[string]any{"id": float64(4), "revision": float64(2), "name": "Prod-Release"}
	out, err := svc.UpdateDefinition(context.Background(), "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	if out["revision"].(float64) != 3 {
		t.Errorf("out = %+v", out)
	}
	if body["id"].(float64) != 4 || body["revision"].(float64) != 2 || body["name"] != "Prod-Release" {
		t.Errorf("body = %v", body)
	}
}

func TestDeleteDefinition_SendsDelete(t *testing.T) {
	called := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/_apis/release/definitions/4" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeleteDefinition(context.Background(), "proj", 4); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("expected DELETE request to reach the server")
	}
}

func TestDeleteDefinition_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if err := svc.DeleteDefinition(context.Background(), "proj", 4); err == nil {
		t.Fatal("expected error")
	}
}
