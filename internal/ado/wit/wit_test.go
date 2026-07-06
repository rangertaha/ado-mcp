// SPDX-License-Identifier: MIT

package wit

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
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

func TestGetWorkItem(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/wit/workitems/42" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("$expand") != "all" {
			t.Errorf("expand = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"id":42,"rev":3,"fields":{"System.Title":"Boom"}}`))
	})
	defer srv.Close()

	wi, err := svc.GetWorkItem(context.Background(), "proj", 42, "all")
	if err != nil {
		t.Fatal(err)
	}
	if wi.ID != 42 || wi.Fields["System.Title"] != "Boom" {
		t.Errorf("got %+v", wi)
	}
}

func TestQuery_PostsWIQL(t *testing.T) {
	var body map[string]string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/wit/wiql" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"queryType":"flat","workItems":[{"id":1},{"id":2}]}`))
	})
	defer srv.Close()

	res, err := svc.Query(context.Background(), "proj", "SELECT [System.Id] FROM WorkItems", 50)
	if err != nil {
		t.Fatal(err)
	}
	if body["query"] != "SELECT [System.Id] FROM WorkItems" {
		t.Errorf("query body = %v", body)
	}
	if len(res.WorkItems) != 2 || res.WorkItems[1].ID != 2 {
		t.Errorf("result = %+v", res)
	}
}

func TestCreateWorkItem_SendsJSONPatch(t *testing.T) {
	var ct string
	var ops []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/wit/workitems/$Bug" {
			t.Errorf("path = %q", r.URL.Path)
		}
		ct = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &ops)
		_, _ = w.Write([]byte(`{"id":99}`))
	})
	defer srv.Close()

	wi, err := svc.CreateWorkItem(context.Background(), "proj", "Bug", map[string]any{"System.Title": "X"})
	if err != nil {
		t.Fatal(err)
	}
	if wi.ID != 99 {
		t.Errorf("id = %d", wi.ID)
	}
	if !strings.HasPrefix(ct, "application/json-patch+json") {
		t.Errorf("content-type = %q, want json-patch", ct)
	}
	if len(ops) != 1 || ops[0]["op"] != "add" || ops[0]["path"] != "/fields/System.Title" {
		t.Errorf("patch ops = %+v", ops)
	}
}

func TestGetWorkItem_OmitsExpandWhenEmpty(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("$expand") {
			t.Errorf("expected no $expand param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"id":42}`))
	})
	defer srv.Close()

	if _, err := svc.GetWorkItem(context.Background(), "proj", 42, ""); err != nil {
		t.Fatal(err)
	}
}

