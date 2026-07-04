// SPDX-License-Identifier: MIT

package wiki

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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

// On a missing page, CreateOrUpdatePage must create it WITHOUT an If-Match header.
func TestCreateOrUpdatePage_CreatesWithoutIfMatch(t *testing.T) {
	var putIfMatch string
	var putSeen bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			http.Error(w, `{"message":"page not found"}`, http.StatusNotFound)
		case http.MethodPut:
			putSeen = true
			putIfMatch = r.Header.Get("If-Match")
			_, _ = w.Write([]byte(`{"path":"/New","content":"hello"}`))
		}
	})
	defer srv.Close()

	p, err := svc.CreateOrUpdatePage(context.Background(), "proj", "wiki", "/New", "hello")
	if err != nil {
		t.Fatal(err)
	}
	if !putSeen {
		t.Fatal("expected a PUT to create the page")
	}
	if putIfMatch != "" {
		t.Errorf("create must not send If-Match, got %q", putIfMatch)
	}
	if p.Path != "/New" {
		t.Errorf("unexpected page: %+v", p)
	}
}

// On an existing page, CreateOrUpdatePage must send If-Match with the page ETag.
func TestCreateOrUpdatePage_UpdatesWithIfMatch(t *testing.T) {
	const etag = `"abc123"`
	var putIfMatch string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("ETag", etag)
			_, _ = w.Write([]byte(`{"path":"/Existing","content":"old"}`))
		case http.MethodPut:
			putIfMatch = r.Header.Get("If-Match")
			_, _ = w.Write([]byte(`{"path":"/Existing","content":"new"}`))
		}
	})
	defer srv.Close()

	if _, err := svc.CreateOrUpdatePage(context.Background(), "proj", "wiki", "/Existing", "new"); err != nil {
		t.Fatal(err)
	}
	if putIfMatch != etag {
		t.Errorf("update must send If-Match=%s, got %q", etag, putIfMatch)
	}
}

// AppendToPage must concatenate existing content with the new content.
func TestAppendToPage_Concatenates(t *testing.T) {
	var putBody struct {
		Content string `json:"content"`
	}
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("ETag", `"v1"`)
			_, _ = w.Write([]byte(`{"path":"/Log","content":"old"}`))
		case http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&putBody)
			_, _ = w.Write([]byte(`{"path":"/Log","content":"old\n\nnew"}`))
		}
	})
	defer srv.Close()

	if _, err := svc.AppendToPage(context.Background(), "proj", "wiki", "/Log", "new", ""); err != nil {
		t.Fatal(err)
	}
	if putBody.Content != "old\n\nnew" {
		t.Errorf("append produced %q, want %q", putBody.Content, "old\n\nnew")
	}
}

// ListWikis must GET the project-scoped wikis collection and decode the list.
func TestListWikis_GetsProjectScopedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/wiki/wikis" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"w1","name":"proj.wiki","type":"projectWiki"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListWikis(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "w1" || out[0].Name != "proj.wiki" {
		t.Errorf("got %+v", out)
	}
}

func TestListWikis_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.ListWikis(context.Background(), "proj"); err == nil {
		t.Fatal("expected error")
	}
}

// GetWiki must GET the single-wiki path by ID or name.
func TestGetWiki_GetsWikiByID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/wiki/wikis/w1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"w1","name":"proj.wiki"}`))
	})
	defer srv.Close()

	w, err := svc.GetWiki(context.Background(), "proj", "w1")
	if err != nil {
		t.Fatal(err)
	}
	if w.ID != "w1" || w.Name != "proj.wiki" {
		t.Errorf("got %+v", w)
	}
}

func TestGetWiki_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, err := svc.GetWiki(context.Background(), "proj", "missing"); err == nil {
		t.Fatal("expected error")
	}
}

// GetPage must forward path, includeContent, and recursionLevel as query params.
func TestGetPage_ForwardsQueryParams(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/wiki/wikis/w1/pages" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("path") != "/Home" || q.Get("includeContent") != "true" || q.Get("recursionLevel") != "oneLevel" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"path":"/Home","content":"hi"}`))
	})
	defer srv.Close()

	p, err := svc.GetPage(context.Background(), "proj", "w1", "/Home", true, "oneLevel")
	if err != nil {
		t.Fatal(err)
	}
	if p.Path != "/Home" || p.Content != "hi" {
		t.Errorf("got %+v", p)
	}
}

// GetPage must omit path/includeContent/recursionLevel entirely when unset.
func TestGetPage_OmitsUnsetParams(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, k := range []string{"path", "includeContent", "recursionLevel"} {
			if _, present := q[k]; present {
				t.Errorf("query param %q should be absent, got %q", k, q.Get(k))
			}
		}
		_, _ = w.Write([]byte(`{"path":"/"}`))
	})
	defer srv.Close()

	if _, err := svc.GetPage(context.Background(), "proj", "w1", "", false, ""); err != nil {
		t.Fatal(err)
	}
}

func TestGetPage_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.GetPage(context.Background(), "proj", "w1", "/Home", false, ""); err == nil {
		t.Fatal("expected error")
	}
}

