// SPDX-License-Identifier: MIT

package macros

import (
	"context"
	"encoding/base64"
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

// CompletePullRequest must GET the PR for its last merge commit, then PATCH it
// to completed using that commit.
func TestCompletePullRequest(t *testing.T) {
	var patchBody map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"pullRequestId":7,"lastMergeSourceCommit":{"commitId":"deadbeef"}}`))
		case http.MethodPatch:
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &patchBody)
			_, _ = w.Write([]byte(`{"pullRequestId":7,"status":"completed"}`))
		}
	})
	defer srv.Close()

	out, err := svc.CompletePullRequest(context.Background(), "proj", "repo", 7, true, false, "squash")
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "completed" {
		t.Errorf("status = %q", out.Status)
	}
	if patchBody["status"] != "completed" {
		t.Errorf("patch status = %v", patchBody["status"])
	}
	lmsc := patchBody["lastMergeSourceCommit"].(map[string]any)
	if lmsc["commitId"] != "deadbeef" {
		t.Errorf("lastMergeSourceCommit = %v", lmsc)
	}
	opts := patchBody["completionOptions"].(map[string]any)
	if opts["deleteSourceBranch"] != true || opts["mergeStrategy"] != "squash" {
		t.Errorf("completionOptions = %v", opts)
	}
}

func TestCompletePullRequest_NotMergeable(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"pullRequestId":7}`)) // no lastMergeSourceCommit
	})
	defer srv.Close()

	if _, err := svc.CompletePullRequest(context.Background(), "proj", "repo", 7, false, false, ""); err == nil {
		t.Fatal("expected error when PR has no last merge source commit")
	}
}

