package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Xuzeipan/silta/desktop/internal/releasefeed"
)

func TestVersionComparison(t *testing.T) {
	cases := []struct {
		candidate, current string
		want               bool
	}{
		{"0.3.0", "0.2.0", true}, {"v0.3.0", "0.3.0", false},
		{"1.0.0", "0.99.9", true}, {"0.2.0", "0.2.0", false},
		{"0.3.0-rc.1", "0.2.0", false}, {"0.3", "0.2.0", false},
	}
	for _, tc := range cases {
		if got := newer(tc.candidate, tc.current); got != tc.want {
			t.Errorf("newer(%q,%q) = %v, want %v", tc.candidate, tc.current, got, tc.want)
		}
	}
}

func TestSelectAssetRequiresExactStableAssetAndDigest(t *testing.T) {
	payload := []byte("release archive")
	asset := makeAsset("silta-0.3.0-macos-arm64.zip", payload)
	release := Release{TagName: "v0.3.0", Assets: []Asset{
		{Name: "silta-0.3.0-macos-arm64-debug.zip", BrowserDownloadURL: asset.BrowserDownloadURL, Size: asset.Size, Digest: asset.Digest},
		asset,
		{Name: "silta-0.2.0-macos-arm64.zip", BrowserDownloadURL: asset.BrowserDownloadURL, Size: asset.Size, Digest: asset.Digest},
	}}
	got, err := SelectAsset(release, "darwin", "arm64")
	if err != nil || got.Name != asset.Name {
		t.Fatalf("selected %+v, err %v", got, err)
	}
	if _, err := SelectAsset(release, "windows", "amd64"); !errors.Is(err, ErrNoAsset) {
		t.Fatalf("want ErrNoAsset, got %v", err)
	}
	asset.Digest = ""
	release.Assets = []Asset{asset}
	if _, err := SelectAsset(release, "darwin", "arm64"); err == nil {
		t.Fatal("asset without a sha256 digest was accepted")
	}
	release.Prerelease = true
	if _, err := SelectAsset(release, "darwin", "arm64"); !errors.Is(err, ErrNoAsset) {
		t.Fatalf("prerelease was accepted: %v", err)
	}
}

func TestCheckAcceptsStableReleaseAndRejectsPrerelease(t *testing.T) {
	clientFor := func(body string) *http.Client {
		return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.String() != ReleaseAPI {
				return nil, fmt.Errorf("unexpected URL %s", req.URL)
			}
			return response(http.StatusOK, body, int64(len(body))), nil
		})}
	}

	payload := []byte("update payload")
	digest := sha256.Sum256(payload)
	valid := fmt.Sprintf(`{"schema":1,"version":"0.3.0","notes":"更新说明","packages":{"darwin/arm64":{"url":"%s/releases/0.3.0/silta-0.3.0-macos-arm64.zip","size":%d,"sha256":"%x","format":"app-zip"},"linux/amd64":{"url":"%s/releases/0.3.0/silta-0.3.0-linux-amd64.tar.gz","size":%d,"sha256":"%x","format":"linux-tar.gz"}}}`, releasefeed.BucketURL, len(payload), digest, releasefeed.BucketURL, len(payload), digest)
	release, update, err := Check(context.Background(), clientFor(valid), "0.2.0")
	if err != nil || !update || release.TagName != "0.3.0" || release.Body != "更新说明" {
		t.Fatalf("release=%+v update=%v err=%v", release, update, err)
	}
	linux, err := SelectAsset(release, "linux", "amd64")
	if err != nil || linux.Name != "silta-0.3.0-linux-amd64.tar.gz" {
		t.Fatalf("linux asset %+v err %v", linux, err)
	}
	for _, bad := range []string{
		`{"schema":1,"version":"0.3.0","packages":{}}`,
		`{"schema":2,"version":"0.3.0","packages":{}}`,
		`{"schema":1,"version":"0.3.0","packages":{"darwin/arm64":{"url":"https://github.example/silta.zip","size":1,"sha256":"` + strings.Repeat("0", 64) + `","format":"app-zip"}}}`,
	} {
		if _, _, err := Check(context.Background(), clientFor(bad), "0.2.0"); err == nil {
			t.Fatalf("invalid manifest accepted: %s", bad)
		}
	}
	_, _, err = Check(context.Background(), clientFor(`{"schema":1,"version":"0.4.0-rc.1","packages":{}}`), "0.3.0")
	if !errors.Is(err, ErrUnstableRelease) {
		t.Fatalf("want unstable release error, got %v", err)
	}
}

