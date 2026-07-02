// SPDX-License-Identifier: MIT

package git

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// These tests exercise the MCP tool handler layer: input struct -> service ->
// structured output (including ListResult wrapping), with a nil request. They
// drive every field on every handler's Input struct through the handler
// itself (not just the underlying service method) to prove the Input struct
// is fully wired through to the service call.

func TestHandler_listRepositories_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj-1/_apis/git/repositories" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"r1","name":"repo-a"},{"id":"r2","name":"repo-b"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listRepositories(context.Background(), nil, ProjectInput{Project: "proj-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || len(out.Items) != 2 || out.Items[0].Name != "repo-a" || out.Items[1].Name != "repo-b" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getRepository_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"repo-1","name":"myrepo","size":42}`))
	})
	defer srv.Close()

	_, out, err := svc.getRepository(context.Background(), nil, RepoInput{Project: "proj-1", Repo: "repo-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "repo-1" || out.Name != "myrepo" || out.Size != 42 {
		t.Errorf("repository = %+v", out)
	}
}

func TestHandler_getRepository_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, out, err := svc.getRepository(context.Background(), nil, RepoInput{Project: "proj-1", Repo: "missing"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

func TestHandler_listRefs_ForwardsAllFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/refs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("filter") != "heads/" || q.Get("includeStatuses") != "true" ||
			q.Get("latestStatusesOnly") != "true" || q.Get("peelTags") != "true" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"refs/heads/main","objectId":"sha-1"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listRefs(context.Background(), nil, ListRefsInput{
		Project: "proj-1", Repo: "repo-1", Filter: "heads/",
		IncludeStatuses: true, LatestStatusesOnly: true, PeelTags: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].Name != "refs/heads/main" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listCommits_ForwardsAllFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/commits" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("searchCriteria.itemVersion.version") != "branch-1" ||
			q.Get("searchCriteria.author") != "author-1" ||
			q.Get("searchCriteria.fromDate") != "2024-01-01" ||
			q.Get("searchCriteria.toDate") != "2024-02-01" ||
			q.Get("searchCriteria.itemPath") != "/path/1" ||
			q.Get("searchCriteria.$top") != "7" ||
			q.Get("searchCriteria.$skip") != "3" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"commitId":"c1","comment":"msg-1"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listCommits(context.Background(), nil, ListCommitsInput{
		Project: "proj-1", Repo: "repo-1", Branch: "branch-1", Author: "author-1",
		FromDate: "2024-01-01", ToDate: "2024-02-01", ItemPath: "/path/1", Top: 7, Skip: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].CommitID != "c1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getFile_WithBranch(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/items" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("path") != "/src/main.go" || q.Get("includeContent") != "true" ||
			q.Get("versionDescriptor.version") != "branch-1" || q.Get("versionDescriptor.versionType") != "branch" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"path":"/src/main.go","content":"package main"}`))
	})
	defer srv.Close()

	_, out, err := svc.getFile(context.Background(), nil, GetFileInput{
		Project: "proj-1", Repo: "repo-1", Path: "/src/main.go", Branch: "branch-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Content != "package main" {
		t.Errorf("item = %+v", out)
	}
}

