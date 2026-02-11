package download

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/metrovoc/sk/internal/auth"
)

func TestDownloadSavesFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("payload"))
	}))
	defer server.Close()

	creds := auth.Credentials{Token: "xoxc-test", Cookie: "xoxd-test"}
	dl := NewDownloader(creds)
	dl.client.Sleep = func(ctx context.Context, d time.Duration) error { return nil }

	outDir := t.TempDir()
	path, err := dl.Download(context.Background(), server.URL+"/file.txt", outDir)
	if err != nil {
		t.Fatalf("download failed: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if string(data) != "payload" {
		t.Fatalf("unexpected content: %s", string(data))
	}
}

func TestIsSlackHost(t *testing.T) {
	cases := map[string]bool{
		"slack.com":          true,
		"api.slack.com":      true,
		"files.slack.com":    true,
		"example.com":        false,
		"slack.com.evil":     false,
		"sub.slack.com.evil": false,
		"":                   false,
	}
	for host, expected := range cases {
		if got := isSlackHost(host); got != expected {
			t.Fatalf("host %s expected %v, got %v", host, expected, got)
		}
	}
}

func TestResolveOutputPath(t *testing.T) {
	tmp := t.TempDir()

	path, err := resolveOutputPath("", "file.txt")
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if filepath.Base(path) != "file.txt" {
		t.Fatalf("unexpected path: %s", path)
	}

	path, err = resolveOutputPath(tmp, "file.txt")
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if filepath.Dir(path) != tmp {
		t.Fatalf("unexpected dir: %s", path)
	}

	custom := filepath.Join(tmp, "custom.txt")
	path, err = resolveOutputPath(custom, "file.txt")
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if path != custom {
		t.Fatalf("unexpected path: %s", path)
	}

	trailing := tmp + string(os.PathSeparator)
	path, err = resolveOutputPath(trailing, "file.txt")
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if filepath.Dir(path) != tmp {
		t.Fatalf("unexpected dir: %s", path)
	}
}
