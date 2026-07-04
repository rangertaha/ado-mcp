// SPDX-License-Identifier: MIT

package git

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// --- Repository operations ---

func TestCreateRepository_PostsNameAndDecodesResponse(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/git/repositories" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"r1","name":"myrepo","defaultBranch":"refs/heads/main"}`))
	})
	defer srv.Close()

	out, err := svc.CreateRepository(context.Background(), "proj", "myrepo")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "r1" || out.Name != "myrepo" || out.DefaultBranch != "refs/heads/main" {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "myrepo" {
		t.Errorf("body = %v", body)
	}
}

func TestDeleteRepository_UsesRepoIDPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/git/repositories/repo-guid" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeleteRepository(context.Background(), "repo-guid"); err != nil {
		t.Fatal(err)
	}
}

func TestListRepositories_PathAndDecoding(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/my project/_apis/git/repositories" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"1","name":"a"},{"id":"2","name":"b"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListRepositories(context.Background(), "my project")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Name != "a" || out[1].Name != "b" {
		t.Errorf("got %+v", out)
	}
}

func TestGetRepository_PathEscaping(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/my repo" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"r1","name":"my repo","size":1024}`))
	})
	defer srv.Close()

	out, err := svc.GetRepository(context.Background(), "proj", "my repo")
	if err != nil {
		t.Fatal(err)
	}
	if out.Size != 1024 {
		t.Errorf("size = %d", out.Size)
	}
}

func TestGetRepository_ErrorPropagates(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, err := svc.GetRepository(context.Background(), "proj", "missing"); err == nil {
		t.Fatal("expected error")
	}
}

// --- Commit statuses ---

func TestListCommitStatuses_PathAndDecoding(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/git/repositories/repo/commits/abc123/statuses" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"state":"succeeded","description":"build ok"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListCommitStatuses(context.Background(), "proj", "repo", "abc123")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].State != "succeeded" {
		t.Errorf("got %+v", out)
	}
}

func TestCreateCommitStatus_PostsBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/git/repositories/repo/commits/abc123/statuses" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"state":"succeeded"}`))
	})
	defer srv.Close()

	in := map[string]any{"state": "succeeded", "description": "ok"}
	out, err := svc.CreateCommitStatus(context.Background(), "proj", "repo", "abc123", in)
	if err != nil {
		t.Fatal(err)
	}
	if out.State != "succeeded" {
		t.Errorf("got %+v", out)
	}
	if body["state"] != "succeeded" || body["description"] != "ok" {
		t.Errorf("body = %v", body)
	}
}

// --- Branch creation ---

func TestCreateBranch_PostsZeroOldObjectIDAndSHA(t *testing.T) {
	var body []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/git/repositories/repo/refs" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"refs/heads/feature","success":true,"newObjectId":"sha1"}]}`))
	})
	defer srv.Close()

	out, err := svc.CreateBranch(context.Background(), "proj", "repo", "feature", "sha1")
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "refs/heads/feature" || !out.Success || out.NewObjectID != "sha1" {
		t.Errorf("got %+v", out)
	}
	if len(body) != 1 {
		t.Fatalf("body = %v", body)
	}
	if body[0]["name"] != "refs/heads/feature" || body[0]["oldObjectId"] != "0000000000000000000000000000000000000000" || body[0]["newObjectId"] != "sha1" {
		t.Errorf("body[0] = %v", body[0])
	}
}

