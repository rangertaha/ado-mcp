// SPDX-License-Identifier: MIT

package servicehooks

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// These tests exercise the MCP tool handler layer: Input struct -> service ->
// structured output, with a nil request. They verify every input field is
// actually wired through to the HTTP request, not just that the service
// methods work when called directly.

func TestHandler_listSubscriptions_ForwardsAllFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/hooks/subscriptions" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("publisherId") != "tfs" {
			t.Errorf("publisherId = %q", q.Get("publisherId"))
		}
		if q.Get("eventType") != "git.push" {
			t.Errorf("eventType = %q", q.Get("eventType"))
		}
		if q.Get("consumerId") != "webHooks" {
			t.Errorf("consumerId = %q", q.Get("consumerId"))
		}
		if q.Get("consumerActionId") != "httpRequest" {
			t.Errorf("consumerActionId = %q", q.Get("consumerActionId"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"s1","eventType":"git.push"}]}`))
	})
	defer srv.Close()

	in := ListSubscriptionsInput{
		PublisherID:      "tfs",
		EventType:        "git.push",
		ConsumerID:       "webHooks",
		ConsumerActionID: "httpRequest",
	}
	_, out, err := svc.listSubscriptions(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "s1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listSubscriptions_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.listSubscriptions(context.Background(), nil, ListSubscriptionsInput{}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getSubscription_UsesSubscriptionID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/hooks/subscriptions/sub-9" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"sub-9","eventType":"build.complete"}`))
	})
	defer srv.Close()

	_, out, err := svc.getSubscription(context.Background(), nil, GetSubscriptionInput{SubscriptionID: "sub-9"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "sub-9" || out.EventType != "build.complete" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_createSubscription_SendsSubscriptionBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/hooks/subscriptions" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"sub-10","eventType":"git.push","publisherId":"tfs"}`))
	})
	defer srv.Close()

	in := CreateSubscriptionInput{
		Subscription: map[string]any{
			"publisherId": "tfs",
			"eventType":   "git.push",
			"consumerId":  "webHooks",
		},
	}
	_, out, err := svc.createSubscription(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "sub-10" {
		t.Errorf("out = %+v", out)
	}
	if body["publisherId"] != "tfs" || body["eventType"] != "git.push" || body["consumerId"] != "webHooks" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_createSubscription_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	if _, _, err := svc.createSubscription(context.Background(), nil, CreateSubscriptionInput{Subscription: map[string]any{}}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_deleteSubscription_UsesSubscriptionID(t *testing.T) {
	var gotMethod, gotPath string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.deleteSubscription(context.Background(), nil, DeleteSubscriptionInput{SubscriptionID: "sub-11"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
	if gotMethod != http.MethodDelete {
		t.Errorf("method = %q, want DELETE", gotMethod)
	}
	if gotPath != "/_apis/hooks/subscriptions/sub-11" {
		t.Errorf("path = %q", gotPath)
	}
}

func TestHandler_deleteSubscription_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, _, err := svc.deleteSubscription(context.Background(), nil, DeleteSubscriptionInput{SubscriptionID: "missing"}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listConsumers_ReturnsWrappedList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/hooks/consumers" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"webHooks","name":"Web Hooks"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listConsumers(context.Background(), nil, EmptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "webHooks" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_listConsumers_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.listConsumers(context.Background(), nil, EmptyInput{}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listPublishers_ReturnsWrappedList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/hooks/publishers" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"tfs","name":"Azure DevOps"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listPublishers(context.Background(), nil, EmptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "tfs" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_listPublishers_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, _, err := svc.listPublishers(context.Background(), nil, EmptyInput{}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
