package netutil

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFetchGitHubLatestTagFromURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("expected HEAD, got %s", r.Method)
		}
		w.Header().Set("Location", "https://github.com/oven-sh/bun/releases/tag/bun-v1.4.5")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()

	tag, err := FetchGitHubLatestTagFromURL(context.Background(), NoRedirectClient(), srv.URL+"/oven-sh/bun/releases/latest")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if tag != "bun-v1.4.5" {
		t.Fatalf("got %q, want %q", tag, "bun-v1.4.5")
	}
}

func TestFetchNPMLatestFromBase(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/@openai/codex/latest" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"name":"@openai/codex","version":"0.180.0"}`))
	}))
	defer srv.Close()

	ver, err := FetchNPMLatestFromBase(context.Background(), srv.Client(), srv.URL, "@openai/codex")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if ver != "0.180.0" {
		t.Fatalf("got %q, want 0.180.0", ver)
	}
}

func TestFetchPyPILatestFromBase(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pypi/markitdown/json" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"info":{"version":"0.1.9"}}`))
	}))
	defer srv.Close()

	ver, err := FetchPyPILatestFromBase(context.Background(), srv.Client(), srv.URL, "markitdown")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if ver != "0.1.9" {
		t.Fatalf("got %q, want 0.1.9", ver)
	}
}

func TestDownloadToFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello-deb-payload"))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "sub", "pkg.deb")
	if err := DownloadToFile(context.Background(), srv.Client(), srv.URL+"/pkg.deb", dest, nil); err != nil {
		t.Fatalf("download failed: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if string(got) != "hello-deb-payload" {
		t.Fatalf("got %q", string(got))
	}
}