// A fully-qualified ref (e.g. "refs/heads/feature") must produce the same
// request as the bare branch name, not a double-nested "refs/heads/refs/heads/feature".
func TestCreateBranch_AcceptsFullyQualifiedRef(t *testing.T) {
	var body []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"refs/heads/feature","success":true,"newObjectId":"sha1"}]}`))
	})
	defer srv.Close()

	if _, err := svc.CreateBranch(context.Background(), "proj", "repo", "refs/heads/feature", "sha1"); err != nil {
		t.Fatal(err)
	}
	if len(body) != 1 || body[0]["name"] != "refs/heads/feature" {
		t.Errorf("body = %v, want a single refs/heads/feature entry (not double-nested)", body)
	}
}

func TestCreateBranch_NoResultsIsError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.CreateBranch(context.Background(), "proj", "repo", "feature", "sha1"); err == nil {
		t.Fatal("expected error when no ref update results are returned")
	}
}

// --- ListRefs ---

// ListRefs's continuation token is returned via the X-MS-ContinuationToken
// response header, not the body, confirmed against Microsoft's REST API
// docs, which also document $top and continuationToken as real query params.
func TestListRefs_ForwardsAllFiltersWhenSet(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/git/repositories/repo/refs" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("filter") != "heads/" {
			t.Errorf("filter = %q", q.Get("filter"))
		}
		if q.Get("includeStatuses") != "true" {
			t.Errorf("includeStatuses = %q", q.Get("includeStatuses"))
		}
		if q.Get("latestStatusesOnly") != "true" {
			t.Errorf("latestStatusesOnly = %q", q.Get("latestStatusesOnly"))
		}
		if q.Get("peelTags") != "true" {
			t.Errorf("peelTags = %q", q.Get("peelTags"))
		}
		if q.Get("$top") != "50" {
			t.Errorf("$top = %q", q.Get("$top"))
		}
		if q.Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q, want %q", q.Get("continuationToken"), "tok-1")
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"refs/heads/main","objectId":"abc"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListRefs(context.Background(), "proj", "repo", "heads/", true, true, true, 50, "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "refs/heads/main" {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListRefs_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, k := range []string{"filter", "includeStatuses", "latestStatusesOnly", "peelTags", "$top", "continuationToken"} {
			if _, ok := q[k]; ok {
				t.Errorf("unexpected query param %q present: %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListRefs(context.Background(), "proj", "repo", "", false, false, false, 0, ""); err != nil {
		t.Fatal(err)
	}
}

// --- ListCommits ---

// TestListCommits_ForwardsAllFiltersWithSearchCriteriaPrefix guards against the
// regression where itemPath and $skip were emitted as bare query params instead
// of being prefixed with "searchCriteria.".
func TestListCommits_ForwardsAllFiltersWithSearchCriteriaPrefix(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/git/repositories/repo/commits" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("searchCriteria.itemVersion.version") != "main" {
			t.Errorf("branch = %q", q.Get("searchCriteria.itemVersion.version"))
		}
		if q.Get("searchCriteria.author") != "jane" {
			t.Errorf("author = %q", q.Get("searchCriteria.author"))
		}
		if q.Get("searchCriteria.fromDate") != "2024-01-01" {
			t.Errorf("fromDate = %q", q.Get("searchCriteria.fromDate"))
		}
		if q.Get("searchCriteria.toDate") != "2024-02-01" {
			t.Errorf("toDate = %q", q.Get("searchCriteria.toDate"))
		}
		// Regression check: itemPath MUST be under the searchCriteria. prefix.
		if q.Get("searchCriteria.itemPath") != "/src/main.go" {
			t.Errorf("searchCriteria.itemPath = %q, want /src/main.go (bare itemPath = %q)", q.Get("searchCriteria.itemPath"), q.Get("itemPath"))
		}
		if got := q.Get("itemPath"); got != "" {
			t.Errorf("unprefixed itemPath must not be set, got %q", got)
		}
		if q.Get("searchCriteria.$top") != "5" {
			t.Errorf("searchCriteria.$top = %q", q.Get("searchCriteria.$top"))
		}
		// Regression check: $skip MUST be under the searchCriteria. prefix.
		if q.Get("searchCriteria.$skip") != "10" {
			t.Errorf("searchCriteria.$skip = %q, want 10 (bare $skip = %q)", q.Get("searchCriteria.$skip"), q.Get("$skip"))
		}
		if got := q.Get("$skip"); got != "" {
			t.Errorf("unprefixed $skip must not be set, got %q", got)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"commitId":"c1","comment":"msg"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListCommits(context.Background(), "proj", "repo", "main", "jane", "2024-01-01", "2024-02-01", "/src/main.go", 5, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].CommitID != "c1" {
		t.Errorf("got %+v", out)
	}
}

// TestListCommits_NormalizesFullyQualifiedBranchRef guards against feeding a
// full ref name -- e.g. Repository.DefaultBranch or a PullRequest's
// sourceRefName/targetRefName, both "refs/heads/..." -- straight into
// searchCriteria.itemVersion.version, which Azure DevOps expects as a bare
// branch name. Without normalization this silently fails to match any
// branch, exactly the flow the review_pr and explore_repo prompts direct an
// agent through (get the PR/repo, then list commits on its branch).
func TestListCommits_NormalizesFullyQualifiedBranchRef(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("searchCriteria.itemVersion.version"); got != "feature/x" {
			t.Errorf("searchCriteria.itemVersion.version = %q, want %q (not the unnormalized full ref)", got, "feature/x")
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListCommits(context.Background(), "proj", "repo", "refs/heads/feature/x", "", "", "", "", 0, 0); err != nil {
		t.Fatal(err)
	}
}

func TestListCommits_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, k := range []string{
			"searchCriteria.itemVersion.version",
			"searchCriteria.author",
			"searchCriteria.fromDate",
			"searchCriteria.toDate",
			"searchCriteria.itemPath",
			"searchCriteria.$top",
			"searchCriteria.$skip",
		} {
			if _, ok := q[k]; ok {
				t.Errorf("unexpected query param %q present: %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListCommits(context.Background(), "proj", "repo", "", "", "", "", "", 0, 0); err != nil {
		t.Fatal(err)
	}
}

// --- GetFile ---

func TestGetFile_WithBranchSetsVersionDescriptor(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo/items" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("path") != "/a.txt" || q.Get("includeContent") != "true" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("versionDescriptor.version") != "main" || q.Get("versionDescriptor.versionType") != "branch" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"path":"/a.txt","content":"hello"}`))
	})
	defer srv.Close()

	out, err := svc.GetFile(context.Background(), "proj", "repo", "/a.txt", "main")
	if err != nil {
		t.Fatal(err)
	}
	if out.Content != "hello" {
		t.Errorf("got %+v", out)
	}
}

