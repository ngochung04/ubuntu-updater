package envpath

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildUserPATHPrependsUserDirsAndLatestNVM(t *testing.T) {
	home := t.TempDir()
	mustMkdir := func(rel string) string {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}

	localBin := mustMkdir(".local/bin")
	bunBin := mustMkdir(".bun/bin")
	cargoBin := mustMkdir(".cargo/bin")
	_ = mustMkdir(".nvm/versions/node/v9.11.2/bin")
	_ = mustMkdir(".nvm/versions/node/v20.19.0/bin")
	nvm22 := mustMkdir(".nvm/versions/node/v22.21.1/bin")

	got := BuildUserPATH(home, "/usr/bin:/bin:"+localBin)
	parts := strings.Split(got, string(os.PathListSeparator))

	wantPrefix := []string{localBin, bunBin, cargoBin, nvm22, "/usr/bin", "/bin"}
	if len(parts) != len(wantPrefix) {
		t.Fatalf("got %v, want %v", parts, wantPrefix)
	}
	for i, w := range wantPrefix {
		if parts[i] != w {
			t.Fatalf("index %d: got %q, want %q (all=%v)", i, parts[i], w, parts)
		}
	}
}
