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
