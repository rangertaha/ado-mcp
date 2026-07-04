// SPDX-License-Identifier: MIT

package processes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// processes uses the primary organization host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

// --- List ---

func TestList_GetsExpectedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/work/processes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"typeId":"p1","name":"Agile"},{"typeId":"p2","name":"Scrum"}]}`))
	})
	defer srv.Close()

	out, err := svc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].TypeID != "p1" || out[0].Name != "Agile" || out[1].Name != "Scrum" {
		t.Errorf("got %+v", out)
	}
}

func TestList_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"unavailable"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	out, err := svc.List(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusInternalServerError {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- Get ---

func TestGet_GetsExpectedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/work/processes/p1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"typeId":"p1","name":"Agile","isDefault":true}`))
	})
	defer srv.Close()

	out, err := svc.Get(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if out.TypeID != "p1" || out.Name != "Agile" || !out.IsDefault {
		t.Errorf("got %+v", out)
	}
}

func TestGet_EscapesProcessTypeID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/_apis/work/processes/id%2Fwith%2Fslash" {
			t.Errorf("escaped path = %q", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`{"typeId":"id/with/slash","name":"n"}`))
	})
	defer srv.Close()

	if _, err := svc.Get(context.Background(), "id/with/slash"); err != nil {
		t.Fatal(err)
	}
}

func TestGet_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"process not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	out, err := svc.Get(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- ListWorkItemTypes ---

func TestListWorkItemTypes_ForwardsExpandWhenSet(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/work/processes/p1/workitemtypes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("$expand"); got != "states" {
			t.Errorf("$expand = %q", got)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"referenceName":"Bug","name":"Bug"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListWorkItemTypes(context.Background(), "p1", "states")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ReferenceName != "Bug" {
		t.Errorf("got %+v", out)
	}
}

func TestListWorkItemTypes_OmitsExpandWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("$expand") {
			t.Errorf("expected $expand to be absent, query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListWorkItemTypes(context.Background(), "p1", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListWorkItemTypes_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"bad"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	out, err := svc.ListWorkItemTypes(context.Background(), "p1", "")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusBadRequest {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- ListFields ---

func TestListFields_GetsExpectedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/work/processes/p1/workItemTypes/Bug/fields" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"referenceName":"System.Title","name":"Title","required":true}]}`))
	})
	defer srv.Close()

	out, err := svc.ListFields(context.Background(), "p1", "Bug")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ReferenceName != "System.Title" || !out[0].Required {
		t.Errorf("got %+v", out)
	}
}

func TestListFields_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	out, err := svc.ListFields(context.Background(), "p1", "Bug")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- ListStates ---

func TestListStates_GetsExpectedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/work/processes/p1/workItemTypes/Bug/states" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"s1","name":"New","stateCategory":"Proposed","order":1}]}`))
	})
	defer srv.Close()

	out, err := svc.ListStates(context.Background(), "p1", "Bug")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "s1" || out[0].Name != "New" || out[0].StateCategory != "Proposed" || out[0].Order != 1 {
		t.Errorf("got %+v", out)
	}
}

func TestListStates_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	out, err := svc.ListStates(context.Background(), "p1", "Bug")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- ListBehaviors ---

func TestListBehaviors_GetsExpectedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/work/processes/p1/behaviors" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"referenceName":"b1","name":"Feature"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListBehaviors(context.Background(), "p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ReferenceName != "b1" || out[0].Name != "Feature" {
		t.Errorf("got %+v", out)
	}
}

