// SPDX-License-Identifier: MIT

package release

import (
	"context"
	"net/http"
	"testing"
)

// Handler-layer tests: input struct -> service (VSRM host) -> structured output.

func TestHandler_listReleases_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":11,"name":"R-11","status":"active"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listReleases(context.Background(), nil, ListReleasesInput{Project: "p", DefinitionID: 9, Top: 3})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 11 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_createRelease_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":12,"name":"R-12"}`))
	})
	defer srv.Close()

	_, out, err := svc.createRelease(context.Background(), nil, CreateReleaseInput{Project: "p", DefinitionID: 9, Description: "go"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 12 {
		t.Errorf("release = %+v", out)
	}
}

func TestHandler_updateApproval_ReturnsPointer(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":55,"status":"approved"}`))
	})
	defer srv.Close()

	_, out, err := svc.updateApproval(context.Background(), nil, UpdateApprovalInput{Project: "p", ApprovalID: 55, Status: "approved", Comments: "ok"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Status != "approved" {
		t.Errorf("approval = %+v", out)
	}
}

func TestHandler_listApprovals_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"access denied"}`))
	})
	defer srv.Close()

	_, _, err := svc.listApprovals(context.Background(), nil, ListApprovalsInput{Project: "p", StatusFilter: "pending"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getDefinition_ReturnsRawMap(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":4,"name":"Prod-Release"}`))
	})
	defer srv.Close()

	_, out, err := svc.getDefinition(context.Background(), nil, DefinitionInput{Project: "p", DefinitionID: 4})
	if err != nil {
		t.Fatal(err)
	}
	if out["id"].(float64) != 4 {
		t.Errorf("out = %+v", out)
	}
}

func TestHandler_deleteDefinition_ReturnsEmptyStructOnSuccess(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.deleteDefinition(context.Background(), nil, DefinitionInput{Project: "p", DefinitionID: 4})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_deleteDefinition_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, out, err := svc.deleteDefinition(context.Background(), nil, DefinitionInput{Project: "p", DefinitionID: 4})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}
