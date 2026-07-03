// SPDX-License-Identifier: MIT

package repostats

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

func TestAggregator_TalliesAndSorts(t *testing.T) {
	agg := newAggregator()
	agg.add(commit{Author: signature{Name: "Ada", Email: "ada@x"}, ChangeCounts: changeCounts{Add: 2, Edit: 1}})
	agg.add(commit{Author: signature{Name: "Ada", Email: "ada@x", Date: "2026-01-05"}, ChangeCounts: changeCounts{Edit: 3}})
	agg.add(commit{Author: signature{Name: "Ada", Email: "ada@x", Date: "2026-01-02"}})
	agg.add(commit{Author: signature{Name: "Bo", Email: "bo@x", Date: "2026-02-01"}})

	st := agg.result("repo:Foo", 1, false)

	if st.CommitsScanned != 4 {
		t.Errorf("CommitsScanned = %d, want 4", st.CommitsScanned)
	}
	if len(st.Contributors) != 2 {
		t.Fatalf("contributors = %d, want 2", len(st.Contributors))
	}
	// Ada has 3 commits and must sort first.
	ada := st.Contributors[0]
	if ada.Email != "ada@x" || ada.Commits != 3 {
		t.Errorf("top contributor = %+v, want Ada with 3 commits", ada)
	}
	if ada.Adds != 2 || ada.Edits != 4 {
		t.Errorf("Ada change counts = adds %d edits %d, want 2/4", ada.Adds, ada.Edits)
	}
	if ada.FirstCommit != "2026-01-02" || ada.LastCommit != "2026-01-05" {
		t.Errorf("Ada dates = %s..%s, want 2026-01-02..2026-01-05", ada.FirstCommit, ada.LastCommit)
	}
	if st.Contributors[1].Email != "bo@x" {
		t.Errorf("second contributor = %s, want bo@x", st.Contributors[1].Email)
	}
}

func TestAggregator_FallsBackToNameWhenNoEmail(t *testing.T) {
	agg := newAggregator()
	agg.add(commit{Author: signature{Name: "NoEmail"}})
	agg.add(commit{Author: signature{Name: "NoEmail"}})
	st := agg.result("x", 1, false)
	if len(st.Contributors) != 1 || st.Contributors[0].Commits != 2 {
		t.Errorf("expected a single contributor with 2 commits, got %+v", st.Contributors)
	}
}

func TestPRAggregator_CountsByStatus(t *testing.T) {
	agg := newPRAggregator()
	mk := func(name, status string) prWire {
		var pr prWire
		pr.Status = status
		pr.CreatedBy.DisplayName = name
		pr.CreatedBy.UniqueName = name + "@x"
		return pr
	}
	agg.add(mk("Ada", "active"))
	agg.add(mk("Ada", "completed"))
	agg.add(mk("Ada", "completed"))
	agg.add(mk("Bo", "abandoned"))

	st := agg.result("project:P", 2, false)

	if st.PRsScanned != 4 {
		t.Errorf("PRsScanned = %d, want 4", st.PRsScanned)
	}
	if st.ByStatus["completed"] != 2 || st.ByStatus["active"] != 1 || st.ByStatus["abandoned"] != 1 {
		t.Errorf("ByStatus = %v", st.ByStatus)
	}
	top := st.Authors[0]
	if top.UniqueName != "Ada@x" || top.Total != 3 || top.Completed != 2 || top.Active != 1 {
		t.Errorf("top author = %+v, want Ada 3/active1/completed2", top)
	}
}

func TestFieldString_ResolvesIdentity(t *testing.T) {
	fields := map[string]any{
		"System.State":      "Active",
		"System.AssignedTo": map[string]any{"displayName": "Ada Lovelace", "uniqueName": "ada@x"},
		"System.Missing":    nil,
	}
	if got := fieldString(fields, "System.State"); got != "Active" {
		t.Errorf("state = %q", got)
	}
	if got := fieldString(fields, "System.AssignedTo"); got != "Ada Lovelace" {
		t.Errorf("assignee = %q, want display name", got)
	}
	if got := fieldString(fields, "System.Missing"); got != "" {
		t.Errorf("missing = %q, want empty", got)
	}
	if got := fieldString(fields, "System.Absent"); got != "" {
		t.Errorf("absent = %q, want empty", got)
	}
}

