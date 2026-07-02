// SPDX-License-Identifier: MIT

package search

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

// search is a POST-based service against the almsearch host.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Search: c}}, srv
}

// decodeBody reads and JSON-decodes the request body into a map for
// field-by-field assertions.
func decodeBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatalf("unmarshal body %q: %v", b, err)
	}
	return body
}

// filterValues extracts filters[key] as a []string from a decoded body,
// failing the test if the key is missing or of the wrong shape.
func filterValues(t *testing.T, body map[string]any, key string) []string {
	t.Helper()
	filters, ok := body["filters"].(map[string]any)
	if !ok {
		t.Fatalf("filters missing or wrong type: %v", body["filters"])
	}
	raw, ok := filters[key]
	if !ok {
		t.Fatalf("filters[%q] missing; filters = %v", key, filters)
	}
	rawSlice, ok := raw.([]any)
	if !ok {
		t.Fatalf("filters[%q] = %v, not a slice", key, raw)
	}
	out := make([]string, len(rawSlice))
	for i, v := range rawSlice {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("filters[%q][%d] = %v, not a string", key, i, v)
		}
		out[i] = s
	}
	return out
}

// --- SearchCode ---

func TestSearchCode_UsesProjectFilterKey(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/search/codesearchresults" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if v := r.URL.Query().Get("api-version"); v != "7.1-preview.1" {
			t.Errorf("api-version = %q", v)
		}
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":1,"results":[{"path":"/a.go"}]}`))
	})
	defer srv.Close()

	out, err := svc.SearchCode(context.Background(), "foo", "myproj", "", "", "", 0, 0, "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 {
		t.Errorf("count = %d", out.Count)
	}

	if got := filterValues(t, body, "Project"); !reflect.DeepEqual(got, []string{"myproj"}) {
		t.Errorf("filters[Project] = %v", got)
	}
	filters := body["filters"].(map[string]any)
	if _, bad := filters["System.TeamProject"]; bad {
		t.Errorf("code search must not use System.TeamProject, filters = %v", filters)
	}
}

func TestSearchCode_ForwardsRepositoryPathBranch(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":0}`))
	})
	defer srv.Close()

	_, err := svc.SearchCode(context.Background(), "foo", "", "myrepo", "/src", "main", 0, 0, "", false, false)
	if err != nil {
		t.Fatal(err)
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
}

// --- SearchWorkItems ---

// TestSearchWorkItems_UsesSystemTeamProjectFilterKey is a regression test for
// a real bug: SearchWorkItems used to send the project filter under the JSON
// key "Project" (as code/wiki search do), which Azure DevOps Search silently
// ignores for work items. Confirmed live against a real org: an unfiltered
// search returned 10000 hits, while filtering by "System.TeamProject"
// correctly reduced it to 3. The correct key for work item search is
// "System.TeamProject".
func TestSearchWorkItems_UsesSystemTeamProjectFilterKey(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/search/workitemsearchresults" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":3}`))
	})
	defer srv.Close()

	out, err := svc.SearchWorkItems(context.Background(), "foo", "myproj", "", "", "", "", 0, 0, "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 3 {
		t.Errorf("count = %d", out.Count)
	}

	filters, ok := body["filters"].(map[string]any)
	if !ok {
		t.Fatalf("filters missing or wrong type: %v", body["filters"])
	}
	if got := filterValues(t, body, "System.TeamProject"); !reflect.DeepEqual(got, []string{"myproj"}) {
		t.Errorf("filters[System.TeamProject] = %v", got)
	}
	if _, bad := filters["Project"]; bad {
		t.Errorf("work item search must not use the bare \"Project\" filter key, filters = %v", filters)
	}
}

func TestSearchWorkItems_ForwardsTypeStateAssignedToAreaPath(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":0}`))
	})
	defer srv.Close()

	_, err := svc.SearchWorkItems(context.Background(), "foo", "", "Bug", "Active", "user@example.com", "proj\\Area", 0, 0, "", false, false)
	if err != nil {
		t.Fatal(err)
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
}

// --- SearchWiki ---

func TestSearchWiki_UsesProjectAndWikiFilterKeys(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/search/wikisearchresults" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":2}`))
	})
	defer srv.Close()

	out, err := svc.SearchWiki(context.Background(), "foo", "myproj", "mywiki", 0, 0, "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 {
		t.Errorf("count = %d", out.Count)
	}

	filters := body["filters"].(map[string]any)
	if got := filterValues(t, body, "Project"); !reflect.DeepEqual(got, []string{"myproj"}) {
		t.Errorf("filters[Project] = %v", got)
	}
	if got := filterValues(t, body, "Wiki"); !reflect.DeepEqual(got, []string{"mywiki"}) {
		t.Errorf("filters[Wiki] = %v", got)
	}
	if _, bad := filters["System.TeamProject"]; bad {
		t.Errorf("wiki search must not use System.TeamProject, filters = %v", filters)
	}
}

// --- splitCSV / multi-value filters ---

func TestSplitCSV(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"one", []string{"one"}},
		{"proj1, proj2", []string{"proj1", "proj2"}},
		{"proj1,proj2,proj3", []string{"proj1", "proj2", "proj3"}},
		{" a , , b ,", []string{"a", "b"}},
		{",,", []string{}},
	}
	for _, tt := range tests {
		if got := splitCSV(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("splitCSV(%q) = %#v, want %#v", tt.in, got, tt.want)
		}
	}
}

func TestSearchCode_MultiValueProjectFilter(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":0}`))
	})
	defer srv.Close()

	_, err := svc.SearchCode(context.Background(), "foo", "proj1, proj2", "", "", "", 0, 0, "", false, false)
	if err != nil {
		t.Fatal(err)
	}

	if got := filterValues(t, body, "Project"); !reflect.DeepEqual(got, []string{"proj1", "proj2"}) {
		t.Errorf("filters[Project] = %v", got)
	}
}

