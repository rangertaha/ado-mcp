// SPDX-License-Identifier: MIT

package pipelines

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

func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

// ListPipelines's continuation token is returned via the
// X-MS-ContinuationToken response header, not the body, confirmed against
// Microsoft's REST API docs.
func TestListPipelines(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/pipelines" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("$top") != "5" {
			t.Errorf("$top = %q", r.URL.RawQuery)
		}
		if r.URL.Query().Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q, want %q", r.URL.Query().Get("continuationToken"), "tok-1")
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":3,"name":"CI"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListPipelines(context.Background(), "proj", 5, "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 3 || out[0].Name != "CI" {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

// GetBuildLog returns a plain-text (non-JSON) body via the raw-body path.
func TestGetBuildLog_RawText(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds/5/logs/2" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "line1\nline2\n")
	})
	defer srv.Close()

	log, err := svc.GetBuildLog(context.Background(), "proj", 5, 2)
	if err != nil {
		t.Fatal(err)
	}
	if log != "line1\nline2\n" {
		t.Errorf("log = %q", log)
	}
}

func TestCancelBuild_PatchesStatus(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %s", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":5,"status":"cancelling"}`))
	})
	defer srv.Close()

	out, err := svc.CancelBuild(context.Background(), "proj", 5)
	if err != nil {
		t.Fatal(err)
	}
	if body["status"] != "cancelling" {
		t.Errorf("body = %v", body)
	}
	if out.ID != 5 {
		t.Errorf("out = %+v", out)
	}
}

func TestGetPipeline(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/pipelines/3" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":3,"name":"CI","revision":2}`))
	})
	defer srv.Close()

	out, err := svc.GetPipeline(context.Background(), "proj", 3)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 3 || out.Name != "CI" || out.Revision != 2 {
		t.Errorf("got %+v", out)
	}
}

func TestListRuns(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/pipelines/3/runs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":100,"state":"completed"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListRuns(context.Background(), "proj", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 100 {
		t.Errorf("got %+v", out)
	}
}

func TestGetRun(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/pipelines/3/runs/100" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":100,"state":"inProgress"}`))
	})
	defer srv.Close()

	out, err := svc.GetRun(context.Background(), "proj", 3, 100)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 100 || out.State != "inProgress" {
		t.Errorf("got %+v", out)
	}
}

func TestRunPipeline_NormalizesBranchToFullRef(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/pipelines/3/runs" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":101,"state":"inProgress"}`))
	})
	defer srv.Close()

	out, err := svc.RunPipeline(context.Background(), "proj", 3, "main")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 101 {
		t.Errorf("out = %+v", out)
	}
	resources, ok := body["resources"].(map[string]any)
	if !ok {
		t.Fatalf("body = %v", body)
	}
	repos := resources["repositories"].(map[string]any)
	self := repos["self"].(map[string]any)
	if self["refName"] != "refs/heads/main" {
		t.Errorf("refName = %v", self["refName"])
	}
}

func TestRunPipeline_NoBranchOmitsResources(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":102}`))
	})
	defer srv.Close()

	if _, err := svc.RunPipeline(context.Background(), "proj", 3, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["resources"]; ok {
		t.Errorf("expected no resources key, body = %v", body)
	}
}

func TestGetBuild(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds/5" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":5,"result":"succeeded"}`))
	})
	defer srv.Close()

	out, err := svc.GetBuild(context.Background(), "proj", 5)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 5 || out.Result != "succeeded" {
		t.Errorf("got %+v", out)
	}
}

func TestListBuilds_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("definitions") != "7" || q.Get("$top") != "5" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("requestedFor") != "user-1" || q.Get("minTime") != "2024-01-01" || q.Get("maxTime") != "2024-02-01" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("statusFilter") != "completed" || q.Get("resultFilter") != "succeeded" || q.Get("reasonFilter") != "manual" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("branchName") != "refs/heads/main" || q.Get("queryOrder") != "queueTimeDescending" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":21,"buildNumber":"20240101.1"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListBuilds(context.Background(), "proj", 7, 5, "user-1", "2024-01-01", "2024-02-01", "completed", "succeeded", "manual", "refs/heads/main", "queueTimeDescending", "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 21 {
		t.Errorf("got %+v", out)
	}
	// The next-page token comes back on the response header, not the JSON
	// body -- without capturing it, pagination silently truncates after the
	// first page.
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListBuilds_OmitsFiltersWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, key := range []string{"definitions", "$top", "requestedFor", "minTime", "maxTime", "statusFilter", "resultFilter", "reasonFilter", "branchName", "queryOrder", "continuationToken"} {
			if q.Get(key) != "" {
				t.Errorf("expected %q to be absent, query = %q", key, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListBuilds(context.Background(), "proj", 0, 0, "", "", "", "", "", "", "", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListBuilds_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListBuilds(context.Background(), "proj", 0, 0, "", "", "", "", "", "", "", "", ""); err == nil {
		t.Fatal("expected error")
	}
}

// ListDefinitions's continuation token is returned via the
// X-MS-ContinuationToken response header, not the body, confirmed against
// Microsoft's REST API docs.
func TestListDefinitions_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/definitions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("name") != "MyBuild*" || q.Get("path") != "\\MyFolder" || q.Get("continuationToken") != "tok-1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":4,"name":"MyBuild-CI"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListDefinitions(context.Background(), "proj", "MyBuild*", "\\MyFolder", "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 4 {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListDefinitions_OmitsFiltersWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("name") != "" || q.Get("path") != "" || q.Has("continuationToken") {
			t.Errorf("expected filters absent, query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListDefinitions(context.Background(), "proj", "", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestGetDefinition_ReturnsRawMap(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/build/definitions/4" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":4,"name":"MyBuild-CI","revision":3}`))
	})
	defer srv.Close()

	out, err := svc.GetDefinition(context.Background(), "proj", 4)
	if err != nil {
		t.Fatal(err)
	}
	if out["id"].(float64) != 4 || out["name"] != "MyBuild-CI" {
		t.Errorf("got %+v", out)
	}
}

