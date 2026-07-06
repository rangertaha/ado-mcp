// SPDX-License-Identifier: MIT

package wit

import (
	"context"
	"encoding/base64"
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

func TestHandler_getWorkItem_ForwardsExpand(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/wit/workitems/42" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("$expand") != "all" {
			t.Errorf("expand = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"id":42,"rev":3,"fields":{"System.Title":"Title-1"}}`))
	})
	defer srv.Close()

	_, out, err := svc.getWorkItem(context.Background(), nil, GetWorkItemInput{
		Project: "proj-1", ID: 42, Expand: "all",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 42 || out.Rev != 3 || out.Fields["System.Title"] != "Title-1" {
		t.Errorf("work item = %+v", out)
	}
}

func TestHandler_getWorkItem_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, out, err := svc.getWorkItem(context.Background(), nil, GetWorkItemInput{Project: "proj-1", ID: 9999})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

func TestHandler_getWorkItems_ForwardsIDsAndFields(t *testing.T) {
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
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"rev":1}]}`))
	})
	defer srv.Close()

	_, out, err := svc.getWorkItems(context.Background(), nil, GetWorkItemsInput{
		IDs: []int{1, 2, 3}, Fields: []string{"System.Title", "System.State"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].ID != 1 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_query_PostsWIQLAndTop(t *testing.T) {
	var body map[string]string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-1/_apis/wit/wiql" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("$top") != "12" {
			t.Errorf("$top = %q", r.URL.RawQuery)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"queryType":"flat","workItems":[{"id":1},{"id":2}]}`))
	})
	defer srv.Close()

	_, out, err := svc.query(context.Background(), nil, QueryInput{
		Project: "proj-1", Wiql: "SELECT [System.Id] FROM WorkItems WHERE [System.Id] = 1", Top: 12,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || len(out.WorkItems) != 2 {
		t.Errorf("query result = %+v", out)
	}
	if body["query"] != "SELECT [System.Id] FROM WorkItems WHERE [System.Id] = 1" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_listComments_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/wit/workItems/42/comments" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("$top") != "5" || r.URL.Query().Get("continuationToken") != "tok-in" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"totalCount":1,"comments":[{"id":1,"text":"comment-1"}],"continuationToken":"tok-out"}`))
	})
	defer srv.Close()

	_, out, err := svc.listComments(context.Background(), nil, WorkItemCommentsInput{
		Project: "proj-1", ID: 42, Top: 5, ContinuationToken: "tok-in",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].Text != "comment-1" {
		t.Errorf("PagedListResult = %+v", out)
	}
	if out.ContinuationToken != "tok-out" {
		t.Errorf("ContinuationToken = %q, want %q", out.ContinuationToken, "tok-out")
	}
}

