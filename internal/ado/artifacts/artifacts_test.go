// SPDX-License-Identifier: MIT

package artifacts

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rangertaha/ado-mcp/internal/ado"
	"github.com/rangertaha/ado-mcp/internal/client"
)

// artifacts uses the Feeds host client.
func newTestService(t *testing.T, h http.HandlerFunc) (*service, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	c, err := client.New(srv.URL, client.NewPATAuthorizer("t"), client.WithAPIVersion("7.1"))
	if err != nil {
		t.Fatal(err)
	}
	return &service{c: &ado.Clients{Feeds: c}}, srv
}

func TestListFeeds_DecodesResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/packaging/feeds" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"f1","name":"Feed One","description":"d","url":"u","fullyQualifiedName":"org/Feed One"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListFeeds(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "f1" || out[0].Name != "Feed One" || out[0].Description != "d" ||
		out[0].URL != "u" || out[0].FullyQualifiedName != "org/Feed One" {
		t.Errorf("got %+v", out)
	}
}

func TestListFeeds_ErrorPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	out, err := svc.ListFeeds(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil output, got %+v", out)
	}
}

func TestGetFeed_DecodesResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/packaging/feeds/f1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"f1","name":"Feed One"}`))
	})
	defer srv.Close()

	out, err := svc.GetFeed(context.Background(), "f1")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "f1" || out.Name != "Feed One" {
		t.Errorf("got %+v", out)
	}
}

func TestGetFeed_ErrorPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	out, err := svc.GetFeed(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil output, got %+v", out)
	}
}

func TestListPackages_ForwardsFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/packaging/Feeds/f1/packages" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("packageNameQuery") != "lodash" {
			t.Errorf("packageNameQuery = %q", q.Get("packageNameQuery"))
		}
		if q.Get("protocolType") != "npm" {
			t.Errorf("protocolType = %q", q.Get("protocolType"))
		}
		if q.Get("includeAllVersions") != "true" {
			t.Errorf("includeAllVersions = %q", q.Get("includeAllVersions"))
		}
		if q.Get("includeDeleted") != "true" {
			t.Errorf("includeDeleted = %q", q.Get("includeDeleted"))
		}
		if q.Get("$top") != "10" {
			t.Errorf("$top = %q", q.Get("$top"))
		}
		if q.Get("$skip") != "20" {
			t.Errorf("$skip = %q", q.Get("$skip"))
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"p1","name":"lodash","protocolType":"npm","url":"u"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListPackages(context.Background(), "f1", "lodash", "npm", true, true, 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "p1" || out[0].Name != "lodash" || out[0].ProtocolType != "npm" || out[0].URL != "u" {
		t.Errorf("got %+v", out)
	}
}

func TestListPackages_OmitsUnsetFilters(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, key := range []string{
			"packageNameQuery", "protocolType", "includeAllVersions", "includeDeleted", "$top", "$skip",
		} {
			if q.Get(key) != "" {
				t.Errorf("expected %q to be absent, got %q", key, q.Get(key))
			}
		}
		_, _ = w.Write([]byte(`{"count":0,"value":[]}`))
	})
	defer srv.Close()

	out, err := svc.ListPackages(context.Background(), "f1", "", "", false, false, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("got %+v", out)
	}
}

func TestListPackages_ErrorPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	out, err := svc.ListPackages(context.Background(), "f1", "", "", false, false, 0, 0)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil output, got %+v", out)
	}
}

func TestListPackageVersions_DecodesResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/packaging/Feeds/f1/Packages/p1/versions" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"v1","version":"1.2.3","publishDate":"2024-01-01","isLatest":true}]}`))
	})
	defer srv.Close()

	out, err := svc.ListPackageVersions(context.Background(), "f1", "p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "v1" || out[0].Version != "1.2.3" || out[0].PublishDate != "2024-01-01" || !out[0].IsLatest {
		t.Errorf("got %+v", out)
	}
}

func TestListPackageVersions_ErrorPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	out, err := svc.ListPackageVersions(context.Background(), "f1", "p1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil output, got %+v", out)
	}
}

func TestGetPackage_DecodesResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/packaging/Feeds/f1/Packages/p1" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"id":"p1","name":"lodash","protocolType":"npm","url":"u"}`))
	})
	defer srv.Close()

	out, err := svc.GetPackage(context.Background(), "f1", "p1")
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != "p1" || out.Name != "lodash" || out.ProtocolType != "npm" || out.URL != "u" {
		t.Errorf("got %+v", out)
	}
}

func TestGetPackage_ErrorPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	})
	defer srv.Close()

	out, err := svc.GetPackage(context.Background(), "f1", "missing")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil output, got %+v", out)
	}
}

func TestListFeedViews_DecodesResponse(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/_apis/packaging/Feeds/f1/views" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"count":1,"value":[{"id":"v1","name":"Release","type":"release","url":"u","visibility":"organization"}]}`))
	})
	defer srv.Close()

	out, err := svc.ListFeedViews(context.Background(), "f1")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ID != "v1" || out[0].Name != "Release" || out[0].Type != "release" ||
		out[0].URL != "u" || out[0].Visibility != "organization" {
		t.Errorf("got %+v", out)
	}
}

func TestListFeedViews_ErrorPath(t *testing.T) {
	svc, srv := newTestService(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})
	defer srv.Close()

	out, err := svc.ListFeedViews(context.Background(), "f1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if out != nil {
		t.Errorf("expected nil output, got %+v", out)
	}
}