func TestDownloadChecksLengthAndDigest(t *testing.T) {
	payload := []byte("verified release archive")
	asset := makeAsset("silta-0.3.0-linux-amd64.tar.gz", payload)
	tempDir := t.TempDir()
	client := clientReturning(response(http.StatusOK, string(payload), int64(len(payload))))

	path, err := downloadTo(context.Background(), client, asset, nil, tempDir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("downloaded bytes %q, err %v", got, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	asset.Digest = "sha256:" + strings.Repeat("0", 64)
	if _, err := downloadTo(context.Background(), client, asset, nil, tempDir); err == nil {
		t.Fatal("download with a bad digest was accepted")
	}
	asset = makeAsset("silta-0.3.0-linux-amd64.tar.gz", payload)
	badLengthClient := clientReturning(response(http.StatusOK, string(payload), int64(len(payload)+1)))
	if _, err := downloadTo(context.Background(), badLengthClient, asset, nil, tempDir); err == nil {
		t.Fatal("download with a mismatched Content-Length was accepted")
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("failed downloads left files behind: entries=%v err=%v", entries, err)
	}
}

func TestDownloadCancellationRemovesPartialArchive(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	asset := makeAsset("silta-0.3.0-linux-amd64.tar.gz", []byte(strings.Repeat("x", 32)))
	tempDir := t.TempDir()
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Body:          &blockingBody{ctx: req.Context(), started: started},
			ContentLength: -1,
			Header:        make(http.Header),
			Request:       req,
		}, nil
	})}
	result := make(chan error, 1)
	go func() {
		_, err := downloadTo(ctx, client, asset, nil, tempDir)
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("download did not start reading the response")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("want context cancellation, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("download did not stop after cancellation")
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("canceled download left files behind: entries=%v err=%v", entries, err)
	}
}

func TestExtractLinuxReleaseArchiveContents(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "silta-0.3.0-linux-amd64.tar.gz")
	writeTarGz(t, archivePath, []tarEntry{
		{name: "silta", mode: 0o755, data: []byte("#!/bin/sh\nexit 0\n")},
		{name: "icon.png", mode: 0o644, data: []byte("icon")},
		{name: "silta.desktop", mode: 0o644, data: []byte("[Desktop Entry]\n")},
		{name: "silta.png", mode: 0o644, data: []byte("image")},
		{name: ".mygo-files/manifest", mode: 0o644, data: []byte("manifest")},
	})
	destination := filepath.Join(t.TempDir(), "payload")
	if err := os.Mkdir(destination, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := extractArchive(archivePath, destination, "linux"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"silta", "icon.png", "silta.desktop", "silta.png", ".mygo-files/manifest"} {
		if _, err := os.Stat(filepath.Join(destination, name)); err != nil {
			t.Errorf("expected extracted file %s: %v", name, err)
		}
	}
	info, err := os.Stat(filepath.Join(destination, "silta"))
	if err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("silta is not executable: info=%v err=%v", info, err)
	}
}

func TestExtractRejectsTraversalAndUnexpectedLinuxFiles(t *testing.T) {
	for _, item := range []tarEntry{
		{name: "../escape", mode: 0o644, data: []byte("bad")},
		{name: "other-program", mode: 0o755, data: []byte("bad")},
		{name: "silta/child", mode: 0o644, data: []byte("bad")},
	} {
		t.Run(item.name, func(t *testing.T) {
			archivePath := filepath.Join(t.TempDir(), "bad.tar.gz")
			writeTarGz(t, archivePath, []tarEntry{item})
			root := t.TempDir()
			destination := filepath.Join(root, "payload")
			if err := os.Mkdir(destination, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := extractArchive(archivePath, destination, "linux"); err == nil {
				t.Fatal("unsafe archive was accepted")
			}
			if _, err := os.Stat(filepath.Join(root, "escape")); !os.IsNotExist(err) {
				t.Fatalf("archive wrote outside destination: %v", err)
			}
		})
	}
}

func TestExtractMacAppBundle(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "silta-0.3.0-macos-arm64.zip")
	writeMacZip(t, archivePath, "")
	destination := filepath.Join(t.TempDir(), "payload")
	if err := os.Mkdir(destination, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := extractArchive(archivePath, destination, "darwin"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(destination, "Silta.app", "Contents", "Info.plist")); err != nil {
		t.Fatalf("missing app Info.plist: %v", err)
	}
	info, err := os.Stat(filepath.Join(destination, "Silta.app", "Contents", "MacOS", "Silta"))
	if err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("missing executable app content: info=%v err=%v", info, err)
	}
}