func TestHandler_listWorkItemTypes_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/wit/workitemtypes" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"Bug-1","color":"ff0000"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listWorkItemTypes(context.Background(), nil, ProjectInput{Project: "proj-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].Name != "Bug-1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listFields_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/wit/fields" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"referenceName":"System.Title-1","name":"Title-1"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listFields(context.Background(), nil, EmptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].ReferenceName != "System.Title-1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listTags_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/wit/tags" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"tag-id-1","name":"tag-name-1"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listTags(context.Background(), nil, ProjectInput{Project: "proj-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].Name != "tag-name-1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listClassificationNodes_ForwardsDepth(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/wit/classificationnodes/Areas" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("$depth") != "3" {
			t.Errorf("$depth = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"id":1,"name":"Area-1"}`))
	})
	defer srv.Close()

	_, out, err := svc.listClassificationNodes(context.Background(), nil, ListClassificationNodesInput{
		Project: "proj-1", StructureGroup: "Areas", Depth: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Name != "Area-1" {
		t.Errorf("node = %+v", out)
	}
}

func TestHandler_listQueries_ForwardsDepth(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/wit/queries" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("$depth") != "2" {
			t.Errorf("$depth = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"q-1","name":"Query-1","isFolder":true}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listQueries(context.Background(), nil, ListQueriesInput{Project: "proj-1", Depth: 2})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].Name != "Query-1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listRevisions_ForwardsPaging(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/wit/workitems/42/revisions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "9" || q.Get("$skip") != "4" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":42,"rev":2}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listRevisions(context.Background(), nil, ListRevisionsInput{
		Project: "proj-1", ID: 42, Top: 9, Skip: 4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].Rev != 2 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getRevision_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/wit/workitems/42/revisions/5" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":42,"rev":5}`))
	})
	defer srv.Close()

	_, out, err := svc.getRevision(context.Background(), nil, GetRevisionInput{
		Project: "proj-1", ID: 42, RevisionNumber: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Rev != 5 {
		t.Errorf("revision = %+v", out)
	}
}

func TestHandler_listDeletedWorkItems_WrapsList(t *testing.T) {
	var calls int
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/wit/recyclebin" {
			t.Errorf("path = %q", r.URL.Path)
		}
		calls++
		if calls == 1 {
			_, _ = w.Write([]byte(`{"count":1,"value":[{"id":7}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":7,"name":"Bug-7"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listDeletedWorkItems(context.Background(), nil, ProjectInput{Project: "proj-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].ID != 7 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getDeletedWorkItem_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/wit/recyclebin/7" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":7,"name":"Bug-7"}`))
	})
	defer srv.Close()

	_, out, err := svc.getDeletedWorkItem(context.Background(), nil, DeletedWorkItemInput{Project: "proj-1", ID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Name != "Bug-7" {
		t.Errorf("deleted work item = %+v", out)
	}
}

func TestHandler_restoreWorkItem_PatchesIsDeletedFalse(t *testing.T) {
	var body map[string]bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj-1/_apis/wit/recyclebin/7" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":7,"name":"Bug-7"}`))
	})
	defer srv.Close()

	_, out, err := svc.restoreWorkItem(context.Background(), nil, DeletedWorkItemInput{Project: "proj-1", ID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 7 {
		t.Errorf("restored work item = %+v", out)
	}
	if body["isDeleted"] != false {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_batchUpdate_BuildsRequests(t *testing.T) {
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

	_, out, err := svc.batchUpdate(context.Background(), nil, BatchUpdateInput{
		Items: []BatchUpdateItemInput{
			{ID: 1, Fields: map[string]any{"System.State": "Active-1"}},
			{ID: 2, Fields: map[string]any{"System.State": "Active-2"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 {
		t.Errorf("ListResult = %+v", out)
	}
	if len(reqs) != 2 {
		t.Fatalf("reqs = %+v", reqs)
	}
	if reqs[0]["uri"] != "/_apis/wit/workitems/1?api-version=7.1" {
		t.Errorf("reqs[0].uri = %v", reqs[0]["uri"])
	}
	if reqs[1]["uri"] != "/_apis/wit/workitems/2?api-version=7.1" {
		t.Errorf("reqs[1].uri = %v", reqs[1]["uri"])
	}
}

func TestHandler_deleteTag_DeletesPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/proj-1/_apis/wit/tags/tag-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{}`))
	})
	defer srv.Close()

	_, out, err := svc.deleteTag(context.Background(), nil, DeleteTagInput{Project: "proj-1", Tag: "tag-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_addRelation_WithComment(t *testing.T) {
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

	_, out, err := svc.addRelation(context.Background(), nil, AddRelationInput{
		ID: 42, Rel: "System.LinkTypes.Related-1", URL: "https://example.com/wi/1", Comment: "relation comment-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 42 {
		t.Errorf("work item = %+v", out)
	}
	if len(ops) != 1 {
		t.Fatalf("ops = %+v", ops)
	}
	value, _ := ops[0]["value"].(map[string]any)
	if value["rel"] != "System.LinkTypes.Related-1" || value["url"] != "https://example.com/wi/1" {
		t.Errorf("value = %v", value)
	}
	attrs, _ := value["attributes"].(map[string]any)
	if attrs["comment"] != "relation comment-1" {
		t.Errorf("attrs = %v", attrs)
	}
}

func TestHandler_createAttachment_DecodesBase64AndUploadsRawBytes(t *testing.T) {
	var gotCT, gotFileName string
	var gotBody []byte
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-1/_apis/wit/attachments" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		gotFileName = r.URL.Query().Get("fileName")
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = b
		_, _ = w.Write([]byte(`{"id":"att-1","url":"https://example.com/att/1"}`))
	})
	defer srv.Close()

	content := base64.StdEncoding.EncodeToString([]byte("attachment content-1"))
	_, out, err := svc.createAttachment(context.Background(), nil, CreateAttachmentInput{
		Project: "proj-1", FileName: "notes-1.txt", Content: content,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "att-1" || out.URL != "https://example.com/att/1" {
		t.Errorf("attachment ref = %+v", out)
	}
	if gotFileName != "notes-1.txt" {
		t.Errorf("fileName = %q", gotFileName)
	}
	if gotCT != "application/octet-stream" {
		t.Errorf("content-type = %q", gotCT)
	}
	if string(gotBody) != "attachment content-1" {
		t.Errorf("body = %q, want the decoded bytes %q", gotBody, "attachment content-1")
	}
}

func TestHandler_createWorkItem_SendsJSONPatch(t *testing.T) {
	var ops []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-1/_apis/wit/workitems/$Bug-1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &ops)
		_, _ = w.Write([]byte(`{"id":101}`))
	})
	defer srv.Close()

	_, out, err := svc.createWorkItem(context.Background(), nil, CreateWorkItemInput{
		Project: "proj-1", Type: "Bug-1", Fields: map[string]any{"System.Title": "Created-Title-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 101 {
		t.Errorf("work item = %+v", out)
	}
	if len(ops) != 1 || ops[0]["path"] != "/fields/System.Title" || ops[0]["value"] != "Created-Title-1" {
		t.Errorf("ops = %+v", ops)
	}
}

func TestHandler_updateWorkItem_SendsJSONPatch(t *testing.T) {
	var ops []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/_apis/wit/workitems/42" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &ops)
		_, _ = w.Write([]byte(`{"id":42,"rev":6}`))
	})
	defer srv.Close()

	_, out, err := svc.updateWorkItem(context.Background(), nil, UpdateWorkItemInput{
		ID: 42, Fields: map[string]any{"System.State": "Updated-State-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Rev != 6 {
		t.Errorf("work item = %+v", out)
	}
	if len(ops) != 1 || ops[0]["path"] != "/fields/System.State" || ops[0]["value"] != "Updated-State-1" {
		t.Errorf("ops = %+v", ops)
	}
}

func TestHandler_addComment_PostsCommentText(t *testing.T) {
	var body map[string]string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-1/_apis/wit/workItems/42/comments" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":8,"text":"comment text-1"}`))
	})
	defer srv.Close()

	_, out, err := svc.addComment(context.Background(), nil, AddCommentInput{
		Project: "proj-1", ID: 42, Text: "comment text-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 8 || out.Text != "comment text-1" {
		t.Errorf("comment = %+v", out)
	}
	if body["text"] != "comment text-1" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_deleteWorkItem_ForwardsDestroy(t *testing.T) {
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

	_, out, err := svc.deleteWorkItem(context.Background(), nil, DeleteWorkItemInput{ID: 42, Destroy: true})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}