func TestListBehaviors_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"unavailable"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	out, err := svc.ListBehaviors(context.Background(), "p1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusInternalServerError {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- Create (process) ---

func TestCreate_PostsExpectedBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/work/processes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("api-version"); got != apiVersion {
			t.Errorf("api-version = %q, want %q", got, apiVersion)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"typeId":"p3","name":"MyProcess"}`))
	})
	defer srv.Close()

	out, err := svc.Create(context.Background(), "MyProcess", "a custom process", "parent-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.TypeID != "p3" || out.Name != "MyProcess" {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "MyProcess" || body["description"] != "a custom process" || body["parentProcessTypeId"] != "parent-1" {
		t.Errorf("body = %v", body)
	}
}

func TestCreate_ExtraFieldsMergeAndOverride(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"typeId":"p3","name":"Overridden"}`))
	})
	defer srv.Close()

	extra := map[string]any{
		"name":      "Overridden", // overrides the default "name"
		"isEnabled": true,         // new field not otherwise set
		"customTag": "abc",
	}
	out, err := svc.Create(context.Background(), "MyProcess", "desc", "parent-1", extra)
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "Overridden" {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "Overridden" {
		t.Errorf("expected extra to override name, body = %v", body)
	}
	if body["isEnabled"] != true {
		t.Errorf("expected extra isEnabled to be present, body = %v", body)
	}
	if body["customTag"] != "abc" {
		t.Errorf("expected extra customTag to be present, body = %v", body)
	}
	// Untouched default fields remain.
	if body["description"] != "desc" || body["parentProcessTypeId"] != "parent-1" {
		t.Errorf("body = %v", body)
	}
}

func TestCreate_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid parent"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	out, err := svc.Create(context.Background(), "MyProcess", "desc", "bogus", nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusBadRequest {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- Delete (process) ---

func TestDelete_DeletesExpectedPath(t *testing.T) {
	called := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/work/processes/p1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("api-version"); got != apiVersion {
			t.Errorf("api-version = %q, want %q", got, apiVersion)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.Delete(context.Background(), "p1"); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("expected server to be called")
	}
}

func TestDelete_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"cannot delete default process"}`, http.StatusForbidden)
	})
	defer srv.Close()

	err := svc.Delete(context.Background(), "p1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusForbidden {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- AddField ---

func TestAddField_PostsExpectedBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/work/processes/p1/workItemTypes/Bug/fields" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("api-version"); got != apiVersion {
			t.Errorf("api-version = %q, want %q", got, apiVersion)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.MyField","name":"My Field","required":true}`))
	})
	defer srv.Close()

	out, err := svc.AddField(context.Background(), "p1", "Bug", "Custom.MyField", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.ReferenceName != "Custom.MyField" || !out.Required {
		t.Errorf("got %+v", out)
	}
	if body["referenceName"] != "Custom.MyField" || body["required"] != true {
		t.Errorf("body = %v", body)
	}
}

func TestAddField_ExtraFieldsMergeAndOverride(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.MyField","name":"My Field"}`))
	})
	defer srv.Close()

	extra := map[string]any{
		"required": false, // overrides the default "required: true"
		"readOnly": true,  // new field
	}
	if _, err := svc.AddField(context.Background(), "p1", "Bug", "Custom.MyField", true, extra); err != nil {
		t.Fatal(err)
	}
	if body["required"] != false {
		t.Errorf("expected extra to override required, body = %v", body)
	}
	if body["readOnly"] != true {
		t.Errorf("expected extra readOnly to be present, body = %v", body)
	}
	if body["referenceName"] != "Custom.MyField" {
		t.Errorf("body = %v", body)
	}
}

func TestAddField_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"field already exists"}`, http.StatusConflict)
	})
	defer srv.Close()

	out, err := svc.AddField(context.Background(), "p1", "Bug", "Custom.MyField", false, nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusConflict {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- AddWorkItemType ---

func TestAddWorkItemType_PostsMinimalBodyWhenOptionalFieldsEmpty(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/work/processes/p1/workItemTypes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("api-version"); got != apiVersion {
			t.Errorf("api-version = %q, want %q", got, apiVersion)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.Wit","name":"MyWit"}`))
	})
	defer srv.Close()

	out, err := svc.AddWorkItemType(context.Background(), "p1", "MyWit", "", "", "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.ReferenceName != "Custom.Wit" {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "MyWit" || body["isDisabled"] != false {
		t.Errorf("body = %v", body)
	}
	for _, k := range []string{"description", "color", "icon", "inheritsFrom"} {
		if _, ok := body[k]; ok {
			t.Errorf("expected %q to be absent when empty, body = %v", k, body)
		}
	}
}

