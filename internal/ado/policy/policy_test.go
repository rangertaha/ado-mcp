// SPDX-License-Identifier: MIT

package policy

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

// newTestService builds a service backed by an httptest server, following the
// pattern established in internal/ado/release/release_test.go.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

// ListConfigurations's underlying "Policy Configurations - List" endpoint
// only documents $top, continuationToken, policyType, and scope as query
// parameters. repositoryId and refName were previously sent as dead,
// confirmed-no-effect params and were removed; this test locks in that fix so
// nobody re-adds them.
func TestListConfigurations_DoesNotSendDeadParams(t *testing.T) {
	allowed := map[string]bool{
		"policyType":        true,
		"continuationToken": true,
		"api-version":       true, // client-level, not a domain filter
	}
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/policy/configurations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		for k := range q {
			if !allowed[k] {
				t.Errorf("unexpected query param %q in %q", k, r.URL.RawQuery)
			}
		}
		if q.Get("repositoryId") != "" {
			t.Errorf("repositoryId must never be sent, got %q", q.Get("repositoryId"))
		}
		if q.Get("refName") != "" {
			t.Errorf("refName must never be sent, got %q", q.Get("refName"))
		}
		if q.Get("policyType") != "abc123" {
			t.Errorf("policyType = %q", q.Get("policyType"))
		}
		if q.Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q, want %q", q.Get("continuationToken"), "tok-1")
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"isEnabled":true,"isBlocking":true}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListConfigurations(context.Background(), "proj", "abc123", "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 1 {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListConfigurations_OmitsPolicyTypeWhenEmpty(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("policyType") != "" || q.Has("continuationToken") {
			t.Errorf("expected no policyType/continuationToken, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, _, err := svc.ListConfigurations(context.Background(), "proj", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestListConfigurations_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"access denied"}`))
	})
	defer srv.Close()

	_, _, err := svc.ListConfigurations(context.Background(), "proj", "", "")
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T: %v", err, err)
	}
	if apiErr.StatusCode != http.StatusForbidden {
		t.Errorf("status = %d", apiErr.StatusCode)
	}
}

func TestGetConfiguration(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/policy/configurations/7" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":7,"isEnabled":true,"isBlocking":false,"url":"https://example/7"}`))
	})
	defer srv.Close()

	out, err := svc.GetConfiguration(context.Background(), "proj", 7)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 7 || !out.IsEnabled || out.IsBlocking {
		t.Errorf("got %+v", out)
	}
}

func TestGetConfiguration_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, err := svc.GetConfiguration(context.Background(), "proj", 7); err == nil {
		t.Fatal("expected error")
	}
}

func TestListTypes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/policy/types" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"abc","displayName":"Minimum reviewers"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListTypes(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "abc" || out[0].DisplayName != "Minimum reviewers" {
		t.Errorf("got %+v", out)
	}
}

func TestCreateConfiguration(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/policy/configurations" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":9,"isEnabled":true,"isBlocking":true}`))
	})
	defer srv.Close()

	in := map[string]any{
		"isEnabled":  true,
		"isBlocking": true,
		"type":       map[string]any{"id": "abc123"},
	}
	out, err := svc.CreateConfiguration(context.Background(), "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 9 {
		t.Errorf("got %+v", out)
	}
	if body["isEnabled"] != true || body["isBlocking"] != true {
		t.Errorf("body = %v", body)
	}
}

func TestUpdateConfiguration_UsesPUT(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj/_apis/policy/configurations/9" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":9,"isEnabled":false,"isBlocking":true}`))
	})
	defer srv.Close()

	in := map[string]any{"isEnabled": false}
	out, err := svc.UpdateConfiguration(context.Background(), "proj", 9, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.IsEnabled {
		t.Errorf("got %+v", out)
	}
	if body["isEnabled"] != false {
		t.Errorf("body = %v", body)
	}
}

func TestDeleteConfiguration(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/_apis/policy/configurations/9" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeleteConfiguration(context.Background(), "proj", 9); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteConfiguration_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":"in use"}`))
	})
	defer srv.Close()

	if err := svc.DeleteConfiguration(context.Background(), "proj", 9); err == nil {
		t.Fatal("expected error")
	}
}

// ListEvaluations must build the artifactId in the documented
// vstfs:///CodeReview/CodeReviewId/{projectId}/{pullRequestId} format.
func TestListEvaluations_BuildsArtifactID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/policy/evaluations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		want := "vstfs:///CodeReview/CodeReviewId/11111111-2222-3333-4444-555555555555/42"
		if got := r.URL.Query().Get("artifactId"); got != want {
			t.Errorf("artifactId = %q, want %q", got, want)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"evaluationId":"e1","status":"approved"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListEvaluations(context.Background(), "proj", "11111111-2222-3333-4444-555555555555", 42)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].EvaluationID != "e1" || out[0].Status != "approved" {
		t.Errorf("got %+v", out)
	}
}

