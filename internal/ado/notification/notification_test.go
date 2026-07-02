// SPDX-License-Identifier: MIT

package notification

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// notification uses the primary Org host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

// --- ListSubscriptions ---

// TestListSubscriptions_QueryOnlyTargetID is a regression test: the real
// "Subscriptions - List" endpoint only supports targetId (plus ids/queryFlags,
// not exposed here). publisherId, subscriberId, and includeUnavailable are not
// real params on this GET endpoint and must never be sent.
func TestListSubscriptions_QueryOnlyTargetID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/notification/subscriptions" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("targetId") != "target-1" {
			t.Errorf("targetId = %q", q.Get("targetId"))
		}
		if q.Has("publisherId") || q.Has("subscriberId") || q.Has("includeUnavailable") {
			t.Errorf("query must not contain publisherId/subscriberId/includeUnavailable, got %q", r.URL.RawQuery)
		}
		for k := range q {
			if k != "targetId" && k != "api-version" {
				t.Errorf("unexpected query param %q in %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListSubscriptions(context.Background(), "target-1"); err != nil {
		t.Fatal(err)
	}
}

func TestListSubscriptions_EmptyTargetID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("targetId") {
			t.Errorf("expected no targetId param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListSubscriptions(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
}

func TestListSubscriptions_Decodes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"sub-1","description":"desc","status":"enabled"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListSubscriptions(context.Background(), "target-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "sub-1" || out[0].Status != "enabled" {
		t.Errorf("got %+v", out)
	}
}

func TestListSubscriptions_ErrorResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, err := svc.ListSubscriptions(context.Background(), "target-1"); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- GetSubscription ---

func TestGetSubscription_PathAndDecode(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/notification/subscriptions/sub-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"sub-1","description":"my sub","status":"enabled"}`))
	})
	defer srv.Close()

	out, err := svc.GetSubscription(context.Background(), "sub-1")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "sub-1" || out.Description != "my sub" {
		t.Errorf("got %+v", out)
	}
}

func TestGetSubscription_ErrorResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, err := svc.GetSubscription(context.Background(), "missing"); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- CreateSubscription ---

func TestCreateSubscription_PostsRawBody(t *testing.T) {
	var gotBody map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/notification/subscriptions" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_, _ = w.Write([]byte(`{"id":"sub-new","status":"enabled"}`))
	})
	defer srv.Close()

	body := map[string]any{
		"description": "notify me",
		"channel":     map[string]any{"type": "EmailHtml"},
	}
	out, err := svc.CreateSubscription(context.Background(), body)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "sub-new" {
		t.Errorf("id = %q", out.ID)
	}
	if gotBody["description"] != "notify me" {
		t.Errorf("body = %v", gotBody)
	}
}

func TestCreateSubscription_ErrorResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"invalid"}`))
	})
	defer srv.Close()

	if _, err := svc.CreateSubscription(context.Background(), map[string]any{}); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- UpdateSubscription ---

func TestUpdateSubscription_PatchesRawBody(t *testing.T) {
	var gotBody map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/_apis/notification/subscriptions/sub-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_, _ = w.Write([]byte(`{"id":"sub-1","status":"disabled"}`))
	})
	defer srv.Close()

	body := map[string]any{"status": "disabledByUser"}
	out, err := svc.UpdateSubscription(context.Background(), "sub-1", body)
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "disabled" {
		t.Errorf("status = %q", out.Status)
	}
	if gotBody["status"] != "disabledByUser" {
		t.Errorf("body = %v", gotBody)
	}
}

func TestUpdateSubscription_ErrorResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":"conflict"}`))
	})
	defer srv.Close()

	if _, err := svc.UpdateSubscription(context.Background(), "sub-1", map[string]any{}); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- DeleteSubscription ---

func TestDeleteSubscription_MethodAndPath(t *testing.T) {
	called := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/notification/subscriptions/sub-1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeleteSubscription(context.Background(), "sub-1"); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("handler was not called")
	}
}

func TestDeleteSubscription_ErrorResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if err := svc.DeleteSubscription(context.Background(), "missing"); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- ListEventTypes ---

