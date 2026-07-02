// SPDX-License-Identifier: MIT

package artifacts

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

func TestHandler_listFeeds_WrapsList(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/packaging/feeds" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"f-h1","name":"Handler Feed"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listFeeds(context.Background(), nil, EmptyInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "f-h1" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listFeeds_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listFeeds(context.Background(), nil, EmptyInput{})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getFeed_UsesFeedID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/packaging/feeds/feed-h2" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"feed-h2","name":"Handler Feed Two"}`))
	})
	defer srv.Close()

	_, out, err := svc.getFeed(context.Background(), nil, GetFeedInput{FeedID: "feed-h2"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "feed-h2" || out.Name != "Handler Feed Two" {
		t.Errorf("getFeed output = %+v", out)
	}
}

func TestHandler_getFeed_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, out, err := svc.getFeed(context.Background(), nil, GetFeedInput{FeedID: "missing"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

func TestHandler_listPackages_ForwardsAllFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/packaging/Feeds/feed-h3/packages" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("packageNameQuery") != "handler-pkg" {
			t.Errorf("packageNameQuery = %q", q.Get("packageNameQuery"))
		}
		if q.Get("protocolType") != "maven" {
			t.Errorf("protocolType = %q", q.Get("protocolType"))
		}
		if q.Get("includeAllVersions") != "true" {
			t.Errorf("includeAllVersions = %q", q.Get("includeAllVersions"))
		}
		if q.Get("includeDeleted") != "true" {
			t.Errorf("includeDeleted = %q", q.Get("includeDeleted"))
		}
		if q.Get("$top") != "15" {
			t.Errorf("$top = %q", q.Get("$top"))
		}
		if q.Get("$skip") != "25" {
			t.Errorf("$skip = %q", q.Get("$skip"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"p-h1","name":"handler-pkg","protocolType":"maven"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listPackages(context.Background(), nil, ListPackagesInput{
		FeedID:             "feed-h3",
		PackageNameQuery:   "handler-pkg",
		ProtocolType:       "maven",
		IncludeAllVersions: true,
		IncludeDeleted:     true,
		Top:                15,
		Skip:               25,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].ID != "p-h1" || out.Items[0].ProtocolType != "maven" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listPackages_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listPackages(context.Background(), nil, ListPackagesInput{FeedID: "feed-h3"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_listPackageVersions_UsesFeedAndPackageID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/packaging/Feeds/feed-h4/Packages/pkg-h4/versions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"v-h1","version":"9.9.9"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listPackageVersions(context.Background(), nil, ListPackageVersionsInput{FeedID: "feed-h4", PackageID: "pkg-h4"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Version != "9.9.9" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listPackageVersions_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listPackageVersions(context.Background(), nil, ListPackageVersionsInput{FeedID: "feed-h4", PackageID: "pkg-h4"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}

func TestHandler_getPackage_UsesFeedAndPackageID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/packaging/Feeds/feed-h5/Packages/pkg-h5" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"pkg-h5","name":"handler-get-pkg"}`))
	})
	defer srv.Close()

	_, out, err := svc.getPackage(context.Background(), nil, GetPackageInput{FeedID: "feed-h5", PackageID: "pkg-h5"})
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.ID != "pkg-h5" || out.Name != "handler-get-pkg" {
		t.Errorf("getPackage output = %+v", out)
	}
}

func TestHandler_getPackage_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	_, out, err := svc.getPackage(context.Background(), nil, GetPackageInput{FeedID: "feed-h5", PackageID: "missing"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
	if out != nil {
		t.Errorf("expected nil output on error, got %+v", out)
	}
}

func TestHandler_listFeedViews_UsesFeedID(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_apis/packaging/Feeds/feed-h6/views" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"view-h1","name":"Handler View"}]}`))
	})
	defer srv.Close()

	_, out, err := svc.listFeedViews(context.Background(), nil, ListFeedViewsInput{FeedID: "feed-h6"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count != 1 || len(out.Items) != 1 || out.Items[0].Name != "Handler View" {
		t.Errorf("ListResult = %+v", out)
	}
}

func TestHandler_listFeedViews_PropagatesError(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	_, _, err := svc.listFeedViews(context.Background(), nil, ListFeedViewsInput{FeedID: "feed-h6"})
	if err == nil {
		t.Fatal("expected error to propagate from handler")
	}
}