// TestGetFile_NormalizesFullyQualifiedBranchRef guards against the same
// unnormalized-full-ref issue as ListCommits (see
// TestListCommits_NormalizesFullyQualifiedBranchRef): versionDescriptor.version
// must be a bare branch name even when the caller passes a full
// "refs/heads/..." ref, as review_pr's "diff on the source branch" step does
// with git_get_pull_request's sourceRefName.
func TestGetFile_NormalizesFullyQualifiedBranchRef(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("versionDescriptor.version"); got != "feature/x" {
			t.Errorf("versionDescriptor.version = %q, want %q (not the unnormalized full ref)", got, "feature/x")
		}
		_, _ = w.Write([]byte(`{"path":"/a.txt"}`))
	})
	defer srv.Close()

	if _, err := svc.GetFile(context.Background(), "proj", "repo", "/a.txt", "refs/heads/feature/x"); err != nil {
		t.Fatal(err)
	}
}

func TestGetFile_WithoutBranchOmitsVersionDescriptor(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if _, ok := q["versionDescriptor.version"]; ok {
			t.Errorf("versionDescriptor.version should not be set: %q", r.URL.RawQuery)
		}
		if _, ok := q["versionDescriptor.versionType"]; ok {
			t.Errorf("versionDescriptor.versionType should not be set: %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"path":"/a.txt"}`))
	})
	defer srv.Close()

	if _, err := svc.GetFile(context.Background(), "proj", "repo", "/a.txt", ""); err != nil {
		t.Fatal(err)
	}
}

// --- Pull requests ---