func TestGetWorkItem_ErrorOnNon2xx(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, err := svc.GetWorkItem(context.Background(), "proj", 9999, ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestGetWorkItems_ForwardsIDsAndFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/wit/workitems" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("ids") != "1,2,3" {
			t.Errorf("ids = %q", q.Get("ids"))
		}
		if q.Get("fields") != "System.Title,System.State" {
			t.Errorf("fields = %q", q.Get("fields"))
		}
		if q.Get("$expand") != "" {
			t.Errorf("expected no $expand when fields given, got %q", q.Get("$expand"))
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.GetWorkItems(context.Background(), []int{1, 2, 3}, []string{"System.Title", "System.State"}); err != nil {
		t.Fatal(err)
	}
}

func TestGetWorkItems_DefaultsToExpandFieldsWhenNoFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("$expand") != "fields" {
			t.Errorf("$expand = %q, want fields", q.Get("$expand"))
		}
		if q.Get("fields") != "" {
			t.Errorf("expected no fields param, got %q", q.Get("fields"))
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.GetWorkItems(context.Background(), []int{1}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateWorkItem_SendsJSONPatch(t *testing.T) {
	var ct string
	var ops []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/_apis/wit/workitems/42" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		ct = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &ops)
		_, _ = w.Write([]byte(`{"id":42,"rev":4}`))
	})
	defer srv.Close()

	wi, err := svc.UpdateWorkItem(context.Background(), 42, map[string]any{"System.State": "Active"})
	if err != nil {
		t.Fatal(err)
	}
	if wi.Rev != 4 {
		t.Errorf("rev = %d", wi.Rev)
	}
	if !strings.HasPrefix(ct, "application/json-patch+json") {
		t.Errorf("content-type = %q", ct)
	}
	if len(ops) != 1 || ops[0]["op"] != "add" || ops[0]["path"] != "/fields/System.State" || ops[0]["value"] != "Active" {
		t.Errorf("patch ops = %+v", ops)
	}
}

func TestDeleteWorkItem_ForwardsDestroy(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/wit/workitems/42" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("destroy") != "true" {
			t.Errorf("destroy = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	defer srv.Close()

	if err := svc.DeleteWorkItem(context.Background(), 42, true); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteWorkItem_OmitsDestroyWhenFalse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("destroy") {
			t.Errorf("expected no destroy param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	defer srv.Close()

	if err := svc.DeleteWorkItem(context.Background(), 42, false); err != nil {
		t.Fatal(err)
	}
}

func TestListRevisions_ForwardsPaging(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/wit/workitems/42/revisions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "5" || q.Get("$skip") != "2" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListRevisions(context.Background(), "proj", 42, 5, 2); err != nil {
		t.Fatal(err)
	}
}

func TestListRevisions_OmitsPagingAndProjectWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/wit/workitems/42/revisions" {
			t.Errorf("path = %q, want org-level (no project)", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Has("$top") || q.Has("$skip") {
			t.Errorf("expected no paging params, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListRevisions(context.Background(), "", 42, 0, 0); err != nil {
		t.Fatal(err)
	}
}

func TestGetRevision(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/wit/workitems/42/revisions/3" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":42,"rev":3}`))
	})
	defer srv.Close()

	wi, err := svc.GetRevision(context.Background(), "proj", 42, 3)
	if err != nil {
		t.Fatal(err)
	}
	if wi.Rev != 3 {
		t.Errorf("rev = %d", wi.Rev)
	}
}

// ListDeletedWorkItems must call GET recyclebin twice: once with no "ids" to
// get shallow {id,url} references, then again with those IDs to get full
// detail. Both are {value,count} envelopes (confirmed live against the real
// recyclebin endpoint, which contradicts the docs' plain-array example
// response).
func TestListDeletedWorkItems(t *testing.T) {
	var calls int
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/wit/recyclebin" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		calls++
		switch calls {
		case 1:
			if r.URL.Query().Has("ids") {
				t.Errorf("first call must not send ids, got %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"count":2,"value":[{"id":7},{"id":9}]}`))
		case 2:
			if got := r.URL.Query().Get("ids"); got != "7,9" {
				t.Errorf("ids = %q, want %q", got, "7,9")
			}
			_, _ = w.Write([]byte(`{"count":2,"value":[{"id":7,"name":"Bug 7","project":"Proj","type":"Bug","deletedBy":"ada"},{"id":9,"name":"Bug 9"}]}`))
		default:
			t.Errorf("unexpected extra call %d", calls)
		}
	})
	defer srv.Close()

	got, err := svc.ListDeletedWorkItems(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("expected 2 requests (shallow refs + full detail), got %d", calls)
	}
	if len(got) != 2 || got[0].ID != 7 || got[0].Name != "Bug 7" || got[0].Project != "Proj" {
		t.Errorf("ListDeletedWorkItems = %+v", got)
	}
}

// An empty recycle bin must skip the second (ids=) call entirely.
func TestListDeletedWorkItems_EmptySkipsSecondCall(t *testing.T) {
	var calls int
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	got, err := svc.ListDeletedWorkItems(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("expected 1 request for an empty recycle bin, got %d", calls)
	}
	if len(got) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestGetDeletedWorkItem(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/wit/recyclebin/7" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":7,"name":"Bug 7"}`))
	})
	defer srv.Close()

	got, err := svc.GetDeletedWorkItem(context.Background(), "proj", 7)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 7 {
		t.Errorf("GetDeletedWorkItem = %+v", got)
	}
}

func TestRestoreWorkItem_PatchesIsDeletedFalse(t *testing.T) {
	var body map[string]bool
	var ct string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj/_apis/wit/recyclebin/7" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		ct = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":7,"name":"Bug 7"}`))
	})
	defer srv.Close()

	got, err := svc.RestoreWorkItem(context.Background(), "proj", 7)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 7 {
		t.Errorf("RestoreWorkItem = %+v", got)
	}
	if body["isDeleted"] != false {
		t.Errorf("body = %v", body)
	}
	if !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content-type = %q", ct)
	}
}

