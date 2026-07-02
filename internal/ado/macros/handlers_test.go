// SPDX-License-Identifier: MIT

package macros

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// These tests exercise the MCP tool handler layer: Input struct -> service
// method(s) -> decoded output, with a nil request. macros_test.go already
// exercises the underlying service methods directly (CompletePullRequest,
// CreateBug, PublishWikiPage, PublishWikiPageWithImages); these tests instead
// confirm that every Input field is actually wired through the handler to
// the service call, which a service-level-only test cannot catch.

func TestHandler_completePullRequest_ForwardsAllFieldsAndDecodesResponse(t *testing.T) {
	var patchBody map[string]any
	var getPath string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			getPath = r.URL.Path
			_, _ = w.Write([]byte(`{"pullRequestId":7,"lastMergeSourceCommit":{"commitId":"deadbeef"}}`))
		case http.MethodPatch:
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &patchBody)
			_, _ = w.Write([]byte(`{"pullRequestId":7,"status":"completed"}`))
		}
	})
	defer srv.Close()

	in := CompletePullRequestInput{
		Project:            "myproj",
		Repo:               "myrepo",
		PullRequestID:      7,
		DeleteSourceBranch: true,
		Squash:             true,
		MergeStrategy:      "rebase",
	}
	_, out, err := svc.completePullRequest(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Status != "completed" {
		t.Fatalf("out = %+v", out)
	}
	if !strings.Contains(getPath, "myproj") || !strings.Contains(getPath, "myrepo") {
		t.Errorf("GET path = %q, want project/repo forwarded", getPath)
	}
	opts, ok := patchBody["completionOptions"].(map[string]any)
	if !ok {
		t.Fatalf("completionOptions missing, patchBody = %+v", patchBody)
	}
	if opts["deleteSourceBranch"] != true {
		t.Errorf("deleteSourceBranch = %v", opts["deleteSourceBranch"])
	}
	if opts["squashMerge"] != true {
		t.Errorf("squashMerge = %v", opts["squashMerge"])
	}
	if opts["mergeStrategy"] != "rebase" {
		t.Errorf("mergeStrategy = %v", opts["mergeStrategy"])
	}
}

func TestHandler_completePullRequest_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	_, out, err := svc.completePullRequest(context.Background(), nil, CompletePullRequestInput{Project: "p", Repo: "r", PullRequestID: 1})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