func TestListPullRequests_ForwardsAllFiltersWhenSet(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo/pullrequests" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("searchCriteria.status") != "active" {
			t.Errorf("status = %q", q.Get("searchCriteria.status"))
		}
		if q.Get("searchCriteria.creatorId") != "creator-1" {
			t.Errorf("creatorId = %q", q.Get("searchCriteria.creatorId"))
		}
		if q.Get("searchCriteria.reviewerId") != "reviewer-1" {
			t.Errorf("reviewerId = %q", q.Get("searchCriteria.reviewerId"))
		}
		if q.Get("$top") != "20" {
			t.Errorf("$top = %q", q.Get("$top"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"pullRequestId":1,"title":"pr1"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListPullRequests(context.Background(), "proj", "repo", "active", "creator-1", "reviewer-1", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].PullRequestID != 1 {
		t.Errorf("got %+v", out)
	}
}

func TestListPullRequests_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, k := range []string{"searchCriteria.status", "searchCriteria.creatorId", "searchCriteria.reviewerId", "$top"} {
			if _, ok := q[k]; ok {
				t.Errorf("unexpected query param %q: %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListPullRequests(context.Background(), "proj", "repo", "", "", "", 0); err != nil {
		t.Fatal(err)
	}
}

func TestGetPullRequest_PathIncludesID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo/pullrequests/42" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"pullRequestId":42,"title":"t","isDraft":true}`))
	})
	defer srv.Close()

	out, err := svc.GetPullRequest(context.Background(), "proj", "repo", 42)
	if err != nil {
		t.Fatal(err)
	}
	if out.PullRequestID != 42 || !out.IsDraft {
		t.Errorf("got %+v", out)
	}
}

func TestCreatePullRequest_PostsBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/git/repositories/repo/pullrequests" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"pullRequestId":5,"title":"new pr"}`))
	})
	defer srv.Close()

	in := map[string]any{"title": "new pr", "sourceRefName": "refs/heads/f", "targetRefName": "refs/heads/main"}
	out, err := svc.CreatePullRequest(context.Background(), "proj", "repo", in)
	if err != nil {
		t.Fatal(err)
	}
	if out.PullRequestID != 5 {
		t.Errorf("got %+v", out)
	}
	if body["title"] != "new pr" {
		t.Errorf("body = %v", body)
	}
}

func TestUpdatePullRequest_PatchesBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj/_apis/git/repositories/repo/pullrequests/9" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"pullRequestId":9,"status":"completed"}`))
	})
	defer srv.Close()

	out, err := svc.UpdatePullRequest(context.Background(), "proj", "repo", 9, map[string]any{"status": "completed"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "completed" {
		t.Errorf("got %+v", out)
	}
	if body["status"] != "completed" {
		t.Errorf("body = %v", body)
	}
}

func TestListThreads_PathIncludesID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo/pullRequests/3/threads" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"status":"active"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListThreads(context.Background(), "proj", "repo", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 1 {
		t.Errorf("got %+v", out)
	}
}

func TestAddComment_PostsCommentBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/git/repositories/repo/pullRequests/3/threads" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":2,"status":"active"}`))
	})
	defer srv.Close()

	out, err := svc.AddComment(context.Background(), "proj", "repo", 3, "hello world")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 2 {
		t.Errorf("got %+v", out)
	}
	comments, ok := body["comments"].([]any)
	if !ok || len(comments) != 1 {
		t.Fatalf("body = %v", body)
	}
	c := comments[0].(map[string]any)
	if c["content"] != "hello world" || c["parentCommentId"] != float64(0) || c["commentType"] != float64(1) {
		t.Errorf("comment = %v", c)
	}
	if body["status"] != float64(1) {
		t.Errorf("status = %v", body["status"])
	}
}

func TestSetVote_PutsVoteBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj/_apis/git/repositories/repo/pullRequests/3/reviewers/rev 1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()

	if err := svc.SetVote(context.Background(), "proj", "repo", 3, "rev 1", 10); err != nil {
		t.Fatal(err)
	}
	if body["vote"] != float64(10) {
		t.Errorf("body = %v", body)
	}
}

func TestListReviewers_PathIncludesID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo/pullRequests/3/reviewers" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"u1","displayName":"Jane","vote":10}]}`))
	})
	defer srv.Close()

	out, err := svc.ListReviewers(context.Background(), "proj", "repo", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Vote != 10 {
		t.Errorf("got %+v", out)
	}
}

