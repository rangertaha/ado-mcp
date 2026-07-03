// SPDX-License-Identifier: MIT

package tfvc

import (
	"context"
	"net/http"
	"testing"
)

// These tests exercise the MCP tool handler layer: Input struct -> HTTP
// request -> service -> structured output (including ListResult wrapping).
// Every field on each Input struct is given a distinct value and asserted
// against the outgoing request, so a field that is defined but never wired
// through to the service call would be caught here.

func TestHandler_listChangesets_WiresAllFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/tfvc/changesets" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		checks := map[string]string{
			"searchCriteria.itemPath":      "$/proj/file.txt",
			"searchCriteria.author":        "jdoe",
			"searchCriteria.fromDate":      "2024-01-01",
			"searchCriteria.toDate":        "2024-02-01",
			"searchCriteria.version":       "42",
			"searchCriteria.versionType":   "changeset",
			"searchCriteria.followRenames": "true",
			"searchCriteria.includeLinks":  "true",
			"$top":                         "10",
			"$skip":                        "5",
		}
		for key, want := range checks {
			if got := q.Get(key); got != want {
				t.Errorf("%s = %q, want %q", key, got, want)
			}
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"changesetId":42,"comment":"fix"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listChangesets(context.Background(), nil, ListChangesetsInput{
		ItemPath:      "$/proj/file.txt",
		Author:        "jdoe",
		FromDate:      "2024-01-01",
		ToDate:        "2024-02-01",
		Version:       "42",
		VersionType:   "changeset",
		FollowRenames: true,
		IncludeLinks:  true,
		Top:           10,
		Skip:          5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ChangesetID != 42 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listChangesets_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad request"}`))
	})
	defer srv.Close()

	if _, _, err := svc.listChangesets(context.Background(), nil, ListChangesetsInput{}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getChangeset_WiresID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/tfvc/changesets/123" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"changesetId":123,"comment":"initial commit","url":"https://example/cs/123"}`))
	})
	defer srv.Close()

	_, out, err := svc.getChangeset(context.Background(), nil, GetChangesetInput{ID: 123})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ChangesetID != 123 || out.Comment != "initial commit" || out.URL != "https://example/cs/123" {
		t.Errorf("changeset = %+v", out)
	}
}

func TestHandler_getChangeset_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"changeset not found"}`))
	})
	defer srv.Close()

	if _, _, err := svc.getChangeset(context.Background(), nil, GetChangesetInput{ID: 999}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listBranches_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/tfvc/branches" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("includeChildren") != "true" {
			t.Errorf("includeChildren = %q", r.URL.Query().Get("includeChildren"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"path":"$/proj","description":"main branch"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listBranches(context.Background(), nil, EmptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || out.Items[0].Path != "$/proj" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listBranches_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, _, err := svc.listBranches(context.Background(), nil, EmptyInput{}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getItem_WiresPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/tfvc/items" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("path") != "$/proj/file.txt" {
			t.Errorf("path param = %q", r.URL.Query().Get("path"))
		}
		_, _ = w.Write([]byte(`{"path":"$/proj/file.txt","content":"hello world","version":7}`))
	})
	defer srv.Close()

	_, out, err := svc.getItem(context.Background(), nil, GetItemInput{Path: "$/proj/file.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Path != "$/proj/file.txt" || out.Content != "hello world" || out.Version != 7 {
		t.Errorf("item = %+v", out)
	}
}

func TestHandler_getItem_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"item not found"}`))
	})
	defer srv.Close()

	if _, _, err := svc.getItem(context.Background(), nil, GetItemInput{Path: "$/proj/missing.txt"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
