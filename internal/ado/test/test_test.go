// SPDX-License-Identifier: MIT

package test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// newTestService builds a service backed by an httptest server, following the
// pattern established in internal/ado/release/release_test.go.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Org: c}}, srv
}

func TestListPlans(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/proj/_apis/testplan/plans" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"Plan A","state":"Active"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListPlans(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 1 || out[0].Name != "Plan A" {
		t.Errorf("got %+v", out)
	}
}

func TestListPlans_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"access denied"}`))
	})
	defer srv.Close()

	_, err := svc.ListPlans(context.Background(), "proj")
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *client.APIError, got %T: %v", err, err)
	}
	if apiErr.StatusCode != http.StatusForbidden {
		t.Errorf("status = %d", apiErr.StatusCode)
	}
}

func TestListSuites(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/testplan/Plans/5/suites" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":2,"name":"Suite A"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListSuites(context.Background(), "proj", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 2 {
		t.Errorf("got %+v", out)
	}
}

func TestListTestCases(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/testplan/Plans/5/Suites/9/TestCase" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"workItem":{"id":100}}]}`))
	})
	defer srv.Close()

	out, err := svc.ListTestCases(context.Background(), "proj", 5, 9)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Errorf("got %+v", out)
	}
}

// ListRuns's underlying "Test Runs - List" endpoint only documents automated,
// buildUri, includeRunDetails, owner, planId, and tmiRunId as query
// parameters. state, $top, and $skip were previously sent as dead params and
// were removed; this test locks in that fix so nobody re-adds them.
func TestListRuns_DoesNotSendDeadParams(t *testing.T) {
	allowed := map[string]bool{
		"planId":            true,
		"includeRunDetails": true,
		"automated":         true,
		"api-version":       true, // client-level, not a domain filter
	}
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/test/runs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		for k := range q {
			if !allowed[k] {
				t.Errorf("unexpected query param %q in %q", k, r.URL.RawQuery)
			}
		}
		if q.Get("state") != "" {
			t.Errorf("state must never be sent, got %q", q.Get("state"))
		}
		if q.Get("$top") != "" {
			t.Errorf("$top must never be sent, got %q", q.Get("$top"))
		}
		if q.Get("$skip") != "" {
			t.Errorf("$skip must never be sent, got %q", q.Get("$skip"))
		}
		if q.Get("planId") != "42" || q.Get("includeRunDetails") != "true" || q.Get("automated") != "true" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListRuns(context.Background(), "proj", 42, true, true); err != nil {
		t.Fatal(err)
	}
}

func TestListRuns_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("planId") != "" || q.Get("includeRunDetails") != "" || q.Get("automated") != "" {
			t.Errorf("expected no filters, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":7,"name":"Run 7"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListRuns(context.Background(), "proj", 0, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 7 {
		t.Errorf("got %+v", out)
	}
}

func TestGetRun(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/test/runs/7" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":7,"name":"Run 7","state":"Completed"}`))
	})
	defer srv.Close()

	out, err := svc.GetRun(context.Background(), "proj", 7)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 7 || out.State != "Completed" {
		t.Errorf("got %+v", out)
	}
}

func TestGetRun_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, err := svc.GetRun(context.Background(), "proj", 999); err == nil {
		t.Fatal("expected error")
	}
}

func TestCreateRun(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/test/runs" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":10,"name":"New Run"}`))
	})
	defer srv.Close()

	out, err := svc.CreateRun(context.Background(), "proj", "New Run", 5)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 10 {
		t.Errorf("id = %d", out.ID)
	}
	if body["name"] != "New Run" || body["automated"] != false {
		t.Errorf("body = %v", body)
	}
	plan, ok := body["plan"].(map[string]any)
	if !ok || plan["id"].(float64) != 5 {
		t.Errorf("plan = %v", body["plan"])
	}
}