func TestAddReviewer_PutsRequiredFlag(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj/_apis/git/repositories/repo/pullRequests/3/reviewers/rev1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"rev1","isRequired":true}`))
	})
	defer srv.Close()

	out, err := svc.AddReviewer(context.Background(), "proj", "repo", 3, "rev1", true)
	if err != nil {
		t.Fatal(err)
	}
	if !out.IsRequired {
		t.Errorf("got %+v", out)
	}
	if body["isRequired"] != true || body["id"] != "rev1" {
		t.Errorf("body = %v", body)
	}
}

func TestRemoveReviewer_DeletesPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/_apis/git/repositories/repo/pullRequests/3/reviewers/rev1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.RemoveReviewer(context.Background(), "proj", "repo", 3, "rev1"); err != nil {
		t.Fatal(err)
	}
}

// --- PR iterations / changes ---

func TestListPRIterations_PathAndDecoding(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo/pullRequests/7/iterations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"description":"init"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListPRIterations(context.Background(), "proj", "repo", 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 1 {
		t.Errorf("got %+v", out)
	}
}

func TestGetPRIterationChanges_ForwardsTopAndSkip(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo/pullRequests/7/iterations/2/changes" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "50" || q.Get("$skip") != "10" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"changeCounts":{"Edit":1}}`))
	})
	defer srv.Close()

	out, err := svc.GetPRIterationChanges(context.Background(), "proj", "repo", 7, 2, 50, 10)
	if err != nil {
		t.Fatal(err)
	}
	if out["changeCounts"] == nil {
		t.Errorf("got %+v", out)
	}
}

func TestGetPRIterationChanges_OmitsUnsetTopSkip(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if _, ok := q["$top"]; ok {
			t.Errorf("$top should not be set: %q", r.URL.RawQuery)
		}
		if _, ok := q["$skip"]; ok {
			t.Errorf("$skip should not be set: %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	defer srv.Close()

	if _, err := svc.GetPRIterationChanges(context.Background(), "proj", "repo", 7, 2, 0, 0); err != nil {
		t.Fatal(err)
	}
}

// --- Commit diffs ---

func TestGetCommitDiffs_DefaultsVersionTypesToBranch(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo/diffs/commits" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("baseVersion") != "main" || q.Get("targetVersion") != "feature" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if q.Get("baseVersionType") != "branch" || q.Get("targetVersionType") != "branch" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"changes":[]}`))
	})
	defer srv.Close()

	if _, err := svc.GetCommitDiffs(context.Background(), "proj", "repo", "main", "feature", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestGetCommitDiffs_HonorsExplicitVersionTypes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("baseVersionType") != "tag" || q.Get("targetVersionType") != "commit" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"changes":[]}`))
	})
	defer srv.Close()

	if _, err := svc.GetCommitDiffs(context.Background(), "proj", "repo", "v1", "abc123", "tag", "commit"); err != nil {
		t.Fatal(err)
	}
}

// --- Annotated tags ---

func TestGetAnnotatedTag_PathAndDecoding(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo/annotatedtags/obj123" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"objectId":"obj123","name":"v1.0","message":"release"}`))
	})
	defer srv.Close()

	out, err := svc.GetAnnotatedTag(context.Background(), "proj", "repo", "obj123")
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "v1.0" || out.Message != "release" {
		t.Errorf("got %+v", out)
	}
}