// TestBuildStats_HonorsMaxBuildsCap verifies the scan clamps its page size to
// the remaining budget instead of pulling a full page and over-tallying.
func TestBuildStats_HonorsMaxBuildsCap(t *testing.T) {
	var tops []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tops = append(tops, r.URL.Query().Get("$top"))
		// Return exactly as many builds as requested via $top.
		n, _ := strconv.Atoi(r.URL.Query().Get("$top"))
		builds := make([]map[string]any, n)
		for i := range builds {
			builds[i] = map[string]any{"id": i, "result": "succeeded",
				"definition": map[string]any{"id": 1, "name": "CI"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"value": builds})
	}))
	defer srv.Close()

	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	svc := &service{c: &ado.Clients{Org: c}}

	st, err := svc.BuildStatsForProject(context.Background(), "proj", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if st.BuildsScanned != 10 {
		t.Errorf("BuildsScanned = %d, want 10 (cap must be honored)", st.BuildsScanned)
	}
	if len(tops) != 1 || tops[0] != "10" {
		t.Errorf("$top sequence = %v, want a single clamped page of 10", tops)
	}
}

// newTestService is shared by the *_test.go files in this package.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

// RepoStats must page the single repository's commits and aggregate them.
func TestRepoStats_ScansSingleRepoAndAggregates(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/git/repositories/repo1/commits" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[
			{"commitId":"a","author":{"name":"Ada","email":"ada@x","date":"2026-01-01"}},
			{"commitId":"b","author":{"name":"Ada","email":"ada@x","date":"2026-01-02"}}
		]}`))
	})
	defer srv.Close()

	st, err := svc.RepoStats(context.Background(), "proj", "repo1", "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if st.Scope != "repo:repo1" || st.Repositories != 1 || st.CommitsScanned != 2 {
		t.Errorf("got %+v", st)
	}
	if len(st.Contributors) != 1 || st.Contributors[0].Commits != 2 {
		t.Errorf("contributors = %+v", st.Contributors)
	}
}

func TestRepoStats_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.RepoStats(context.Background(), "proj", "repo1", "", "", 0); err == nil {
		t.Fatal("expected error")
	}
}

// ProjectStats must aggregate across every repository in the project and
// count (rather than abort on) a repository whose commits can't be read.
func TestProjectStats_AggregatesAcrossReposAndSkipsFailures(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proj/_apis/git/repositories":
			_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"r1","name":"Repo1"},{"id":"r2","name":"Repo2"}]}`))
		case "/proj/_apis/git/repositories/r1/commits":
			_, _ = w.Write([]byte(`{"count":1,"value":[{"commitId":"a","author":{"name":"Ada","email":"ada@x"}}]}`))
		case "/proj/_apis/git/repositories/r2/commits":
			http.Error(w, `{"message":"disabled repo"}`, http.StatusNotFound)
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	defer srv.Close()

	st, err := svc.ProjectStats(context.Background(), "proj", "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if st.Scope != "project:proj" || st.Repositories != 2 || st.SkippedRepos != 1 {
		t.Errorf("got %+v", st)
	}
	if st.CommitsScanned != 1 {
		t.Errorf("CommitsScanned = %d, want 1", st.CommitsScanned)
	}
}

func TestProjectStats_ListReposError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.ProjectStats(context.Background(), "proj", "", "", 0); err == nil {
		t.Fatal("expected error")
	}
}

// OrgStats must aggregate across every project and every repository within it.
func TestOrgStats_AggregatesAcrossProjectsAndRepos(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_apis/projects":
			_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"p1","name":"P1"},{"id":"p2","name":"P2"}]}`))
		case "/p1/_apis/git/repositories":
			_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"r1","name":"Repo1"}]}`))
		case "/p1/_apis/git/repositories/r1/commits":
			_, _ = w.Write([]byte(`{"count":1,"value":[{"commitId":"a","author":{"name":"Ada","email":"ada@x"}}]}`))
		case "/p2/_apis/git/repositories":
			http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	defer srv.Close()

	st, err := svc.OrgStats(context.Background(), "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if st.Scope != "org" || st.Repositories != 1 || st.CommitsScanned != 1 {
		t.Errorf("got %+v", st)
	}
	// p2's repo list failed entirely: that must be visible in the report
	// (not just silently dropped) so a caller doesn't mistake a partial org
	// survey for a complete one.
	if st.SkippedProjects != 1 {
		t.Errorf("SkippedProjects = %d, want 1 (p2's repo list failed)", st.SkippedProjects)
	}
}

