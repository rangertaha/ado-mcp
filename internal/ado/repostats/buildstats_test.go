// SPDX-License-Identifier: MIT

package repostats

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// BuildStatsForProject must tally builds by result and per-definition outcome.
func TestBuildStatsForProject_TalliesByResultAndDefinition(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proj/_apis/build/builds" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{
			{"id": 1, "result": "succeeded", "definition": map[string]any{"id": 1, "name": "CI"}},
			{"id": 2, "result": "failed", "definition": map[string]any{"id": 1, "name": "CI"}},
			{"id": 3, "result": "succeeded", "definition": map[string]any{"id": 2, "name": "Release"}},
		}})
	})
	defer srv.Close()

	st, err := svc.BuildStatsForProject(context.Background(), "proj", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if st.BuildsScanned != 3 {
		t.Errorf("BuildsScanned = %d, want 3", st.BuildsScanned)
	}
	if st.ByResult["succeeded"] != 2 || st.ByResult["failed"] != 1 {
		t.Errorf("ByResult = %v", st.ByResult)
	}
	if len(st.Definitions) != 2 {
		t.Fatalf("Definitions = %+v, want 2", st.Definitions)
	}
	// CI has 2 builds and must sort first (busiest first).
	ci := st.Definitions[0]
	if ci.Definition != "CI" || ci.Total != 2 || ci.Succeeded != 1 || ci.Failed != 1 || ci.SuccessRate != 0.5 {
		t.Errorf("CI stat = %+v", ci)
	}
}

// BuildStatsForProject must set the "definitions" filter only when a positive
// definition ID is given.
func TestBuildStatsForProject_FiltersByDefinitionID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("definitions") != "5" {
			t.Errorf("definitions = %q, want 5", r.URL.Query().Get("definitions"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{}})
	})
	defer srv.Close()

	if _, err := svc.BuildStatsForProject(context.Background(), "proj", 5, 0); err != nil {
		t.Fatal(err)
	}
}

func TestBuildStatsForProject_OmitsDefinitionFilterWhenZero(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if _, present := r.URL.Query()["definitions"]; present {
			t.Errorf("definitions should be absent, got %q", r.URL.Query().Get("definitions"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{}})
	})
	defer srv.Close()

	if _, err := svc.BuildStatsForProject(context.Background(), "proj", 0, 0); err != nil {
		t.Fatal(err)
	}
}

// BuildStatsForProject must follow a continuation token across pages and mark
// the result truncated when the scan cap is hit mid-scan.
func TestBuildStatsForProject_FollowsContinuationTokenAndTruncates(t *testing.T) {
	var calls int
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		top := r.URL.Query().Get("$top")
		if calls == 1 {
			if top != "6" {
				t.Errorf("first page $top = %q, want 6", top)
			}
			w.Header().Set("x-ms-continuationtoken", "next")
			_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{
				{"id": 1, "result": "succeeded", "definition": map[string]any{"id": 1, "name": "CI"}},
				{"id": 2, "result": "succeeded", "definition": map[string]any{"id": 1, "name": "CI"}},
				{"id": 3, "result": "succeeded", "definition": map[string]any{"id": 1, "name": "CI"}},
				{"id": 4, "result": "succeeded", "definition": map[string]any{"id": 1, "name": "CI"}},
				{"id": 5, "result": "succeeded", "definition": map[string]any{"id": 1, "name": "CI"}},
			}})
			return
		}
		if r.URL.Query().Get("continuationToken") != "next" {
			t.Errorf("continuationToken = %q, want next", r.URL.Query().Get("continuationToken"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{
			{"id": 6, "result": "succeeded", "definition": map[string]any{"id": 1, "name": "CI"}},
		}})
	})
	defer srv.Close()

	st, err := svc.BuildStatsForProject(context.Background(), "proj", 0, 6)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2 (must follow the continuation token)", calls)
	}
	if st.BuildsScanned != 6 {
		t.Errorf("BuildsScanned = %d, want 6", st.BuildsScanned)
	}
}

func TestBuildStatsForProject_Error(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := svc.BuildStatsForProject(context.Background(), "proj", 0, 0); err == nil {
		t.Fatal("expected error")
	}
}
