// SPDX-License-Identifier: MIT

package serviceendpoint

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"
)

// These tests exercise the MCP tool handler layer: Input struct -> service ->
// structured output, with a nil request. They verify every input field is
// actually wired through to the HTTP request, not just that the service
// methods work when called directly.

func TestHandler_list_ForwardsAllFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj1/_apis/serviceendpoint/endpoints" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("type") != "github" {
			t.Errorf("type = %q", q.Get("type"))
		}
		if q.Get("authSchemes") != "Token" {
			t.Errorf("authSchemes = %q", q.Get("authSchemes"))
		}
		if q.Get("includeFailed") != "true" {
			t.Errorf("includeFailed = %q", q.Get("includeFailed"))
		}
		if q.Get("includeDetails") != "true" {
			t.Errorf("includeDetails = %q", q.Get("includeDetails"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"e1","name":"GitHub","type":"github"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.list(context.Background(), nil, ListInput{
		Project:        "proj1",
		Type:           "github",
		AuthSchemes:    "Token",
		IncludeFailed:  true,
		IncludeDetails: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "e1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_list_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.list(context.Background(), nil, ListInput{Project: "proj1"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_get_UsesProjectAndEndpointID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj2/_apis/serviceendpoint/endpoints/end-2" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"end-2","name":"Azure","type":"azurerm"}`))
	})
	defer srv.Close()

	_, out, err := svc.get(context.Background(), nil, GetInput{Project: "proj2", EndpointID: "end-2"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "end-2" || out.Name != "Azure" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_listTypes_ReturnsWrappedList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/serviceendpoint/types" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"name":"github","displayName":"GitHub"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listTypes(context.Background(), nil, EmptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Name != "github" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_create_SendsProjectAndBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj3/_apis/serviceendpoint/endpoints" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"e3","name":"New","type":"github"}`))
	})
	defer srv.Close()

	in := CreateInput{
		Project: "proj3",
		Body: map[string]any{
			"name": "New",
			"type": "github",
		},
	}
	_, out, err := svc.create(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "e3" {
		t.Errorf("out = %+v", out)
	}
	if body["name"] != "New" || body["type"] != "github" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_create_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	if _, _, err := svc.create(context.Background(), nil, CreateInput{Project: "proj3", Body: map[string]any{}}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_update_SendsProjectEndpointIDAndBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj4/_apis/serviceendpoint/endpoints/end-4" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"end-4","name":"Renamed","type":"github"}`))
	})
	defer srv.Close()

	in := UpdateInput{
		Project:    "proj4",
		EndpointID: "end-4",
		Body:       map[string]any{"name": "Renamed"},
	}
	_, out, err := svc.update(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Name != "Renamed" {
		t.Errorf("out = %+v", out)
	}
	if body["name"] != "Renamed" {
		t.Errorf("body = %v", body)
	}
}

// TestHandler_delete_IsOrgScopedWithProjectIDsQueryParam is the handler-level
// lock-in for the DeleteInput -> DeleteEndpoint wiring: EndpointID must land
// in the path, ProjectIDs must land in the org-scoped projectIds query
// parameter, and no project must appear in the path (unlike create/update).
func TestHandler_delete_IsOrgScopedWithProjectIDsQueryParam(t *testing.T) {
	var gotMethod, gotPath, gotQuery string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	in := DeleteInput{
		EndpointID: "end-5",
		ProjectIDs: "pid-1,pid-2",
	}
	_, out, err := svc.delete(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
	if gotMethod != http.MethodDelete {
		t.Errorf("method = %q, want DELETE", gotMethod)
	}
	if gotPath != "/_apis/serviceendpoint/endpoints/end-5" {
		t.Errorf("path = %q, want org-scoped (no project segment)", gotPath)
	}
	q, err := url.ParseQuery(gotQuery)
	if err != nil {
		t.Fatal(err)
	}
	if q.Get("projectIds") != "pid-1,pid-2" {
		t.Errorf("projectIds = %q, query = %q", q.Get("projectIds"), gotQuery)
	}
}

func TestHandler_delete_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"cannot delete"}`, http.StatusConflict)
	})
	defer srv.Close()

	_, out, err := svc.delete(context.Background(), nil, DeleteInput{EndpointID: "end-5", ProjectIDs: "pid-1"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}
