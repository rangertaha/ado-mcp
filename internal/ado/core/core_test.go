// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// newTestService builds a core service whose Org client points at the given URL.
func newTestService(t *testing.T, baseURL string) *service {
	t.Helper()
	c, err := client.New(baseURL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}
}

func TestListProjects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/projects" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if r.URL.Query().Get("$top") != "2" {
			t.Errorf("$top not forwarded: %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"1","name":"Alpha"},{"id":"2","name":"Beta"}]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.ListProjects(context.Background(), 2, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "Alpha" || got[1].ID != "2" {
		t.Errorf("ListProjects = %+v", got)
	}
}

func TestGetProject(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/projects/Alpha" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"1","name":"Alpha","state":"wellFormed"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.GetProject(context.Background(), "Alpha")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Alpha" || got.State != "wellFormed" {
		t.Errorf("GetProject = %+v", got)
	}
}

func TestListTeamMembers_UnwrapsIdentity(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":1,"value":[{"identity":{"id":"u1","displayName":"Ada"}}]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.ListTeamMembers(context.Background(), "Alpha", "TeamA", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].DisplayName != "Ada" {
		t.Errorf("ListTeamMembers = %+v", got)
	}
}

func TestListProjects_ForwardsAllFilters(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("$top") != "5" || q.Get("$skip") != "10" || q.Get("stateFilter") != "wellFormed" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, err := svc.ListProjects(context.Background(), 5, 10, "wellFormed"); err != nil {
		t.Fatal(err)
	}
}