func TestHandler_createBug_ForwardsAllFieldsAndDecodesResponse(t *testing.T) {
	var ops []patchOp
	var sawComment bool
	var commentBody map[string]string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/_apis/wit/workitems/$Bug"):
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &ops)
			_, _ = w.Write([]byte(`{"id":42}`))
		case strings.Contains(r.URL.Path, "/_apis/wit/workItems/42/comments"):
			sawComment = true
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &commentBody)
			_, _ = w.Write([]byte(`{"id":1}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	defer srv.Close()

	in := CreateBugInput{
		Project:       "myproj",
		Title:         "Something broke",
		ReproSteps:    "1. click 2. boom",
		Severity:      "1 - Critical",
		AssignedTo:    "user@example.com",
		AreaPath:      "myproj\\Area",
		IterationPath: "myproj\\Sprint 1",
		Comment:       "filed from macro",
	}
	_, out, err := svc.createBug(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 42 {
		t.Fatalf("out = %+v", out)
	}
	if !sawComment {
		t.Fatal("expected a comment to be added")
	}
	if commentBody["text"] != "filed from macro" {
		t.Errorf("comment text = %q", commentBody["text"])
	}

	want := map[string]string{
		"/fields/System.Title":                   "Something broke",
		"/fields/Microsoft.VSTS.TCM.ReproSteps":  "1. click 2. boom",
		"/fields/Microsoft.VSTS.Common.Severity": "1 - Critical",
		"/fields/System.AssignedTo":              "user@example.com",
		"/fields/System.AreaPath":                "myproj\\Area",
		"/fields/System.IterationPath":           "myproj\\Sprint 1",
	}
	got := map[string]any{}
	for _, op := range ops {
		got[op.Path] = op.Value
	}
	for path, val := range want {
		if got[path] != val {
			t.Errorf("op %q = %v, want %v", path, got[path], val)
		}
	}
}

func TestHandler_createBug_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	_, out, err := svc.createBug(context.Background(), nil, CreateBugInput{Project: "p", Title: "t"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

func TestHandler_publishWikiPage_ForwardsAllFieldsAndDecodesResponse(t *testing.T) {
	var getPath, putPath, putContent string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			getPath = r.URL.Path + "?" + r.URL.RawQuery
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		case http.MethodPut:
			putPath = r.URL.Path
			var body map[string]string
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &body)
			putContent = body["content"]
			_, _ = w.Write([]byte(`{"path":"/Onboarding/Setup"}`))
		}
	})
	defer srv.Close()

	in := PublishWikiPageInput{
		Project: "myproj",
		Wiki:    "mywiki",
		Path:    "/Onboarding/Setup",
		Content: "# Setup\nDo the thing.",
	}
	_, out, err := svc.publishWikiPage(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || !out.Created || out.Page["path"] != "/Onboarding/Setup" {
		t.Fatalf("out = %+v", out)
	}
	if !strings.Contains(getPath, "myproj") || !strings.Contains(getPath, "mywiki") || !strings.Contains(getPath, "Onboarding") {
		t.Errorf("GET path/query = %q, want project/wiki/path forwarded", getPath)
	}
	if !strings.Contains(putPath, "myproj") || !strings.Contains(putPath, "mywiki") {
		t.Errorf("PUT path = %q, want project/wiki forwarded", putPath)
	}
	if putContent != "# Setup\nDo the thing." {
		t.Errorf("PUT content = %q", putContent)
	}
}

func TestHandler_publishWikiPage_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		case http.MethodPut:
			http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
		}
	})
	defer srv.Close()

	_, out, err := svc.publishWikiPage(context.Background(), nil, PublishWikiPageInput{Project: "p", Wiki: "w", Path: "/x", Content: "c"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

func TestHandler_publishWikiPageWithImages_ForwardsAllFieldsAndDecodesResponse(t *testing.T) {
	var uploadedNames []string
	var publishedContent string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/attachments"):
			name := r.URL.Query().Get("name")
			uploadedNames = append(uploadedNames, name)
			_, _ = w.Write([]byte(`{"name":"` + name + `","path":"/.attachments/` + name + `"}`))
		case r.Method == http.MethodGet:
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		case r.Method == http.MethodPut:
			var body map[string]string
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &body)
			publishedContent = body["content"]
			_, _ = w.Write([]byte(`{"path":"/Design/Overview"}`))
		}
	})
	defer srv.Close()

	in := PublishWikiPageWithImagesInput{
		Project: "myproj",
		Wiki:    "mywiki",
		Path:    "/Design/Overview",
		Content: "See ![a]({{att:a.png}}) and ![b]({{att:b.png}})",
		Images: []WikiImageInput{
			{Name: "a.png", Content: "YQ=="},
			{Name: "b.png", Content: "Yg=="},
		},
	}
	_, out, err := svc.publishWikiPageWithImages(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || !out.Created || out.Page["path"] != "/Design/Overview" {
		t.Fatalf("out = %+v", out)
	}
	if len(out.Attachments) != 2 {
		t.Fatalf("Attachments = %+v", out.Attachments)
	}
	if len(uploadedNames) != 2 || uploadedNames[0] != "a.png" || uploadedNames[1] != "b.png" {
		t.Errorf("uploadedNames = %v, want both images uploaded in order", uploadedNames)
	}
	if !strings.Contains(publishedContent, "/.attachments/a.png") || !strings.Contains(publishedContent, "/.attachments/b.png") {
		t.Errorf("placeholders not substituted for all images: %q", publishedContent)
	}
}

func TestHandler_publishWikiPageWithImages_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"upload failed"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	in := PublishWikiPageWithImagesInput{
		Project: "p", Wiki: "w", Path: "/x", Content: "{{att:a.png}}",
		Images: []WikiImageInput{{Name: "a.png", Content: "YQ=="}},
	}
	_, out, err := svc.publishWikiPageWithImages(context.Background(), nil, in)
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}
