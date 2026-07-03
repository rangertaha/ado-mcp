// SPDX-License-Identifier: MIT

package security

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// These tests exercise the MCP tool handler layer: Input struct -> service
// -> ListResult/struct wrapping, with a nil request.

func TestHandler_listNamespaces_ForwardsFieldAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/securitynamespaces/ns-42" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"namespaceId":"ns-42","name":"Git","displayName":"Git Repositories"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listNamespaces(context.Background(), nil, ListNamespacesInput{NamespaceID: "ns-42"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].NamespaceID != "ns-42" || out.Items[0].DisplayName != "Git Repositories" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listNamespaces_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"namespace not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	_, _, err := svc.listNamespaces(context.Background(), nil, ListNamespacesInput{NamespaceID: "bogus"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listAccessControlLists_ForwardsAllFieldsAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/accesscontrollists/ns-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("token") != "repoV2/proj-1" {
			t.Errorf("token = %q", q.Get("token"))
		}
		if q.Get("includeExtendedInfo") != "true" {
			t.Errorf("includeExtendedInfo = %q", q.Get("includeExtendedInfo"))
		}
		if q.Get("descriptors") != "desc-1,desc-2" {
			t.Errorf("descriptors = %q", q.Get("descriptors"))
		}
		if q.Get("recurse") != "true" {
			t.Errorf("recurse = %q", q.Get("recurse"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"inheritPermissions":true,"token":"repoV2/proj-1"}]}`))
	})
	defer srv.Close()

	in := ListAccessControlListsInput{
		NamespaceID:         "ns-1",
		Token:               "repoV2/proj-1",
		IncludeExtendedInfo: true,
		Descriptors:         "desc-1,desc-2",
		Recurse:             true,
	}
	_, out, err := svc.listAccessControlLists(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || !out.Items[0].InheritPermissions || out.Items[0].Token != "repoV2/proj-1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listAccessControlLists_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"bad token"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	_, _, err := svc.listAccessControlLists(context.Background(), nil, ListAccessControlListsInput{NamespaceID: "ns-1", Token: "bad"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_setAccessControlEntries_ForwardsBodyAndWrapsList(t *testing.T) {
	var gotBody map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/accesscontrolentries/ns-9" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &gotBody); err != nil {
			t.Fatalf("unmarshal request body: %v", err)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"descriptor":"desc-1","allow":1,"deny":0}]}`))
	})
	defer srv.Close()

	body := map[string]any{
		"token": "repoV2/proj-1",
		"merge": true,
		"accessControlEntries": []any{
			map[string]any{"descriptor": "desc-1", "allow": float64(1), "deny": float64(0)},
		},
	}
	_, out, err := svc.setAccessControlEntries(context.Background(), nil, SetAccessControlEntriesInput{NamespaceID: "ns-9", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 {
		t.Errorf("ListResult = %+v", out)
	}
	if gotBody["token"] != "repoV2/proj-1" || gotBody["merge"] != true {
		t.Errorf("gotBody = %+v", gotBody)
	}
}

func TestHandler_setAccessControlEntries_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid entry"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	_, _, err := svc.setAccessControlEntries(context.Background(), nil, SetAccessControlEntriesInput{NamespaceID: "ns-1", Body: map[string]any{"token": "t"}})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_removeAccessControlLists_ForwardsTokensAndReturnsEmptyStruct(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/accesscontrollists/ns-5" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("tokens"); got != "repoV2/proj-1,repoV2/proj-2" {
			t.Errorf("tokens = %q", got)
		}
		if got := r.URL.Query().Get("recurse"); got != "true" {
			t.Errorf("recurse = %q, want true", got)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	in := RemoveAccessControlListsInput{NamespaceID: "ns-5", Tokens: "repoV2/proj-1,repoV2/proj-2", Recurse: true}
	_, out, err := svc.removeAccessControlLists(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_removeAccessControlLists_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"cannot remove"}`, http.StatusForbidden)
	})
	defer srv.Close()

	_, out, err := svc.removeAccessControlLists(context.Background(), nil, RemoveAccessControlListsInput{NamespaceID: "ns-1", Tokens: "tok-1"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}