func TestExtractMacRejectsMetadataAndTraversal(t *testing.T) {
	for _, unsafeEntry := range []string{"metadata", "traversal"} {
		t.Run(unsafeEntry, func(t *testing.T) {
			archivePath := filepath.Join(t.TempDir(), "bad.zip")
			writeMacZip(t, archivePath, unsafeEntry)
			destination := filepath.Join(t.TempDir(), "payload")
			if err := os.Mkdir(destination, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := extractArchive(archivePath, destination, "darwin"); err == nil {
				t.Fatalf("unsafe archive entry %q was accepted", unsafeEntry)
			}
		})
	}
}

func TestMacInstallTargetRequiresExactBundleExecutable(t *testing.T) {
	target, err := macInstallTarget("/Applications/Silta.app/Contents/MacOS/Silta")
	if err != nil || target != "/Applications/Silta.app" {
		t.Fatalf("target=%q err=%v", target, err)
	}
	for _, path := range []string{
		"Silta", "/Applications/Silta", "/Applications/Silta.app/Silta",
		"/dev/Silta.app/Contents/MacOS/Silta", "/Applications/Other.app/Contents/MacOS/Silta",
	} {
		if _, err := macInstallTarget(path); err == nil {
			t.Errorf("invalid executable path %q was accepted", path)
		}
	}
}

func TestInstallScriptReplacesLinuxTargetInTemporaryDirectory(t *testing.T) {
	root := t.TempDir()
	workDir := filepath.Join(root, "work")
	if err := os.Mkdir(workDir, 0o700); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(root, "installed")
	if err := os.Mkdir(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(parent, "silta")
	if err := os.WriteFile(target, []byte("old version"), 0o755); err != nil {
		t.Fatal(err)
	}
	pidFile := filepath.Join(root, "launched-pid")
	source := filepath.Join(workDir, "silta")
	program := fmt.Sprintf("#!/bin/sh\nprintf '%%s' \"$$\" > %q\nexec sleep 60\n", pidFile)
	if err := os.WriteFile(source, []byte(program), 0o755); err != nil {
		t.Fatal(err)
	}
	if err, output := runInstallScript(t, installScript(source, target, 2147483647, workDir, "linux"), workDir, nil); err != nil {
		t.Fatalf("installer failed: %v\n%s", err, output)
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, []byte(program)) {
		t.Fatalf("target=%q err=%v", got, err)
	}
	var pidText []byte
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		pidText, err = os.ReadFile(pidFile)
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("installer did not restart the installed program: %v", err)
	}
	pid, err := strconv.Atoi(string(pidText))
	if err != nil {
		t.Fatal(err)
	}
	if process, err := os.FindProcess(pid); err == nil {
		_ = process.Kill()
	}
	if _, err := os.Stat(workDir); !os.IsNotExist(err) {
		t.Fatalf("installer work directory was not cleaned: %v", err)
	}
}

func TestInstallScriptRollsBackWhenReplacementFails(t *testing.T) {
	root := t.TempDir()
	workDir := filepath.Join(root, "work")
	if err := os.Mkdir(workDir, 0o700); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(root, "installed")
	if err := os.Mkdir(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(parent, "silta")
	if err := os.WriteFile(target, []byte("old version"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(workDir, "silta")
	if err := os.WriteFile(source, []byte("new version"), 0o755); err != nil {
		t.Fatal(err)
	}
	wrapperDir := filepath.Join(root, "bin")
	if err := os.Mkdir(wrapperDir, 0o755); err != nil {
		t.Fatal(err)
	}
	counter := filepath.Join(root, "mv-count")
	wrapper := fmt.Sprintf("#!/bin/sh\nn=0\n[ ! -f %q ] || n=$(cat %q)\nn=$((n+1))\nprintf '%%s' \"$n\" > %q\n[ \"$n\" -ne 2 ] || exit 1\nexec /bin/mv \"$@\"\n", counter, counter, counter)
	if err := os.WriteFile(filepath.Join(wrapperDir, "mv"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "PATH="+wrapperDir+":"+os.Getenv("PATH"))
	if err, _ := runInstallScript(t, installScript(source, target, 2147483647, workDir, "linux"), workDir, env); err == nil {
		t.Fatal("injected move failure should fail installation")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "old version" {
		t.Fatalf("failed replacement did not restore previous target: content=%q err=%v", got, err)
	}
	if _, err := os.Stat(workDir); !os.IsNotExist(err) {
		t.Fatalf("installer work directory was not cleaned: %v", err)
	}
	if _, err := os.Stat(parent); err != nil {
		t.Fatalf("install target parent disappeared: %v", err)
	}
	matches, err := filepath.Glob(filepath.Join(parent, ".silta-update.*"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("installer staging directory remained: matches=%v err=%v", matches, err)
	}
}

func TestInstallScriptRollsBackWhenRestartFails(t *testing.T) {
	root := t.TempDir()
	workDir := filepath.Join(root, "work")
	parent := filepath.Join(root, "installed")
	if err := os.Mkdir(workDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(parent, "silta")
	if err := os.WriteFile(target, []byte("old version"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(workDir, "silta")
	if err := os.WriteFile(source, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err, output := runInstallScript(t, installScript(source, target, 2147483647, workDir, "linux"), workDir, nil); err == nil {
		t.Fatalf("failed restart should fail installation: %s", output)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "old version" {
		t.Fatalf("restart failure did not restore previous target: content=%q err=%v", got, err)
	}
	matches, err := filepath.Glob(filepath.Join(parent, ".silta-update.*"))
	if err != nil || len(matches) != 0 {
		t.Fatalf("installer staging directory remained: matches=%v err=%v", matches, err)
	}
}

func makeAsset(name string, payload []byte) Asset {
	digest := sha256.Sum256(payload)
	return Asset{
		Name:               name,
		BrowserDownloadURL: releasefeed.BucketURL + "/releases/v0.3.0/" + name,
		Size:               int64(len(payload)),
		Digest:             "sha256:" + hex.EncodeToString(digest[:]),
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func clientReturning(resp *http.Response) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		copyResp := *resp
		if resp.Body != nil {
			data, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, err
			}
			resp.Body = io.NopCloser(bytes.NewReader(data))
			copyResp.Body = io.NopCloser(bytes.NewReader(data))
		}
		return &copyResp, nil
	})}
}

func response(status int, body string, contentLength int64) *http.Response {
	return &http.Response{
		StatusCode:    status,
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: contentLength,
		Header:        make(http.Header),
	}
}

type blockingBody struct {
	ctx     context.Context
	started chan struct{}
	sent    bool
}

func (b *blockingBody) Read(p []byte) (int, error) {
	if !b.sent {
		b.sent = true
		close(b.started)
		return copy(p, []byte("partial")), nil
	}
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (b *blockingBody) Close() error { return nil }

type tarEntry struct {
	name string
	mode int64
	data []byte
}

func writeTarGz(t *testing.T, archivePath string, entries []tarEntry) {
	t.Helper()
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	writer := tar.NewWriter(gz)
	for _, entry := range entries {
		header := &tar.Header{Name: entry.name, Mode: entry.mode, Size: int64(len(entry.data)), Typeflag: tar.TypeReg}
		if strings.HasSuffix(entry.name, "/") {
			header.Typeflag = tar.TypeDir
			header.Size = 0
		}
		if err := writer.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write(entry.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func writeMacZip(t *testing.T, archivePath, unsafeEntry string) {
	t.Helper()
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	add := func(name string, mode os.FileMode, data string) {
		t.Helper()
		header := &zip.FileHeader{Name: name}
		header.SetMode(mode)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	add("Silta.app/", os.ModeDir|0o755, "")
	add("Silta.app/Contents/", os.ModeDir|0o755, "")
	add("Silta.app/Contents/Info.plist", 0o644, "<?xml version=\"1.0\"?><plist/>")
	add("Silta.app/Contents/MacOS/", os.ModeDir|0o755, "")
	add("Silta.app/Contents/MacOS/Silta", 0o755, "binary")
	switch unsafeEntry {
	case "metadata":
		add("__MACOSX/._Silta", 0o644, "metadata")
	case "traversal":
		add("../escape", 0o644, "bad")
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func runInstallScript(t *testing.T, script, workDir string, env []string) (error, []byte) {
	t.Helper()
	scriptPath := filepath.Join(workDir, "install.sh")
	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", scriptPath)
	cmd.Dir = workDir
	if env != nil {
		cmd.Env = env
	}
	output, err := cmd.CombinedOutput()
	return err, output
}
