// SPDX-License-Identifier: MIT

package graph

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

func TestHandler_listUsers_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("subjectTypes") != "aad,vsts" {
			t.Errorf("subjectTypes = %q", q.Get("subjectTypes"))
		}
		if q.Get("continuationToken") != "tok-users" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next-users")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"subjectKind":"user","displayName":"Jane Doe"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listUsers(context.Background(), nil, ListUsersInput{SubjectTypes: "aad,vsts", ContinuationToken: "tok-users"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].DisplayName != "Jane Doe" {
		t.Errorf("PagedListResult = %+v", out)
	}
	if out.ContinuationToken != "tok-next-users" {
		t.Errorf("ContinuationToken = %q, want %q (must surface the header token so callers can page)", out.ContinuationToken, "tok-next-users")
	}
}

func TestHandler_listUsers_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listUsers(context.Background(), nil, ListUsersInput{})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listGroups_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("subjectTypes") != "vssgp" {
			t.Errorf("subjectTypes = %q", q.Get("subjectTypes"))
		}
		if q.Get("continuationToken") != "tok-groups" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next-groups")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"subjectKind":"group","displayName":"Contributors"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listGroups(context.Background(), nil, ListGroupsInput{SubjectTypes: "vssgp", ContinuationToken: "tok-groups"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].DisplayName != "Contributors" {
		t.Errorf("PagedListResult = %+v", out)
	}
	if out.ContinuationToken != "tok-next-groups" {
		t.Errorf("ContinuationToken = %q, want %q (must surface the header token so callers can page)", out.ContinuationToken, "tok-next-groups")
	}
}

func TestHandler_listGroups_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listGroups(context.Background(), nil, ListGroupsInput{})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listMemberships_UsesSubjectAndDirection(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/graph/Memberships/aad.subject" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("direction") != "down" {
			t.Errorf("direction = %q", r.URL.Query().Get("direction"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"containerDescriptor":"vssgp.c","memberDescriptor":"aad.m"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listMemberships(context.Background(), nil, ListMembershipsInput{SubjectDescriptor: "aad.subject", Direction: "down"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ContainerDescriptor != "vssgp.c" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listMemberships_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, _, err := svc.listMemberships(context.Background(), nil, ListMembershipsInput{SubjectDescriptor: "aad.subject"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_addMembership_UsesBothDescriptors(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/graph/memberships/aad.member1/vssgp.container1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"containerDescriptor":"vssgp.container1","memberDescriptor":"aad.member1"}`))
	})
	defer srv.Close()

	_, out, err := svc.addMembership(context.Background(), nil, MembershipInput{SubjectDescriptor: "aad.member1", ContainerDescriptor: "vssgp.container1"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ContainerDescriptor != "vssgp.container1" || out.MemberDescriptor != "aad.member1" {
		t.Errorf("addMembership output = %+v", out)
	}
}

func TestHandler_addMembership_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"already a member"}`))
	})
	defer srv.Close()

	_, out, err := svc.addMembership(context.Background(), nil, MembershipInput{SubjectDescriptor: "aad.member1", ContainerDescriptor: "vssgp.container1"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

func TestHandler_removeMembership_UsesBothDescriptors(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/graph/memberships/aad.member2/vssgp.container2" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.removeMembership(context.Background(), nil, MembershipInput{SubjectDescriptor: "aad.member2", ContainerDescriptor: "vssgp.container2"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_removeMembership_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, out, err := svc.removeMembership(context.Background(), nil, MembershipInput{SubjectDescriptor: "aad.member2", ContainerDescriptor: "vssgp.container2"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

func TestHandler_getDescriptor_UsesStorageKey(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/graph/descriptors/S-1-9-key" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"value":"aad.resolved-key"}`))
	})
	defer srv.Close()

	_, out, err := svc.getDescriptor(context.Background(), nil, GetDescriptorInput{StorageKey: "S-1-9-key"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Value != "aad.resolved-key" {
		t.Errorf("getDescriptor output = %+v", out)
	}
}

func TestHandler_getDescriptor_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, out, err := svc.getDescriptor(context.Background(), nil, GetDescriptorInput{StorageKey: "S-1-9-key"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}
