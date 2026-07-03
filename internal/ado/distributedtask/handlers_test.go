// SPDX-License-Identifier: MIT

package distributedtask

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// These tests exercise the MCP tool handler layer: Input struct -> service ->
// structured output, with a nil request. They verify every input field is
// actually wired through to the HTTP request, not just that the service
// methods work when called directly.

func TestHandler_listVariableGroups_ForwardsAllFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/_apis/distributedtask/variablegroups" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("groupName") != "grp-1" || q.Get("actionFilter") != "manage" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"grp-1"}]}`))
	})
	defer srv.Close()

	in := ListVariableGroupsInput{Project: "proj1", GroupName: "grp-1", ActionFilter: "manage"}
	_, out, err := svc.listVariableGroups(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Name != "grp-1" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_listVariableGroups_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.listVariableGroups(context.Background(), nil, ListVariableGroupsInput{Project: "proj1"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getVariableGroup_UsesProjectAndGroupID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj2/_apis/distributedtask/variablegroups/42" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":42,"name":"grp-42","description":"d"}`))
	})
	defer srv.Close()

	_, out, err := svc.getVariableGroup(context.Background(), nil, GetVariableGroupInput{Project: "proj2", GroupID: 42})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 42 || out.Name != "grp-42" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_createVariableGroup_SendsProjectAndBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj3/_apis/distributedtask/variablegroups" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":7,"name":"grp-7"}`))
	})
	defer srv.Close()

	in := CreateVariableGroupInput{Project: "proj3", Body: map[string]any{"name": "grp-7", "type": "Vsts"}}
	_, out, err := svc.createVariableGroup(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 7 {
		t.Errorf("out = %+v", out)
	}
	if body["name"] != "grp-7" || body["type"] != "Vsts" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_createVariableGroup_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	in := CreateVariableGroupInput{Project: "proj3", Body: map[string]any{}}
	if _, _, err := svc.createVariableGroup(context.Background(), nil, in); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listEnvironments_UsesProject(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj4/_apis/distributedtask/environments" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":1,"name":"dev"},{"id":2,"name":"prod"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listEnvironments(context.Background(), nil, ListEnvironmentsInput{Project: "proj4"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || len(out.Items) != 2 {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_getEnvironment_UsesProjectAndEnvironmentID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj5/_apis/distributedtask/environments/5" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":5,"name":"staging"}`))
	})
	defer srv.Close()

	_, out, err := svc.getEnvironment(context.Background(), nil, GetEnvironmentInput{Project: "proj5", EnvironmentID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 5 || out.Name != "staging" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_createEnvironment_SendsProjectNameAndDescription(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj6/_apis/distributedtask/environments" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":9,"name":"env-9","description":"created"}`))
	})
	defer srv.Close()

	in := CreateEnvironmentInput{Project: "proj6", Name: "env-9", Description: "created"}
	_, out, err := svc.createEnvironment(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 9 || out.Name != "env-9" || out.Description != "created" {
		t.Errorf("out = %+v", out)
	}
	if body["name"] != "env-9" || body["description"] != "created" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_createEnvironment_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	in := CreateEnvironmentInput{Project: "proj6", Name: "env"}
	if _, _, err := svc.createEnvironment(context.Background(), nil, in); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listAgentPools_ForwardsAllFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/distributedtask/pools" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("poolName") != "default" || q.Get("poolType") != "automation" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"default","poolType":"automation"}]}`))
	})
	defer srv.Close()

	in := ListAgentPoolsInput{PoolName: "default", PoolType: "automation"}
	_, out, err := svc.listAgentPools(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Name != "default" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_listAgentPools_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.listAgentPools(context.Background(), nil, ListAgentPoolsInput{}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listSecureFiles_ForwardsProjectAndNamePattern(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj7/_apis/distributedtask/securefiles" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("namePattern") != "*.pfx" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"abc","name":"cert.pfx"}]}`))
	})
	defer srv.Close()

	in := ListSecureFilesInput{Project: "proj7", NamePattern: "*.pfx"}
	_, out, err := svc.listSecureFiles(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Name != "cert.pfx" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_listDeploymentGroups_ForwardsProjectAndName(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj8/_apis/distributedtask/deploymentgroups" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("name") != "dg-1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"dg-1"}]}`))
	})
	defer srv.Close()

	in := ListDeploymentGroupsInput{Project: "proj8", Name: "dg-1"}
	_, out, err := svc.listDeploymentGroups(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Name != "dg-1" {
		t.Errorf("out = %+v", out)
	}
}

// TestHandler_getDeploymentGroup_IncludeTargetsMapsToExpandMachines is the
// handler-level lock-in for GetDeploymentGroupInput.IncludeTargets ->
// GetDeploymentGroup(..., includeTargets) -> "expand=machines" query param.
// The service-level regression test already covers the singular-vs-plural
// query key bug; this confirms the handler actually passes the bool through
// rather than dropping it (the "field defined but never wired through" bug
// class this session focused on).
func TestHandler_getDeploymentGroup_IncludeTargetsMapsToExpandMachines(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj9/_apis/distributedtask/deploymentgroups/3" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$expand") != "machines" {
			t.Errorf("$expand = %q, want %q", q.Get("$expand"), "machines")
		}
		if q.Has("expand") || q.Has("expands") {
			t.Errorf("query incorrectly contains a non-$-prefixed expand key: %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"id":3,"name":"dg-3","machines":[{"id":1}]}`))
	})
	defer srv.Close()

	in := GetDeploymentGroupInput{Project: "proj9", DeploymentGroupID: 3, IncludeTargets: true}
	_, out, err := svc.getDeploymentGroup(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 3 || out.Machines == nil {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_getDeploymentGroup_NoExpandWhenIncludeTargetsFalse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("$expand") || q.Has("expand") || q.Has("expands") {
			t.Errorf("query = %q, want no expand param", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"id":3,"name":"dg-3"}`))
	})
	defer srv.Close()

	in := GetDeploymentGroupInput{Project: "proj9", DeploymentGroupID: 3, IncludeTargets: false}
	if _, _, err := svc.getDeploymentGroup(context.Background(), nil, in); err != nil {
		t.Fatal(err)
	}
}

func TestHandler_getDeploymentGroup_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	defer srv.Close()

	in := GetDeploymentGroupInput{Project: "proj9", DeploymentGroupID: 999}
	if _, _, err := svc.getDeploymentGroup(context.Background(), nil, in); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_createDeploymentGroup_SendsProjectNameAndDescription(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj10/_apis/distributedtask/deploymentgroups" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":8,"name":"dg-8","description":"created"}`))
	})
	defer srv.Close()

	in := CreateDeploymentGroupInput{Project: "proj10", Name: "dg-8", Description: "created"}
	_, out, err := svc.createDeploymentGroup(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 8 || out.Name != "dg-8" || out.Description != "created" {
		t.Errorf("out = %+v", out)
	}
	if body["name"] != "dg-8" || body["description"] != "created" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_createDeploymentGroup_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	defer srv.Close()

	in := CreateDeploymentGroupInput{Project: "proj10", Name: "dg"}
	if _, _, err := svc.createDeploymentGroup(context.Background(), nil, in); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_deleteDeploymentGroup_UsesProjectAndGroupID(t *testing.T) {
	var gotMethod, gotPath string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	in := DeleteDeploymentGroupInput{Project: "proj11", DeploymentGroupID: 6}
	_, out, err := svc.deleteDeploymentGroup(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
	if gotMethod != http.MethodDelete {
		t.Errorf("method = %q, want DELETE", gotMethod)
	}
	if gotPath != "/proj11/_apis/distributedtask/deploymentgroups/6" {
		t.Errorf("path = %q", gotPath)
	}
}

func TestHandler_deleteDeploymentGroup_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	in := DeleteDeploymentGroupInput{Project: "proj11", DeploymentGroupID: 999}
	_, out, err := svc.deleteDeploymentGroup(context.Background(), nil, in)
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestHandler_listDeploymentGroupTargets_ForwardsAllFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj12/_apis/distributedtask/deploymentgroups/4/targets" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "50" || q.Get("continuationToken") != "tok-1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"tags":["web"]}]}`))
	})
	defer srv.Close()

	in := ListDeploymentGroupTargetsInput{Project: "proj12", DeploymentGroupID: 4, Top: 50, ContinuationToken: "tok-1"}
	_, out, err := svc.listDeploymentGroupTargets(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 1 {
		t.Errorf("out = %+v", out)
	}
	if out.ContinuationToken != "tok-next" {
		t.Errorf("ContinuationToken = %q, want %q", out.ContinuationToken, "tok-next")
	}
}

func TestHandler_listDeploymentGroupTargets_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	in := ListDeploymentGroupTargetsInput{Project: "proj12", DeploymentGroupID: 4}
	if _, _, err := svc.listDeploymentGroupTargets(context.Background(), nil, in); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
