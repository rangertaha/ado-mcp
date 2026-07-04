// SPDX-License-Identifier: MIT

package extension

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// extension reaches a distinct host (extmgmt.dev.azure.com), wired through
// ado.Clients.ExtMgmt rather than .Org.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{ExtMgmt: c}}, srv
}

func TestListInstalled_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/extensionmanagement/installedextensions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		// includeDisabled maps to the "includeDisabledExtensions" query key, not
		// "includeDisabled" — this is easy to get wrong and worth pinning down.
		if q.Get("includeDisabledExtensions") != "true" {
			t.Errorf("includeDisabledExtensions = %q, query = %q", q.Get("includeDisabledExtensions"), r.URL.RawQuery)
		}
		if q.Has("includeDisabled") {
			t.Errorf("unexpected includeDisabled key in query = %q", r.URL.RawQuery)
		}
		if q.Get("includeErrors") != "true" {
			t.Errorf("includeErrors = %q", q.Get("includeErrors"))
		}
		if q.Get("includeInstallationIssues") != "true" {
			t.Errorf("includeInstallationIssues = %q", q.Get("includeInstallationIssues"))
		}
		if q.Get("api-version") != apiVersion {
			t.Errorf("api-version = %q, want %q", q.Get("api-version"), apiVersion)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"extensionId":"ext1","extensionName":"Ext One","publisherId":"pub1"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListInstalled(context.Background(), true, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ExtensionID != "ext1" || out[0].ExtensionName != "Ext One" {
		t.Errorf("got %+v", out)
	}
}

func TestListInstalled_NoFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("includeDisabledExtensions") || q.Has("includeDisabled") || q.Has("includeErrors") || q.Has("includeInstallationIssues") {
			t.Errorf("unexpected filter keys in query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, err := svc.ListInstalled(context.Background(), false, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
}

func TestListInstalled_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	if _, err := svc.ListInstalled(context.Background(), false, false, false); err == nil {
		t.Fatal("expected error")
	}
}

func TestGet_PathEscapesIdentifiers(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/extensionmanagement/installedextensionsbyname/pub one/ext one" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"extensionId":"ext one","publisherId":"pub one","version":"1.2.3"}`))
	})
	defer srv.Close()

	out, err := svc.Get(context.Background(), "pub one", "ext one")
	if err != nil {
		t.Fatal(err)
	}
	if out.Version != "1.2.3" {
		t.Errorf("got %+v", out)
	}
}

func TestGet_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if _, err := svc.Get(context.Background(), "pub", "ext"); err == nil {
		t.Fatal("expected error")
	}
}

func TestInstall_PostsToPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/extensionmanagement/installedextensionsbyname/pub1/ext1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"extensionId":"ext1","publisherId":"pub1","version":"2.0.0"}`))
	})
	defer srv.Close()

	out, err := svc.Install(context.Background(), "pub1", "ext1")
	if err != nil {
		t.Fatal(err)
	}
	if out.Version != "2.0.0" {
		t.Errorf("got %+v", out)
	}
}

func TestInstall_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"already installed"}`))
	})
	defer srv.Close()

	if _, err := svc.Install(context.Background(), "pub1", "ext1"); err == nil {
		t.Fatal("expected error")
	}
}

func TestUninstall_DeletesPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/extensionmanagement/installedextensionsbyname/pub1/ext1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.Uninstall(context.Background(), "pub1", "ext1"); err != nil {
		t.Fatal(err)
	}
}

func TestUninstall_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	if err := svc.Uninstall(context.Background(), "pub1", "ext1"); err == nil {
		t.Fatal("expected error")
	}
}

// TestSetState_Enabled_SendsNoneFlag and TestSetState_Disabled_SendsDisabledFlag
// pin the critical enabled<->flags mapping in both directions:
// enabled=true -> {"installState":{"flags":"none"}}
// enabled=false -> {"installState":{"flags":"disabled"}}
//
// They also lock in the real "Installed Extensions - Update" shape: no
// publisher/extension path segments (unlike the ByName family used by
// Get/Install/Uninstall), and a full InstalledExtension body (not just
// installState) -- confirmed against Microsoft's REST API docs. SetState gets
// the current extension first, so each test mocks a GET then a PATCH.
func TestSetState_Enabled_SendsNoneFlag(t *testing.T) {
	var body map[string]any
	calls := 0
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.Method {
		case http.MethodGet:
			if r.URL.Path != "/_apis/extensionmanagement/installedextensionsbyname/pub1/ext1" {
				t.Errorf("GET path = %q", r.URL.Path)
			}
			_, _ = w.Write([]byte(`{"extensionId":"ext1","publisherId":"pub1","publisherName":"pub1"}`))
		case http.MethodPatch:
			if r.URL.Path != "/_apis/extensionmanagement/installedextensions" {
				t.Errorf("PATCH path = %q, want no publisher/extension segments", r.URL.Path)
			}
			b, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(b, &body); err != nil {
				t.Fatal(err)
			}
			if body["extensionId"] != "ext1" {
				t.Errorf("PATCH body missing the full extension object: %v", body)
			}
			_, _ = w.Write([]byte(`{"extensionId":"ext1","publisherId":"pub1"}`))
		default:
			t.Errorf("method = %q", r.Method)
		}
	})
	defer srv.Close()

	out, err := svc.SetState(context.Background(), "pub1", "ext1", true)
	if err != nil {
		t.Fatal(err)
	}
	if out.ExtensionID != "ext1" {
		t.Errorf("got %+v", out)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2 (GET then PATCH)", calls)
	}

	installState, ok := body["installState"].(map[string]any)
	if !ok {
		t.Fatalf("installState missing or wrong type: %v", body)
	}
	if installState["flags"] != "none" {
		t.Errorf("flags = %v, want %q", installState["flags"], "none")
	}
}

func TestSetState_Disabled_SendsDisabledFlag(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"extensionId":"ext1","publisherId":"pub1","publisherName":"pub1"}`))
		case http.MethodPatch:
			b, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(b, &body); err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(`{"extensionId":"ext1","publisherId":"pub1"}`))
		default:
			t.Errorf("method = %q", r.Method)
		}
	})
	defer srv.Close()

	out, err := svc.SetState(context.Background(), "pub1", "ext1", false)
	if err != nil {
		t.Fatal(err)
	}
	if out.ExtensionID != "ext1" {
		t.Errorf("got %+v", out)
	}

	installState, ok := body["installState"].(map[string]any)
	if !ok {
		t.Fatalf("installState missing or wrong type: %v", body)
	}
	if installState["flags"] != "disabled" {
		t.Errorf("flags = %v, want %q", installState["flags"], "disabled")
	}
}

func TestSetState_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"forbidden"}`))
	})
	defer srv.Close()

	if _, err := svc.SetState(context.Background(), "pub1", "ext1", true); err == nil {
		t.Fatal("expected error")
	}
}
