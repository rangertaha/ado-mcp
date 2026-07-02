// SPDX-License-Identifier: MIT

package operations

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// operations uses the primary organization host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

func TestGet_RequestsExpectedPathAndDecodes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/operations/op-123" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("api-version") != "7.1" {
			t.Errorf("api-version = %q", r.URL.Query().Get("api-version"))
		}
		_, _ = w.Write([]byte(`{"id":"op-123","status":"succeeded","url":"https://dev.azure.com/x","resultMessage":"done","detailedMessage":"all good"}`))
	})
	defer srv.Close()

	out, err := svc.Get(context.Background(), "op-123")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "op-123" || out.Status != "succeeded" || out.URL != "https://dev.azure.com/x" {
		t.Errorf("got %+v", out)
	}
	if out.ResultMessage != "done" || out.DetailedMessage != "all good" {
		t.Errorf("got %+v", out)
	}
}

func TestGet_EscapesOperationIDInPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/_apis/operations/op%2F123" {
			t.Errorf("escaped path = %q", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`{"id":"op/123","status":"queued"}`))
	})
	defer srv.Close()

	out, err := svc.Get(context.Background(), "op/123")
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "queued" {
		t.Errorf("got %+v", out)
	}
}

// --- Handler-layer tests ---

func TestHandler_get_RequestsExpectedOperationIDAndDecodes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/operations/handler-op-42" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"handler-op-42","status":"inProgress","url":"https://dev.azure.com/y","resultMessage":"working","detailedMessage":"still going"}`))
	})
	defer srv.Close()

	_, out, err := svc.get(context.Background(), nil, GetInput{OperationID: "handler-op-42"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "handler-op-42" || out.Status != "inProgress" {
		t.Errorf("out = %+v", out)
	}
	if out.URL != "https://dev.azure.com/y" || out.ResultMessage != "working" || out.DetailedMessage != "still going" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_get_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"operation not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	_, out, err := svc.get(context.Background(), nil, GetInput{OperationID: "missing"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestGet_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"operation not found"}`, http.StatusNotFound)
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
	if apiErr.Message != "operation not found" {
		t.Errorf("Message = %q", apiErr.Message)
	}
}