func TestHandler_listPullRequests_ForwardsAllFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullrequests" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("searchCriteria.status") != "active" || q.Get("searchCriteria.creatorId") != "creator-1" ||
			q.Get("searchCriteria.reviewerId") != "reviewer-1" || q.Get("$top") != "15" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"pullRequestId":1,"title":"pr-1"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listPullRequests(context.Background(), nil, ListPullRequestsInput{
		Project: "proj-1", Repo: "repo-1", Status: "active", CreatorID: "creator-1", ReviewerID: "reviewer-1", Top: 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].PullRequestID != 1 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getPullRequest_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullrequests/9" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"pullRequestId":9,"title":"pr-9"}`))
	})
	defer srv.Close()

	_, out, err := svc.getPullRequest(context.Background(), nil, PullRequestInput{
		Project: "proj-1", Repo: "repo-1", PullRequestID: 9,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.PullRequestID != 9 || out.Title != "pr-9" {
		t.Errorf("pull request = %+v", out)
	}
}

func TestHandler_listThreads_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullRequests/9/threads" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":4,"status":"active"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listThreads(context.Background(), nil, PullRequestInput{
		Project: "proj-1", Repo: "repo-1", PullRequestID: 9,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].ID != 4 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_createPullRequest_BuildsBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullrequests" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"pullRequestId":11,"title":"pr title-1"}`))
	})
	defer srv.Close()

	_, out, err := svc.createPullRequest(context.Background(), nil, CreatePullRequestInput{
		Project: "proj-1", Repo: "repo-1", SourceBranch: "feature-src", TargetBranch: "refs/heads/main-target",
		Title: "pr title-1", Description: "pr description-1", IsDraft: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.PullRequestID != 11 {
		t.Errorf("pull request = %+v", out)
	}
	if body["sourceRefName"] != "refs/heads/feature-src" {
		t.Errorf("sourceRefName = %v", body["sourceRefName"])
	}
	if body["targetRefName"] != "refs/heads/main-target" {
		t.Errorf("targetRefName = %v", body["targetRefName"])
	}
	if body["title"] != "pr title-1" || body["description"] != "pr description-1" || body["isDraft"] != true {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_updatePullRequest_BuildsBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullrequests/9" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"pullRequestId":9,"status":"completed"}`))
	})
	defer srv.Close()

	_, out, err := svc.updatePullRequest(context.Background(), nil, UpdatePullRequestInput{
		Project: "proj-1", Repo: "repo-1", PullRequestID: 9,
		Status: "completed", Title: "new title-1", Description: "new description-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Status != "completed" {
		t.Errorf("pull request = %+v", out)
	}
	if body["status"] != "completed" || body["title"] != "new title-1" || body["description"] != "new description-1" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_addComment_PostsCommentBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullRequests/9/threads" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":6,"status":"active"}`))
	})
	defer srv.Close()

	_, out, err := svc.addComment(context.Background(), nil, AddPRCommentInput{
		Project: "proj-1", Repo: "repo-1", PullRequestID: 9, Content: "comment content-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 6 {
		t.Errorf("thread = %+v", out)
	}
	comments, _ := body["comments"].([]any)
	if len(comments) != 1 {
		t.Fatalf("body = %v", body)
	}
	c := comments[0].(map[string]any)
	if c["content"] != "comment content-1" {
		t.Errorf("comment = %v", c)
	}
}

func TestHandler_vote_PutsVoteBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullRequests/9/reviewers/reviewer-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()

	_, out, err := svc.vote(context.Background(), nil, VoteInput{
		Project: "proj-1", Repo: "repo-1", PullRequestID: 9, ReviewerID: "reviewer-1", Vote: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
	if body["vote"] != float64(10) {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_listCommitStatuses_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/commits/commit-1/statuses" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"state":"succeeded","description":"build ok"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listCommitStatuses(context.Background(), nil, ListCommitStatusesInput{
		Project: "proj-1", Repo: "repo-1", CommitID: "commit-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].State != "succeeded" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_createRepository_PostsNameAndDecodes(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-1/_apis/git/repositories" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"r-new","name":"new-repo-1"}`))
	})
	defer srv.Close()

	_, out, err := svc.createRepository(context.Background(), nil, CreateRepositoryInput{
		Project: "proj-1", Name: "new-repo-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "r-new" || out.Name != "new-repo-1" {
		t.Errorf("repository = %+v", out)
	}
	if body["name"] != "new-repo-1" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_deleteRepository_ReturnsEmptyStructOnSuccess(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/git/repositories/repo-guid-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.deleteRepository(context.Background(), nil, DeleteRepositoryInput{RepoID: "repo-guid-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_createCommitStatus_BuildsBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/commits/commit-1/statuses" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"state":"succeeded","description":"status description-1"}`))
	})
	defer srv.Close()

	_, out, err := svc.createCommitStatus(context.Background(), nil, CreateCommitStatusInput{
		Project: "proj-1", Repo: "repo-1", CommitID: "commit-1", State: "succeeded",
		Description: "status description-1", TargetURL: "https://example.com/build/1",
		ContextName: "context-name-1", ContextGenre: "context-genre-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.State != "succeeded" {
		t.Errorf("commit status = %+v", out)
	}
	if body["state"] != "succeeded" || body["description"] != "status description-1" || body["targetUrl"] != "https://example.com/build/1" {
		t.Errorf("body = %v", body)
	}
	ctx, ok := body["context"].(map[string]any)
	if !ok || ctx["name"] != "context-name-1" || ctx["genre"] != "context-genre-1" {
		t.Errorf("context = %v", body["context"])
	}
}

func TestHandler_createBranch_PostsRefUpdate(t *testing.T) {
	var body []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/refs" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"refs/heads/branch-1","success":true,"newObjectId":"sha-1"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.createBranch(context.Background(), nil, CreateBranchInput{
		Project: "proj-1", Repo: "repo-1", Branch: "branch-1", SHA: "sha-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Name != "refs/heads/branch-1" || !out.Success || out.NewObjectID != "sha-1" {
		t.Errorf("ref result = %+v", out)
	}
	if len(body) != 1 || body[0]["name"] != "refs/heads/branch-1" || body[0]["newObjectId"] != "sha-1" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_listReviewers_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullRequests/9/reviewers" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"u1","displayName":"Jane","vote":10}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listReviewers(context.Background(), nil, PullRequestInput{
		Project: "proj-1", Repo: "repo-1", PullRequestID: 9,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].DisplayName != "Jane" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_addReviewer_PutsRequiredFlag(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullRequests/9/reviewers/reviewer-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"reviewer-1","isRequired":true}`))
	})
	defer srv.Close()

	_, out, err := svc.addReviewer(context.Background(), nil, AddReviewerInput{
		Project: "proj-1", Repo: "repo-1", PullRequestID: 9, ReviewerID: "reviewer-1", Required: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || !out.IsRequired {
		t.Errorf("reviewer = %+v", out)
	}
	if body["isRequired"] != true || body["id"] != "reviewer-1" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_removeReviewer_DeletesPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullRequests/9/reviewers/reviewer-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.removeReviewer(context.Background(), nil, RemoveReviewerInput{
		Project: "proj-1", Repo: "repo-1", PullRequestID: 9, ReviewerID: "reviewer-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_pushFile_ResolvesBranchAndPushes(t *testing.T) {
	var pushBody map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/proj-1/_apis/git/repositories/repo-1/refs":
			if r.URL.Query().Get("filter") != "heads/branch-1" {
				t.Errorf("ref filter = %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"refs/heads/branch-1","objectId":"old-sha-1"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/proj-1/_apis/git/repositories/repo-1/pushes":
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &pushBody)
			_, _ = w.Write([]byte(`{"pushId":21}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	defer srv.Close()

	_, out, err := svc.pushFile(context.Background(), nil, PushFileInput{
		Project: "proj-1", Repo: "repo-1", Branch: "branch-1", Path: "/path/file-1.txt",
		Content: "file content-1", Message: "commit message-1", ChangeType: "edit",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.PushID != 21 {
		t.Errorf("push = %+v", out)
	}
	refUpdates, _ := pushBody["refUpdates"].([]any)
	ru := refUpdates[0].(map[string]any)
	if ru["name"] != "refs/heads/branch-1" || ru["oldObjectId"] != "old-sha-1" {
		t.Errorf("refUpdate = %v", ru)
	}
	commits, _ := pushBody["commits"].([]any)
	commit := commits[0].(map[string]any)
	if commit["comment"] != "commit message-1" {
		t.Errorf("commit = %v", commit)
	}
	changes, _ := commit["changes"].([]any)
	change := changes[0].(map[string]any)
	if change["changeType"] != "edit" {
		t.Errorf("change = %v", change)
	}
	item, _ := change["item"].(map[string]any)
	if item["path"] != "/path/file-1.txt" {
		t.Errorf("item = %v", item)
	}
	newContent, _ := change["newContent"].(map[string]any)
	if newContent["content"] != "file content-1" {
		t.Errorf("newContent = %v", newContent)
	}
}

func TestHandler_listPRIterations_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullRequests/9/iterations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":2,"description":"iteration-1"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listPRIterations(context.Background(), nil, PRIterationsInput{
		Project: "proj-1", Repo: "repo-1", PullRequestID: 9,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].Description != "iteration-1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getPRIterationChanges_ForwardsTopAndSkip(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pullRequests/9/iterations/4/changes" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "30" || q.Get("$skip") != "6" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"changeCounts":{"Edit":1}}`))
	})
	defer srv.Close()

	_, out, err := svc.getPRIterationChanges(context.Background(), nil, PRIterationChangesInput{
		Project: "proj-1", Repo: "repo-1", PullRequestID: 9, IterationID: 4, Top: 30, Skip: 6,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["changeCounts"] == nil {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_getCommitDiffs_ForwardsAllFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/diffs/commits" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("baseVersion") != "base-1" || q.Get("targetVersion") != "target-1" ||
			q.Get("baseVersionType") != "tag" || q.Get("targetVersionType") != "commit" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"changes":[]}`))
	})
	defer srv.Close()

	_, out, err := svc.getCommitDiffs(context.Background(), nil, GetCommitDiffsInput{
		Project: "proj-1", Repo: "repo-1", Base: "base-1", Target: "target-1",
		BaseVersionType: "tag", TargetVersionType: "commit",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["changes"] == nil {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_getAnnotatedTag_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/annotatedtags/obj-1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"objectId":"obj-1","name":"tag-1","message":"msg-1"}`))
	})
	defer srv.Close()

	_, out, err := svc.getAnnotatedTag(context.Background(), nil, AnnotatedTagInput{
		Project: "proj-1", Repo: "repo-1", ObjectID: "obj-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Name != "tag-1" || out.Message != "msg-1" {
		t.Errorf("tag = %+v", out)
	}
}

func TestHandler_createAnnotatedTag_CreatesTagThenRef(t *testing.T) {
	var tagBody, refBody map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/proj-1/_apis/git/repositories/repo-1/annotatedtags":
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &tagBody)
			_, _ = w.Write([]byte(`{"objectId":"tagobj-1","name":"tag-name-1","message":"tag message-1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/proj-1/_apis/git/repositories/repo-1/refs":
			var refs []map[string]any
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &refs)
			if len(refs) == 1 {
				refBody = refs[0]
			}
			_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"refs/tags/tag-name-1","success":true,"newObjectId":"tagobj-1"}]}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
	})
	defer srv.Close()

	_, out, err := svc.createAnnotatedTag(context.Background(), nil, CreateAnnotatedTagInput{
		Project: "proj-1", Repo: "repo-1", Name: "tag-name-1", TargetObjectID: "target-commit-1", Message: "tag message-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ObjectID != "tagobj-1" {
		t.Errorf("tag = %+v", out)
	}
	if tagBody["name"] != "tag-name-1" || tagBody["message"] != "tag message-1" {
		t.Errorf("tagBody = %v", tagBody)
	}
	taggedObject, _ := tagBody["taggedObject"].(map[string]any)
	if taggedObject["objectId"] != "target-commit-1" {
		t.Errorf("taggedObject = %v", taggedObject)
	}
	if refBody["name"] != "refs/tags/tag-name-1" || refBody["newObjectId"] != "tagobj-1" {
		t.Errorf("refBody = %v", refBody)
	}
}

func TestHandler_listPushes_ForwardsAllFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/pushes" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "8" || q.Get("$skip") != "2" || q.Get("searchCriteria.pusherId") != "pusher-1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"pushId":55}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listPushes(context.Background(), nil, ListPushesInput{
		Project: "proj-1", Repo: "repo-1", Top: 8, Skip: 2, PusherID: "pusher-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].PushID != 55 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_importRepository_ForwardsAllFields(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/importRequests" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"importRequestId":13,"status":"queued"}`))
	})
	defer srv.Close()

	_, out, err := svc.importRepository(context.Background(), nil, ImportRepositoryInput{
		Project: "proj-1", Repo: "repo-1", SourceURL: "https://example.com/source-1.git", ServiceEndpointID: "endpoint-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ImportRequestID != 13 || out.Status != "queued" {
		t.Errorf("import request = %+v", out)
	}
	params, _ := body["parameters"].(map[string]any)
	if params["serviceEndpointId"] != "endpoint-1" {
		t.Errorf("serviceEndpointId = %v", params["serviceEndpointId"])
	}
	gitSource, _ := params["gitSource"].(map[string]any)
	if gitSource["url"] != "https://example.com/source-1.git" {
		t.Errorf("gitSource = %v", gitSource)
	}
}

func TestHandler_getImportRequest_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/git/repositories/repo-1/importRequests/13" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"importRequestId":13,"status":"completed"}`))
	})
	defer srv.Close()

	_, out, err := svc.getImportRequest(context.Background(), nil, ImportRequestInput{
		Project: "proj-1", Repo: "repo-1", ImportRequestID: 13,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Status != "completed" {
		t.Errorf("import request = %+v", out)
	}
}