// ListPages defaults to the root path with full recursion and no content.
func TestListPages_DefaultsRootPathAndFullRecursion(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("path") != "/" || q.Get("recursionLevel") != "full" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		if _, present := q["includeContent"]; present {
			t.Errorf("includeContent should be absent, got %q", q.Get("includeContent"))
		}
		_, _ = w.Write([]byte(`{"path":"/","subPages":[]}`))
	})
	defer srv.Close()

	p, err := svc.ListPages(context.Background(), "proj", "w1", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Path != "/" {
		t.Errorf("got %+v", p)
	}
}

// ListPages must forward a non-empty rootPath instead of defaulting.
func TestListPages_ForwardsExplicitRootPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("path") != "/Docs" {
			t.Errorf("path query = %q", r.URL.Query().Get("path"))
		}
		_, _ = w.Write([]byte(`{"path":"/Docs"}`))
	})
	defer srv.Close()

	if _, err := svc.ListPages(context.Background(), "proj", "w1", "/Docs"); err != nil {
		t.Fatal(err)
	}
}

// CreateWiki must POST the name/projectId/type body to the wikis collection.
func TestCreateWiki_PostsBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/wiki/wikis" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"id":"w2","name":"NewWiki"}`))
	})
	defer srv.Close()

	w, err := svc.CreateWiki(context.Background(), "proj", "NewWiki", "pid-1", "projectWiki")
	if err != nil {
		t.Fatal(err)
	}
	if w.ID != "w2" || w.Name != "NewWiki" {
		t.Errorf("got %+v", w)
	}
	if body["name"] != "NewWiki" || body["projectId"] != "pid-1" || body["type"] != "projectWiki" {
		t.Errorf("posted body = %+v", body)
	}
}

func TestCreateWiki_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	if _, err := svc.CreateWiki(context.Background(), "proj", "NewWiki", "pid-1", "projectWiki"); err == nil {
		t.Fatal("expected error")
	}
}

// DeletePage must DELETE with the page path as a query parameter.
func TestDeletePage_SendsPathQuery(t *testing.T) {
	var sawDelete bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		sawDelete = true
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/_apis/wiki/wikis/w1/pages" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("path") != "/Old" {
			t.Errorf("path query = %q", r.URL.Query().Get("path"))
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeletePage(context.Background(), "proj", "w1", "/Old"); err != nil {
		t.Fatal(err)
	}
	if !sawDelete {
		t.Fatal("expected a DELETE request")
	}
}

func TestDeletePage_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if err := svc.DeletePage(context.Background(), "proj", "w1", "/Missing"); err == nil {
		t.Fatal("expected error")
	}
}

// CreateAttachment must decode its base64 content and PUT the decoded raw
// bytes with an octet-stream content type, not the base64 text itself and
// not JSON-encoded -- the real endpoint's request body is the raw byte
// stream, confirmed against Microsoft's REST API docs.
func TestCreateAttachment_DecodesBase64AndPutsRawBodyWithOctetStream(t *testing.T) {
	var gotBody []byte
	var gotContentType string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj/_apis/wiki/wikis/w1/attachments" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("name") != "diagram.png" {
			t.Errorf("name query = %q", r.URL.Query().Get("name"))
		}
		gotContentType = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = b
		_, _ = w.Write([]byte(`{"name":"diagram.png","path":"/.attachments/diagram.png"}`))
	})
	defer srv.Close()

	content := base64.StdEncoding.EncodeToString([]byte("raw-bytes"))
	a, err := svc.CreateAttachment(context.Background(), "proj", "w1", "diagram.png", content)
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "diagram.png" || a.Path != "/.attachments/diagram.png" {
		t.Errorf("got %+v", a)
	}
	if gotContentType != "application/octet-stream" {
		t.Errorf("content-type = %q", gotContentType)
	}
	if string(gotBody) != "raw-bytes" {
		t.Errorf("body = %q, want the decoded bytes %q", gotBody, "raw-bytes")
	}
}

func TestCreateAttachment_RejectsInvalidBase64(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("must not make a request when content isn't valid base64")
	})
	defer srv.Close()

	if _, err := svc.CreateAttachment(context.Background(), "proj", "w1", "diagram.png", "not-valid-base64!!"); err == nil {
		t.Fatal("expected error")
	}
}

func TestCreateAttachment_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	content := base64.StdEncoding.EncodeToString([]byte("raw-bytes"))
	if _, err := svc.CreateAttachment(context.Background(), "proj", "w1", "diagram.png", content); err == nil {
		t.Fatal("expected error")
	}
}

// MovePage must POST the from/to paths under the pagemoves path.
func TestMovePage_PostsFromAndToPath(t *testing.T) {
	var body map[string]string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/wiki/wikis/w1/pagemoves" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"page":{"path":"/New"}}`))
	})
	defer srv.Close()

	out, err := svc.MovePage(context.Background(), "proj", "w1", "/Old", "/New")
	if err != nil {
		t.Fatal(err)
	}
	if body["path"] != "/Old" || body["newPath"] != "/New" {
		t.Errorf("posted body = %+v", body)
	}
	if out["page"] == nil {
		t.Errorf("got %+v", out)
	}
}

