// SPDX-License-Identifier: MIT

package deliveryplans

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

func TestListPlans_GetsProjectScopedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/work/plans" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"p1","name":"Roadmap"},{"id":"p2","name":"Q3 Plan","type":"deliverytimelineview"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListPlans(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].ID != "p1" || out[0].Name != "Roadmap" {
		t.Errorf("got %+v", out)
	}
	if out[1].Type != "deliverytimelineview" {
		t.Errorf("got %+v", out[1])
	}
}

func TestListPlans_PathEscapesProject(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/My%20Project/_apis/work/plans" {
			t.Errorf("path = %q", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListPlans(context.Background(), "My Project"); err != nil {
		t.Fatal(err)
	}
}

func TestListPlans_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.ListPlans(context.Background(), "proj"); err == nil {
		t.Fatal("expected error")
	}
}

func TestGetPlan_GetsProjectAndIDScopedPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/work/plans/p1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"p1","name":"Roadmap","revision":3}`))
	})
	defer srv.Close()

	out, err := svc.GetPlan(context.Background(), "proj", "p1")
	if err != nil {
		t.Fatal(err)
	}
	if out["id"] != "p1" || out["name"] != "Roadmap" {
		t.Errorf("got %+v", out)
	}
	if rev, ok := out["revision"].(float64); !ok || rev != 3 {
		t.Errorf("revision = %v", out["revision"])
	}
}

func TestGetPlan_PathEscapesIDs(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/My%20Project/_apis/work/plans/p%2F1" {
			t.Errorf("path = %q", r.URL.EscapedPath())
		}
		_, _ = w.Write([]byte(`{"id":"p/1"}`))
	})
	defer srv.Close()

	if _, err := svc.GetPlan(context.Background(), "My Project", "p/1"); err != nil {
		t.Fatal(err)
	}
}

func TestGetPlan_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, err := svc.GetPlan(context.Background(), "proj", "missing"); err == nil {
		t.Fatal("expected error")
	}
}

// --- Handler-layer tests ---

func TestHandler_listPlans_RequestsExpectedProjectAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/handler-proj/_apis/work/plans" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"id":"hp1","name":"Handler Plan 1"},{"id":"hp2","name":"Handler Plan 2"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listPlans(context.Background(), nil, ListPlansInput{Project: "handler-proj"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || len(out.Items) != 2 || out.Items[0].ID != "hp1" || out.Items[1].Name != "Handler Plan 2" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listPlans_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	_, _, err := svc.listPlans(context.Background(), nil, ListPlansInput{Project: "handler-proj"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getPlan_RequestsExpectedProjectAndIDAndDecodes(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/handler-proj/_apis/work/plans/hp1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"hp1","name":"Handler Plan 1","revision":9}`))
	})
	defer srv.Close()

	_, out, err := svc.getPlan(context.Background(), nil, GetPlanInput{Project: "handler-proj", ID: "hp1"})
	if err != nil {
		t.Fatal(err)
	}
	if out["id"] != "hp1" || out["name"] != "Handler Plan 1" {
		t.Errorf("out = %+v", out)
	}
	if rev, ok := out["revision"].(float64); !ok || rev != 9 {
		t.Errorf("revision = %v", out["revision"])
	}
}

func TestHandler_getPlan_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	_, out, err := svc.getPlan(context.Background(), nil, GetPlanInput{Project: "handler-proj", ID: "missing"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil result on error, got %+v", out)
	}
}