func TestAddWorkItemType_IncludesOptionalFieldsWhenSet(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.Wit","name":"MyWit"}`))
	})
	defer srv.Close()

	_, err := svc.AddWorkItemType(context.Background(), "p1", "MyWit", "a description", "ff0000", "icon-url", "Custom.BaseWit", nil)
	if err != nil {
		t.Fatal(err)
	}
	if body["description"] != "a description" || body["color"] != "ff0000" || body["icon"] != "icon-url" || body["inheritsFrom"] != "Custom.BaseWit" {
		t.Errorf("body = %v", body)
	}
}

func TestAddWorkItemType_ExtraFieldsMergeAndOverride(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.Wit","name":"MyWit"}`))
	})
	defer srv.Close()

	extra := map[string]any{
		"isDisabled": true, // overrides default false
		"custom":     "xyz",
	}
	if _, err := svc.AddWorkItemType(context.Background(), "p1", "MyWit", "", "", "", "", extra); err != nil {
		t.Fatal(err)
	}
	if body["isDisabled"] != true {
		t.Errorf("expected extra to override isDisabled, body = %v", body)
	}
	if body["custom"] != "xyz" {
		t.Errorf("expected extra custom field to be present, body = %v", body)
	}
}

func TestAddWorkItemType_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid name"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	out, err := svc.AddWorkItemType(context.Background(), "p1", "", "", "", "", "", nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusBadRequest {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- CreateBehavior ---

func TestCreateBehavior_PostsMinimalBodyWhenOptionalFieldsEmpty(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/work/processes/p1/behaviors" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("api-version"); got != apiVersion {
			t.Errorf("api-version = %q, want %q", got, apiVersion)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.Behavior","name":"MyBehavior"}`))
	})
	defer srv.Close()

	out, err := svc.CreateBehavior(context.Background(), "p1", "MyBehavior", "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.ReferenceName != "Custom.Behavior" {
		t.Errorf("got %+v", out)
	}
	if len(body) != 1 || body["name"] != "MyBehavior" {
		t.Errorf("body = %v", body)
	}
}

// The create request's "inherits" field is the parent behavior's ID as a
// plain string, confirmed against Microsoft's REST API docs -- the nested
// {"behaviorRefName": ...} object is only the shape of the *response*.
func TestCreateBehavior_IncludesColorAndInheritsWhenSet(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.Behavior","name":"MyBehavior"}`))
	})
	defer srv.Close()

	_, err := svc.CreateBehavior(context.Background(), "p1", "MyBehavior", "00ff00", "Custom.BaseBehavior", nil)
	if err != nil {
		t.Fatal(err)
	}
	if body["color"] != "00ff00" {
		t.Errorf("body = %v", body)
	}
	if body["inherits"] != "Custom.BaseBehavior" {
		t.Errorf("inherits = %v, want the plain string %q", body["inherits"], "Custom.BaseBehavior")
	}
}

func TestCreateBehavior_OmitsColorAndInheritsWhenUnset(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.Behavior","name":"MyBehavior"}`))
	})
	defer srv.Close()

	if _, err := svc.CreateBehavior(context.Background(), "p1", "MyBehavior", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["color"]; ok {
		t.Errorf("expected color to be absent, body = %v", body)
	}
	if _, ok := body["inherits"]; ok {
		t.Errorf("expected inherits to be absent, body = %v", body)
	}
}

func TestCreateBehavior_ExtraFieldsMergeAndOverride(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.Behavior","name":"Overridden"}`))
	})
	defer srv.Close()

	extra := map[string]any{
		"name": "Overridden",
		"rank": float64(3),
	}
	out, err := svc.CreateBehavior(context.Background(), "p1", "MyBehavior", "", "", extra)
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "Overridden" {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "Overridden" {
		t.Errorf("expected extra to override name, body = %v", body)
	}
	if body["rank"] != float64(3) {
		t.Errorf("expected extra rank to be present, body = %v", body)
	}
}

