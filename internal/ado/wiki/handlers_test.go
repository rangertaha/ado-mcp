// SPDX-License-Identifier: MIT

package wiki

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// These tests exercise the MCP tool handler layer: Input struct -> HTTP
// request -> service -> structured output (including ListResult wrapping
// and the deletePage/deleteWiki empty-struct results). Every field on each
// Input struct is given a distinct value and asserted against the outgoing
// request, so a field that is defined but never wired through to the
// service call would be caught here.

func TestHandler_listWikis_WiresProject(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/_apis/wiki/wikis" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"w1","name":"proj.wiki"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listWikis(context.Background(), nil, ListWikisInput{Project: "proj1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].ID != "w1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listWikis_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.listWikis(context.Background(), nil, ListWikisInput{Project: "proj1"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getWiki_WiresFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/_apis/wiki/wikis/w1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"w1","name":"proj.wiki"}`))
	})
	defer srv.Close()

	_, out, err := svc.getWiki(context.Background(), nil, GetWikiInput{Project: "proj1", WikiID: "w1"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "w1" || out.Name != "proj.wiki" {
		t.Errorf("wiki = %+v", out)
	}
}

func TestHandler_getWiki_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, _, err := svc.getWiki(context.Background(), nil, GetWikiInput{Project: "proj1", WikiID: "missing"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getPage_WiresAllFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/_apis/wiki/wikis/w1/pages" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("path") != "/Home" || q.Get("includeContent") != "true" || q.Get("recursionLevel") != "full" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"path":"/Home","content":"hi"}`))
	})
	defer srv.Close()

	_, out, err := svc.getPage(context.Background(), nil, GetPageInput{
		Project: "proj1", WikiID: "w1", Path: "/Home", IncludeContent: true, RecursionLevel: "full",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Path != "/Home" || out.Content != "hi" {
		t.Errorf("page = %+v", out)
	}
}

func TestHandler_getPage_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.getPage(context.Background(), nil, GetPageInput{Project: "proj1", WikiID: "w1", Path: "/Home"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_createOrUpdatePage_WiresFields(t *testing.T) {
	var putBody struct {
		Content string `json:"content"`
	}
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path != "/proj1/_apis/wiki/wikis/w1/pages" || r.URL.Query().Get("path") != "/New" {
				t.Errorf("probe GET path/query = %q %q", r.URL.Path, r.URL.RawQuery)
			}
			http.Error(w, `{"message":"page not found"}`, http.StatusNotFound)
		case http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&putBody)
			_, _ = w.Write([]byte(`{"path":"/New","content":"hello"}`))
		}
	})
	defer srv.Close()

	_, out, err := svc.createOrUpdatePage(context.Background(), nil, CreateOrUpdatePageInput{
		Project: "proj1", WikiID: "w1", Path: "/New", Content: "hello",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Path != "/New" {
		t.Errorf("page = %+v", out)
	}
	if putBody.Content != "hello" {
		t.Errorf("PUT body content = %q, want %q", putBody.Content, "hello")
	}
}

func TestHandler_createOrUpdatePage_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.createOrUpdatePage(context.Background(), nil, CreateOrUpdatePageInput{
		Project: "proj1", WikiID: "w1", Path: "/New", Content: "hello",
	}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_createWiki_WiresAllFields(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj1/_apis/wiki/wikis" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"id":"w2","name":"NewWiki"}`))
	})
	defer srv.Close()

	_, out, err := svc.createWiki(context.Background(), nil, CreateWikiInput{
		Project: "proj1", Name: "NewWiki", ProjectID: "pid-1", Type: "projectWiki",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "w2" || out.Name != "NewWiki" {
		t.Errorf("wiki = %+v", out)
	}
	if body["name"] != "NewWiki" || body["projectId"] != "pid-1" || body["type"] != "projectWiki" {
		t.Errorf("posted body = %+v", body)
	}
}

func TestHandler_createWiki_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	if _, _, err := svc.createWiki(context.Background(), nil, CreateWikiInput{
		Project: "proj1", Name: "NewWiki", ProjectID: "pid-1", Type: "projectWiki",
	}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_deletePage_WiresFieldsAndReturnsEmptyStruct(t *testing.T) {
	var sawDelete bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		sawDelete = true
		if r.Method != http.MethodDelete || r.URL.Path != "/proj1/_apis/wiki/wikis/w1/pages" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("path") != "/Old" {
			t.Errorf("path query = %q", r.URL.Query().Get("path"))
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.deletePage(context.Background(), nil, DeletePageInput{Project: "proj1", WikiID: "w1", Path: "/Old"})
	if err != nil {
		t.Fatal(err)
	}
	if !sawDelete {
		t.Fatal("expected a DELETE request")
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_deletePage_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, _, err := svc.deletePage(context.Background(), nil, DeletePageInput{Project: "proj1", WikiID: "w1", Path: "/Missing"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_createAttachment_WiresAllFields(t *testing.T) {
	var gotBody string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj1/_apis/wiki/wikis/w1/attachments" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("name") != "diagram.png" {
			t.Errorf("name query = %q", r.URL.Query().Get("name"))
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"name":"diagram.png","path":"/.attachments/diagram.png"}`))
	})
	defer srv.Close()

	content := base64.StdEncoding.EncodeToString([]byte("raw-bytes"))
	_, out, err := svc.createAttachment(context.Background(), nil, CreateAttachmentInput{
		Project: "proj1", WikiID: "w1", Name: "diagram.png", Content: content,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Name != "diagram.png" || out.Path != "/.attachments/diagram.png" {
		t.Errorf("attachment = %+v", out)
	}
	if gotBody != "raw-bytes" {
		t.Errorf("body = %q, want the decoded bytes %q", gotBody, "raw-bytes")
	}
}

func TestHandler_createAttachment_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	content := base64.StdEncoding.EncodeToString([]byte("raw-bytes"))
	if _, _, err := svc.createAttachment(context.Background(), nil, CreateAttachmentInput{
		Project: "proj1", WikiID: "w1", Name: "diagram.png", Content: content,
	}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_movePage_WiresAllFields(t *testing.T) {
	var body map[string]string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj1/_apis/wiki/wikis/w1/pagemoves" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"page":{"path":"/New"}}`))
	})
	defer srv.Close()

	_, out, err := svc.movePage(context.Background(), nil, MovePageInput{
		Project: "proj1", WikiID: "w1", Path: "/Old", NewPath: "/New",
	})
	if err != nil {
		t.Fatal(err)
	}
	if body["path"] != "/Old" || body["newPath"] != "/New" {
		t.Errorf("posted body = %+v", body)
	}
	if out == nil || out.Page == nil {
		t.Errorf("movePageOutput = %+v", out)
	}
}

func TestHandler_movePage_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.movePage(context.Background(), nil, MovePageInput{
		Project: "proj1", WikiID: "w1", Path: "/Old", NewPath: "/New",
	}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getPageByID_WiresAllFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/_apis/wiki/wikis/w1/pages/42" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("includeContent") != "true" {
			t.Errorf("includeContent = %q", r.URL.Query().Get("includeContent"))
		}
		_, _ = w.Write([]byte(`{"path":"/Home","content":"hi"}`))
	})
	defer srv.Close()

	_, out, err := svc.getPageByID(context.Background(), nil, GetPageByIDInput{
		Project: "proj1", WikiID: "w1", PageID: 42, IncludeContent: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Content != "hi" {
		t.Errorf("page = %+v", out)
	}
}

func TestHandler_getPageByID_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, _, err := svc.getPageByID(context.Background(), nil, GetPageByIDInput{
		Project: "proj1", WikiID: "w1", PageID: 999,
	}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getPageStats_WiresAllFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/_apis/wiki/wikis/w1/pages/42/stats" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("pageViewsForDays") != "30" {
			t.Errorf("pageViewsForDays = %q", r.URL.Query().Get("pageViewsForDays"))
		}
		_, _ = w.Write([]byte(`{"id":42,"path":"/Home","viewStats":[{"day":"2026-06-01T00:00:00","count":5}]}`))
	})
	defer srv.Close()

	_, out, err := svc.getPageStats(context.Background(), nil, GetPageStatsInput{
		Project: "proj1", WikiID: "w1", PageID: 42, Days: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.TotalViews != 5 {
		t.Errorf("stats = %+v", out)
	}
}

func TestHandler_getPageStats_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.getPageStats(context.Background(), nil, GetPageStatsInput{
		Project: "proj1", WikiID: "w1", PageID: 42, Days: 30,
	}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_updateWiki_WiresAllFields(t *testing.T) {
	var body map[string]string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj1/_apis/wiki/wikis/w1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"id":"w1","name":"Renamed"}`))
	})
	defer srv.Close()

	_, out, err := svc.updateWiki(context.Background(), nil, UpdateWikiInput{Project: "proj1", WikiID: "w1", Name: "Renamed"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Name != "Renamed" {
		t.Errorf("wiki = %+v", out)
	}
	if body["name"] != "Renamed" {
		t.Errorf("posted body = %+v", body)
	}
}

func TestHandler_updateWiki_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.updateWiki(context.Background(), nil, UpdateWikiInput{Project: "proj1", WikiID: "w1", Name: "Renamed"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_deleteWiki_WiresFieldsAndReturnsEmptyStruct(t *testing.T) {
	var sawDelete bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		sawDelete = true
		if r.Method != http.MethodDelete || r.URL.Path != "/proj1/_apis/wiki/wikis/w1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.deleteWiki(context.Background(), nil, DeleteWikiInput{Project: "proj1", WikiID: "w1"})
	if err != nil {
		t.Fatal(err)
	}
	if !sawDelete {
		t.Fatal("expected a DELETE request")
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_deleteWiki_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, _, err := svc.deleteWiki(context.Background(), nil, DeleteWikiInput{Project: "proj1", WikiID: "missing"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_appendToPage_WiresAllFields(t *testing.T) {
	var putBody struct {
		Content string `json:"content"`
	}
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Query().Get("path") != "/Log" {
				t.Errorf("probe path query = %q", r.URL.Query().Get("path"))
			}
			w.Header().Set("ETag", `"v1"`)
			_, _ = w.Write([]byte(`{"path":"/Log","content":"old"}`))
		case http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&putBody)
			_, _ = w.Write([]byte(`{"path":"/Log","content":"old|new"}`))
		}
	})
	defer srv.Close()

	_, out, err := svc.appendToPage(context.Background(), nil, AppendToPageInput{
		Project: "proj1", WikiID: "w1", Path: "/Log", Content: "new", Separator: "|",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Content != "old|new" {
		t.Errorf("page = %+v", out)
	}
	if putBody.Content != "old|new" {
		t.Errorf("PUT body content = %q, want %q (separator must be wired through)", putBody.Content, "old|new")
	}
}

func TestHandler_appendToPage_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.appendToPage(context.Background(), nil, AppendToPageInput{
		Project: "proj1", WikiID: "w1", Path: "/Log", Content: "new",
	}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listPages_WiresRootPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj1/_apis/wiki/wikis/w1/pages" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("path") != "/Docs" {
			t.Errorf("path query = %q", r.URL.Query().Get("path"))
		}
		_, _ = w.Write([]byte(`{"path":"/Docs"}`))
	})
	defer srv.Close()

	_, out, err := svc.listPages(context.Background(), nil, ListPagesInput{Project: "proj1", WikiID: "w1", RootPath: "/Docs"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Path != "/Docs" {
		t.Errorf("page = %+v", out)
	}
}

func TestHandler_listPages_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.listPages(context.Background(), nil, ListPagesInput{Project: "proj1", WikiID: "w1", RootPath: "/Docs"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
