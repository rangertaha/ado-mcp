// SPDX-License-Identifier: MIT

package identities

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// identities reaches the legacy Identity host, wired through ado.Clients.VSSPS.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{VSSPS: c}}, srv
}

func TestRead_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/identities" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("searchFilter") != "General" {
			t.Errorf("searchFilter = %q", q.Get("searchFilter"))
		}
		if q.Get("filterValue") != "jane" {
			t.Errorf("filterValue = %q", q.Get("filterValue"))
		}
		if q.Get("descriptors") != "aad.abc,aad.def" {
			t.Errorf("descriptors = %q", q.Get("descriptors"))
		}
		if q.Get("queryMembership") != "Expanded" {
			t.Errorf("queryMembership = %q", q.Get("queryMembership"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"id-1","descriptor":"aad.abc","isActive":true}]}`))
	})
	defer srv.Close()

	out, err := svc.Read(context.Background(), "General", "jane", "aad.abc,aad.def", "Expanded")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "id-1" || !out[0].IsActive {
		t.Errorf("got %+v", out)
	}
}

func TestRead_NoFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("searchFilter") || q.Has("filterValue") || q.Has("descriptors") || q.Has("queryMembership") {
			t.Errorf("unexpected filter keys in query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, err := svc.Read(context.Background(), "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
}

func TestRead_PartialFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("searchFilter") != "AccountName" {
			t.Errorf("searchFilter = %q", q.Get("searchFilter"))
		}
		if q.Has("filterValue") || q.Has("descriptors") || q.Has("queryMembership") {
			t.Errorf("unexpected filter keys in query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.Read(context.Background(), "AccountName", "", "", ""); err != nil {
		t.Fatal(err)
	}
}

func TestRead_DecodesMembershipFields(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"id-1","descriptor":"aad.abc","subjectDescriptor":"aad.sub","providerDisplayName":"Jane Doe","isActive":true,"members":["aad.m1"],"memberOf":["aad.g1"],"properties":{"Account":{"$value":"jane"}}}]}`))
	})
	defer srv.Close()

	out, err := svc.Read(context.Background(), "", "", "", "Direct")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("got %+v", out)
	}
	id := out[0]
	if id.SubjectDescriptor != "aad.sub" || id.ProviderDisplayName != "Jane Doe" {
		t.Errorf("got %+v", id)
	}
	if id.Members == nil || id.MemberOf == nil || id.Properties == nil {
		t.Errorf("expected members/memberOf/properties to be decoded, got %+v", id)
	}
}

func TestRead_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"unauthorized"}`))
	})
	defer srv.Close()

	if _, err := svc.Read(context.Background(), "General", "jane", "", ""); err == nil {
		t.Fatal("expected error")
	}
}
