package sources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"ubuntu-updater/internal/model"
)

func TestUpdateSelfVerifiesELFAndSHA256(t *testing.T) {
	elfPayload := append([]byte{0x7f, 'E', 'L', 'F'}, []byte("fake-new-binary-payload-v0.2.0")...)
	sum := sha256.Sum256(elfPayload)
	sumHex := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ubuntu-updater-linux-amd64":
			_, _ = w.Write(elfPayload)
		case "/SHA256SUMS":
			_, _ = w.Write([]byte(sumHex + "  ubuntu-updater-linux-amd64\n"))
		case "/bad.html":
			_, _ = w.Write([]byte("<html>404 Not Found</html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	exePath := filepath.Join(t.TempDir(), "ubuntu-updater")
	if err := os.WriteFile(exePath, []byte{0x7f, 'E', 'L', 'F', 1, 2, 3}, 0o755); err != nil {
		t.Fatal(err)
	}

	// Reject non-ELF payload without overwriting current binary
	badItem := model.AppItem{
		Meta: map[string]string{
			"tag":          "v0.2.0",
			"asset_name":   "ubuntu-updater-linux-amd64",
			"download_url": srv.URL + "/bad.html",
			"exe_path":     exePath,
		},
	}
	if err := UpdateSelf(context.Background(), srv.Client(), badItem, nil); err == nil {
		t.Fatal("expected non-ELF download to be rejected")
	}

	// Valid ELF + matching SHA256 replaces binary atomically
	goodItem := model.AppItem{
		Meta: map[string]string{
			"tag":           "v0.2.0",
			"asset_name":    "ubuntu-updater-linux-amd64",
			"download_url":  srv.URL + "/ubuntu-updater-linux-amd64",
			"checksums_url": srv.URL + "/SHA256SUMS",
			"exe_path":      exePath,
		},
	}
	if err := UpdateSelf(context.Background(), srv.Client(), goodItem, nil); err != nil {
		t.Fatalf("UpdateSelf failed: %v", err)
	}
	got, err := os.ReadFile(exePath)
	if err != nil || string(got) != string(elfPayload) {
		t.Fatalf("binary was not replaced cleanly: err=%v len=%d", err, len(got))
	}
}
