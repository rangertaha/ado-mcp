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

// ListSuites's continuation token is returned via the X-MS-ContinuationToken
// response header, not the body, confirmed against Microsoft's REST API docs.
func TestListSuites(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/testplan/Plans/5/suites" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q, want %q", r.URL.Query().Get("continuationToken"), "tok-1")
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":2,"name":"Suite A"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListSuites(context.Background(), "proj", 5, "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != 2 {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListSuites_OmitsContinuationTokenWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("continuationToken") {
			t.Errorf("expected no continuationToken param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListSuites(context.Background(), "proj", 5, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
	if token != "" {
		t.Errorf("continuation token = %q, want empty", token)
	}
}

// ListTestCases's continuation token is returned via the
// X-MS-ContinuationToken response header, not the body, confirmed against
// Microsoft's REST API docs.
func TestListTestCases(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/testplan/Plans/5/Suites/9/TestCase" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q, want %q", r.URL.Query().Get("continuationToken"), "tok-1")
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"workItem":{"id":100}}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListTestCases(context.Background(), "proj", 5, 9, "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListTestCases_OmitsContinuationTokenWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("continuationToken") {
			t.Errorf("expected no continuationToken param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListTestCases(context.Background(), "proj", 5, 9, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
	if token != "" {
		t.Errorf("continuation token = %q, want empty", token)
	}
}

// ListRuns's underlying "Test Runs - List" endpoint documents automated,
// buildUri, includeRunDetails, owner, planId, tmiRunId, $skip, and $top as
// query parameters (confirmed against Microsoft's REST API docs) -- "state"
// is the only one that is not supported and must never be sent.
func TestListRuns_DoesNotSendStateParam(t *testing.T) {
	allowed := map[string]bool{
		"planId":            true,
		"$top":              true,
		"$skip":             true,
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
		if q.Get("planId") != "42" || q.Get("$top") != "10" || q.Get("$skip") != "5" ||
			q.Get("includeRunDetails") != "true" || q.Get("automated") != "true" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	if _, err := svc.ListRuns(context.Background(), "proj", 42, 10, 5, true, true); err != nil {
		t.Fatal(err)
	}
}

func TestListRuns_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("planId") != "" || q.Get("$top") != "" || q.Get("$skip") != "" ||
			q.Get("includeRunDetails") != "" || q.Get("automated") != "" {
			t.Errorf("expected no filters, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":7,"name":"Run 7"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListRuns(context.Background(), "proj", 0, 0, 0, false, false)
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

// CreateRun's plan.id must be sent as a string, not a JSON number: the
// RunCreateModel's "plan" field is a ShallowReference whose "id" is typed
// string (the docs' own sample sends "id": "1"), confirmed against
// Microsoft's REST API docs.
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
	if !ok || plan["id"] != "5" {
		t.Errorf("plan = %v, want id to be the string \"5\"", body["plan"])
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
		// Real Azure DevOps shape (SuiteTestCase): the work item reference is
		// under "testCase", not "workItem" -- confirmed against Microsoft's
		// REST API docs, including a live example response.
		_, _ = w.Write([]byte(`{"count":2,"value":[{"testCase":{"id":"1"}},{"testCase":{"id":"2"}}]}`))
	})
	defer srv.Close()

	out, err := svc.AddSuiteCases(context.Background(), "proj", 5, 9, "1, 2,3")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].TestCase == nil {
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

// The real endpoint has no $top/$skip at all -- its only paging mechanism is
// continuationToken (query in, X-MS-ContinuationToken header out), confirmed
// against Microsoft's REST API docs.
func TestListConfigurations_UsesTestplanPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/_apis/testplan/configurations") {
			t.Errorf("path = %q, want it to contain /_apis/testplan/configurations", r.URL.Path)
		}
		if strings.Contains(r.URL.Path, "/_apis/test/configurations") {
			t.Errorf("path = %q must not use the legacy /_apis/test/configurations endpoint", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Has("$top") || q.Has("$skip") {
			t.Errorf("query must not contain $top/$skip (not real params), got %q", r.URL.RawQuery)
		}
		if q.Get("continuationToken") != "tok-1" {
			t.Errorf("continuationToken = %q, want %q", q.Get("continuationToken"), "tok-1")
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-next")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"Config A"}]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListConfigurations(context.Background(), "proj", "tok-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Name != "Config A" {
		t.Errorf("got %+v", out)
	}
	if token != "tok-next" {
		t.Errorf("continuation token = %q, want %q", token, "tok-next")
	}
}

func TestListConfigurations_OmitsContinuationTokenWhenUnset(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("continuationToken") {
			t.Errorf("expected no continuationToken param, got %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, token, err := svc.ListConfigurations(context.Background(), "proj", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
	if token != "" {
		t.Errorf("continuation token = %q, want empty (no more pages)", token)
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

// These tests exercise the MCP tool handler layer: input struct -> service ->
// structured output (including ListResult wrapping), with a nil request. They
// exist because the service-level tests above can't catch an input field that
// is defined on the Input struct but never wired through to the service call.

func TestHandler_listPlans(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-plans/_apis/testplan/plans" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"Plan A"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listPlans(context.Background(), nil, ListPlansInput{Project: "proj-plans"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 1 || out.Items[0].Name != "Plan A" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getPlan(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-plan/_apis/testplan/plans/11" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":11,"name":"Plan B","state":"Active"}`))
	})
	defer srv.Close()

	_, out, err := svc.getPlan(context.Background(), nil, GetPlanInput{Project: "proj-plan", PlanID: 11})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 11 || out.Name != "Plan B" || out.State != "Active" {
		t.Errorf("plan = %+v", out)
	}
}

func TestHandler_getPlan_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	})
	defer srv.Close()

	if _, _, err := svc.getPlan(context.Background(), nil, GetPlanInput{Project: "proj-plan", PlanID: 999}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listSuites(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-suites/_apis/testplan/Plans/22/suites" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":2,"name":"Suite A"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listSuites(context.Background(), nil, ListSuitesInput{Project: "proj-suites", PlanID: 22})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 2 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listTestCases(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-cases/_apis/testplan/Plans/33/Suites/44/TestCase" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"workItem":{"id":100}}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listTestCases(context.Background(), nil, ListTestCasesInput{Project: "proj-cases", PlanID: 33, SuiteID: 44})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listRuns(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-runs/_apis/test/runs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("planId") != "55" || q.Get("$top") != "20" || q.Get("$skip") != "10" ||
			q.Get("includeRunDetails") != "true" || q.Get("automated") != "true" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":5,"name":"Run 5"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listRuns(context.Background(), nil, ListRunsInput{
		Project: "proj-runs", PlanID: 55, Top: 20, Skip: 10, IncludeRunDetails: true, Automated: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 5 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_getRun(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-run/_apis/test/runs/66" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":66,"name":"Run 66","state":"Completed"}`))
	})
	defer srv.Close()

	_, out, err := svc.getRun(context.Background(), nil, GetRunInput{Project: "proj-run", RunID: 66})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 66 || out.Name != "Run 66" {
		t.Errorf("run = %+v", out)
	}
}

func TestHandler_listResults(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-results/_apis/test/Runs/77/results" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("$skip") != "5" || q.Get("$top") != "20" || q.Get("detailsToInclude") != "Iterations,WorkItems" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"outcome":"Passed"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listResults(context.Background(), nil, ListResultsInput{
		Project: "proj-results", RunID: 77, Skip: 5, Top: 20, DetailsToInclude: "Iterations,WorkItems",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Outcome != "Passed" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_createRun(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-createrun/_apis/test/runs" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":88,"name":"New Run"}`))
	})
	defer srv.Close()

	_, out, err := svc.createRun(context.Background(), nil, CreateRunInput{Project: "proj-createrun", Name: "New Run", PlanID: 88})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 88 {
		t.Errorf("run = %+v", out)
	}
	if body["name"] != "New Run" {
		t.Errorf("body = %v", body)
	}
	plan, ok := body["plan"].(map[string]any)
	if !ok || plan["id"] != "88" {
		t.Errorf("plan = %v, want id to be the string \"88\"", body["plan"])
	}
}

func TestHandler_updateRun(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj-updaterun/_apis/test/runs/99" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":99,"state":"Aborted"}`))
	})
	defer srv.Close()

	_, out, err := svc.updateRun(context.Background(), nil, UpdateRunInput{Project: "proj-updaterun", RunID: 99, State: "Aborted"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.State != "Aborted" {
		t.Errorf("run = %+v", out)
	}
	if body["state"] != "Aborted" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_addResults(t *testing.T) {
	var body []any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-addresults/_apis/test/Runs/100/results" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"outcome":"Passed"}]}`))
	})
	defer srv.Close()

	results := []any{map[string]any{"outcome": "Passed", "testCase": map[string]any{"id": "1"}}}
	_, out, err := svc.addResults(context.Background(), nil, AddResultsInput{Project: "proj-addresults", RunID: 100, Results: results})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 {
		t.Errorf("ListResult = %+v", out)
	}
	if len(body) != 1 {
		t.Errorf("body = %+v", body)
	}
	item, ok := body[0].(map[string]any)
	if !ok || item["outcome"] != "Passed" {
		t.Errorf("body[0] = %v", body[0])
	}
}

