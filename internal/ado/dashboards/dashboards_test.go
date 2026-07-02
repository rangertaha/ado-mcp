// SPDX-License-Identifier: MIT

package dashboards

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

// dashboards uses the primary organization host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

// --- ListDashboards ---

func TestListDashboards_GetsExpectedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/team-a/_apis/dashboard/dashboards" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"d1","name":"Overview"},{"id":"d2","name":"Sprint"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListDashboards(context.Background(), "proj", "team-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].ID != "d1" || out[0].Name != "Overview" || out[1].ID != "d2" {
		t.Errorf("got %+v", out)
	}
}

func TestListDashboards_EscapesProjectAndTeam(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/my%20proj/my%20team/_apis/dashboard/dashboards" {
			t.Errorf("escaped path = %q", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListDashboards(context.Background(), "my proj", "my team"); err != nil {
		t.Fatal(err)
	}
}

func TestListDashboards_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"project not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	out, err := svc.ListDashboards(context.Background(), "bogus", "team-a")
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
	if apiErr.Message != "project not found" {
		t.Errorf("Message = %q", apiErr.Message)
	}
}

// --- GetDashboard ---

func TestGetDashboard_GetsExpectedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/team-a/_apis/dashboard/dashboards/d1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"d1","name":"Overview","description":"desc","ownerId":"team-a","position":1}`))
	})
	defer srv.Close()

	out, err := svc.GetDashboard(context.Background(), "proj", "team-a", "d1")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "d1" || out.Name != "Overview" || out.Description != "desc" || out.OwnerID != "team-a" || out.Position != 1 {
		t.Errorf("got %+v", out)
	}
}

func TestGetDashboard_EscapesDashboardID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/proj/team-a/_apis/dashboard/dashboards/id%2Fwith%2Fslash" {
			t.Errorf("escaped path = %q", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`{"id":"id/with/slash","name":"n"}`))
	})
	defer srv.Close()

	out, err := svc.GetDashboard(context.Background(), "proj", "team-a", "id/with/slash")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "id/with/slash" {
		t.Errorf("got %+v", out)
	}
}

func TestGetDashboard_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"dashboard not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	out, err := svc.GetDashboard(context.Background(), "proj", "team-a", "missing")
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

// --- CreateDashboard ---

func TestCreateDashboard_PostsNameBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/team-a/_apis/dashboard/dashboards" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":"d3","name":"New Dashboard"}`))
	})
	defer srv.Close()

	out, err := svc.CreateDashboard(context.Background(), "proj", "team-a", "New Dashboard")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "d3" || out.Name != "New Dashboard" {
		t.Errorf("got %+v", out)
	}
	if len(body) != 1 || body["name"] != "New Dashboard" {
		t.Errorf("body = %v", body)
	}
}

func TestCreateDashboard_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"bad request"}`, http.StatusBadRequest)
	})
	defer srv.Close()

	out, err := svc.CreateDashboard(context.Background(), "proj", "team-a", "")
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

// --- DeleteDashboard ---

func TestDeleteDashboard_DeletesExpectedPath(t *testing.T) {
	called := false
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/team-a/_apis/dashboard/dashboards/d1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeleteDashboard(context.Background(), "proj", "team-a", "d1"); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("expected server to be called")
	}
}

func TestDeleteDashboard_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"cannot delete"}`, http.StatusForbidden)
	})
	defer srv.Close()

	err := svc.DeleteDashboard(context.Background(), "proj", "team-a", "d1")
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

// --- ListWidgets ---

func TestListWidgets_GetsExpectedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/team-a/_apis/dashboard/dashboards/d1/widgets" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"w1","name":"Burndown","contributionId":"ms.vss-dashboards.burndown"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListWidgets(context.Background(), "proj", "team-a", "d1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "w1" || out[0].Name != "Burndown" || out[0].ContributionID != "ms.vss-dashboards.burndown" {
		t.Errorf("got %+v", out)
	}
}

func TestListWidgets_EscapesDashboardID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/proj/team-a/_apis/dashboard/dashboards/id%20with%20space/widgets" {
			t.Errorf("escaped path = %q", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListWidgets(context.Background(), "proj", "team-a", "id with space"); err != nil {
		t.Fatal(err)
	}
}

func TestListWidgets_PropagatesAPIError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"widgets unavailable"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	out, err := svc.ListWidgets(context.Background(), "proj", "team-a", "d1")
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
