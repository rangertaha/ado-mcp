// SPDX-License-Identifier: MIT

package extension

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// These tests exercise the MCP tool handler layer: input struct -> service ->
// structured output (including ListResult wrapping), with a nil request. They
// pin every Input field to a distinct value and assert it reaches the HTTP
// request, which catches fields that are defined but never wired through to
// the service call.

func TestHandler_listInstalled_ForwardsAllFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("includeDisabledExtensions") != "true" {
			t.Errorf("includeDisabledExtensions = %q", q.Get("includeDisabledExtensions"))
		}
		if q.Get("includeErrors") != "true" {
			t.Errorf("includeErrors = %q", q.Get("includeErrors"))
		}
		if q.Get("includeInstallationIssues") != "true" {
			t.Errorf("includeInstallationIssues = %q", q.Get("includeInstallationIssues"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"extensionId":"ext1","extensionName":"Ext One"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listInstalled(context.Background(), nil, ListInstalledInput{
		IncludeDisabled:           true,
		IncludeErrors:             true,
		IncludeInstallationIssues: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ExtensionID != "ext1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listInstalled_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listInstalled(context.Background(), nil, ListInstalledInput{})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_get_UsesBothIdentifiers(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/extensionmanagement/installedextensionsbyname/pub-x/ext-y" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"extensionId":"ext-y","publisherId":"pub-x","version":"3.0.0"}`))
	})
	defer srv.Close()

	_, out, err := svc.get(context.Background(), nil, GetInput{PublisherID: "pub-x", ExtensionID: "ext-y"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Version != "3.0.0" {
		t.Errorf("get output = %+v", out)
	}
}

func TestHandler_install_UsesBothNames(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/extensionmanagement/installedextensionsbyname/pub-a/ext-b" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"extensionId":"ext-b","publisherId":"pub-a"}`))
	})
	defer srv.Close()

	_, out, err := svc.install(context.Background(), nil, InstallInput{PublisherName: "pub-a", ExtensionName: "ext-b"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ExtensionID != "ext-b" {
		t.Errorf("install output = %+v", out)
	}
}

func TestHandler_uninstall_ReturnsEmptyStructOnSuccess(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("method = %q", r.Method)
		}
		if r.URL.Path != "/_apis/extensionmanagement/installedextensionsbyname/pub-c/ext-d" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.uninstall(context.Background(), nil, UninstallInput{PublisherName: "pub-c", ExtensionName: "ext-d"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_uninstall_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, out, err := svc.uninstall(context.Background(), nil, UninstallInput{PublisherName: "pub-c", ExtensionName: "ext-d"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

// TestHandler_setState_EnabledTrue_SendsNoneFlag and
// TestHandler_setState_EnabledFalse_SendsDisabledFlag verify, at the handler
// layer (not just the service layer), that SetStateInput.Enabled is actually
// wired through to the enabled->flags translation. This is the exact bug
// class this suite targets: an input field that's defined but never passed on.
func TestHandler_setState_EnabledTrue_SendsNoneFlag(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"extensionId":"ext-f","publisherId":"pub-e"}`))
			return
		case http.MethodPatch:
			if r.URL.Path != "/_apis/extensionmanagement/installedextensions" {
				t.Errorf("path = %q, want no publisher/extension segments", r.URL.Path)
			}
		default:
			t.Errorf("method = %q", r.Method)
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &body); err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(`{"extensionId":"ext-f","publisherId":"pub-e"}`))
	})
	defer srv.Close()

	_, out, err := svc.setState(context.Background(), nil, SetStateInput{
		PublisherName: "pub-e", ExtensionName: "ext-f", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ExtensionID != "ext-f" {
		t.Errorf("setState output = %+v", out)
	}
	installState, ok := body["installState"].(map[string]any)
	if !ok {
		t.Fatalf("installState missing or wrong type: %v", body)
	}
	if installState["flags"] != "none" {
		t.Errorf("flags = %v, want %q", installState["flags"], "none")
	}
}

func TestHandler_setState_EnabledFalse_SendsDisabledFlag(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"extensionId":"ext-f","publisherId":"pub-e"}`))
			return
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &body); err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(`{"extensionId":"ext-f","publisherId":"pub-e"}`))
	})
	defer srv.Close()

	_, _, err := svc.setState(context.Background(), nil, SetStateInput{
		PublisherName: "pub-e", ExtensionName: "ext-f", Enabled: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	installState, ok := body["installState"].(map[string]any)
	if !ok {
		t.Fatalf("installState missing or wrong type: %v", body)
	}
	if installState["flags"] != "disabled" {
		t.Errorf("flags = %v, want %q", installState["flags"], "disabled")
	}
}

func TestHandler_setState_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"forbidden"}`))
	})
	defer srv.Close()

	_, out, err := svc.setState(context.Background(), nil, SetStateInput{PublisherName: "pub-e", ExtensionName: "ext-f", Enabled: true})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}