func TestHandler_addSuiteCases(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-addsuite/_apis/test/Plans/111/Suites/222/testcases/1,2,3" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":2,"value":[{"testCase":{"id":"1"}},{"testCase":{"id":"2"}}]}`))
	})
	defer srv.Close()

	_, out, err := svc.addSuiteCases(context.Background(), nil, AddSuiteCasesInput{
		Project: "proj-addsuite", PlanID: 111, SuiteID: 222, TestCaseIDs: "1,2,3",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || len(out.Items) != 2 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_removeSuiteCases(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/proj-removesuite/_apis/test/Plans/333/Suites/444/testcases/4,5" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.removeSuiteCases(context.Background(), nil, RemoveSuiteCasesInput{
		Project: "proj-removesuite", PlanID: 333, SuiteID: 444, TestCaseIDs: "4,5",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_listPoints(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-points/_apis/test/Plans/555/Suites/666/points" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("testCaseId") != "777" || q.Get("$top") != "10" || q.Get("$skip") != "2" {
			t.Errorf("query = %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"outcome":"Passed"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listPoints(context.Background(), nil, ListPointsInput{
		Project: "proj-points", PlanID: 555, SuiteID: 666, TestCaseID: "777", Top: 10, Skip: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != 1 {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_updatePoints(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj-updatepoints/_apis/test/Plans/888/Suites/999/points/1,2" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"outcome":"Failed"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.updatePoints(context.Background(), nil, UpdatePointsInput{
		Project: "proj-updatepoints", PlanID: 888, SuiteID: 999, PointIDs: "1,2", Outcome: "Failed",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Outcome != "Failed" {
		t.Errorf("ListResult = %+v", out)
	}
	if body["outcome"] != "Failed" {
		t.Errorf("body = %v", body)
	}
}

func TestHandler_listConfigurations(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-listcfg/_apis/testplan/configurations" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.Query().Get("continuationToken") != "tok-in" {
			t.Errorf("continuationToken = %q", r.URL.Query().Get("continuationToken"))
		}
		w.Header().Set("X-MS-ContinuationToken", "tok-out")
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":1,"name":"Config A"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listConfigurations(context.Background(), nil, ListConfigurationsInput{
		Project: "proj-listcfg", ContinuationToken: "tok-in",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Name != "Config A" {
		t.Errorf("PagedListResult = %+v", out)
	}
	if out.ContinuationToken != "tok-out" {
		t.Errorf("ContinuationToken = %q, want %q", out.ContinuationToken, "tok-out")
	}
}

func TestHandler_getConfiguration(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj-getcfg/_apis/testplan/configurations/1234" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":1234,"name":"Config B"}`))
	})
	defer srv.Close()

	_, out, err := svc.getConfiguration(context.Background(), nil, GetConfigurationInput{Project: "proj-getcfg", ConfigurationID: 1234})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 1234 || out.Name != "Config B" {
		t.Errorf("config = %+v", out)
	}
}

