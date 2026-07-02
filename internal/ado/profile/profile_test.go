// SPDX-License-Identifier: MIT

package profile

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// profile uses the Graph/Identity (VSSPS) host client.
func newTestClients(t *testing.T, h http.HandlerFunc) (*ado.Clients, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &ado.Clients{VSSPS: c}, srv
}

func TestGetMe_RequestsExpectedPathAndDecodes(t *testing.T) {
	clients, srv := newTestClients(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/profile/profiles/me" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if v := r.URL.Query().Get("api-version"); v != "7.1-preview.3" {
			t.Errorf("api-version = %q, want %q", v, "7.1-preview.3")
		}
		_, _ = w.Write([]byte(`{"id":"user-1","displayName":"Ada Lovelace","emailAddress":"ada@example.com","publicAlias":"ada","coreRevision":3,"timeStamp":"2024-01-01T00:00:00Z","revision":5}`))
	})
	defer srv.Close()

	svc := &service{c: clients}
	out, err := svc.GetMe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "user-1" || out.DisplayName != "Ada Lovelace" || out.EmailAddress != "ada@example.com" {
		t.Errorf("got %+v", out)
	}
	if out.PublicAlias != "ada" || out.CoreRevision != 3 || out.Revision != 5 || out.TimeStamp != "2024-01-01T00:00:00Z" {
		t.Errorf("got %+v", out)
	}
}

// --- Handler-layer tests ---

func TestHandler_getMe_RequestsExpectedPathAndDecodes(t *testing.T) {
	clients, srv := newTestClients(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/profile/profiles/me" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		if v := r.URL.Query().Get("api-version"); v != "7.1-preview.3" {
			t.Errorf("api-version = %q, want %q", v, "7.1-preview.3")
		}
		_, _ = w.Write([]byte(`{"id":"handler-user","displayName":"Handler User","emailAddress":"handler@example.com","publicAlias":"hu","coreRevision":7,"timeStamp":"2026-02-02T00:00:00Z","revision":9}`))
	})
	defer srv.Close()

	svc := &service{c: clients}
	_, out, err := svc.getMe(context.Background(), nil, EmptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "handler-user" || out.DisplayName != "Handler User" || out.EmailAddress != "handler@example.com" {
		t.Errorf("out = %+v", out)
	}
	if out.PublicAlias != "hu" || out.CoreRevision != 7 || out.Revision != 9 || out.TimeStamp != "2026-02-02T00:00:00Z" {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_getMe_PropagatesError(t *testing.T) {
	clients, srv := newTestClients(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"unauthorized"}`, http.StatusUnauthorized)
	})
	defer srv.Close()

	svc := &service{c: clients}
	_, out, err := svc.getMe(context.Background(), nil, EmptyInput{})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}

func TestGetMe_PropagatesAPIError(t *testing.T) {
	clients, srv := newTestClients(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"unauthorized"}`, http.StatusUnauthorized)
	})
	defer srv.Close()

	svc := &service{c: clients}
	out, err := svc.GetMe(context.Background())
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
	if apiErr.StatusCode != http.StatusUnauthorized {
		t.Errorf("StatusCode = %d", apiErr.StatusCode)
	}
	if apiErr.Message != "unauthorized" {
		t.Errorf("Message = %q", apiErr.Message)
	}
}

func TestCheck_DelegatesToGetMe(t *testing.T) {
	clients, srv := newTestClients(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/profile/profiles/me" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"user-2","displayName":"Grace Hopper"}`))
	})
	defer srv.Close()

	out, err := Check(context.Background(), clients)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "user-2" || out.DisplayName != "Grace Hopper" {
		t.Errorf("got %+v", out)
	}
}

func TestCheck_PropagatesAPIError(t *testing.T) {
	clients, srv := newTestClients(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	out, err := Check(context.Background(), clients)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}