// TestCreateAnnotatedTag_CreatesTagObjectThenRef locks in the two-step behavior:
// CreateAnnotatedTag must (1) POST to .../annotatedtags to create the tag object,
// then (2) POST to .../refs creating refs/tags/{name} with oldObjectId set to the
// zero SHA and newObjectId equal to the tag object's own objectId from step 1.
// The ref-creation step was originally missing entirely; without it the tag is
// invisible to git fetch, ListRefs, and the ADO UI.
func TestCreateAnnotatedTag_CreatesTagObjectThenRef(t *testing.T) {
	var (
		calls        []string
		tagBody      map[string]any
		refBody      []map[string]any
		sawTagBefore bool
	)
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/proj/_apis/git/repositories/repo/annotatedtags":
			calls = append(calls, "tag")
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &tagBody)
			_, _ = w.Write([]byte(`{"objectId":"tagobj456","name":"v2.0","message":"second release"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/proj/_apis/git/repositories/repo/refs":
			calls = append(calls, "ref")
			sawTagBefore = tagBody != nil
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &refBody)
			_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"refs/tags/v2.0","success":true,"newObjectId":"tagobj456"}]}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	defer srv.Close()

	out, err := svc.CreateAnnotatedTag(context.Background(), "proj", "repo", "v2.0", "commitSHA789", "second release")
	if err != nil {
		t.Fatal(err)
	}
	if out.ObjectID != "tagobj456" || out.Name != "v2.0" {
		t.Errorf("got %+v", out)
	}

	// Exactly two calls, tag object first, then ref.
	if len(calls) != 2 || calls[0] != "tag" || calls[1] != "ref" {
		t.Fatalf("calls = %v, want [tag ref]", calls)
	}
	if !sawTagBefore {
		t.Error("ref creation happened before tag object body was recorded (order violated)")
	}

	// Step 1 body: tag object pointing at the target commit.
	if tagBody["name"] != "v2.0" || tagBody["message"] != "second release" {
		t.Errorf("tagBody = %v", tagBody)
	}
	taggedObject, ok := tagBody["taggedObject"].(map[string]any)
	if !ok || taggedObject["objectId"] != "commitSHA789" {
		t.Errorf("taggedObject = %v", tagBody["taggedObject"])
	}

	// Step 2 body: refs/tags/{name} ref update using the *tag object's* own ID
	// (from step 1's response), zero SHA as oldObjectId.
	if len(refBody) != 1 {
		t.Fatalf("refBody = %v", refBody)
	}
	ref := refBody[0]
	if ref["name"] != "refs/tags/v2.0" {
		t.Errorf("ref name = %v", ref["name"])
	}
	if ref["oldObjectId"] != "0000000000000000000000000000000000000000" {
		t.Errorf("ref oldObjectId = %v, want zero SHA", ref["oldObjectId"])
	}
	if ref["newObjectId"] != "tagobj456" {
		t.Errorf("ref newObjectId = %v, want tagobj456 (the tag object's own id, not the target commit)", ref["newObjectId"])
	}
}

// TestCreateAnnotatedTag_TagCreationErrorSkipsRefCreation ensures that when the
// first (tag object) request fails, no second (ref) request is attempted.
func TestCreateAnnotatedTag_TagCreationErrorSkipsRefCreation(t *testing.T) {
	refCalled := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proj/_apis/git/repositories/repo/annotatedtags":
			http.Error(w, `{"message":"bad request"}`, http.StatusBadRequest)
		case "/proj/_apis/git/repositories/repo/refs":
			refCalled = true
			_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	defer srv.Close()

	if _, err := svc.CreateAnnotatedTag(context.Background(), "proj", "repo", "bad", "sha", "msg"); err == nil {
		t.Fatal("expected error")
	}
	if refCalled {
		t.Error("ref creation must not be attempted when tag object creation fails")
	}
}

// TestCreateAnnotatedTag_RefCreationErrorIsWrapped ensures that when the tag
// object is created successfully but the ref creation fails, the error surfaces
// (rather than being silently swallowed, which would leave a dangling tag
// object invisible anywhere).
func TestCreateAnnotatedTag_RefCreationErrorIsWrapped(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proj/_apis/git/repositories/repo/annotatedtags":
			_, _ = w.Write([]byte(`{"objectId":"tagobj456","name":"v2.0"}`))
		case "/proj/_apis/git/repositories/repo/refs":
			http.Error(w, `{"message":"conflict"}`, http.StatusConflict)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	defer srv.Close()

	_, err := svc.CreateAnnotatedTag(context.Background(), "proj", "repo", "v2.0", "commitSHA789", "msg")
	if err == nil {
		t.Fatal("expected error when ref creation fails")
	}
}

// --- Pushes ---

func TestListPushes_ForwardsAllFiltersWhenSet(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo/pushes" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "10" || q.Get("$skip") != "5" || q.Get("searchCriteria.pusherId") != "pusher-1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"pushId":100}]}`))
	})
	defer srv.Close()

	out, err := svc.ListPushes(context.Background(), "proj", "repo", 10, 5, "pusher-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].PushID != 100 {
		t.Errorf("got %+v", out)
	}
}