func TestHandler_createConfiguration(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/proj-createcfg/_apis/testplan/configurations" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":10,"name":"Config C"}`))
	})
	defer srv.Close()

	_, out, err := svc.createConfiguration(context.Background(), nil, CreateConfigurationInput{
		Project: "proj-createcfg", Name: "Config C", Description: "a desc", Values: map[string]string{"Browser": "Chrome"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != 10 {
		t.Errorf("config = %+v", out)
	}
	if body["name"] != "Config C" || body["description"] != "a desc" {
		t.Errorf("body = %v", body)
	}
	values, ok := body["values"].([]any)
	if !ok || len(values) != 1 {
		t.Fatalf("values = %v", body["values"])
	}
}

func TestHandler_updateConfiguration(t *testing.T) {
	var body map[string]any
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != "/proj-updatecfg/_apis/testplan/configurations/5678" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(`{"id":5678,"name":"Renamed"}`))
	})
	defer srv.Close()

	_, out, err := svc.updateConfiguration(context.Background(), nil, UpdateConfigurationInput{
		Project: "proj-updatecfg", ConfigurationID: 5678, Name: "Renamed", Description: "new desc", Values: map[string]string{"OS": "Linux"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Name != "Renamed" {
		t.Errorf("config = %+v", out)
	}
	if body["name"] != "Renamed" || body["description"] != "new desc" {
		t.Errorf("body = %v", body)
	}
	values, ok := body["values"].([]any)
	if !ok || len(values) != 1 {
		t.Fatalf("values = %v", body["values"])
	}
}

func TestHandler_deleteConfiguration(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/proj-deletecfg/_apis/testplan/configurations/9999" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	defer srv.Close()

	_, out, err := svc.deleteConfiguration(context.Background(), nil, DeleteConfigurationInput{Project: "proj-deletecfg", ConfigurationID: 9999})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil {
		t.Error("expected non-nil empty struct")
	}
}

func TestHandler_deleteConfiguration_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":"in use"}`))
	})
	defer srv.Close()

	if _, _, err := svc.deleteConfiguration(context.Background(), nil, DeleteConfigurationInput{Project: "proj-deletecfg", ConfigurationID: 9999}); err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