func TestListProjects_OmitsFiltersWhenZero(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("$top") || q.Has("$skip") || q.Has("stateFilter") {
			t.Errorf("expected no filter params, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, err := svc.ListProjects(context.Background(), 0, 0, ""); err != nil {
		t.Fatal(err)
	}
}

func TestGetProject_EscapesName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/projects/My Project" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if r.URL.EscapedPath() != "/_apis/projects/My%20Project" {
			t.Errorf("expected escaped path, got %q", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`{"id":"1","name":"My Project"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.GetProject(context.Background(), "My Project")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "My Project" {
		t.Errorf("GetProject = %+v", got)
	}
}

func TestGetProject_ErrorOnNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, err := svc.GetProject(context.Background(), "Missing"); err == nil {
		t.Fatal("expected error")
	}
}

func TestListTeams_ForwardsFilters(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/projects/Proj1/teams" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$mine") != "true" || q.Get("$top") != "5" || q.Get("$skip") != "2" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"t1","name":"TeamA"}]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.ListTeams(context.Background(), "Proj1", true, 5, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "TeamA" {
		t.Errorf("ListTeams = %+v", got)
	}
}

func TestListTeams_OmitsFiltersWhenZero(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("$mine") || q.Has("$top") || q.Has("$skip") {
			t.Errorf("expected no filter params, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, err := svc.ListTeams(context.Background(), "Proj1", false, 0, 0); err != nil {
		t.Fatal(err)
	}
}

func TestGetTeam(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/projects/Proj1/teams/TeamA" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"t1","name":"TeamA"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.GetTeam(context.Background(), "Proj1", "TeamA")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "t1" {
		t.Errorf("GetTeam = %+v", got)
	}
}

func TestListTeamMembers_ForwardsPaging(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/projects/Proj1/teams/TeamA/members" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "5" || q.Get("$skip") != "1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, err := svc.ListTeamMembers(context.Background(), "Proj1", "TeamA", 5, 1); err != nil {
		t.Fatal(err)
	}
}

func TestListTeamMembers_OmitsPagingWhenZero(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("$top") || q.Has("$skip") {
			t.Errorf("expected no paging params, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, err := svc.ListTeamMembers(context.Background(), "Proj1", "TeamA", 0, 0); err != nil {
		t.Fatal(err)
	}
}

func TestListProcesses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/process/processes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"p1","name":"Agile"}]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.ListProcesses(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "Agile" {
		t.Errorf("ListProcesses = %+v", got)
	}
}

func TestGetTeamSettings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"bugsBehavior":"asTasks","workingDays":["monday","tuesday"]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.GetTeamSettings(context.Background(), "Proj1", "TeamA")
	if err != nil {
		t.Fatal(err)
	}
	if got["bugsBehavior"] != "asTasks" {
		t.Errorf("GetTeamSettings = %+v", got)
	}
}

func TestUpdateTeamSettings_SendsBodyUnmodified(t *testing.T) {
	want := map[string]any{"bugsBehavior": "asTasks"}
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = w.Write([]byte(`{"bugsBehavior":"asTasks"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, err := svc.UpdateTeamSettings(context.Background(), "Proj1", "TeamA", want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}

func TestGetTeamFieldValues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings/teamfieldvalues" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"defaultValue":"Proj1\\Area1"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.GetTeamFieldValues(context.Background(), "Proj1", "TeamA")
	if err != nil {
		t.Fatal(err)
	}
	if got["defaultValue"] != `Proj1\Area1` {
		t.Errorf("GetTeamFieldValues = %+v", got)
	}
}

func TestUpdateTeamFieldValues_SendsBodyUnmodified(t *testing.T) {
	want := map[string]any{"defaultValue": "Proj1\\Area1"}
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings/teamfieldvalues" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, err := svc.UpdateTeamFieldValues(context.Background(), "Proj1", "TeamA", want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}

func TestAddTeamIteration(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings/iterations" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"iter-1","name":"Sprint 1"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.AddTeamIteration(context.Background(), "Proj1", "TeamA", "iter-1")
	if err != nil {
		t.Fatal(err)
	}
	if body["id"] != "iter-1" {
		t.Errorf("body = %v", body)
	}
	if got["name"] != "Sprint 1" {
		t.Errorf("AddTeamIteration = %+v", got)
	}
}

func TestRemoveTeamIteration(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings/iterations/iter-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if err := svc.RemoveTeamIteration(context.Background(), "Proj1", "TeamA", "iter-1"); err != nil {
		t.Fatal(err)
	}
}

func TestCreateProject_BuildsBodyWithDefaults(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/projects" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"op-1","status":"queued"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.CreateProject(context.Background(), "NewProj", "desc", "tmpl-1", "")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"name":        "NewProj",
		"description": "desc",
		"capabilities": map[string]any{
			"versioncontrol":  map[string]any{"sourceControlType": "Git"},
			"processTemplate": map[string]any{"templateTypeId": "tmpl-1"},
		},
	}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("body = %v, want %v", body, want)
	}
	if got["status"] != "queued" {
		t.Errorf("CreateProject = %+v", got)
	}
}

func TestCreateProject_OmitsDescriptionWhenEmpty(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, err := svc.CreateProject(context.Background(), "NewProj", "", "tmpl-1", "Tfvc"); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["description"]; ok {
		t.Errorf("expected no description key, got %v", body)
	}
	caps, _ := body["capabilities"].(map[string]any)
	vc, _ := caps["versioncontrol"].(map[string]any)
	if vc["sourceControlType"] != "Tfvc" {
		t.Errorf("sourceControlType = %v, want Tfvc", vc["sourceControlType"])
	}
}

func TestUpdateProject_SendsBodyUnmodified(t *testing.T) {
	want := map[string]any{"description": "new description"}
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/_apis/projects/proj-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = w.Write([]byte(`{"id":"op-2"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, err := svc.UpdateProject(context.Background(), "proj-1", want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}

func TestDeleteProject(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/projects/proj-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"op-3","status":"queued"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	got, err := svc.DeleteProject(context.Background(), "proj-1")
	if err != nil {
		t.Fatal(err)
	}
	if got["status"] != "queued" {
		t.Errorf("DeleteProject = %+v", got)
	}
}

func TestDeleteProject_ErrorOnNon2xx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"forbidden"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, err := svc.DeleteProject(context.Background(), "proj-1"); err == nil {
		t.Fatal("expected error")
	}
}

// --- Handler-layer tests ---
//
// These exercise the MCP tool handler functions in tools.go directly (input
// struct -> service -> structured output), with a nil request, to catch bugs
// where an input field is defined but never wired through to the service call.

func TestHandler_listProjects_ForwardsFieldsAndWrapsList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/projects" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "7" || q.Get("$skip") != "3" || q.Get("stateFilter") != "wellFormed" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"1","name":"Alpha"},{"id":"2","name":"Beta"}]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.listProjects(context.Background(), nil, ListProjectsInput{Top: 7, Skip: 3, StateFilter: "wellFormed"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || len(out.Items) != 2 || out.Items[0].Name != "Alpha" || out.Items[1].ID != "2" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getProject_ReturnsPointer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/projects/Alpha" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"1","name":"Alpha","state":"wellFormed"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.getProject(context.Background(), nil, ProjectInput{Project: "Alpha"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Name != "Alpha" || out.State != "wellFormed" {
		t.Errorf("getProject = %+v", out)
	}
}

func TestHandler_getProject_PropagatesError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, _, err := svc.getProject(context.Background(), nil, ProjectInput{Project: "Missing"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getTeam_ReturnsPointer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/projects/Proj1/teams/TeamA" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"t1","name":"TeamA"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.getTeam(context.Background(), nil, TeamInput{Project: "Proj1", Team: "TeamA"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "t1" || out.Name != "TeamA" {
		t.Errorf("getTeam = %+v", out)
	}
}

func TestHandler_listTeams_ForwardsFieldsAndWrapsList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/projects/Proj1/teams" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$mine") != "true" || q.Get("$top") != "5" || q.Get("$skip") != "2" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"t1","name":"TeamA"}]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.listTeams(context.Background(), nil, ListTeamsInput{Project: "Proj1", Mine: true, Top: 5, Skip: 2})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Name != "TeamA" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listTeamMembers_ForwardsFieldsAndWrapsList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/projects/Proj1/teams/TeamA/members" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "5" || q.Get("$skip") != "1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"identity":{"id":"u1","displayName":"Ada"}}]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.listTeamMembers(context.Background(), nil, ListTeamMembersInput{Project: "Proj1", Team: "TeamA", Top: 5, Skip: 1})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].DisplayName != "Ada" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listProcesses_WrapsList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/process/processes" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"p1","name":"Agile"}]}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.listProcesses(context.Background(), nil, EmptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Name != "Agile" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getTeamSettings_ReturnsMap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"bugsBehavior":"asTasks"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.getTeamSettings(context.Background(), nil, TeamInput{Project: "Proj1", Team: "TeamA"})
	if err != nil {
		t.Fatal(err)
	}
	if out["bugsBehavior"] != "asTasks" {
		t.Errorf("getTeamSettings = %+v", out)
	}
}

func TestHandler_updateTeamSettings_ForwardsBody(t *testing.T) {
	want := map[string]any{"bugsBehavior": "asTasks"}
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = w.Write([]byte(`{"bugsBehavior":"asTasks"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.updateTeamSettings(context.Background(), nil, UpdateTeamSettingsInput{Project: "Proj1", Team: "TeamA", Body: want})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
	if out["bugsBehavior"] != "asTasks" {
		t.Errorf("updateTeamSettings = %+v", out)
	}
}

func TestHandler_getTeamFieldValues_ReturnsMap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings/teamfieldvalues" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"defaultValue":"Proj1\\Area1"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.getTeamFieldValues(context.Background(), nil, TeamInput{Project: "Proj1", Team: "TeamA"})
	if err != nil {
		t.Fatal(err)
	}
	if out["defaultValue"] != `Proj1\Area1` {
		t.Errorf("getTeamFieldValues = %+v", out)
	}
}

func TestHandler_updateTeamFieldValues_ForwardsBody(t *testing.T) {
	want := map[string]any{"defaultValue": "Proj1\\Area1"}
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings/teamfieldvalues" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, _, err := svc.updateTeamFieldValues(context.Background(), nil, UpdateTeamFieldValuesInput{Project: "Proj1", Team: "TeamA", Body: want}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}

func TestHandler_addTeamIteration_ForwardsIterationID(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings/iterations" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"iter-1","name":"Sprint 1"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.addTeamIteration(context.Background(), nil, TeamIterationInput{Project: "Proj1", Team: "TeamA", IterationID: "iter-1"})
	if err != nil {
		t.Fatal(err)
	}
	if body["id"] != "iter-1" {
		t.Errorf("body = %v", body)
	}
	if out["name"] != "Sprint 1" {
		t.Errorf("addTeamIteration = %+v", out)
	}
}

func TestHandler_removeTeamIteration_ReturnsEmptyStruct(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/Proj1/TeamA/_apis/work/teamsettings/iterations/iter-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.removeTeamIteration(context.Background(), nil, TeamIterationInput{Project: "Proj1", Team: "TeamA", IterationID: "iter-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_removeTeamIteration_PropagatesError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"forbidden"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	if _, _, err := svc.removeTeamIteration(context.Background(), nil, TeamIterationInput{Project: "Proj1", Team: "TeamA", IterationID: "iter-1"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_createProject_ForwardsAllFields(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/projects" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"op-1","status":"queued"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.createProject(context.Background(), nil, CreateProjectInput{
		Name:              "NewProj",
		Description:       "desc",
		ProcessTemplateID: "tmpl-1",
		SourceControlType: "Tfvc",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"name":        "NewProj",
		"description": "desc",
		"capabilities": map[string]any{
			"versioncontrol":  map[string]any{"sourceControlType": "Tfvc"},
			"processTemplate": map[string]any{"templateTypeId": "tmpl-1"},
		},
	}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("body = %v, want %v", body, want)
	}
	if out["status"] != "queued" {
		t.Errorf("createProject = %+v", out)
	}
}

func TestHandler_updateProject_ForwardsProjectIDAndBody(t *testing.T) {
	want := map[string]any{"description": "new description"}
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/_apis/projects/proj-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		_, _ = w.Write([]byte(`{"id":"op-2"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.updateProject(context.Background(), nil, UpdateProjectInput{ProjectID: "proj-1", Body: want})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
	if out["id"] != "op-2" {
		t.Errorf("updateProject = %+v", out)
	}
}

func TestHandler_deleteProject_ForwardsProjectID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/projects/proj-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"op-3","status":"queued"}`))
	}))
	defer srv.Close()

	svc := newTestService(t, srv.URL)
	_, out, err := svc.deleteProject(context.Background(), nil, DeleteProjectInput{ProjectID: "proj-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out["status"] != "queued" {
		t.Errorf("deleteProject = %+v", out)
	}
}
