// SPDX-License-Identifier: MIT

package client

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func TestDo_GETDecodesAndAddsAPIVersion(t *testing.T) {
	var gotAuth, gotAccept, gotAPIVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAccept = r.Header.Get("Accept")
		gotAPIVersion = r.URL.Query().Get("api-version")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":2,"value":[{"name":"a"},{"name":"b"}]}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL, NewPATAuthorizer("tok"), WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}

	var out List[struct {
		Name string `json:"name"`
	}]
	if err := c.GetJSON(context.Background(), "/_apis/projects", nil, &out); err != nil {
		t.Fatalf("GetJSON: %v", err)
	}

	if out.Count != 2 || len(out.Value) != 2 || out.Value[0].Name != "a" {
		t.Errorf("unexpected decode: %+v", out)
	}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte(":tok"))
	if gotAuth != wantAuth {
		t.Errorf("auth header = %q, want %q", gotAuth, wantAuth)
	}
	if gotAccept != "application/json" {
		t.Errorf("accept header = %q", gotAccept)
	}
	if gotAPIVersion != "7.1" {
		t.Errorf("api-version = %q, want 7.1", gotAPIVersion)
	}
}

func TestDo_APIVersionOverride(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query().Get("api-version")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewPATAuthorizer("t"), WithAPIVersion("7.1"))
	_, err := c.Do(context.Background(), Request{Method: http.MethodGet, Path: "/x", APIVersion: "7.1-preview.3", Out: &map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if got != "7.1-preview.3" {
		t.Errorf("api-version = %q, want override", got)
	}
}

func TestDo_ErrorEnvelopeIsParsed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"TF401232: work item does not exist","typeKey":"WorkItemDoesNotExist"}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"))
	err := c.GetJSON(context.Background(), "/_apis/wit/workitems/9999", nil, &struct{}{})
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error is not *APIError: %v", err)
	}
	if apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d", apiErr.StatusCode)
	}
	if apiErr.Message != "TF401232: work item does not exist" {
		t.Errorf("message = %q", apiErr.Message)
	}
	if apiErr.TypeKey != "WorkItemDoesNotExist" {
		t.Errorf("typeKey = %q", apiErr.TypeKey)
	}
}