// BatchUpdate's outer dispatch call must use PATCH, confirmed against
// Microsoft's REST API docs ("PATCH : .../_apis/wit/$batch") -- distinct from
// each individual sub-request's own "method": "PATCH" field in the body.
func TestBatchUpdate_BuildsRequests(t *testing.T) {
	var reqs []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/_apis/wit/$batch" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &reqs)
		_, _ = w.Write([]byte(`[{"code":200},{"code":200}]`))
	})
	defer srv.Close()

	items := []BatchUpdateItem{
		{ID: 1, Fields: map[string]any{"System.State": "Active"}},
		{ID: 2, Fields: map[string]any{"System.Title": "Renamed"}},
	}
	out, err := svc.BatchUpdate(context.Background(), items)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Errorf("out = %+v", out)
	}
	if len(reqs) != 2 {
		t.Fatalf("reqs = %+v", reqs)
	}
	for i, id := range []int{1, 2} {
		req := reqs[i]
		if req["method"] != "PATCH" {
			t.Errorf("reqs[%d].method = %v", i, req["method"])
		}
		wantURI := "/_apis/wit/workitems/" + strconv.Itoa(id) + "?api-version=7.1"
		if req["uri"] != wantURI {
			t.Errorf("reqs[%d].uri = %v, want %v", i, req["uri"], wantURI)
		}
		headers, _ := req["headers"].(map[string]any)
		if headers["Content-Type"] != "application/json-patch+json" {
			t.Errorf("reqs[%d].headers = %v", i, headers)
		}
		body, _ := req["body"].([]any)
		if len(body) != 1 {
			t.Errorf("reqs[%d].body = %v", i, body)
		}
	}
}

func TestListComments_UsesPreviewAPIVersion(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/wit/workItems/42/comments" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("api-version") != "7.1-preview.4" {
			t.Errorf("api-version = %q", r.URL.Query().Get("api-version"))
		}
		_, _ = w.Write([]byte(`{"totalCount":3,"comments":[{"id":1,"text":"hi"}],"continuationToken":"tok-next"}`))
	})
	defer srv.Close()

	got, token, err := svc.ListComments(context.Background(), "proj", 42, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Text != "hi" {
		t.Errorf("ListComments = %+v", got)
	}
	// The continuation token comes back in the response body here (unlike
	// several other paged endpoints, which use a response header) --
	// without threading it through, comments beyond the first page would be
	// silently unreachable.
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

// ListComments must forward top and continuationToken when set.
func TestListComments_ForwardsPaging(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("$top") != "5" || q.Get("continuationToken") != "tok-1" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"totalCount":10,"comments":[]}`))
	})
	defer srv.Close()

	_, token, err := svc.ListComments(context.Background(), "proj", 42, 5, "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		t.Errorf("continuation token = %q, want empty (no more pages)", token)
	}
}

func TestAddComment_UsesPreviewAPIVersion(t *testing.T) {
	var body map[string]string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/wit/workItems/42/comments" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("api-version") != "7.1-preview.4" {
			t.Errorf("api-version = %q", r.URL.Query().Get("api-version"))
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":9,"text":"hello there"}`))
	})
	defer srv.Close()

	got, err := svc.AddComment(context.Background(), "proj", 42, "hello there")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 9 {
		t.Errorf("AddComment = %+v", got)
	}
	if body["text"] != "hello there" {
		t.Errorf("body = %v", body)
	}
}

func TestListWorkItemTypes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/wit/workitemtypes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"Bug","color":"ff0000"}]}`))
	})
	defer srv.Close()

	got, err := svc.ListWorkItemTypes(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "Bug" {
		t.Errorf("ListWorkItemTypes = %+v", got)
	}
}

func TestListFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/wit/fields" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"referenceName":"System.Title","name":"Title"}]}`))
	})
	defer srv.Close()

	got, err := svc.ListFields(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ReferenceName != "System.Title" {
		t.Errorf("ListFields = %+v", got)
	}
}

func TestListTags(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/wit/tags" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"tag-1","name":"urgent"}]}`))
	})
	defer srv.Close()

	got, err := svc.ListTags(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "urgent" {
		t.Errorf("ListTags = %+v", got)
	}
}

func TestDeleteTag(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/_apis/wit/tags/urgent" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	defer srv.Close()

	if err := svc.DeleteTag(context.Background(), "proj", "urgent"); err != nil {
		t.Fatal(err)
	}
}

func TestListClassificationNodes_ForwardsDepth(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/wit/classificationnodes/Areas" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("$depth") != "2" {
			t.Errorf("$depth = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"id":1,"name":"Area"}`))
	})
	defer srv.Close()

	got, err := svc.ListClassificationNodes(context.Background(), "proj", "Areas", 2)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Area" {
		t.Errorf("ListClassificationNodes = %+v", got)
	}
}

func TestListClassificationNodes_OmitsDepthWhenZero(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("$depth") {
			t.Errorf("expected no $depth param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"id":1,"name":"Area"}`))
	})
	defer srv.Close()

	if _, err := svc.ListClassificationNodes(context.Background(), "proj", "Areas", 0); err != nil {
		t.Fatal(err)
	}
}

