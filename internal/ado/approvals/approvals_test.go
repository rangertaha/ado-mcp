// SPDX-License-Identifier: MIT

package approvals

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

// approvals uses the primary organization host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

func TestGet_RequestsExpectedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/pipelines/approvals/approval-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("api-version") != approvalsAPIVersion {
			t.Errorf("api-version = %q, want %q", r.URL.Query().Get("api-version"), approvalsAPIVersion)
		}
		_, _ = w.Write([]byte(`{"id":"approval-1","status":"pending","instructions":"please review","minRequiredApprovers":2}`))
	})
	defer srv.Close()

	out, err := svc.Get(context.Background(), "proj", "approval-1")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "approval-1" || out.Status != "pending" || out.Instructions != "please review" || out.MinRequiredApprovers != 2 {
		t.Errorf("got %+v", out)
	}
}

func TestGet_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"approval not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	out, err := svc.Get(context.Background(), "proj", "missing")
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
	if apiErr.Message != "approval not found" {
		t.Errorf("Message = %q", apiErr.Message)
	}
}

func TestListCheckConfigurations_ForwardsResourceFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/pipelines/checks/configurations" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("resourceType") != "environment" {
			t.Errorf("resourceType = %q", q.Get("resourceType"))
		}
		if q.Get("resourceId") != "env-42" {
			t.Errorf("resourceId = %q", q.Get("resourceId"))
		}
		if q.Get("api-version") != checksAPIVersion {
			t.Errorf("api-version = %q, want %q", q.Get("api-version"), checksAPIVersion)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":7,"type":"approval"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListCheckConfigurations(context.Background(), "proj", "environment", "env-42")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 7 {
		t.Errorf("got %+v", out)
	}
}

func TestListCheckConfigurations_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"bad request"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	out, err := svc.ListCheckConfigurations(context.Background(), "proj", "environment", "env-42")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestUpdate_PatchesApprovalArrayWithComment(t *testing.T) {
	var body []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj/_apis/pipelines/approvals" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("api-version") != approvalsAPIVersion {
			t.Errorf("api-version = %q, want %q", r.URL.Query().Get("api-version"), approvalsAPIVersion)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"approval-1","status":"approved"}]}`))
	})
	defer srv.Close()

	out, err := svc.Update(context.Background(), "proj", "approval-1", "approved", "looks good")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("got %+v", out)
	}
	if len(body) != 1 {
		t.Fatalf("body = %v", body)
	}
	if body[0]["approvalId"] != "approval-1" || body[0]["status"] != "approved" || body[0]["comment"] != "looks good" {
		t.Errorf("body[0] = %v", body[0])
	}
}

func TestUpdate_OmitsCommentWhenUnset(t *testing.T) {
	var body []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"approval-1","status":"rejected"}]}`))
	})
	defer srv.Close()

	_, err := svc.Update(context.Background(), "proj", "approval-1", "rejected", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(body) != 1 {
		t.Fatalf("body = %v", body)
	}
	if _, present := body[0]["comment"]; present {
		t.Errorf("expected comment key absent, body[0] = %v", body[0])
	}
	if body[0]["status"] != "rejected" {
		t.Errorf("status = %v", body[0]["status"])
	}
}

func TestUpdate_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"cannot approve"}`, http.StatusConflict)
	})
	defer srv.Close()

	out, err := svc.Update(context.Background(), "proj", "approval-1", "approved", "")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestGetCheckConfiguration_RequestsExpectedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/pipelines/checks/configurations/9" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("api-version") != checksAPIVersion {
			t.Errorf("api-version = %q, want %q", r.URL.Query().Get("api-version"), checksAPIVersion)
		}
		_, _ = w.Write([]byte(`{"id":9,"type":{"name":"Approval"}}`))
	})
	defer srv.Close()

	out, err := svc.GetCheckConfiguration(context.Background(), "proj", 9)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 9 {
		t.Errorf("got %+v", out)
	}
}

func TestGetCheckConfiguration_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	out, err := svc.GetCheckConfiguration(context.Background(), "proj", 9)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestCreateCheckConfiguration_PostsRawBodyVerbatim(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/pipelines/checks/configurations" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("api-version") != checksAPIVersion {
			t.Errorf("api-version = %q, want %q", r.URL.Query().Get("api-version"), checksAPIVersion)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":21,"type":{"name":"Approval"}}`))
	})
	defer srv.Close()

	in := map[string]any{
		"type":     map[string]any{"id": "8c6f20a7-a545-4486-9777-f762fafe0d4d", "name": "Approval"},
		"settings": map[string]any{"approvers": []any{"user-1"}},
		"resource": map[string]any{"type": "environment", "id": "env-42"},
		"timeout":  43200,
	}
	out, err := svc.CreateCheckConfiguration(context.Background(), "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 21 {
		t.Errorf("got %+v", out)
	}
	if body["timeout"].(float64) != 43200 {
		t.Errorf("timeout = %v", body["timeout"])
	}
	typ, ok := body["type"].(map[string]any)
	if !ok || typ["name"] != "Approval" {
		t.Errorf("type = %v", body["type"])
	}
}

