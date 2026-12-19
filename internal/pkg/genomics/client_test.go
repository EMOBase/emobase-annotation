package genomics

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	configs "github.com/EMOBase/emobase-annotation/internal/pkg/config"
)

func server(t *testing.T, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/versions" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"data":{"versions":[{"name":"v1","isDefault":false},{"name":"Release 2","isDefault":true}],"total":2,"page":1,"pageSize":100}}`)
	}))
}

func TestResolve(t *testing.T) {
	var hits atomic.Int32
	srv := server(t, &hits)
	defer srv.Close()
	c := New(configs.GenomicsConfig{URL: srv.URL})
	ctx := context.Background()

	r, err := c.Resolve(ctx, "")
	if err != nil || r.Name != "Release 2" || r.Slug != "release_2" {
		t.Fatalf("default: %+v, %v", r, err)
	}
	r, err = c.Resolve(ctx, "v1")
	if err != nil || r.Slug != "v1" {
		t.Fatalf("named: %+v, %v", r, err)
	}
	if _, err = c.Resolve(ctx, "nope"); !errors.Is(err, ErrUnknownVersion) {
		t.Fatalf("unknown: %v", err)
	}
	if hits.Load() != 1 {
		t.Errorf("expected the version list to be cached, got %d fetches", hits.Load())
	}
}

func TestResolveFallsBackToStaleCache(t *testing.T) {
	var hits atomic.Int32
	srv := server(t, &hits)
	c := New(configs.GenomicsConfig{URL: srv.URL, CacheTTL: 1})
	if _, err := c.Resolve(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	srv.Close()
	r, err := c.Resolve(context.Background(), "")
	if err != nil || r.Name != "Release 2" {
		t.Fatalf("stale fallback: %+v, %v", r, err)
	}
}

func TestResolveUnavailable(t *testing.T) {
	c := New(configs.GenomicsConfig{URL: "http://127.0.0.1:1"})
	if _, err := c.Resolve(context.Background(), ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("got %v", err)
	}
}

func TestResolveOverrideAndDisabled(t *testing.T) {
	c := New(configs.GenomicsConfig{DefaultVersionOverride: "Dev One"})
	r, err := c.Resolve(context.Background(), "")
	if err != nil || r.Slug != "dev_one" {
		t.Fatalf("%+v, %v", r, err)
	}
	r, err = c.Resolve(context.Background(), "anything")
	if err != nil || r.Slug != "anything" {
		t.Fatalf("%+v, %v", r, err)
	}
}