func TestCreateBehavior_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"behavior exists"}`, http.StatusConflict)
	})
	defer srv.Close()

	out, err := svc.CreateBehavior(context.Background(), "p1", "MyBehavior", "", "", nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusConflict {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- DeleteBehavior ---

func TestDeleteBehavior_DeletesExpectedPath(t *testing.T) {
	called := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/work/processes/p1/behaviors/Custom.Behavior" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("api-version"); got != apiVersion {
			t.Errorf("api-version = %q, want %q", got, apiVersion)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeleteBehavior(context.Background(), "p1", "Custom.Behavior"); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("expected server to be called")
	}
}

func TestDeleteBehavior_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"behavior in use"}`, http.StatusForbidden)
	})
	defer srv.Close()

	err := svc.DeleteBehavior(context.Background(), "p1", "Custom.Behavior")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusForbidden {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- Handler-layer tests ---
//
// These exercise the MCP tool handler functions in tools.go directly (input
// struct -> service -> structured output), with a nil request, to catch bugs
// where an input field is defined but never wired through to the service call.

func TestHandler_list_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/work/processes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"typeId":"p1","name":"Agile"},{"typeId":"p2","name":"Scrum"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.list(context.Background(), nil, ListInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || len(out.Items) != 2 || out.Items[0].TypeID != "p1" || out.Items[1].Name != "Scrum" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_get_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/work/processes/p1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"typeId":"p1","name":"Agile","isDefault":true}`))
	})
	defer srv.Close()

	_, out, err := svc.get(context.Background(), nil, GetInput{ProcessTypeID: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.TypeID != "p1" || !out.IsDefault {
		t.Errorf("get = %+v", out)
	}
}

func TestHandler_get_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"process not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, _, err := svc.get(context.Background(), nil, GetInput{ProcessTypeID: "missing"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listWorkItemTypes_ForwardsFieldsAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/work/processes/p1/workitemtypes" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("$expand"); got != "states" {
			t.Errorf("$expand = %q", got)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"referenceName":"Bug","name":"Bug"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listWorkItemTypes(context.Background(), nil, ListWorkItemTypesInput{ProcessTypeID: "p1", Expand: "states"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ReferenceName != "Bug" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listFields_ForwardsFieldsAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/work/processes/p1/workItemTypes/Bug/fields" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"referenceName":"System.Title","name":"Title","required":true}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listFields(context.Background(), nil, ListFieldsInput{ProcessTypeID: "p1", WitRefName: "Bug"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ReferenceName != "System.Title" || !out.Items[0].Required {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listStates_ForwardsFieldsAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/work/processes/p1/workItemTypes/Bug/states" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"s1","name":"New","stateCategory":"Proposed","order":1}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listStates(context.Background(), nil, ListStatesInput{ProcessTypeID: "p1", WitRefName: "Bug"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "s1" || out.Items[0].Order != 1 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listBehaviors_ForwardsFieldsAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/work/processes/p1/behaviors" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"referenceName":"b1","name":"Feature"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listBehaviors(context.Background(), nil, ListBehaviorsInput{ProcessTypeID: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ReferenceName != "b1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_create_ForwardsAllFields(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/work/processes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"typeId":"p3","name":"MyProcess"}`))
	})
	defer srv.Close()

	extra := map[string]any{"customTag": "abc"}
	_, out, err := svc.create(context.Background(), nil, CreateInput{
		Name:                "MyProcess",
		Description:         "a custom process",
		ParentProcessTypeID: "parent-1",
		Extra:               extra,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.TypeID != "p3" {
		t.Errorf("create = %+v", out)
	}
	if body["name"] != "MyProcess" || body["description"] != "a custom process" || body["parentProcessTypeId"] != "parent-1" || body["customTag"] != "abc" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_create_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid parent"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	if _, _, err := svc.create(context.Background(), nil, CreateInput{Name: "MyProcess", ParentProcessTypeID: "bogus"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_delete_ReturnsEmptyStructOnSuccess(t *testing.T) {
	called := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/work/processes/p1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.delete(context.Background(), nil, DeleteInput{ProcessTypeID: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
	if !called {
		t.Error("expected server to be called")
	}
}

func TestHandler_delete_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"cannot delete default process"}`, http.StatusForbidden)
	})
	defer srv.Close()

	if _, _, err := svc.delete(context.Background(), nil, DeleteInput{ProcessTypeID: "p1"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_addField_ForwardsAllFields(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/work/processes/p1/workItemTypes/Bug/fields" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.MyField","name":"My Field","required":true}`))
	})
	defer srv.Close()

	extra := map[string]any{"readOnly": true}
	_, out, err := svc.addField(context.Background(), nil, AddFieldInput{
		ProcessID:    "p1",
		WitRefName:   "Bug",
		FieldRefName: "Custom.MyField",
		Required:     true,
		Extra:        extra,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ReferenceName != "Custom.MyField" || !out.Required {
		t.Errorf("addField = %+v", out)
	}
	if body["referenceName"] != "Custom.MyField" || body["required"] != true || body["readOnly"] != true {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_addField_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"field already exists"}`, http.StatusConflict)
	})
	defer srv.Close()

	if _, _, err := svc.addField(context.Background(), nil, AddFieldInput{ProcessID: "p1", WitRefName: "Bug", FieldRefName: "Custom.MyField"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_addWorkItemType_ForwardsAllFields(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/work/processes/p1/workItemTypes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.Wit","name":"MyWit"}`))
	})
	defer srv.Close()

	extra := map[string]any{"custom": "xyz"}
	_, out, err := svc.addWorkItemType(context.Background(), nil, AddWorkItemTypeInput{
		ProcessID:    "p1",
		Name:         "MyWit",
		Description:  "a description",
		Color:        "ff0000",
		Icon:         "icon-url",
		InheritsFrom: "Custom.BaseWit",
		Extra:        extra,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ReferenceName != "Custom.Wit" {
		t.Errorf("addWorkItemType = %+v", out)
	}
	if body["name"] != "MyWit" || body["description"] != "a description" || body["color"] != "ff0000" ||
		body["icon"] != "icon-url" || body["inheritsFrom"] != "Custom.BaseWit" || body["custom"] != "xyz" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_addWorkItemType_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid name"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	if _, _, err := svc.addWorkItemType(context.Background(), nil, AddWorkItemTypeInput{ProcessID: "p1"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_createBehavior_ForwardsAllFields(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/work/processes/p1/behaviors" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"referenceName":"Custom.Behavior","name":"MyBehavior"}`))
	})
	defer srv.Close()

	extra := map[string]any{"rank": float64(3)}
	_, out, err := svc.createBehavior(context.Background(), nil, CreateBehaviorInput{
		ProcessID:    "p1",
		Name:         "MyBehavior",
		Color:        "00ff00",
		InheritsFrom: "Custom.BaseBehavior",
		Extra:        extra,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ReferenceName != "Custom.Behavior" {
		t.Errorf("createBehavior = %+v", out)
	}
	if body["color"] != "00ff00" || body["rank"] != float64(3) {
		t.Errorf("body = %v", body)
	}
	if body["inherits"] != "Custom.BaseBehavior" {
		t.Errorf("inherits = %v, want the plain string %q", body["inherits"], "Custom.BaseBehavior")
	}
}

func TestHandler_createBehavior_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"behavior exists"}`, http.StatusConflict)
	})
	defer srv.Close()

	if _, _, err := svc.createBehavior(context.Background(), nil, CreateBehaviorInput{ProcessID: "p1", Name: "MyBehavior"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_deleteBehavior_ReturnsEmptyStructOnSuccess(t *testing.T) {
	called := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/work/processes/p1/behaviors/Custom.Behavior" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.deleteBehavior(context.Background(), nil, DeleteBehaviorInput{ProcessID: "p1", BehaviorRefName: "Custom.Behavior"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
	if !called {
		t.Error("expected server to be called")
	}
}

func TestHandler_deleteBehavior_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"behavior in use"}`, http.StatusForbidden)
	})
	defer srv.Close()

	if _, _, err := svc.deleteBehavior(context.Background(), nil, DeleteBehaviorInput{ProcessID: "p1", BehaviorRefName: "Custom.Behavior"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