func TestListPushes_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, k := range []string{"$top", "$skip", "searchCriteria.pusherId"} {
			if _, ok := q[k]; ok {
				t.Errorf("unexpected query param %q: %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListPushes(context.Background(), "proj", "repo", 0, 0, ""); err != nil {
		t.Fatal(err)
	}
}

// --- Repository import ---

func TestImportRepository_WithoutServiceEndpoint(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/git/repositories/repo/importRequests" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"importRequestId":9,"status":"queued"}`))
	})
	defer srv.Close()

	out, err := svc.ImportRepository(context.Background(), "proj", "repo", "https://example.com/src.git", "")
	if err != nil {
		t.Fatal(err)
	}
	if out.ImportRequestID != 9 || out.Status != "queued" {
		t.Errorf("got %+v", out)
	}
	params, ok := body["parameters"].(map[string]any)
	if !ok {
		t.Fatalf("parameters missing: %v", body)
	}
	if _, ok := params["serviceEndpointId"]; ok {
		t.Errorf("serviceEndpointId should be omitted, got %v", params["serviceEndpointId"])
	}
	gitSource, ok := params["gitSource"].(map[string]any)
	if !ok || gitSource["url"] != "https://example.com/src.git" {
		t.Errorf("gitSource = %v", params["gitSource"])
	}
}

func TestImportRepository_WithServiceEndpoint(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"importRequestId":10,"status":"queued"}`))
	})
	defer srv.Close()

	if _, err := svc.ImportRepository(context.Background(), "proj", "repo", "https://example.com/src.git", "endpoint-1"); err != nil {
		t.Fatal(err)
	}
	params := body["parameters"].(map[string]any)
	if params["serviceEndpointId"] != "endpoint-1" {
		t.Errorf("serviceEndpointId = %v", params["serviceEndpointId"])
	}
}

func TestGetImportRequest_PathIncludesID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo/importRequests/9" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"importRequestId":9,"status":"completed"}`))
	})
	defer srv.Close()

	out, err := svc.GetImportRequest(context.Background(), "proj", "repo", 9)
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "completed" {
		t.Errorf("got %+v", out)
	}
}

func TestImportRepository_ErrorPropagates(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid url"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	if _, err := svc.ImportRepository(context.Background(), "proj", "repo", "not-a-url", ""); err == nil {
		t.Fatal("expected error")
	}
}

// --- PushFile: delete change type ---

// TestPushFile_DeleteOmitsNewContent ensures a "delete" change does not include
// a newContent payload (which would be meaningless/invalid for a delete).
func TestPushFile_DeleteOmitsNewContent(t *testing.T) {
	var pushBody map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"refs/heads/main","objectId":"abc123"}]}`))
		case http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &pushBody)
			_, _ = w.Write([]byte(`{"pushId":3}`))
		}
	})
	defer srv.Close()

	if _, err := svc.PushFile(context.Background(), "proj", "repo", "main", "/a.txt", "", "delete file", "delete"); err != nil {
		t.Fatal(err)
	}
	commits := pushBody["commits"].([]any)
	commit := commits[0].(map[string]any)
	changes := commit["changes"].([]any)
	change := changes[0].(map[string]any)
	if change["changeType"] != "delete" {
		t.Errorf("changeType = %v", change["changeType"])
	}
	if _, ok := change["newContent"]; ok {
		t.Errorf("newContent should be omitted for delete, got %v", change["newContent"])
	}
}
