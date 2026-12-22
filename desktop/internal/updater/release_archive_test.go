package updater

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// SILTA_RELEASE_DIR points at the actual assets before uploading a release.
func TestReleaseArchives(t *testing.T) {
	dir := os.Getenv("SILTA_RELEASE_DIR")
	if dir == "" {
		t.Skip("release archives not supplied")
	}
	for _, suffix := range []string{"macos-arm64.zip", "macos-amd64.zip", "linux-amd64.tar.gz"} {
		t.Run(suffix, func(t *testing.T) {
			files, err := filepath.Glob(filepath.Join(dir, "silta-*-"+suffix))
			if err != nil || len(files) != 1 {
				t.Fatalf("expected exactly one archive, got %v (%v)", files, err)
			}
			platform, binary := "linux", "silta"
			if strings.HasPrefix(suffix, "macos") {
				platform, binary = "darwin", "Silta.app/Contents/MacOS/Silta"
			}
			dst := t.TempDir()
			if err := extractArchive(files[0], dst, platform); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(filepath.Join(dst, binary))
			if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 || info.Size() == 0 {
				t.Fatalf("invalid executable %s: %v", binary, err)
			}
			if platform == "darwin" && runtime.GOOS == "darwin" {
				out, err := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", filepath.Join(dst, "Silta.app")).CombinedOutput()
				if err != nil {
					t.Fatalf("invalid bundle signature: %s (%v)", out, err)
				}
			}
		})
	}
}
