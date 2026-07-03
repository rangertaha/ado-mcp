// SPDX-License-Identifier: MIT

package advsec

import (
	"context"
	"net/http"
	"testing"
)

// These tests exercise the MCP tool handler layer: input struct -> service ->
// structured output (including ListResult wrapping), with a nil request. They
// pin every Input field to a distinct value and assert it reaches the HTTP
// request, which catches fields that are defined but never wired through to
// the service call.

func TestHandler_listAlerts_ForwardsAllFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-h/_apis/alert/repositories/repo-h/alerts" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("criteria.alertType") != "secret" {
			t.Errorf("criteria.alertType = %q", q.Get("criteria.alertType"))
		}
		if q.Get("criteria.states") != "dismissed" {
			t.Errorf("criteria.states = %q", q.Get("criteria.states"))
		}
		if q.Get("criteria.severities") != "critical" {
			t.Errorf("criteria.severities = %q", q.Get("criteria.severities"))
		}
		if q.Get("criteria.ref") != "refs/heads/handler-branch" {
			t.Errorf("criteria.ref = %q", q.Get("criteria.ref"))
		}
		if q.Get("criteria.onlyDefaultBranch") != "true" {
			t.Errorf("criteria.onlyDefaultBranch = %q", q.Get("criteria.onlyDefaultBranch"))
		}
		if q.Get("continuationToken") != "tok-handler" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		if q.Get("top") != "7" {
			t.Errorf("top = %q", q.Get("top"))
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-handler-next")
		_, _ = w.Write([]byte(`[{"alertId":9,"title":"handler alert","alertType":"secret","state":"dismissed","severity":"critical"}]`))
	})
	defer srv.Close()

	_, out, err := svc.listAlerts(context.Background(), nil, ListAlertsInput{
		Project:           "proj-h",
		Repository:        "repo-h",
		AlertType:         "secret",
		States:            "dismissed",
		Severities:        "critical",
		Ref:               "refs/heads/handler-branch",
		OnlyDefaultBranch: true,
		ContinuationToken: "tok-handler",
		Top:               7,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].AlertID != 9 || out.Items[0].Title != "handler alert" {
		t.Errorf("PagedListResult = %+v", out)
	}
	if out.ContinuationToken != "tok-handler-next" {
		t.Errorf("ContinuationToken = %q, want %q", out.ContinuationToken, "tok-handler-next")
	}
}

func TestHandler_listAlerts_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listAlerts(context.Background(), nil, ListAlertsInput{Project: "proj-h", Repository: "repo-h"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getAlert_UsesAllFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-g/_apis/alert/repositories/repo-g/alerts/123" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"alertId":123,"title":"handler get","alertType":"code","state":"active","severity":"medium"}`))
	})
	defer srv.Close()

	_, out, err := svc.getAlert(context.Background(), nil, GetAlertInput{Project: "proj-g", Repository: "repo-g", AlertID: 123})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.AlertID != 123 || out.Title != "handler get" {
		t.Errorf("getAlert output = %+v", out)
	}
}

func TestHandler_getAlert_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, out, err := svc.getAlert(context.Background(), nil, GetAlertInput{Project: "proj-g", Repository: "repo-g", AlertID: 999})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}
