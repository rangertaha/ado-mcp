// SPDX-License-Identifier: MIT

package search

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

// These tests exercise the MCP tool handler layer: Input struct -> service
// method -> decoded response, with a nil request. They guard against a real
// bug class where an Input field is defined but never wired through to the
// service call.

func TestHandler_searchCode_ForwardsAllFieldsAndDecodesResponse(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/search/codesearchresults" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":1,"results":[{"path":"/a.go"}]}`))
	})
	defer srv.Close()

	in := SearchCodeInput{
		SearchText:        "TODO",
		Project:           "proj1,proj2",
		Repository:        "myrepo",
		Path:              "/src",
		Branch:            "main",
		Top:               15,
		Skip:              5,
		OrderByField:      "filename",
		OrderByDescending: true,
		IncludeFacets:     true,
	}
	_, out, err := svc.searchCode(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Count != 1 {
		t.Fatalf("out = %+v", out)
	}

	if body["searchText"] != "TODO" {
		t.Errorf("searchText = %v", body["searchText"])
	}
	if got := filterValues(t, body, "Project"); !reflect.DeepEqual(got, []string{"proj1", "proj2"}) {
		t.Errorf("filters[Project] = %v", got)
	}
	if got := filterValues(t, body, "Repository"); !reflect.DeepEqual(got, []string{"myrepo"}) {
		t.Errorf("filters[Repository] = %v", got)
	}
	if got := filterValues(t, body, "Path"); !reflect.DeepEqual(got, []string{"/src"}) {
		t.Errorf("filters[Path] = %v", got)
	}
	if got := filterValues(t, body, "Branch"); !reflect.DeepEqual(got, []string{"main"}) {
		t.Errorf("filters[Branch] = %v", got)
	}
	if got := body["$top"].(float64); got != 15 {
		t.Errorf("$top = %v", got)
	}
	if got := body["$skip"].(float64); got != 5 {
		t.Errorf("$skip = %v", got)
	}
	orderBy, ok := body["$orderBy"].([]any)
	if !ok || len(orderBy) != 1 {
		t.Fatalf("$orderBy = %v", body["$orderBy"])
	}
	clause := orderBy[0].(map[string]any)
	if clause["field"] != "filename" || clause["sortOrder"] != "DESC" {
		t.Errorf("$orderBy[0] = %v", clause)
	}
	if includeFacets, ok := body["includeFacets"].(bool); !ok || !includeFacets {
		t.Errorf("includeFacets = %v", body["includeFacets"])
	}
}

func TestHandler_searchCode_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, out, err := svc.searchCode(context.Background(), nil, SearchCodeInput{SearchText: "x"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

// TestHandler_searchWorkItems_UsesSystemTeamProjectFilterKey is a
// handler-level check for the same regression covered at the service level in
// search_test.go: the project filter must be forwarded under the JSON key
// "System.TeamProject", not "Project", all the way from the Input struct.
func TestHandler_searchWorkItems_ForwardsAllFieldsAndDecodesResponse(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/search/workitemsearchresults" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":3,"results":[{"fields":{}}]}`))
	})
	defer srv.Close()

	in := SearchWorkItemsInput{
		SearchText:        "crash",
		Project:           "myproj",
		WorkItemType:      "Bug",
		State:             "Active",
		AssignedTo:        "user@example.com",
		AreaPath:          "proj\\Area",
		Top:               20,
		Skip:              2,
		OrderByField:      "system.changeddate",
		OrderByDescending: true,
		IncludeFacets:     true,
	}
	_, out, err := svc.searchWorkItems(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Count != 3 {
		t.Fatalf("out = %+v", out)
	}

	filters, ok := body["filters"].(map[string]any)
	if !ok {
		t.Fatalf("filters missing or wrong type: %v", body["filters"])
	}
	if got := filterValues(t, body, "System.TeamProject"); !reflect.DeepEqual(got, []string{"myproj"}) {
		t.Errorf("filters[System.TeamProject] = %v", got)
	}
	if _, bad := filters["Project"]; bad {
		t.Errorf("handler must forward the project filter as System.TeamProject, not Project; filters = %v", filters)
	}
	if got := filterValues(t, body, "System.WorkItemType"); !reflect.DeepEqual(got, []string{"Bug"}) {
		t.Errorf("filters[System.WorkItemType] = %v", got)
	}
	if got := filterValues(t, body, "System.State"); !reflect.DeepEqual(got, []string{"Active"}) {
		t.Errorf("filters[System.State] = %v", got)
	}
	if got := filterValues(t, body, "System.AssignedTo"); !reflect.DeepEqual(got, []string{"user@example.com"}) {
		t.Errorf("filters[System.AssignedTo] = %v", got)
	}
	if got := filterValues(t, body, "System.AreaPath"); !reflect.DeepEqual(got, []string{"proj\\Area"}) {
		t.Errorf("filters[System.AreaPath] = %v", got)
	}
	if got := body["$top"].(float64); got != 20 {
		t.Errorf("$top = %v", got)
	}
	if got := body["$skip"].(float64); got != 2 {
		t.Errorf("$skip = %v", got)
	}
}

func TestHandler_searchWiki_ForwardsAllFieldsAndDecodesResponse(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/search/wikisearchresults" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":2,"results":[{"path":"/Home"}]}`))
	})
	defer srv.Close()

	in := SearchWikiInput{
		SearchText:        "onboarding",
		Project:           "myproj",
		Wiki:              "mywiki",
		Top:               7,
		Skip:              1,
		OrderByField:      "path",
		OrderByDescending: false,
		IncludeFacets:     true,
	}
	_, out, err := svc.searchWiki(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Count != 2 {
		t.Fatalf("out = %+v", out)
	}

	if got := filterValues(t, body, "Project"); !reflect.DeepEqual(got, []string{"myproj"}) {
		t.Errorf("filters[Project] = %v", got)
	}
	if got := filterValues(t, body, "Wiki"); !reflect.DeepEqual(got, []string{"mywiki"}) {
		t.Errorf("filters[Wiki] = %v", got)
	}
	if got := body["$top"].(float64); got != 7 {
		t.Errorf("$top = %v", got)
	}
	if got := body["$skip"].(float64); got != 1 {
		t.Errorf("$skip = %v", got)
	}
	orderBy, ok := body["$orderBy"].([]any)
	if !ok || len(orderBy) != 1 {
		t.Fatalf("$orderBy = %v", body["$orderBy"])
	}
	clause := orderBy[0].(map[string]any)
	if clause["field"] != "path" || clause["sortOrder"] != "ASC" {
		t.Errorf("$orderBy[0] = %v", clause)
	}
	if includeFacets, ok := body["includeFacets"].(bool); !ok || !includeFacets {
		t.Errorf("includeFacets = %v", body["includeFacets"])
	}
}