func TestCreateCheckConfiguration_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid check type"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	out, err := svc.CreateCheckConfiguration(context.Background(), "proj", map[string]any{"type": "bogus"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestUpdateCheckConfiguration_PatchesRawBodyVerbatim(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj/_apis/pipelines/checks/configurations/21" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("api-version") != checksAPIVersion {
			t.Errorf("api-version = %q, want %q", r.URL.Query().Get("api-version"), checksAPIVersion)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":21,"settings":{"approvers":["user-2"]}}`))
	})
	defer srv.Close()

	in := map[string]any{"settings": map[string]any{"approvers": []any{"user-2"}}}
	out, err := svc.UpdateCheckConfiguration(context.Background(), "proj", 21, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 21 {
		t.Errorf("got %+v", out)
	}
	settings, ok := body["settings"].(map[string]any)
	if !ok {
		t.Fatalf("settings = %v", body["settings"])
	}
	approvers, ok := settings["approvers"].([]any)
	if !ok || len(approvers) != 1 || approvers[0] != "user-2" {
		t.Errorf("approvers = %v", settings["approvers"])
	}
}

func TestUpdateCheckConfiguration_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"conflict"}`, http.StatusConflict)
	})
	defer srv.Close()

	out, err := svc.UpdateCheckConfiguration(context.Background(), "proj", 21, map[string]any{"timeout": 100})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestDeleteCheckConfiguration_SendsDelete(t *testing.T) {
	called := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/_apis/pipelines/checks/configurations/21" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("api-version") != checksAPIVersion {
			t.Errorf("api-version = %q, want %q", r.URL.Query().Get("api-version"), checksAPIVersion)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeleteCheckConfiguration(context.Background(), "proj", 21); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("expected handler to be called")
	}
}

func TestDeleteCheckConfiguration_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"in use"}`, http.StatusConflict)
	})
	defer srv.Close()

	err := svc.DeleteCheckConfiguration(context.Background(), "proj", 21)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T (%v)", err, err)
	}
	if apiErr.StatusCode != http.StatusConflict {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
}

// --- Handler-layer tests ---
//
// These exercise the MCP tool handlers directly (Input struct -> service ->
// structured output), to catch the bug class where a handler forgets to wire
// an input field through to the underlying service call.