func TestUpdateRun(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj/_apis/test/runs/10" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":10,"state":"Completed"}`))
	})
	defer srv.Close()

	out, err := svc.UpdateRun(context.Background(), "proj", 10, "Completed")
	if err != nil {
		t.Fatal(err)
	}
	if out.State != "Completed" || body["state"] != "Completed" {
		t.Errorf("out=%+v body=%v", out, body)
	}
}

func TestAddResults(t *testing.T) {
	var body []any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/test/Runs/10/results" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"outcome":"Passed"}]}`))
	})
	defer srv.Close()

	results := []any{map[string]any{"outcome": "Passed", "testCase": map[string]any{"id": "1"}}}
	out, err := svc.AddResults(context.Background(), "proj", 10, results)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Errorf("out = %+v", out)
	}
	// The results slice is sent as the raw request body, not wrapped.
	if len(body) != 1 {
		t.Errorf("body = %+v", body)
	}
	item, ok := body[0].(map[string]any)
	if !ok || item["outcome"] != "Passed" {
		t.Errorf("body[0] = %v", body[0])
	}
}

func TestListResults_ForwardsPaging(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/test/Runs/10/results" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$skip") != "5" || q.Get("$top") != "20" || q.Get("detailsToInclude") != "Iterations,WorkItems" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"outcome":"Passed"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListResults(context.Background(), "proj", 10, 5, 20, "Iterations,WorkItems")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Outcome != "Passed" {
		t.Errorf("got %+v", out)
	}
}

func TestListResults_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("$skip") != "" || q.Get("$top") != "" || q.Get("detailsToInclude") != "" {
			t.Errorf("expected no filters, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListResults(context.Background(), "proj", 10, 0, 0, ""); err != nil {
		t.Fatal(err)
	}
}

func TestAddSuiteCases(t *testing.T) {
	var reqURI string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		reqURI = r.RequestURI
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/proj/_apis/test/Plans/5/Suites/9/testcases/1,2,3" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"workItem":{"id":1}},{"workItem":{"id":2}}]}`))
	})
	defer srv.Close()

	out, err := svc.AddSuiteCases(context.Background(), "proj", 5, 9, "1, 2,3")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Errorf("out = %+v", out)
	}
	// Commas separating IDs must never be percent-encoded.
	if strings.Contains(reqURI, "%2C") {
		t.Errorf("request URI %q must not %%-encode commas", reqURI)
	}
}

func TestRemoveSuiteCases(t *testing.T) {
	var reqURI string
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		reqURI = r.RequestURI
		if r.Method != http.MethodDelete {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/proj/_apis/test/Plans/5/Suites/9/testcases/1,2,3" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.RemoveSuiteCases(context.Background(), "proj", 5, 9, "1,2,3"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(reqURI, "%2C") {
		t.Errorf("request URI %q must not %%-encode commas", reqURI)
	}
}

func TestListPoints_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/test/Plans/5/Suites/9/points" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("testCaseId") != "100" || q.Get("$top") != "10" || q.Get("$skip") != "2" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"outcome":"Passed"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListPoints(context.Background(), "proj", 5, 9, "100", 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 1 {
		t.Errorf("got %+v", out)
	}
}

func TestListPoints_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("testCaseId") != "" || q.Get("$top") != "" || q.Get("$skip") != "" {
			t.Errorf("expected no filters, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListPoints(context.Background(), "proj", 5, 9, "", 0, 0); err != nil {
		t.Fatal(err)
	}
}

func TestUpdatePoints(t *testing.T) {
	var reqURI string
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		reqURI = r.RequestURI
		if r.Method != http.MethodPatch {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path != "/proj/_apis/test/Plans/5/Suites/9/points/1,2,3" {
			t.Errorf("path = %q", r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"outcome":"Passed"}]}`))
	})
	defer srv.Close()

	out, err := svc.UpdatePoints(context.Background(), "proj", 5, 9, "1,2,3", "Passed")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Errorf("out = %+v", out)
	}
	if body["outcome"] != "Passed" {
		t.Errorf("body = %v", body)
	}
	if strings.Contains(reqURI, "%2C") {
		t.Errorf("request URI %q must not %%-encode commas", reqURI)
	}
}

func TestUpdatePoints_EmptyOutcomeOmitsField(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.UpdatePoints(context.Background(), "proj", 5, 9, "1", ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["outcome"]; ok {
		t.Errorf("expected no outcome field, body = %v", body)
	}
}

// ListConfigurations, GetConfiguration, CreateConfiguration,
// UpdateConfiguration, and DeleteConfiguration must all use the Test Plans
// "/_apis/testplan/configurations" endpoint, not the legacy
// "/_apis/test/configurations" one.

func TestListConfigurations_UsesTestplanPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/_apis/testplan/configurations") {
			t.Errorf("path = %q, want it to contain /_apis/testplan/configurations", r.URL.Path)
		}
		if strings.Contains(r.URL.Path, "/_apis/test/configurations") {
			t.Errorf("path = %q must not use the legacy /_apis/test/configurations endpoint", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$top") != "10" || q.Get("$skip") != "2" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"Config A"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListConfigurations(context.Background(), "proj", 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "Config A" {
		t.Errorf("got %+v", out)
	}
}

func TestListConfigurations_OmitsUnsetPaging(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("$top") != "" || q.Get("$skip") != "" {
			t.Errorf("expected no paging params, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListConfigurations(context.Background(), "proj", 0, 0); err != nil {
		t.Fatal(err)
	}
}

func TestGetConfiguration_UsesTestplanPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/testplan/configurations/3" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":3,"name":"Config C"}`))
	})
	defer srv.Close()

	out, err := svc.GetConfiguration(context.Background(), "proj", 3)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 3 {
		t.Errorf("got %+v", out)
	}
}