func TestSearchCode_EmptyFilterOmitted(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":0}`))
	})
	defer srv.Close()

	_, err := svc.SearchCode(context.Background(), "foo", "", "", "", "", 0, 0, "", false, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, present := body["filters"]; present {
		t.Errorf("filters should be omitted entirely when no filter values are set, got %v", body["filters"])
	}
}

// --- orderBy / includeFacets / top defaulting ---

func TestSearchCode_OrderByAscending(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":0}`))
	})
	defer srv.Close()

	_, err := svc.SearchCode(context.Background(), "foo", "", "", "", "", 0, 0, "filename", false, false)
	if err != nil {
		t.Fatal(err)
	}

	orderBy, ok := body["$orderBy"].([]any)
	if !ok || len(orderBy) != 1 {
		t.Fatalf("$orderBy = %v", body["$orderBy"])
	}
	clause := orderBy[0].(map[string]any)
	if clause["field"] != "filename" || clause["sortOrder"] != "ASC" {
		t.Errorf("$orderBy[0] = %v", clause)
	}
}

func TestSearchWorkItems_OrderByDescending(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":0}`))
	})
	defer srv.Close()

	_, err := svc.SearchWorkItems(context.Background(), "foo", "", "", "", "", "", 0, 0, "system.changeddate", true, false)
	if err != nil {
		t.Fatal(err)
	}

	orderBy, ok := body["$orderBy"].([]any)
	if !ok || len(orderBy) != 1 {
		t.Fatalf("$orderBy = %v", body["$orderBy"])
	}
	clause := orderBy[0].(map[string]any)
	if clause["field"] != "system.changeddate" || clause["sortOrder"] != "DESC" {
		t.Errorf("$orderBy[0] = %v", clause)
	}
}

func TestSearchWiki_OrderByOmittedWhenFieldEmpty(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":0}`))
	})
	defer srv.Close()

	_, err := svc.SearchWiki(context.Background(), "foo", "", "", 0, 0, "", true, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, present := body["$orderBy"]; present {
		t.Errorf("$orderBy should be omitted when orderByField is empty, got %v", body["$orderBy"])
	}
}

func TestSearchCode_IncludeFacetsTopLevelBool(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":0}`))
	})
	defer srv.Close()

	_, err := svc.SearchCode(context.Background(), "foo", "", "", "", "", 0, 0, "", false, true)
	if err != nil {
		t.Fatal(err)
	}

	if includeFacets, ok := body["includeFacets"].(bool); !ok || !includeFacets {
		t.Errorf("includeFacets = %v", body["includeFacets"])
	}
}

func TestSearchWiki_TopDefaultsTo50(t *testing.T) {
	for _, top := range []int{0, -1, -100} {
		var body map[string]any
		svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
			body = decodeBody(t, r)
			_, _ = w.Write([]byte(`{"count":0}`))
		})

		_, err := svc.SearchWiki(context.Background(), "foo", "", "", top, 0, "", false, false)
		srv.Close()
		if err != nil {
			t.Fatal(err)
		}

		if got := body["$top"].(float64); got != 50 {
			t.Errorf("top=%d: $top = %v, want 50", top, got)
		}
	}
}

func TestSearchWorkItems_TopAndSkipForwarded(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		body = decodeBody(t, r)
		_, _ = w.Write([]byte(`{"count":0}`))
	})
	defer srv.Close()

	_, err := svc.SearchWorkItems(context.Background(), "foo", "", "", "", "", "", 25, 10, "", false, false)
	if err != nil {
		t.Fatal(err)
	}

	if got := body["$top"].(float64); got != 25 {
		t.Errorf("$top = %v", got)
	}
	if got := body["$skip"].(float64); got != 10 {
		t.Errorf("$skip = %v", got)
	}
}

// --- error path ---

func TestSearchCode_NonSuccessStatusReturnsError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, err := svc.SearchCode(context.Background(), "foo", "", "", "", "", 0, 0, "", false, false)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestSearchWorkItems_NonSuccessStatusReturnsError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad request"}`))
	})
	defer srv.Close()

	_, err := svc.SearchWorkItems(context.Background(), "foo", "", "", "", "", "", 0, 0, "", false, false)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestSearchWiki_NonSuccessStatusReturnsError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"forbidden"}`))
	})
	defer srv.Close()

	_, err := svc.SearchWiki(context.Background(), "foo", "", "", 0, 0, "", false, false)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