func TestCreateDefinition_PostsBodyUnmodified(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/build/definitions" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":9,"name":"New-CI","revision":1}`))
	})
	defer srv.Close()

	in := map[string]any{"name": "New-CI", "type": "build"}
	out, err := svc.CreateDefinition(context.Background(), "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	if out["id"].(float64) != 9 {
		t.Errorf("out = %+v", out)
	}
	if body["name"] != "New-CI" || body["type"] != "build" {
		t.Errorf("body = %v", body)
	}
}

func TestUpdateDefinition_PutsToPerIDPathWithBodyUnmodified(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj/_apis/build/definitions/4" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":4,"name":"MyBuild-CI","revision":4}`))
	})
	defer srv.Close()

	in := map[string]any{"id": float64(4), "revision": float64(3), "name": "MyBuild-CI"}
	out, err := svc.UpdateDefinition(context.Background(), "proj", 4, in)
	if err != nil {
		t.Fatal(err)
	}
	if out["revision"].(float64) != 4 {
		t.Errorf("out = %+v", out)
	}
	if body["id"].(float64) != 4 || body["revision"].(float64) != 3 || body["name"] != "MyBuild-CI" {
		t.Errorf("body = %v", body)
	}
}

func TestDeleteDefinition_SendsDelete(t *testing.T) {
	called := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/_apis/build/definitions/4" {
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

func TestListBuildTags_ReturnsTags(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/build/builds/5/tags" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`["release","hotfix"]`))
	})
	defer srv.Close()

	out, err := svc.ListBuildTags(context.Background(), "proj", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0] != "release" || out[1] != "hotfix" {
		t.Errorf("got %+v", out)
	}
}

func TestAddBuildTag_PathEscapesTagWithSpace(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/proj/_apis/build/builds/5/tags/my tag" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if !strings.Contains(r.URL.EscapedPath(), "my%20tag") && !strings.Contains(r.URL.EscapedPath(), "my+tag") {
			t.Errorf("escaped path = %q, want percent-escaped space", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`["my tag"]`))
	})
	defer srv.Close()

	out, err := svc.AddBuildTag(context.Background(), "proj", 5, "my tag")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0] != "my tag" {
		t.Errorf("got %+v", out)
	}
}

func TestRemoveBuildTag_PathEscapesTagWithSpace(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/proj/_apis/build/builds/5/tags/my tag" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`[]`))
	})
	defer srv.Close()

	out, err := svc.RemoveBuildTag(context.Background(), "proj", 5, "my tag")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
}

func TestListArtifacts(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds/5/artifacts" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"drop"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListArtifacts(context.Background(), "proj", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "drop" {
		t.Errorf("got %+v", out)
	}
}

func TestListBuildLogs(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds/5/logs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":2,"type":"Container","lineCount":10}]}`))
	})
	defer srv.Close()

	out, err := svc.ListBuildLogs(context.Background(), "proj", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 2 || out[0].LineCount != 10 {
		t.Errorf("got %+v", out)
	}
}

func TestGetBuildTimeline(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds/5/timeline" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"tl-1","records":[{"id":"r1"}]}`))
	})
	defer srv.Close()

	out, err := svc.GetBuildTimeline(context.Background(), "proj", 5)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "tl-1" {
		t.Errorf("got %+v", out)
	}
}

func TestGetBuildChanges(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds/5/changes" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"c1","message":"fix bug"}]}`))
	})
	defer srv.Close()

	out, err := svc.GetBuildChanges(context.Background(), "proj", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Message != "fix bug" {
		t.Errorf("got %+v", out)
	}
}