func TestListQueries_ForwardsDepth(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/wit/queries" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("$depth") != "1" {
			t.Errorf("$depth = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"q1","name":"My Queries","isFolder":true}]}`))
	})
	defer srv.Close()

	got, err := svc.ListQueries(context.Background(), "proj", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].IsFolder {
		t.Errorf("ListQueries = %+v", got)
	}
}

func TestListQueries_OmitsDepthWhenZero(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("$depth") {
			t.Errorf("expected no $depth param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListQueries(context.Background(), "proj", 0); err != nil {
		t.Fatal(err)
	}
}

func TestAddRelation_WithComment(t *testing.T) {
	var ops []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/_apis/wit/workitems/42" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &ops)
		_, _ = w.Write([]byte(`{"id":42}`))
	})
	defer srv.Close()

	if _, err := svc.AddRelation(context.Background(), 42, "System.LinkTypes.Related", "https://example/wi/1", "see also"); err != nil {
		t.Fatal(err)
	}
	if len(ops) != 1 || ops[0]["op"] != "add" || ops[0]["path"] != "/relations/-" {
		t.Fatalf("ops = %+v", ops)
	}
	value, _ := ops[0]["value"].(map[string]any)
	if value["rel"] != "System.LinkTypes.Related" || value["url"] != "https://example/wi/1" {
		t.Errorf("value = %v", value)
	}
	attrs, _ := value["attributes"].(map[string]any)
	if attrs["comment"] != "see also" {
		t.Errorf("attributes = %v", attrs)
	}
}

func TestAddRelation_WithoutComment(t *testing.T) {
	var ops []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &ops)
		_, _ = w.Write([]byte(`{"id":42}`))
	})
	defer srv.Close()

	if _, err := svc.AddRelation(context.Background(), 42, "AttachedFile", "https://example/att/1", ""); err != nil {
		t.Fatal(err)
	}
	value, _ := ops[0]["value"].(map[string]any)
	if _, ok := value["attributes"]; ok {
		t.Errorf("expected no attributes key, got %v", value)
	}
}

// CreateAttachment must decode its base64 content and PUT the decoded raw
// bytes with an octet-stream content type -- the real endpoint's request
// body is the raw byte stream, confirmed against Microsoft's REST API docs.
func TestCreateAttachment_DecodesBase64AndUploadsRawBytes(t *testing.T) {
	var gotCT string
	var gotBody []byte
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/wit/attachments" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("fileName") != "notes.txt" {
			t.Errorf("fileName = %q", r.URL.RawQuery)
		}
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = b
		_, _ = w.Write([]byte(`{"id":"att-1","url":"https://example/att/1"}`))
	})
	defer srv.Close()

	content := base64.StdEncoding.EncodeToString([]byte("hello world"))
	ref, err := svc.CreateAttachment(context.Background(), "proj", "notes.txt", content)
	if err != nil {
		t.Fatal(err)
	}
	if ref.ID != "att-1" || ref.URL != "https://example/att/1" {
		t.Errorf("CreateAttachment = %+v", ref)
	}
	if gotCT != "application/octet-stream" {
		t.Errorf("content-type = %q", gotCT)
	}
	if string(gotBody) != "hello world" {
		t.Errorf("body = %q, want the decoded bytes %q", gotBody, "hello world")
	}
}

func TestCreateAttachment_RejectsInvalidBase64(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("must not make a request when content isn't valid base64")
	})
	defer srv.Close()

	if _, err := svc.CreateAttachment(context.Background(), "proj", "notes.txt", "not-valid-base64!!"); err == nil {
		t.Fatal("expected error")
	}
}

func TestQuery_OmitsTopWhenZero(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("$top") {
			t.Errorf("expected no $top param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"queryType":"flat","workItems":[]}`))
	})
	defer srv.Close()

	if _, err := svc.Query(context.Background(), "proj", "SELECT 1", 0); err != nil {
		t.Fatal(err)
	}
}

func TestQuery_ForwardsTop(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("$top") != "25" {
			t.Errorf("$top = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"queryType":"flat","workItems":[]}`))
	})
	defer srv.Close()

	if _, err := svc.Query(context.Background(), "proj", "SELECT 1", 25); err != nil {
		t.Fatal(err)
	}
}

func TestCreateWorkItem_ErrorOnNon2xx(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"invalid field"}`))
	})
	defer srv.Close()

	if _, err := svc.CreateWorkItem(context.Background(), "proj", "Bug", map[string]any{"System.Title": "X"}); err == nil {
		t.Fatal("expected error")
	}
}