func TestDo_PostSendsJSONBody(t *testing.T) {
	var gotBody, gotCT string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, r.ContentLength)
		_, _ = r.Body.Read(b)
		gotBody = string(b)
		gotCT = r.Header.Get("Content-Type")
		_, _ = w.Write([]byte(`{"id":"new"}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"))
	var out struct {
		ID string `json:"id"`
	}
	in := map[string]string{"name": "x"}
	if err := c.PostJSON(context.Background(), "/things", nil, in, &out); err != nil {
		t.Fatal(err)
	}
	if out.ID != "new" {
		t.Errorf("id = %q", out.ID)
	}
	if gotCT != "application/json" {
		t.Errorf("content-type = %q", gotCT)
	}
	if gotBody != `{"name":"x"}` {
		t.Errorf("body = %q", gotBody)
	}
}

func TestContinuationTokenSurfaced(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-ms-continuationtoken", "next-page")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"))
	resp, err := c.Do(context.Background(), Request{Method: http.MethodGet, Path: "/", Query: url.Values{}, Out: &map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ContinuationToken != "next-page" {
		t.Errorf("continuation token = %q", resp.ContinuationToken)
	}
}

func TestDo_NegotiatesAPIVersionOnMismatch(t *testing.T) {
	var versions []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query().Get("api-version")
		versions = append(versions, v)
		if v == "7.1" {
			w.Header().Set("Api-Supported-Versions", "5.0,6.0,7.0,7.1-preview.1")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"The requested REST API version of 7.1 is not supported."}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewPATAuthorizer("t"), WithAPIVersion("7.1"))
	var out map[string]any
	if err := c.GetJSON(context.Background(), "/_apis/audit/auditlog", nil, &out); err != nil {
		t.Fatalf("expected success after negotiation, got %v", err)
	}
	if len(versions) != 2 || versions[0] != "7.1" || versions[1] != "7.1-preview.1" {
		t.Errorf("expected retry with 7.1-preview.1, got sequence %v", versions)
	}
	if out["ok"] != true {
		t.Errorf("unexpected body: %v", out)
	}
}

func TestDo_CachesGETWithinTTL(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{"n":1}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"), WithCacheTTL(time.Minute))
	for range 3 {
		var out map[string]any
		if err := c.GetJSON(context.Background(), "/x", nil, &out); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Errorf("expected 1 network call for repeated identical GETs, got %d", calls)
	}
}

// TestDo_RespCacheBoundedWithoutWrites guards against unbounded growth of
// respCache on a long-running, read-heavy client: a large number of distinct
// GET URLs (e.g. many different work items, PRs, or projects), each hit
// once, with no intervening write to trigger the existing full-clear
// invalidation. TTL expiry alone does not sweep entries whose key is never
// read again, so without a size cap the map would grow without bound.
func TestDo_RespCacheBoundedWithoutWrites(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"), WithCacheTTL(time.Minute))

	const n = maxRespCacheEntries * 3
	for i := range n {
		var out map[string]any
		if err := c.GetJSON(context.Background(), fmt.Sprintf("/item/%d", i), nil, &out); err != nil {
			t.Fatalf("GET %d: %v", i, err)
		}
	}

	count := 0
	c.respCache.Range(func(_, _ any) bool { count++; return true })
	if count > maxRespCacheEntries {
		t.Errorf("respCache grew to %d entries after %d distinct GETs with no writes; expected it capped at %d", count, n, maxRespCacheEntries)
	}
}

func TestDo_WriteInvalidatesCache(t *testing.T) {
	var gets int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			gets++
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"), WithCacheTTL(time.Minute))
	var out map[string]any
	_ = c.GetJSON(context.Background(), "/x", nil, &out)
	_ = c.GetJSON(context.Background(), "/x", nil, &out)
	if gets != 1 {
		t.Fatalf("expected the second GET to hit the cache, got %d network calls", gets)
	}

	if err := c.PostJSON(context.Background(), "/x", nil, map[string]string{}, &out); err != nil {
		t.Fatal(err)
	}
	_ = c.GetJSON(context.Background(), "/x", nil, &out)
	if gets != 2 {
		t.Errorf("expected a write to invalidate the cache, got %d GET network calls", gets)
	}
}

// TestDo_ConcurrentWriteDuringInFlightGETDoesNotResurrectStaleCache guards
// against a race where a write completing (and clearing the cache) while an
// earlier, slower GET for the same key is still in flight could have that
// GET's now-stale response stored into the cache afterward, undoing the
// invalidation for the rest of the TTL.
func TestDo_ConcurrentWriteDuringInFlightGETDoesNotResurrectStaleCache(t *testing.T) {
	entered := make(chan struct{})
	unblock := make(chan struct{})
	var getCount int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if atomic.AddInt32(&getCount, 1) == 1 {
				close(entered)
				<-unblock
				_, _ = w.Write([]byte(`{"n":"stale"}`))
				return
			}
			_, _ = w.Write([]byte(`{"n":"fresh"}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"), WithCacheTTL(time.Minute))

	done := make(chan struct{})
	go func() {
		defer close(done)
		var out map[string]any
		_ = c.GetJSON(context.Background(), "/x", nil, &out)
	}()

	<-entered // the slow GET has reached the handler and is now blocked

	var wout map[string]any
	if err := c.PostJSON(context.Background(), "/x", nil, map[string]string{}, &wout); err != nil {
		t.Fatal(err)
	}

	close(unblock) // let the slow GET's (now-stale) response proceed
	<-done

	var out2 map[string]any
	if err := c.GetJSON(context.Background(), "/x", nil, &out2); err != nil {
		t.Fatal(err)
	}
	if out2["n"] != "fresh" {
		t.Errorf("got %v after a write raced an in-flight GET; want a fresh network fetch, not a resurrected stale cached value", out2)
	}
	if atomic.LoadInt32(&getCount) != 2 {
		t.Errorf("expected 2 network GETs (the stale in-flight response must not have repopulated the cache), got %d", getCount)
	}
}

func TestDo_NoCacheByDefault(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"))
	var out map[string]any
	_ = c.GetJSON(context.Background(), "/x", nil, &out)
	_ = c.GetJSON(context.Background(), "/x", nil, &out)
	if calls != 2 {
		t.Errorf("expected no caching without WithCacheTTL, got %d calls", calls)
	}
}

func TestDo_NegotiatedVersionIsCachedForNextCall(t *testing.T) {
	var versions []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query().Get("api-version")
		versions = append(versions, v)
		if v == "7.1" {
			w.Header().Set("Api-Supported-Versions", "5.0,6.0,7.0,7.1-preview.1")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"The requested REST API version of 7.1 is not supported."}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewPATAuthorizer("t"), WithAPIVersion("7.1"))
	var out map[string]any
	if err := c.GetJSON(context.Background(), "/_apis/audit/auditlog", nil, &out); err != nil {
		t.Fatalf("first call: %v", err)
	}
	if err := c.GetJSON(context.Background(), "/_apis/audit/auditlog", nil, &out); err != nil {
		t.Fatalf("second call: %v", err)
	}
	want := []string{"7.1", "7.1-preview.1", "7.1-preview.1"}
	if len(versions) != len(want) {
		t.Fatalf("expected sequence %v, got %v", want, versions)
	}
	for i := range want {
		if versions[i] != want[i] {
			t.Errorf("versions[%d] = %q, want %q (full sequence %v)", i, versions[i], want[i], versions)
		}
	}
}

