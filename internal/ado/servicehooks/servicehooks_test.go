// SPDX-License-Identifier: MIT

package servicehooks

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// servicehooks uses the Org host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

func TestListSubscriptions_ForwardsFilters(t *testing.T) {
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
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"s1","eventType":"git.push","publisherId":"tfs"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListSubscriptions(context.Background(), "tfs", "git.push", "webHooks", "httpRequest")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "s1" || out[0].EventType != "git.push" || out[0].PublisherID != "tfs" {
		t.Errorf("got %+v", out)
	}
}

func TestListSubscriptions_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, k := range []string{"publisherId", "eventType", "consumerId", "consumerActionId"} {
			if q.Has(k) {
				t.Errorf("expected %q to be absent, query = %q", k, r.URL.RawQuery)
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, err := svc.ListSubscriptions(context.Background(), "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
}

func TestListSubscriptions_PartialFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("eventType") != "build.complete" {
			t.Errorf("eventType = %q", q.Get("eventType"))
		}
		if q.Has("publisherId") || q.Has("consumerId") || q.Has("consumerActionId") {
			t.Errorf("expected only eventType set, query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListSubscriptions(context.Background(), "", "build.complete", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestGetSubscription(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/hooks/subscriptions/s1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"s1","eventType":"git.push","consumerId":"webHooks","consumerActionId":"httpRequest","status":"enabled","publisherId":"tfs","url":"https://example.com"}`))
	})
	defer srv.Close()

	out, err := svc.GetSubscription(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "s1" || out.EventType != "git.push" || out.ConsumerID != "webHooks" ||
		out.ConsumerActionID != "httpRequest" || out.Status != "enabled" || out.PublisherID != "tfs" ||
		out.URL != "https://example.com" {
		t.Errorf("got %+v", out)
	}
}

func TestGetSubscription_NotFound(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"subscription not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	out, err := svc.GetSubscription(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected error")
	}
	if out != nil {
		t.Errorf("expected nil result, got %+v", out)
	}
	if !strings.Contains(err.Error(), "subscription not found") {
		t.Errorf("error = %v", err)
	}
}

func TestCreateSubscription_RawBodyPassthrough(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/_apis/hooks/subscriptions" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"s2","eventType":"git.push","publisherId":"tfs"}`))
	})
	defer srv.Close()

	reqBody := map[string]any{
		"publisherId": "tfs",
		"eventType":   "git.push",
		"consumerId":  "webHooks",
		"publisherInputs": map[string]any{
			"projectId": "proj-id",
		},
	}
	out, err := svc.CreateSubscription(context.Background(), reqBody)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "s2" || out.EventType != "git.push" {
		t.Errorf("got %+v", out)
	}
	if body["publisherId"] != "tfs" || body["eventType"] != "git.push" || body["consumerId"] != "webHooks" {
		t.Errorf("body = %v", body)
	}
	if _, ok := body["publisherInputs"]; !ok {
		t.Errorf("body missing publisherInputs: %v", body)
	}
}

func TestCreateSubscription_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"invalid subscription"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	out, err := svc.CreateSubscription(context.Background(), map[string]any{})
	if err == nil {
		t.Fatal("expected error")
	}
	if out != nil {
		t.Errorf("expected nil result, got %+v", out)
	}
	if !strings.Contains(err.Error(), "invalid subscription") {
		t.Errorf("error = %v", err)
	}
}

func TestDeleteSubscription(t *testing.T) {
	var gotMethod, gotPath string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeleteSubscription(context.Background(), "s1"); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodDelete {
		t.Errorf("method = %q, want DELETE", gotMethod)
	}
	if gotPath != "/_apis/hooks/subscriptions/s1" {
		t.Errorf("path = %q", gotPath)
	}
}

func TestDeleteSubscription_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"subscription not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	err := svc.DeleteSubscription(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "subscription not found") {
		t.Errorf("error = %v", err)
	}
}

func TestListConsumers(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/hooks/consumers" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"webHooks","name":"Web Hooks","description":"generic http","url":"https://example.com"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListConsumers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "webHooks" || out[0].Name != "Web Hooks" || out[0].Description != "generic http" || out[0].URL != "https://example.com" {
		t.Errorf("got %+v", out)
	}
}

func TestListConsumers_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"internal error"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	out, err := svc.ListConsumers(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	if out != nil {
		t.Errorf("expected nil result, got %+v", out)
	}
}

func TestListPublishers(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/hooks/publishers" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"tfs","name":"Azure DevOps","description":"core events","url":"https://example.com"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListPublishers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "tfs" || out[0].Name != "Azure DevOps" || out[0].Description != "core events" || out[0].URL != "https://example.com" {
		t.Errorf("got %+v", out)
	}
}

func TestListPublishers_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"internal error"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	out, err := svc.ListPublishers(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	if out != nil {
		t.Errorf("expected nil result, got %+v", out)
	}
}
