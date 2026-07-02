// SPDX-License-Identifier: MIT

package repostats

import (
	"context"
	"net/http"
	"testing"
)

// PullRequestStats for a single repo must scope the request to that repo and
// default the status filter to "all".
func TestPullRequestStats_SingleRepoDefaultsStatusToAll(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo1/pullrequests" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("searchCriteria.status") != "all" {
			t.Errorf("status = %q, want all", r.URL.Query().Get("searchCriteria.status"))
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[
			{"pullRequestId":1,"status":"active","createdBy":{"displayName":"Ada","uniqueName":"ada@x"}},
			{"pullRequestId":2,"status":"completed","createdBy":{"displayName":"Ada","uniqueName":"ada@x"}}
		]}`))
	})
	defer srv.Close()

	st, err := svc.PullRequestStats(context.Background(), "proj", "repo1", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if st.Scope != "repo:repo1" || st.Repositories != 1 || st.PRsScanned != 2 {
		t.Errorf("got %+v", st)
	}
	if st.ByStatus["active"] != 1 || st.ByStatus["completed"] != 1 {
		t.Errorf("ByStatus = %v", st.ByStatus)
	}
}

// PullRequestStats must forward an explicit status filter instead of "all".
func TestPullRequestStats_ForwardsExplicitStatus(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("searchCriteria.status") != "completed" {
			t.Errorf("status = %q, want completed", r.URL.Query().Get("searchCriteria.status"))
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.PullRequestStats(context.Background(), "proj", "repo1", "completed", 0); err != nil {
		t.Fatal(err)
	}
}

// A single-repo request must propagate a failure directly rather than
// skipping it, since there is no other repo to fall back on.
func TestPullRequestStats_SingleRepoError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.PullRequestStats(context.Background(), "proj", "repo1", "", 0); err == nil {
		t.Fatal("expected error")
	}
}

// PullRequestStats for a project (no repo given) must aggregate across every
// repository and skip (rather than abort on) one whose PRs can't be read.
func TestPullRequestStats_ProjectAggregatesAndSkipsFailures(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proj/_apis/git/repositories":
			_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"r1","name":"Repo1"},{"id":"r2","name":"Repo2"}]}`))
		case "/proj/_apis/git/repositories/r1/pullrequests":
			_, _ = w.Write([]byte(`{"count":1,"value":[{"pullRequestId":1,"status":"active","createdBy":{"displayName":"Ada","uniqueName":"ada@x"}}]}`))
		case "/proj/_apis/git/repositories/r2/pullrequests":
			http.Error(w, `{"message":"disabled repo"}`, http.StatusNotFound)
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	defer srv.Close()

	st, err := svc.PullRequestStats(context.Background(), "proj", "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if st.Scope != "project:proj" || st.Repositories != 2 || st.SkippedRepos != 1 || st.PRsScanned != 1 {
		t.Errorf("got %+v", st)
	}
}

func TestPullRequestStats_ListReposError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.PullRequestStats(context.Background(), "proj", "", "", 0); err == nil {
		t.Fatal("expected error")
	}
}

// --- Handler-layer tests ---

func TestHandler_pullRequestStats_ForwardsAllFieldsAndDecodes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/handler-proj/_apis/git/repositories/handler-repo/pullrequests" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("searchCriteria.status") != "completed" {
			t.Errorf("status = %q, want completed", q.Get("searchCriteria.status"))
		}
		if q.Get("$top") != "1" {
			t.Errorf("$top = %q, want 1 (maxPRs must be wired through)", q.Get("$top"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"pullRequestId":1,"status":"completed","createdBy":{"displayName":"Ada","uniqueName":"ada@x"}}]}`))
	})
	defer srv.Close()

	in := PullRequestStatsInput{Project: "handler-proj", Repo: "handler-repo", Status: "completed", MaxPRs: 1}
	_, out, err := svc.pullRequestStats(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Scope != "repo:handler-repo" || out.PRsScanned != 1 || out.ByStatus["completed"] != 1 {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_pullRequestStats_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	_, out, err := svc.pullRequestStats(context.Background(), nil, PullRequestStatsInput{Project: "handler-proj", Repo: "handler-repo"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}