func TestOrgStats_ListProjectsError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.OrgStats(context.Background(), "", "", 0); err == nil {
		t.Fatal("expected error")
	}
}

// --- Handler-layer tests ---
//
// These exercise the MCP tool handlers directly (Input struct -> service ->
// structured output), so that an input field defined but never wired through
// to the service call (a real bug class this project hit) would be caught.

func TestHandler_repoContributors_ForwardsAllFieldsAndDecodes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/handler-proj/_apis/git/repositories/handler-repo/commits" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("searchCriteria.fromDate") != "2026-01-01" || q.Get("searchCriteria.toDate") != "2026-01-31" {
			t.Errorf("fromDate/toDate = %q/%q", q.Get("searchCriteria.fromDate"), q.Get("searchCriteria.toDate"))
		}
		if q.Get("searchCriteria.$top") != "1" {
			t.Errorf("$top = %q, want 1 (maxCommits must be wired through)", q.Get("searchCriteria.$top"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"commitId":"a","author":{"name":"Ada","email":"ada@x"}}]}`))
	})
	defer srv.Close()

	in := RepoContributorsInput{Project: "handler-proj", Repo: "handler-repo", FromDate: "2026-01-01", ToDate: "2026-01-31", MaxCommits: 1}
	_, out, err := svc.repoContributors(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Scope != "repo:handler-repo" || out.CommitsScanned != 1 {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_repoContributors_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	_, out, err := svc.repoContributors(context.Background(), nil, RepoContributorsInput{Project: "handler-proj", Repo: "handler-repo"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestHandler_projectContributors_ForwardsAllFieldsAndDecodes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/handler-proj/_apis/git/repositories":
			_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"hr1","name":"HandlerRepo"}]}`))
		case "/handler-proj/_apis/git/repositories/hr1/commits":
			q := r.URL.Query()
			if q.Get("searchCriteria.fromDate") != "2026-02-01" || q.Get("searchCriteria.toDate") != "2026-02-28" {
				t.Errorf("fromDate/toDate = %q/%q", q.Get("searchCriteria.fromDate"), q.Get("searchCriteria.toDate"))
			}
			if q.Get("searchCriteria.$top") != "5" {
				t.Errorf("$top = %q, want 5 (maxCommits must be wired through)", q.Get("searchCriteria.$top"))
			}
			_, _ = w.Write([]byte(`{"count":1,"value":[{"commitId":"a","author":{"name":"Ada","email":"ada@x"}}]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	defer srv.Close()

	in := ProjectStatsInput{Project: "handler-proj", FromDate: "2026-02-01", ToDate: "2026-02-28", MaxCommits: 5}
	_, out, err := svc.projectContributors(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Scope != "project:handler-proj" || out.Repositories != 1 || out.CommitsScanned != 1 {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_projectContributors_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	_, out, err := svc.projectContributors(context.Background(), nil, ProjectStatsInput{Project: "handler-proj"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestHandler_orgContributors_ForwardsAllFieldsAndDecodes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/_apis/projects":
			_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"hp1","name":"HandlerProject"}]}`))
		case "/hp1/_apis/git/repositories":
			_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"hr1","name":"HandlerRepo"}]}`))
		case "/hp1/_apis/git/repositories/hr1/commits":
			q := r.URL.Query()
			if q.Get("searchCriteria.fromDate") != "2026-03-01" || q.Get("searchCriteria.toDate") != "2026-03-31" {
				t.Errorf("fromDate/toDate = %q/%q", q.Get("searchCriteria.fromDate"), q.Get("searchCriteria.toDate"))
			}
			if q.Get("searchCriteria.$top") != "3" {
				t.Errorf("$top = %q, want 3 (maxCommits must be wired through)", q.Get("searchCriteria.$top"))
			}
			_, _ = w.Write([]byte(`{"count":1,"value":[{"commitId":"a","author":{"name":"Ada","email":"ada@x"}}]}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	defer srv.Close()

	in := OrgStatsInput{FromDate: "2026-03-01", ToDate: "2026-03-31", MaxCommits: 3}
	_, out, err := svc.orgContributors(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Scope != "org" || out.Repositories != 1 || out.CommitsScanned != 1 {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_orgContributors_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	_, out, err := svc.orgContributors(context.Background(), nil, OrgStatsInput{})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}