func TestListEvaluations_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad artifact"}`))
	})
	defer srv.Close()

	if _, err := svc.ListEvaluations(context.Background(), "proj", "bad", 1); err == nil {
		t.Fatal("expected error")
	}
}

// These tests exercise the MCP tool handler layer: input struct -> service ->
// structured output (including ListResult wrapping), with a nil request. They
// exist because the service-level tests above can't catch an input field that
// is defined on the Input struct but never wired through to the service call.

func TestHandler_listConfigurations(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-listcfg/_apis/policy/configurations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("policyType"); got != "typeX" {
			t.Errorf("policyType = %q", got)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"isEnabled":true,"isBlocking":true}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listConfigurations(context.Background(), nil, ListConfigurationsInput{
		Project: "proj-listcfg", PolicyType: "typeX",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 1 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listConfigurations_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"access denied"}`))
	})
	defer srv.Close()

	if _, _, err := svc.listConfigurations(context.Background(), nil, ListConfigurationsInput{Project: "proj-listcfg"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getConfiguration(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-getcfg/_apis/policy/configurations/55" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":55,"isEnabled":true,"isBlocking":false,"url":"https://example/55"}`))
	})
	defer srv.Close()

	_, out, err := svc.getConfiguration(context.Background(), nil, GetConfigurationInput{Project: "proj-getcfg", ConfigurationID: 55})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 55 || !out.IsEnabled || out.IsBlocking {
		t.Errorf("config = %+v", out)
	}
}

func TestHandler_listTypes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-types/_apis/policy/types" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"abc","displayName":"Minimum reviewers"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listTypes(context.Background(), nil, ListTypesInput{Project: "proj-types"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "abc" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_createConfiguration(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-createcfg/_apis/policy/configurations" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":9,"isEnabled":true,"isBlocking":true}`))
	})
	defer srv.Close()

	in := map[string]any{
		"isEnabled":  true,
		"isBlocking": true,
		"type":       map[string]any{"id": "abc123"},
	}
	_, out, err := svc.createConfiguration(context.Background(), nil, CreateConfigurationInput{Project: "proj-createcfg", Body: in})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 9 {
		t.Errorf("config = %+v", out)
	}
	if body["isEnabled"] != true || body["isBlocking"] != true {
		t.Errorf("body = %v", body)
	}
	typ, ok := body["type"].(map[string]any)
	if !ok || typ["id"] != "abc123" {
		t.Errorf("type = %v", body["type"])
	}
}

func TestHandler_updateConfiguration(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/proj-updatecfg/_apis/policy/configurations/77" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":77,"isEnabled":false,"isBlocking":true}`))
	})
	defer srv.Close()

	in := map[string]any{"isEnabled": false, "isBlocking": true}
	_, out, err := svc.updateConfiguration(context.Background(), nil, UpdateConfigurationInput{
		Project: "proj-updatecfg", ConfigurationID: 77, Body: in,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.IsEnabled || !out.IsBlocking {
		t.Errorf("config = %+v", out)
	}
	if body["isEnabled"] != false || body["isBlocking"] != true {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_deleteConfiguration(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/proj-deletecfg/_apis/policy/configurations/88" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.deleteConfiguration(context.Background(), nil, DeleteConfigurationInput{Project: "proj-deletecfg", ConfigurationID: 88})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_deleteConfiguration_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":"in use"}`))
	})
	defer srv.Close()

	if _, _, err := svc.deleteConfiguration(context.Background(), nil, DeleteConfigurationInput{Project: "proj-deletecfg", ConfigurationID: 88}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listEvaluations(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-evals/_apis/policy/evaluations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		want := "vstfs:///CodeReview/CodeReviewId/22222222-3333-4444-5555-666666666666/43"
		if got := r.URL.Query().Get("artifactId"); got != want {
			t.Errorf("artifactId = %q, want %q", got, want)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"evaluationId":"e2","status":"rejected"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listEvaluations(context.Background(), nil, ListEvaluationsInput{
		Project: "proj-evals", ProjectID: "22222222-3333-4444-5555-666666666666", PullRequestID: 43,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].EvaluationID != "e2" || out.Items[0].Status != "rejected" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listEvaluations_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"bad artifact"}`))
	})
	defer srv.Close()

	if _, _, err := svc.listEvaluations(context.Background(), nil, ListEvaluationsInput{Project: "proj-evals", ProjectID: "bad", PullRequestID: 1}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
