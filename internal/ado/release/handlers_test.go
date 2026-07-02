// SPDX-License-Identifier: MIT

package release

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// Handler-layer tests: input struct -> service (VSRM host) -> structured output.

func TestHandler_listReleases_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":11,"name":"R-11","status":"active"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listReleases(context.Background(), nil, ListReleasesInput{Project: "p", DefinitionID: 9, Top: 3})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 11 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_createRelease_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":12,"name":"R-12"}`))
	})
	defer srv.Close()

	_, out, err := svc.createRelease(context.Background(), nil, CreateReleaseInput{Project: "p", DefinitionID: 9, Description: "go"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 12 {
		t.Errorf("release = %+v", out)
	}
}

func TestHandler_updateApproval_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":55,"status":"approved"}`))
	})
	defer srv.Close()

	_, out, err := svc.updateApproval(context.Background(), nil, UpdateApprovalInput{Project: "p", ApprovalID: 55, Status: "approved", Comments: "ok"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Status != "approved" {
		t.Errorf("approval = %+v", out)
	}
}

func TestHandler_listApprovals_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"access denied"}`))
	})
	defer srv.Close()

	_, _, err := svc.listApprovals(context.Background(), nil, ListApprovalsInput{Project: "p", StatusFilter: "pending"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getDefinition_ReturnsRawMap(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":4,"name":"Prod-Release"}`))
	})
	defer srv.Close()

	_, out, err := svc.getDefinition(context.Background(), nil, DefinitionInput{Project: "p", DefinitionID: 4})
	if err != nil {
		t.Fatal(err)
	}
	if out["id"].(float64) != 4 {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_deleteDefinition_ReturnsEmptyStructOnSuccess(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.deleteDefinition(context.Background(), nil, DefinitionInput{Project: "p", DefinitionID: 4})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_deleteDefinition_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, out, err := svc.deleteDefinition(context.Background(), nil, DefinitionInput{Project: "p", DefinitionID: 4})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

func TestHandler_listDefinitions_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/release/definitions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"Prod-Release"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listDefinitions(context.Background(), nil, ProjectInput{Project: "proj"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 1 || out.Items[0].Name != "Prod-Release" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getRelease_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/release/releases/11" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":11,"name":"Release-11","status":"active"}`))
	})
	defer srv.Close()

	_, out, err := svc.getRelease(context.Background(), nil, ReleaseInput{Project: "proj", ReleaseID: 11})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 11 || out.Status != "active" {
		t.Errorf("release = %+v", out)
	}
}

func TestHandler_listDeployments_ForwardsAllFilters(t *testing.T) {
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
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":33,"deploymentStatus":"succeeded"}]}`))
	})
	defer srv.Close()

	in := ListDeploymentsInput{
		Project:          "proj",
		DefinitionID:     9,
		Top:              5,
		CreatedBy:        "user-1",
		MinStartedTime:   "2024-01-01",
		MaxStartedTime:   "2024-02-01",
		DeploymentStatus: "succeeded",
		OperationStatus:  "queued",
		SourceBranch:     "refs/heads/main",
	}
	_, out, err := svc.listDeployments(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 33 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listDeployments_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listDeployments(context.Background(), nil, ListDeploymentsInput{Project: "proj"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listManualInterventions_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/release/releases/11/manualinterventions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"mi-1","status":"pending"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listManualInterventions(context.Background(), nil, ListManualInterventionsInput{Project: "proj", ReleaseID: 11})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Status != "pending" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_updateManualIntervention_PatchesStatusAndComment(t *testing.T) {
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

	in := UpdateManualInterventionInput{Project: "proj", ReleaseID: 11, InterventionID: 2, Status: "approved", Comment: "go ahead"}
	_, out, err := svc.updateManualIntervention(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Status != "approved" {
		t.Errorf("intervention = %+v", out)
	}
	if body["status"] != "approved" || body["comment"] != "go ahead" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_deployEnvironment_PatchesStatusAndReturnsPointer(t *testing.T) {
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

	_, out, err := svc.deployEnvironment(context.Background(), nil, DeployEnvironmentInput{Project: "proj", ReleaseID: 11, EnvironmentID: 4})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Status != "inProgress" {
		t.Errorf("environment = %+v", out)
	}
	if body["status"] != "inProgress" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_createDefinition_PostsBodyAndReturnsMap(t *testing.T) {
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

	in := CreateDefinitionInput{Project: "proj", Body: map[string]any{"name": "New-Release", "environments": []any{}}}
	_, out, err := svc.createDefinition(context.Background(), nil, in)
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

func TestHandler_updateDefinition_PutsToCollectionWithBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj/_apis/release/definitions" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":4,"name":"Prod-Release","revision":3}`))
	})
	defer srv.Close()

	in := UpdateDefinitionInput{Project: "proj", Body: map[string]any{"id": float64(4), "revision": float64(2), "name": "Prod-Release"}}
	_, out, err := svc.updateDefinition(context.Background(), nil, in)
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
