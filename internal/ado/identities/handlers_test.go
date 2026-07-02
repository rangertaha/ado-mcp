// SPDX-License-Identifier: MIT

package identities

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

func TestHandler_read_ForwardsAllFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/identities" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("searchFilter") != "DisplayName" {
			t.Errorf("searchFilter = %q", q.Get("searchFilter"))
		}
		if q.Get("filterValue") != "jane-handler" {
			t.Errorf("filterValue = %q", q.Get("filterValue"))
		}
		if q.Get("descriptors") != "aad.h1,aad.h2" {
			t.Errorf("descriptors = %q", q.Get("descriptors"))
		}
		if q.Get("queryMembership") != "Direct" {
			t.Errorf("queryMembership = %q", q.Get("queryMembership"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"id-handler","descriptor":"aad.h1","isActive":true}]}`))
	})
	defer srv.Close()

	_, out, err := svc.read(context.Background(), nil, ReadInput{
		SearchFilter:    "DisplayName",
		FilterValue:     "jane-handler",
		Descriptors:     "aad.h1,aad.h2",
		QueryMembership: "Direct",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "id-handler" || !out.Items[0].IsActive {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_read_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"unauthorized"}`))
	})
	defer srv.Close()

	_, _, err := svc.read(context.Background(), nil, ReadInput{SearchFilter: "General"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