func TestDo_DoesNotRetryNonVersion400(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Api-Supported-Versions", "7.1,7.1-preview.1")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"TF400898: invalid argument"}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewPATAuthorizer("t"), WithAPIVersion("7.1"))
	err := c.GetJSON(context.Background(), "/x", nil, &map[string]any{})
	if err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Errorf("non-version 400 must not retry; got %d calls", calls)
	}
}

// TestDo_429NeverTriggersVersionNegotiation guards against a rate-limit
// response (HTTP 429, as Azure DevOps sends once a caller exceeds its TSTU
// budget) being mistaken for a version-mismatch 400. negotiateAPIVersion
// itself never inspects the status code, so if a 429 response happened to
// carry an "Api-Supported-Versions" header not listing our version (e.g. a
// gateway quirk), the old code would retry with a different api-version —
// nonsensical for a rate limit and liable to add to the load that triggered
// it in the first place. Do now gates negotiation strictly to HTTP 400.
func TestDo_429NeverTriggersVersionNegotiation(t *testing.T) {
	var versions []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		versions = append(versions, r.URL.Query().Get("api-version"))
		w.Header().Set("Retry-After", "30")
		w.Header().Set("Api-Supported-Versions", "5.0,6.0,7.0") // deliberately excludes 7.1
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("rate limited"))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewPATAuthorizer("t"), WithAPIVersion("7.1"))
	err := c.GetJSON(context.Background(), "/x", nil, &map[string]any{})
	if err == nil {
		t.Fatal("expected error")
	}
	if len(versions) != 1 {
		t.Errorf("429 must never trigger version-negotiation retry; got request sequence %v", versions)
	}
}

// TestDo_APIError429PreservesRetryAfter guards against silently discarding
// the "Retry-After" header on a rate-limited (429) response. Azure DevOps
// tells callers exactly how long to wait before retrying; without surfacing
// it, an LLM driving this MCP server sees only an opaque "HTTP 429" failure
// with no indication of how long to back off.
func TestDo_APIError429PreservesRetryAfter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("TF400733: The request has been canceled: Request was blocked due to exceeding usage of resource CoreApi in namespace 00000000-0000-0000-0000-000000000000."))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"))
	err := c.GetJSON(context.Background(), "/x", nil, &map[string]any{})
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error is not *APIError: %v", err)
	}
	if apiErr.StatusCode != http.StatusTooManyRequests {
		t.Errorf("status = %d", apiErr.StatusCode)
	}
	if apiErr.RetryAfter != "30" {
		t.Errorf("RetryAfter = %q, want %q", apiErr.RetryAfter, "30")
	}
	if !strings.Contains(err.Error(), "Retry-After: 30") {
		t.Errorf("Error() does not surface Retry-After: %q", err.Error())
	}
}

