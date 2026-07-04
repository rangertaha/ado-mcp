// SPDX-License-Identifier: MIT

package audit

import (
	"context"
	"net/http"
	"testing"
)

// These tests exercise the MCP tool handler layer: QueryLogInput -> service
// -> ListResult wrapping, with a nil request.

func TestHandler_queryLog_ForwardsAllFieldsAndWrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/audit/auditlog" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("startTime") != "2024-03-01T00:00:00Z" {
			t.Errorf("startTime = %q", q.Get("startTime"))
		}
		if q.Get("endTime") != "2024-04-01T00:00:00Z" {
			t.Errorf("endTime = %q", q.Get("endTime"))
		}
		if q.Get("batchSize") != "25" {
			t.Errorf("batchSize = %q", q.Get("batchSize"))
		}
		if q.Get("continuationToken") != "tok-abc" {
			t.Errorf("continuationToken = %q", q.Get("continuationToken"))
		}
		_, _ = w.Write([]byte(`{"decoratedAuditLogEntries":[{"id":"e1","actionId":"Project.Created"},{"id":"e2","actionId":"Project.Deleted"}],"continuationToken":"tok-next","hasMore":true}`))
	})
	defer srv.Close()

	in := QueryLogInput{
		StartTime:         "2024-03-01T00:00:00Z",
		EndTime:           "2024-04-01T00:00:00Z",
		BatchSize:         25,
		ContinuationToken: "tok-abc",
	}
	_, out, err := svc.queryLog(context.Background(), nil, in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 2 || len(out.Items) != 2 {
		t.Fatalf("ListResult = %+v", out)
	}
	if out.Items[0].ID != "e1" || out.Items[0].ActionID != "Project.Created" {
		t.Errorf("Items[0] = %+v", out.Items[0])
	}
	if out.Items[1].ID != "e2" || out.Items[1].ActionID != "Project.Deleted" {
		t.Errorf("Items[1] = %+v", out.Items[1])
	}
	if out.ContinuationToken != "tok-next" {
		t.Errorf("ContinuationToken = %q, want %q", out.ContinuationToken, "tok-next")
	}
}

func TestHandler_queryLog_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"insufficient permissions"}`, http.StatusForbidden)
	})
	defer srv.Close()

	_, _, err := svc.queryLog(context.Background(), nil, QueryLogInput{})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