func TestHandler_get_RequestsExpectedPathAndDecodes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/handler-proj/_apis/pipelines/approvals/appr-77" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"appr-77","status":"pending"}`))
	})
	defer srv.Close()

	_, out, err := svc.get(context.Background(), nil, GetInput{Project: "handler-proj", ApprovalID: "appr-77"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "appr-77" || out.Status != "pending" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_get_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	_, out, err := svc.get(context.Background(), nil, GetInput{Project: "handler-proj", ApprovalID: "missing"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestHandler_listCheckConfigurations_ForwardsFiltersAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/handler-proj/_apis/pipelines/checks/configurations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("resourceType") != "endpoint" || q.Get("resourceId") != "ep-9" {
			t.Errorf("resourceType/resourceId = %q/%q", q.Get("resourceType"), q.Get("resourceId"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":3}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listCheckConfigurations(context.Background(), nil, ListCheckConfigurationsInput{
		Project: "handler-proj", ResourceType: "endpoint", ResourceID: "ep-9",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 3 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_update_SendsStatusAndCommentWrapsList(t *testing.T) {
	var body []map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/handler-proj/_apis/pipelines/approvals" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"appr-77","status":"approved"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.update(context.Background(), nil, UpdateInput{
		Project: "handler-proj", ApprovalID: "appr-77", Status: "approved", Comment: "ship it",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 {
		t.Errorf("ListResult = %+v", out)
	}
	if len(body) != 1 || body[0]["approvalId"] != "appr-77" || body[0]["status"] != "approved" || body[0]["comment"] != "ship it" {
		t.Errorf("posted body = %+v", body)
	}
}

func TestHandler_getCheckConfiguration_RequestsExpectedIDAndDecodes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/handler-proj/_apis/pipelines/checks/configurations/55" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":55,"type":{"name":"Approval"}}`))
	})
	defer srv.Close()

	_, out, err := svc.getCheckConfiguration(context.Background(), nil, GetCheckConfigurationInput{
		Project: "handler-proj", CheckConfigurationID: 55,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 55 {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_createCheckConfiguration_PostsBodyVerbatimAndDecodes(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/handler-proj/_apis/pipelines/checks/configurations" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":88,"type":{"name":"Approval"}}`))
	})
	defer srv.Close()

	in := CreateCheckConfigurationInput{
		Project: "handler-proj",
		Body:    map[string]any{"timeout": 999, "type": map[string]any{"name": "Approval"}},
	}
	_, out, err := svc.createCheckConfiguration(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 88 {
		t.Errorf("out = %+v", out)
	}
	if body["timeout"].(float64) != 999 {
		t.Errorf("posted body = %+v", body)
	}
}

func TestHandler_updateCheckConfiguration_PatchesIDAndBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/handler-proj/_apis/pipelines/checks/configurations/66" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":66,"settings":{"approvers":["u1"]}}`))
	})
	defer srv.Close()

	in := UpdateCheckConfigurationInput{
		Project:              "handler-proj",
		CheckConfigurationID: 66,
		Body:                 map[string]any{"timeout": 111},
	}
	_, out, err := svc.updateCheckConfiguration(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 66 {
		t.Errorf("out = %+v", out)
	}
	if body["timeout"].(float64) != 111 {
		t.Errorf("posted body = %+v", body)
	}
}

func TestHandler_deleteCheckConfiguration_SendsDeleteAndReturnsEmptyStruct(t *testing.T) {
	var sawDelete bool
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		sawDelete = true
		if r.Method != http.MethodDelete || r.URL.Path != "/handler-proj/_apis/pipelines/checks/configurations/77" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.deleteCheckConfiguration(context.Background(), nil, DeleteCheckConfigurationInput{
		Project: "handler-proj", CheckConfigurationID: 77,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
	if !sawDelete {
		t.Error("expected a DELETE request")
	}
}

func TestHandler_deleteCheckConfiguration_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"in use"}`, http.StatusConflict)
	})
	defer srv.Close()

	_, out, err := svc.deleteCheckConfiguration(context.Background(), nil, DeleteCheckConfigurationInput{
		Project: "handler-proj", CheckConfigurationID: 77,
	})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

// TestEndpoints_UseTheCorrectAPIVersionPerFamily replaces an earlier
// "all approvals/checks endpoints share one api-version" assumption, which
// was itself the bug: Get/Update (the plain approvals endpoints) require
// plain 7.1, confirmed against Microsoft's REST API docs, while the
// check-configuration endpoints genuinely require 7.1-preview.1. This
// asserts each family gets its own constant rather than all sharing one.
func TestEndpoints_UseTheCorrectAPIVersionPerFamily(t *testing.T) {
	var got []string
	record := func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.Query().Get("api-version"))
		switch {
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPatch && r.URL.Path == "/proj/_apis/pipelines/approvals":
			// Update's body decodes into client.List[any].
			_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
		case r.URL.Path == "/proj/_apis/pipelines/approvals/a1":
			// Get decodes into Approval, whose ID is a string.
			_, _ = w.Write([]byte(`{"id":"a1"}`))
		default:
			// Check-configuration endpoints decode into CheckConfiguration
			// (int ID) or client.List[CheckConfiguration].
			_, _ = w.Write([]byte(`{"id":1,"count":0,"value":[]}`))
		}
	}
	svc, srv := newTestService(t, record)
	defer srv.Close()

	ctx := context.Background()
	if _, err := svc.Get(ctx, "proj", "a1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListCheckConfigurations(ctx, "proj", "environment", "env-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, "proj", "a1", "approved", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetCheckConfiguration(ctx, "proj", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateCheckConfiguration(ctx, "proj", map[string]any{"type": "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateCheckConfiguration(ctx, "proj", 1, map[string]any{"timeout": 1}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteCheckConfiguration(ctx, "proj", 1); err != nil {
		t.Fatal(err)
	}

	want := []string{
		approvalsAPIVersion, // Get
		checksAPIVersion,    // ListCheckConfigurations
		approvalsAPIVersion, // Update
		checksAPIVersion,    // GetCheckConfiguration
		checksAPIVersion,    // CreateCheckConfiguration
		checksAPIVersion,    // UpdateCheckConfiguration
		checksAPIVersion,    // DeleteCheckConfiguration
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d recorded requests, got %d: %v", len(want), len(got), got)
	}
	for i, v := range got {
		if v != want[i] {
			t.Errorf("request %d used api-version %q, want %q", i, v, want[i])
		}
	}
}