// roundTripperFunc adapts a function to http.RoundTripper so tests can prove a
// custom *http.Client (set via WithHTTPClient) is the one actually used.
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWithHTTPClient_UsesCustomClient(t *testing.T) {
	var used bool
	custom := &http.Client{
		Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
			used = true
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{}`)),
			}, nil
		}),
	}

	c, err := New("https://example.invalid", NewBearerAuthorizer("t"), WithHTTPClient(custom))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := c.GetJSON(context.Background(), "/x", nil, &out); err != nil {
		t.Fatalf("GetJSON: %v", err)
	}
	if !used {
		t.Error("expected the custom http.Client's RoundTripper to be used")
	}
}

func TestWithUserAgent_SetsHeader(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"), WithUserAgent("my-agent/1.0"))
	var out map[string]any
	if err := c.GetJSON(context.Background(), "/x", nil, &out); err != nil {
		t.Fatal(err)
	}
	if got != "my-agent/1.0" {
		t.Errorf("User-Agent = %q, want %q", got, "my-agent/1.0")
	}
}

func TestWithUserAgent_DefaultWhenUnset(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"))
	var out map[string]any
	if err := c.GetJSON(context.Background(), "/x", nil, &out); err != nil {
		t.Fatal(err)
	}
	if got != "ado-mcp" {
		t.Errorf("default User-Agent = %q, want %q", got, "ado-mcp")
	}
}

func TestRawBody_String(t *testing.T) {
	rb := &RawBody{Bytes: []byte("hello raw body")}
	if got := rb.String(); got != "hello raw body" {
		t.Errorf("String() = %q, want %q", got, "hello raw body")
	}
}

func TestAPIError_Error(t *testing.T) {
	cases := []struct {
		name string
		err  *APIError
		want string
	}{
		{
			name: "message present",
			err: &APIError{
				Method: "GET", URL: "/_apis/wit/workitems/9999", StatusCode: 404,
				Message: "TF401232: work item does not exist", TypeKey: "WorkItemDoesNotExist",
			},
			want: "GET /_apis/wit/workitems/9999 -> HTTP 404: TF401232: work item does not exist",
		},
		{
			name: "no message falls back to body",
			err: &APIError{
				Method: "POST", URL: "/x", StatusCode: 500,
				Body: "internal server error",
			},
			want: "POST /x -> HTTP 500: internal server error",
		},
		{
			name: "no message and no body",
			err: &APIError{
				Method: "DELETE", URL: "/y", StatusCode: 503,
			},
			want: "DELETE /y -> HTTP 503: (no response body)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.err.Error(); got != tc.want {
				t.Errorf("Error() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPutJSON_SendsPUTAndDecodes(t *testing.T) {
	var gotMethod, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"id":"put-1"}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"))
	var out struct {
		ID string `json:"id"`
	}
	if err := c.PutJSON(context.Background(), "/things/1", nil, map[string]string{"name": "x"}, &out); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPut {
		t.Errorf("method = %q, want PUT", gotMethod)
	}
	if gotBody != `{"name":"x"}` {
		t.Errorf("body = %q", gotBody)
	}
	if out.ID != "put-1" {
		t.Errorf("id = %q", out.ID)
	}
}

func TestPatchJSON_SendsPATCHWithContentType(t *testing.T) {
	var gotMethod, gotCT string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotCT = r.Header.Get("Content-Type")
		_, _ = w.Write([]byte(`{"id":"patch-1"}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"))
	var out struct {
		ID string `json:"id"`
	}
	if err := c.PatchJSON(context.Background(), "/things/1", nil, map[string]string{"name": "x"}, &out, "application/json-patch+json"); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPatch {
		t.Errorf("method = %q, want PATCH", gotMethod)
	}
	if gotCT != "application/json-patch+json" {
		t.Errorf("content-type = %q, want application/json-patch+json", gotCT)
	}
	if out.ID != "patch-1" {
		t.Errorf("id = %q", out.ID)
	}
}

func TestDelete_SendsDELETE(t *testing.T) {
	var gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"))
	if err := c.Delete(context.Background(), "/things/1", nil, nil); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodDelete {
		t.Errorf("method = %q, want DELETE", gotMethod)
	}
}

func TestGetJSONVersion_PinsAPIVersion(t *testing.T) {
	var gotMethod, gotVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotVersion = r.URL.Query().Get("api-version")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	// Client default is 7.1, but this call pins a preview version.
	c, _ := New(srv.URL, NewBearerAuthorizer("t"), WithAPIVersion("7.1"))
	var out map[string]any
	if err := c.GetJSONVersion(context.Background(), "/x", nil, &out, "7.1-preview.2"); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodGet {
		t.Errorf("method = %q, want GET", gotMethod)
	}
	if gotVersion != "7.1-preview.2" {
		t.Errorf("api-version = %q, want 7.1-preview.2", gotVersion)
	}
}

func TestPostJSONVersion_PinsAPIVersion(t *testing.T) {
	var gotMethod, gotVersion, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotVersion = r.URL.Query().Get("api-version")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"id":"v-1"}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"))
	var out struct {
		ID string `json:"id"`
	}
	if err := c.PostJSONVersion(context.Background(), "/things", map[string]string{"name": "x"}, &out, "7.2-preview.1"); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotVersion != "7.2-preview.1" {
		t.Errorf("api-version = %q, want 7.2-preview.1", gotVersion)
	}
	if gotBody != `{"name":"x"}` {
		t.Errorf("body = %q", gotBody)
	}
	if out.ID != "v-1" {
		t.Errorf("id = %q", out.ID)
	}
}

func TestPostJSONPatch_SendsJSONPatchContentType(t *testing.T) {
	var gotMethod, gotCT, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"id":123}`))
	}))
	defer srv.Close()

	c, _ := New(srv.URL, NewBearerAuthorizer("t"))
	var out struct {
		ID int `json:"id"`
	}
	patch := []map[string]string{{"op": "add", "path": "/fields/System.Title", "value": "x"}}
	if err := c.PostJSONPatch(context.Background(), "/workitems/$Task", patch, &out); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotCT != "application/json-patch+json" {
		t.Errorf("content-type = %q, want application/json-patch+json", gotCT)
	}
	if gotBody != `[{"op":"add","path":"/fields/System.Title","value":"x"}]` {
		t.Errorf("body = %q", gotBody)
	}
	if out.ID != 123 {
		t.Errorf("id = %d", out.ID)
	}
}

func TestTruncateKeepsValidUTF8(t *testing.T) {
	got := truncate("aé", 2) // 'é' is two bytes; a cut at byte 2 splits it
	if !utf8.ValidString(got) {
		t.Fatalf("truncate produced invalid UTF-8: %q", got)
	}
}