// CreateBug posts a JSON-patch create, then a comment when one is supplied.
func TestCreateBug_WithComment(t *testing.T) {
	var sawCreate, sawComment bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/_apis/wit/workitems/$Bug"):
			sawCreate = true
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json-patch+json") {
				t.Errorf("create content-type = %q", r.Header.Get("Content-Type"))
			}
			_, _ = w.Write([]byte(`{"id":7}`))
		case strings.Contains(r.URL.Path, "/_apis/wit/workItems/7/comments"):
			sawComment = true
			_, _ = w.Write([]byte(`{"id":1,"text":"note"}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	defer srv.Close()

	wi, err := svc.CreateBug(context.Background(), "proj", "Boom", "repro", "2 - High", "", "", "", "note")
	if err != nil {
		t.Fatal(err)
	}
	if wi.ID != 7 || !sawCreate || !sawComment {
		t.Errorf("id=%d create=%v comment=%v", wi.ID, sawCreate, sawComment)
	}
}

// PublishWikiPage on an existing page must send If-Match with the page ETag and
// report created=false.
func TestPublishWikiPage_UpdateUsesIfMatch(t *testing.T) {
	var putIfMatch string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("ETag", `"v9"`)
			_, _ = w.Write([]byte(`{"path":"/P","content":"old"}`))
		case http.MethodPut:
			putIfMatch = r.Header.Get("If-Match")
			_, _ = w.Write([]byte(`{"path":"/P"}`))
		}
	})
	defer srv.Close()

	created, _, err := svc.PublishWikiPage(context.Background(), "proj", "wiki", "/P", "new")
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Error("expected created=false for an existing page")
	}
	if putIfMatch != `"v9"` {
		t.Errorf("If-Match = %q, want \"v9\"", putIfMatch)
	}
}

// PublishWikiPageWithImages uploads attachments and substitutes {{att:NAME}}.
// It must also decode each image's base64 content before uploading it: the
// real Azure DevOps attachment endpoint's request body is the raw byte
// stream, not base64, confirmed against Microsoft's REST API docs.
func TestPublishWikiPageWithImages_SubstitutesPlaceholder(t *testing.T) {
	var publishedContent string
	var uploadedBody []byte
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/attachments"):
			uploadedBody, _ = io.ReadAll(r.Body)
			_, _ = w.Write([]byte(`{"name":"diagram.png","path":"/.attachments/diagram.png"}`))
		case r.Method == http.MethodGet: // page existence probe
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		case r.Method == http.MethodPut: // publish
			var body map[string]string
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &body)
			publishedContent = body["content"]
			_, _ = w.Write([]byte(`{"path":"/Design"}`))
		}
	})
	defer srv.Close()

	content := base64.StdEncoding.EncodeToString([]byte("png-bytes"))
	created, _, atts, err := svc.PublishWikiPageWithImages(
		context.Background(), "proj", "wiki", "/Design",
		"See ![diagram]({{att:diagram.png}})",
		[]WikiImage{{Name: "diagram.png", Content: content}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Error("expected created=true for a new page")
	}
	if !strings.Contains(publishedContent, "/.attachments/diagram.png") {
		t.Errorf("placeholder not substituted: %q", publishedContent)
	}
	if len(atts) != 1 || atts[0].Path != "/.attachments/diagram.png" {
		t.Errorf("attachments = %+v", atts)
	}
	if string(uploadedBody) != "png-bytes" {
		t.Errorf("uploaded body = %q, want the decoded bytes %q", uploadedBody, "png-bytes")
	}
}

// CompletePullRequest must propagate a failure fetching the PR without
// attempting the completion PATCH.
func TestCompletePullRequest_GetError(t *testing.T) {
	var patchSeen bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		case http.MethodPatch:
			patchSeen = true
		}
	})
	defer srv.Close()

	if _, err := svc.CompletePullRequest(context.Background(), "proj", "repo", 7, false, false, ""); err == nil {
		t.Fatal("expected error")
	}
	if patchSeen {
		t.Error("must not attempt completion after a failed PR fetch")
	}
}

// CompletePullRequest must omit squashMerge and mergeStrategy from
// completionOptions when they are not requested.
func TestCompletePullRequest_OmitsOptionalCompletionOptions(t *testing.T) {
	var patchBody map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"pullRequestId":7,"lastMergeSourceCommit":{"commitId":"deadbeef"}}`))
		case http.MethodPatch:
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &patchBody)
			_, _ = w.Write([]byte(`{"pullRequestId":7,"status":"completed"}`))
		}
	})
	defer srv.Close()

	if _, err := svc.CompletePullRequest(context.Background(), "proj", "repo", 7, false, false, ""); err != nil {
		t.Fatal(err)
	}
	opts := patchBody["completionOptions"].(map[string]any)
	if _, present := opts["squashMerge"]; present {
		t.Errorf("squashMerge should be absent, got %v", opts["squashMerge"])
	}
	if _, present := opts["mergeStrategy"]; present {
		t.Errorf("mergeStrategy should be absent, got %v", opts["mergeStrategy"])
	}
	if opts["deleteSourceBranch"] != false {
		t.Errorf("deleteSourceBranch = %v", opts["deleteSourceBranch"])
	}
}

// CreateBug must propagate a failure creating the work item.
func TestCreateBug_CreateFails(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.CreateBug(context.Background(), "proj", "Boom", "", "", "", "", "", ""); err == nil {
		t.Fatal("expected error")
	}
}

// CreateBug must still return the created work item, alongside an error, when
// the bug is created successfully but adding the comment fails.
func TestCreateBug_CommentFails(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/_apis/wit/workitems/$Bug"):
			_, _ = w.Write([]byte(`{"id":7}`))
		case strings.Contains(r.URL.Path, "/_apis/wit/workItems/7/comments"):
			http.Error(w, `{"message":"comment failed"}`, http.StatusInternalServerError)
		}
	})
	defer srv.Close()

	wi, err := svc.CreateBug(context.Background(), "proj", "Boom", "", "", "", "", "", "note")
	if err == nil {
		t.Fatal("expected error from failed comment")
	}
	if wi == nil || wi.ID != 7 {
		t.Errorf("expected the created work item to still be returned, got %+v", wi)
	}
}