func TestListEventTypes_Decodes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/notification/eventtypes" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"et-1","name":"Build Completed"},{"id":"et-2","name":"Code Pushed"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListEventTypes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].ID != "et-1" || out[1].Name != "Code Pushed" {
		t.Errorf("got %+v", out)
	}
}

func TestListEventTypes_ErrorResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, err := svc.ListEventTypes(context.Background()); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- Handler tests ---
// These exercise the MCP tool handler layer directly: Input struct -> service
// call -> structured output, verifying every input field reaches the HTTP
// request and the service's return value decodes correctly through the
// handler.

func TestHandler_listSubscriptions_WiresTargetID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("targetId") != "target-9" {
			t.Errorf("targetId = %q", r.URL.Query().Get("targetId"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"sub-9","status":"enabled"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listSubscriptions(context.Background(), nil, ListSubscriptionsInput{TargetID: "target-9"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "sub-9" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listSubscriptions_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listSubscriptions(context.Background(), nil, ListSubscriptionsInput{})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getSubscription_WiresSubscriptionID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/notification/subscriptions/sub-77" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"sub-77","description":"my sub 77"}`))
	})
	defer srv.Close()

	_, out, err := svc.getSubscription(context.Background(), nil, GetSubscriptionInput{SubscriptionID: "sub-77"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "sub-77" || out.Description != "my sub 77" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_getSubscription_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, _, err := svc.getSubscription(context.Background(), nil, GetSubscriptionInput{SubscriptionID: "missing"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_createSubscription_WiresBody(t *testing.T) {
	var gotBody map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/notification/subscriptions" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_, _ = w.Write([]byte(`{"id":"sub-new-h"}`))
	})
	defer srv.Close()

	in := CreateSubscriptionInput{Body: map[string]any{"description": "handler test", "channel": map[string]any{"type": "Slack"}}}
	_, out, err := svc.createSubscription(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "sub-new-h" {
		t.Errorf("out = %+v", out)
	}
	if gotBody["description"] != "handler test" {
		t.Errorf("body = %v", gotBody)
	}
}

func TestHandler_createSubscription_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"invalid"}`))
	})
	defer srv.Close()

	_, _, err := svc.createSubscription(context.Background(), nil, CreateSubscriptionInput{Body: map[string]any{}})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_updateSubscription_WiresSubscriptionIDAndBody(t *testing.T) {
	var gotBody map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/_apis/notification/subscriptions/sub-88" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		_, _ = w.Write([]byte(`{"id":"sub-88","status":"disabled"}`))
	})
	defer srv.Close()

	in := UpdateSubscriptionInput{SubscriptionID: "sub-88", Body: map[string]any{"status": "disabledByUser"}}
	_, out, err := svc.updateSubscription(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Status != "disabled" {
		t.Errorf("out = %+v", out)
	}
	if gotBody["status"] != "disabledByUser" {
		t.Errorf("body = %v", gotBody)
	}
}

func TestHandler_updateSubscription_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":"conflict"}`))
	})
	defer srv.Close()

	_, _, err := svc.updateSubscription(context.Background(), nil, UpdateSubscriptionInput{SubscriptionID: "sub-88", Body: map[string]any{}})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_deleteSubscription_WiresSubscriptionID(t *testing.T) {
	called := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete || r.URL.Path != "/_apis/notification/subscriptions/sub-99" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.deleteSubscription(context.Background(), nil, DeleteSubscriptionInput{SubscriptionID: "sub-99"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
	if !called {
		t.Fatal("handler was not called")
	}
}

func TestHandler_deleteSubscription_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, out, err := svc.deleteSubscription(context.Background(), nil, DeleteSubscriptionInput{SubscriptionID: "missing"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestHandler_listEventTypes_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/notification/eventtypes" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"et-9","name":"Work Item Updated"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listEventTypes(context.Background(), nil, EmptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Name != "Work Item Updated" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listEventTypes_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listEventTypes(context.Background(), nil, EmptyInput{})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