func TestGetConfiguration_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, err := svc.GetConfiguration(context.Background(), "proj", 3); err == nil {
		t.Fatal("expected error")
	}
}

func TestCreateConfiguration_UsesTestplanPathAndBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj/_apis/testplan/configurations" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":4,"name":"Config D"}`))
	})
	defer srv.Close()

	out, err := svc.CreateConfiguration(context.Background(), "proj", "Config D", "desc", map[string]string{"Browser": "Chrome", "OS": "Linux"})
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != 4 {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "Config D" || body["description"] != "desc" {
		t.Errorf("body = %v", body)
	}
	values, ok := body["values"].([]any)
	if !ok || len(values) != 2 {
		t.Fatalf("values = %v", body["values"])
	}
	first := values[0].(map[string]any)
	if first["name"] != "Browser" || first["value"] != "Chrome" {
		t.Errorf("values[0] = %v (expected sorted, Browser first)", first)
	}
}

func TestCreateConfiguration_OmitsEmptyFields(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":4}`))
	})
	defer srv.Close()

	if _, err := svc.CreateConfiguration(context.Background(), "proj", "Config D", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["description"]; ok {
		t.Errorf("expected no description field, body = %v", body)
	}
	if _, ok := body["values"]; ok {
		t.Errorf("expected no values field, body = %v", body)
	}
}

func TestUpdateConfiguration_UsesTestplanPathAndPartialBody(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj/_apis/testplan/configurations/4" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":4,"name":"Renamed"}`))
	})
	defer srv.Close()

	out, err := svc.UpdateConfiguration(context.Background(), "proj", 4, "Renamed", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.Name != "Renamed" {
		t.Errorf("got %+v", out)
	}
	if body["name"] != "Renamed" {
		t.Errorf("body = %v", body)
	}
	if _, ok := body["description"]; ok {
		t.Errorf("expected no description field, body = %v", body)
	}
	if _, ok := body["values"]; ok {
		t.Errorf("expected no values field, body = %v", body)
	}
}

func TestDeleteConfiguration_UsesTestplanPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/proj/_apis/testplan/configurations/4" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	if err := svc.DeleteConfiguration(context.Background(), "proj", 4); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteConfiguration_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":"in use"}`))
	})
	defer srv.Close()

	if err := svc.DeleteConfiguration(context.Background(), "proj", 4); err == nil {
		t.Fatal("expected error")
	}
}

// idList must preserve literal commas between IDs while still escaping any
// characters within each ID that require it.
func TestIdList(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"1,2,3", "1,2,3"},
		{"1, 2, 3", "1,2,3"},
		{"1", "1"},
		{" 7 ", "7"},
	}
	for _, c := range cases {
		if got := idList(c.in); got != c.want {
			t.Errorf("idList(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestConfigValues_SortsByName(t *testing.T) {
	out := configValues(map[string]string{"OS": "Linux", "Browser": "Chrome"})
	if len(out) != 2 || out[0].Name != "Browser" || out[1].Name != "OS" {
		t.Errorf("got %+v", out)
	}
}

func TestConfigValues_NilForEmptyMap(t *testing.T) {
	if out := configValues(nil); out != nil {
		t.Errorf("got %+v, want nil", out)
	}
	if out := configValues(map[string]string{}); out != nil {
		t.Errorf("got %+v, want nil", out)
	}
}