func TestMovePage_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.MovePage(context.Background(), "proj", "w1", "/Old", "/New"); err == nil {
		t.Fatal("expected error")
	}
}

// DeleteWiki must DELETE the single-wiki path.
func TestDeleteWiki_DeletesByID(t *testing.T) {
	var sawDelete bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		sawDelete = true
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/_apis/wiki/wikis/w1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeleteWiki(context.Background(), "proj", "w1"); err != nil {
		t.Fatal(err)
	}
	if !sawDelete {
		t.Fatal("expected a DELETE request")
	}
}

func TestDeleteWiki_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if err := svc.DeleteWiki(context.Background(), "proj", "missing"); err == nil {
		t.Fatal("expected error")
	}
}

// UpdateWiki must PATCH the name field.
func TestUpdateWiki_PatchesName(t *testing.T) {
	var body map[string]string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj/_apis/wiki/wikis/w1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"id":"w1","name":"Renamed"}`))
	})
	defer srv.Close()

	w, err := svc.UpdateWiki(context.Background(), "proj", "w1", "Renamed")
	if err != nil {
		t.Fatal(err)
	}
	if w.Name != "Renamed" {
		t.Errorf("got %+v", w)
	}
	if body["name"] != "Renamed" {
		t.Errorf("posted body = %+v", body)
	}
}

func TestUpdateWiki_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.UpdateWiki(context.Background(), "proj", "w1", "Renamed"); err == nil {
		t.Fatal("expected error")
	}
}

// GetPageByID must GET the numeric page-ID path and forward includeContent.
func TestGetPageByID_GetsNumericPageID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/wiki/wikis/w1/pages/42" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("includeContent") != "true" {
			t.Errorf("includeContent = %q", r.URL.Query().Get("includeContent"))
		}
		_, _ = w.Write([]byte(`{"path":"/Home","content":"hi"}`))
	})
	defer srv.Close()

	p, err := svc.GetPageByID(context.Background(), "proj", "w1", 42, true)
	if err != nil {
		t.Fatal(err)
	}
	if p.Content != "hi" {
		t.Errorf("got %+v", p)
	}
}

func TestGetPageByID_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, err := svc.GetPageByID(context.Background(), "proj", "w1", 999, false); err == nil {
		t.Fatal("expected error")
	}
}

// GetPageStats must forward pageViewsForDays only when a positive day count is given.
func TestGetPageStats_ForwardsDays(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/wiki/wikis/w1/pages/42/stats" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("pageViewsForDays") != "30" {
			t.Errorf("pageViewsForDays = %q", r.URL.Query().Get("pageViewsForDays"))
		}
		// Real Azure DevOps shape (WikiPageDetail): id/path plus a per-day
		// viewStats breakdown -- no top-level count field.
		_, _ = w.Write([]byte(`{"id":42,"path":"/Home","viewStats":[{"day":"2026-06-01T00:00:00","count":2},{"day":"2026-06-02T00:00:00","count":3}]}`))
	})
	defer srv.Close()

	st, err := svc.GetPageStats(context.Background(), "proj", "w1", 42, 30)
	if err != nil {
		t.Fatal(err)
	}
	if st.TotalViews != 5 {
		t.Errorf("got %+v", st)
	}
	if len(st.ViewStats) != 2 || st.ViewStats[0].Count != 2 || st.ViewStats[1].Day != "2026-06-02T00:00:00" {
		t.Errorf("viewStats not decoded: %+v", st.ViewStats)
	}
}

func TestGetPageStats_OmitsDaysWhenZero(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if _, present := r.URL.Query()["pageViewsForDays"]; present {
			t.Errorf("pageViewsForDays should be absent, got %q", r.URL.Query().Get("pageViewsForDays"))
		}
		_, _ = w.Write([]byte(`{"id":42,"path":"/Home"}`))
	})
	defer srv.Close()

	if _, err := svc.GetPageStats(context.Background(), "proj", "w1", 42, 0); err != nil {
		t.Fatal(err)
	}
}

func TestGetPageStats_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.GetPageStats(context.Background(), "proj", "w1", 42, 30); err == nil {
		t.Fatal("expected error")
	}
}

// CreateOrUpdatePage must propagate a non-404 error from the existence probe
// instead of swallowing it and attempting to create the page anyway.
func TestCreateOrUpdatePage_PropagatesProbeError(t *testing.T) {
	var putSeen bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			http.Error(w, `{"message":"server error"}`, http.StatusInternalServerError)
		case http.MethodPut:
			putSeen = true
		}
	})
	defer srv.Close()

	if _, err := svc.CreateOrUpdatePage(context.Background(), "proj", "w1", "/X", "content"); err == nil {
		t.Fatal("expected error")
	}
	if putSeen {
		t.Error("must not attempt to PUT after a non-404 probe error")
	}
}