// CreateBug must omit optional fields from the patch document when empty, and
// include them when supplied.
func TestCreateBug_OmitsEmptyOptionalFields(t *testing.T) {
	var ops []patchOp
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &ops)
		_, _ = w.Write([]byte(`{"id":9}`))
	})
	defer srv.Close()

	if _, err := svc.CreateBug(context.Background(), "proj", "Boom", "", "", "", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0].Path != "/fields/System.Title" {
		t.Errorf("ops = %+v, want only the title field", ops)
	}

	if _, err := svc.CreateBug(context.Background(), "proj", "Boom", "repro", "2 - High", "user@x", "Area", "Iter", ""); err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, op := range ops {
		paths[op.Path] = true
	}
	for _, want := range []string{
		"/fields/System.Title",
		"/fields/Microsoft.VSTS.TCM.ReproSteps",
		"/fields/Microsoft.VSTS.Common.Severity",
		"/fields/System.AssignedTo",
		"/fields/System.AreaPath",
		"/fields/System.IterationPath",
	} {
		if !paths[want] {
			t.Errorf("missing patch op for %q, got %+v", want, ops)
		}
	}
}

// PublishWikiPage on a missing page must create it without an If-Match header
// and report created=true.
func TestPublishWikiPage_CreatesNewPageWithoutIfMatch(t *testing.T) {
	var putIfMatch string
	var putSeen bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		case http.MethodPut:
			putSeen = true
			putIfMatch = r.Header.Get("If-Match")
			_, _ = w.Write([]byte(`{"path":"/New"}`))
		}
	})
	defer srv.Close()

	created, page, err := svc.PublishWikiPage(context.Background(), "proj", "wiki", "/New", "content")
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Error("expected created=true for a new page")
	}
	if !putSeen {
		t.Fatal("expected a PUT to create the page")
	}
	if putIfMatch != "" {
		t.Errorf("create must not send If-Match, got %q", putIfMatch)
	}
	if page["path"] != "/New" {
		t.Errorf("page = %+v", page)
	}
}

// A non-404 error checking for the existing page (e.g. a transient 500, a
// permission problem, a rate limit) must abort the publish rather than being
// treated as "page doesn't exist" -- the latter would skip the If-Match ETag
// and PUT unconditionally, risking a silent overwrite of an existing page.
func TestPublishWikiPage_NonNotFoundGETErrorAborts(t *testing.T) {
	var putSeen bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			http.Error(w, `{"message":"internal error"}`, http.StatusInternalServerError)
		case http.MethodPut:
			putSeen = true
			_, _ = w.Write([]byte(`{"path":"/Existing"}`))
		}
	})
	defer srv.Close()

	if _, _, err := svc.PublishWikiPage(context.Background(), "proj", "wiki", "/Existing", "content"); err == nil {
		t.Fatal("expected a non-404 GET error to abort the publish")
	}
	if putSeen {
		t.Error("must not PUT when the existence check failed with a non-404 error")
	}
}

// PublishWikiPage must propagate a failure writing the page.
func TestPublishWikiPage_PutError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
		case http.MethodPut:
			http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
		}
	})
	defer srv.Close()

	if _, _, err := svc.PublishWikiPage(context.Background(), "proj", "wiki", "/New", "content"); err == nil {
		t.Fatal("expected error")
	}
}

// PublishWikiPageWithImages must propagate a failure uploading an attachment
// without attempting to publish the page.
func TestPublishWikiPageWithImages_UploadError(t *testing.T) {
	var putPageSeen bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/attachments"):
			http.Error(w, `{"message":"upload failed"}`, http.StatusInternalServerError)
		case r.Method == http.MethodPut:
			putPageSeen = true
		}
	})
	defer srv.Close()

	if _, _, _, err := svc.PublishWikiPageWithImages(
		context.Background(), "proj", "wiki", "/Design", "See {{att:diagram.png}}",
		[]WikiImage{{Name: "diagram.png", Content: "Ym9G"}},
	); err == nil {
		t.Fatal("expected error")
	}
	if putPageSeen {
		t.Error("must not attempt to publish the page after a failed attachment upload")
	}
}
