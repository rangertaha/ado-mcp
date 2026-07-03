// SPDX-License-Identifier: MIT

package pipelines

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// These tests exercise the MCP tool handler layer: input struct -> service ->
// structured output (including ListResult wrapping), with a nil request.

func TestHandler_listPipelines_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":1,"name":"a"},{"id":2,"name":"b"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listPipelines(context.Background(), nil, ListPipelinesInput{Project: "p", Top: 10})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || len(out.Items) != 2 || out.Items[0].Name != "a" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getBuild_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":5,"result":"succeeded"}`))
	})
	defer srv.Close()

	_, out, err := svc.getBuild(context.Background(), nil, BuildInput{Project: "p", BuildID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 5 || out.Result != "succeeded" {
		t.Errorf("build = %+v", out)
	}
}

func TestHandler_getBuildLog_WrapsTextInObject(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("log body"))
	})
	defer srv.Close()

	_, out, err := svc.getBuildLog(context.Background(), nil, BuildLogInput{Project: "p", BuildID: 5, LogID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Log != "log body" {
		t.Errorf("log output = %+v", out)
	}
}

func TestHandler_runPipeline_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"pipeline not found"}`))
	})
	defer srv.Close()

	_, _, err := svc.runPipeline(context.Background(), nil, RunPipelineInput{Project: "p", PipelineID: 99, Branch: "main"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listBuildTags_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`["a","b"]`))
	})
	defer srv.Close()

	_, out, err := svc.listBuildTags(context.Background(), nil, BuildInput{Project: "p", BuildID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || len(out.Items) != 2 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getDefinition_ReturnsRawMap(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":4,"name":"MyBuild-CI"}`))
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

	_, _, err := svc.deleteDefinition(context.Background(), nil, DefinitionInput{Project: "p", DefinitionID: 4})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getPipeline_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/pipelines/3" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":3,"name":"CI","revision":2}`))
	})
	defer srv.Close()

	_, out, err := svc.getPipeline(context.Background(), nil, PipelineInput{Project: "proj", PipelineID: 3})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 3 || out.Name != "CI" || out.Revision != 2 {
		t.Errorf("pipeline = %+v", out)
	}
}

func TestHandler_listRuns_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/pipelines/3/runs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":100,"state":"completed"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listRuns(context.Background(), nil, PipelineInput{Project: "proj", PipelineID: 3})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 100 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getRun_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/pipelines/3/runs/100" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":100,"state":"inProgress"}`))
	})
	defer srv.Close()

	_, out, err := svc.getRun(context.Background(), nil, RunInput{Project: "proj", PipelineID: 3, RunID: 100})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 100 || out.State != "inProgress" {
		t.Errorf("run = %+v", out)
	}
}

func TestHandler_listBuilds_ForwardsAllFilters(t *testing.T) {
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
		if q.Get("continuationToken") != "tok-in" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-out")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":21,"buildNumber":"20240101.1"}]}`))
	})
	defer srv.Close()

	in := ListBuildsInput{
		Project:           "proj",
		DefinitionID:      7,
		Top:               5,
		RequestedFor:      "user-1",
		MinTime:           "2024-01-01",
		MaxTime:           "2024-02-01",
		StatusFilter:      "completed",
		ResultFilter:      "succeeded",
		ReasonFilter:      "manual",
		BranchName:        "refs/heads/main",
		QueryOrder:        "queueTimeDescending",
		ContinuationToken: "tok-in",
	}
	_, out, err := svc.listBuilds(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 21 {
		t.Errorf("PagedListResult = %+v", out)
	}
	if out.ContinuationToken != "tok-out" {
		t.Errorf("ContinuationToken = %q, want %q", out.ContinuationToken, "tok-out")
	}
}

func TestHandler_listBuilds_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listBuilds(context.Background(), nil, ListBuildsInput{Project: "proj"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listDefinitions_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/definitions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("name") != "MyBuild*" || q.Get("path") != "\\MyFolder" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":4,"name":"MyBuild-CI"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listDefinitions(context.Background(), nil, ListDefinitionsInput{Project: "proj", Name: "MyBuild*", Path: "\\MyFolder"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 4 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listArtifacts_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds/5/artifacts" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"drop"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listArtifacts(context.Background(), nil, BuildInput{Project: "proj", BuildID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Name != "drop" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listBuildLogs_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds/5/logs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":2,"type":"Container","lineCount":10}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listBuildLogs(context.Background(), nil, BuildInput{Project: "proj", BuildID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 2 || out.Items[0].LineCount != 10 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getBuildTimeline_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds/5/timeline" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"tl-1","records":[{"id":"r1"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.getBuildTimeline(context.Background(), nil, BuildInput{Project: "proj", BuildID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Fatalf("timeline = nil")
	}
	records, ok := out.Records.([]any)
	if out.ID != "tl-1" || !ok || len(records) != 1 {
		t.Errorf("timeline = %+v", out)
	}
}

func TestHandler_getBuildChanges_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds/5/changes" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"c1","message":"fix bug"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.getBuildChanges(context.Background(), nil, BuildInput{Project: "proj", BuildID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Message != "fix bug" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_cancelBuild_PatchesStatusAndReturnsPointer(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj/_apis/build/builds/5" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":5,"status":"cancelling"}`))
	})
	defer srv.Close()

	_, out, err := svc.cancelBuild(context.Background(), nil, BuildInput{Project: "proj", BuildID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if body["status"] != "cancelling" {
		t.Errorf("body = %v", body)
	}
	if out == nil || out.ID != 5 {
		t.Errorf("build = %+v", out)
	}
}

func TestHandler_createDefinition_PostsBodyAndReturnsMap(t *testing.T) {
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

	in := CreateDefinitionInput{Project: "proj", Body: map[string]any{"name": "New-CI", "type": "build"}}
	_, out, err := svc.createDefinition(context.Background(), nil, in)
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

func TestHandler_updateDefinition_PutsToPerIDPathWithBody(t *testing.T) {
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

	in := UpdateDefinitionInput{
		Project:      "proj",
		DefinitionID: 4,
		Body:         map[string]any{"id": float64(4), "revision": float64(3), "name": "MyBuild-CI"},
	}
	_, out, err := svc.updateDefinition(context.Background(), nil, in)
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

func TestHandler_addBuildTag_PutsTagAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj/_apis/build/builds/5/tags/my tag" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`["my tag"]`))
	})
	defer srv.Close()

	_, out, err := svc.addBuildTag(context.Background(), nil, BuildTagInput{Project: "proj", BuildID: 5, Tag: "my tag"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0] != "my tag" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_removeBuildTag_DeletesTagAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/_apis/build/builds/5/tags/my tag" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`[]`))
	})
	defer srv.Close()

	_, out, err := svc.removeBuildTag(context.Background(), nil, BuildTagInput{Project: "proj", BuildID: 5, Tag: "my tag"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 0 || len(out.Items) != 0 {
		t.Errorf("ListResult = %+v", out)
	}
}
