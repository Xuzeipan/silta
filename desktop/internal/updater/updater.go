// Package updater discovers and stages Silta releases without touching user configuration.
package updater

import (
	"archive/tar"
	"archive/zip"

	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Xuzeipan/silta/desktop/internal/releasefeed"
)

const (
	ReleaseAPI        = releasefeed.BucketURL + "/updates.json"
	checkTimeout      = 12 * time.Second
	downloadTimeout   = 10 * time.Minute
	maxReleaseJSON    = 2 << 20
	maxDownloadSize   = int64(2 << 30)
	maxExpandedSize   = int64(8 << 30)
	maxArchiveEntries = 100000
)

var (
	ErrNoAsset         = errors.New("没有找到适合当前系统的安装包")
	ErrUnstableRelease = errors.New("版本服务返回的不是稳定版本")
)

type Release struct {
	TagName    string  `json:"tag_name"`
	Name       string  `json:"name"`
	Body       string  `json:"body"`
	HTMLURL    string  `json:"html_url"`
	Prerelease bool    `json:"prerelease"`
	Draft      bool    `json:"draft"`
	Assets     []Asset `json:"assets"`
}

type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"`
}

type Progress func(downloaded, total int64)

func Check(ctx context.Context, client *http.Client, current string) (Release, bool, error) {
	if client == nil {
		client = &http.Client{}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ReleaseAPI, nil)
	if err != nil {
		return Release{}, false, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := trustedClient(client).Do(req)
	if err != nil {
		return Release{}, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, false, fmt.Errorf("版本服务返回 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseJSON+1))
	if err != nil {
		return Release{}, false, err
	}
	if int64(len(data)) > maxReleaseJSON {
		return Release{}, false, errors.New("版本服务响应过大")
	}
	var manifest releasefeed.Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Release{}, false, err
	}
	version, ok := stableVersion(manifest.Version)
	if manifest.Schema != 1 || !ok || len(manifest.Packages) == 0 {
		return Release{}, false, ErrUnstableRelease
	}
	if len(manifest.Notes) > 16000 {
		return Release{}, false, errors.New("版本说明过长")
	}
	release := Release{TagName: version, Name: "Silta v" + version, Body: manifest.Notes, HTMLURL: releasefeed.BucketURL + "/download"}
	for platform, pkg := range manifest.Packages {
		if pkg.Format != "app-zip" && pkg.Format != "linux-tar.gz" {
			return Release{}, false, ErrUnstableRelease
		}
		parts := strings.Split(platform, "/")
		if len(parts) != 2 {
			return Release{}, false, ErrUnstableRelease
		}
		name := fmt.Sprintf("silta-%s-%s-%s.%s", version, platformName(parts[0]), parts[1], archiveExtension(pkg.Format))
		asset := Asset{Name: name, BrowserDownloadURL: pkg.URL, Size: pkg.Size, Digest: "sha256:" + pkg.SHA256}
		if err := validateAssetMetadata(asset); err != nil {
			return Release{}, false, err
		}
		release.Assets = append(release.Assets, asset)
	}
	return release, newer(version, current), nil
}

func platformName(goos string) string {
	if goos == "darwin" {
		return "macos"
	}
	return goos
}

func archiveExtension(format string) string {
	if format == "linux-tar.gz" {
		return "tar.gz"
	}
	return "zip"
}

func newer(candidate, current string) bool {
	candidateParts, ok := parseVersion(candidate)
	if !ok {
		return false
	}
	currentParts, ok := parseVersion(current)
	if !ok {
		return true
	}
	for i := range candidateParts {
		if candidateParts[i] < currentParts[i] {
			return false
		}
		if candidateParts[i] > currentParts[i] {
			return true
		}
	}
	return false
}

func stableVersion(s string) (string, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "v"))
	if _, ok := parseVersion(s); !ok {
		return "", false
	}
	return s, true
}

func parseVersion(s string) ([3]uint64, bool) {
	var parts [3]uint64
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "v"))
	items := strings.Split(s, ".")
	if len(items) != len(parts) {
		return parts, false
	}
	for i, item := range items {
		if item == "" || (len(item) > 1 && item[0] == '0') {
			return parts, false
		}
		for _, r := range item {
			if r < '0' || r > '9' {
				return parts, false
			}
		}
		value, err := strconv.ParseUint(item, 10, 64)
		if err != nil {
			return parts, false
		}
		parts[i] = value
	}
	return parts, true
}

func SelectAsset(release Release, goos, goarch string) (Asset, error) {
	version, ok := stableVersion(release.TagName)
	if !ok || release.Draft || release.Prerelease {
		return Asset{}, ErrNoAsset
	}
	var platform, extension string
	switch goos {
	case "darwin":
		platform, extension = "macos", ".zip"
	case "linux":
		platform, extension = "linux", ".tar.gz"
	default:
		return Asset{}, ErrNoAsset
	}
	if goarch != "arm64" && goarch != "amd64" {
		return Asset{}, ErrNoAsset
	}
	wanted := fmt.Sprintf("silta-%s-%s-%s%s", version, platform, goarch, extension)
	var selected *Asset
	for i := range release.Assets {
		if release.Assets[i].Name != wanted {
			continue
		}
		if selected != nil {
			return Asset{}, errors.New("版本清单包含重复平台")
		}
		selected = &release.Assets[i]
	}
	if selected == nil {
		return Asset{}, ErrNoAsset
	}
	return *selected, validateAssetMetadata(*selected)
}

func Download(ctx context.Context, client *http.Client, asset Asset, progress Progress) (string, error) {
	return downloadTo(ctx, client, asset, progress, os.TempDir())
}

func downloadTo(ctx context.Context, client *http.Client, asset Asset, progress Progress, tempDir string) (string, error) {
	if err := validateAssetMetadata(asset); err != nil {
		return "", err
	}
	if client == nil {
		client = &http.Client{}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := trustedClient(client).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载返回 HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != asset.Size {
		return "", fmt.Errorf("安装包长度不符：清单声明 %d 字节，响应为 %d 字节", asset.Size, resp.ContentLength)
	}

	suffix := ".tar.gz"
	if strings.HasSuffix(asset.Name, ".zip") {
		suffix = ".zip"
	}
	f, err := os.CreateTemp(tempDir, "silta-update-*"+suffix)
	if err != nil {
		return "", err
	}
	archivePath := f.Name()
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(archivePath)
		}
	}()

	digest := sha256.New()
	reader := io.Reader(io.LimitReader(resp.Body, asset.Size+1))
	if progress != nil {
		reader = &progressReader{r: reader, total: asset.Size, fn: progress}
	}
	written, err := io.Copy(io.MultiWriter(f, digest), reader)
	if err != nil {
		_ = f.Close()
		return "", err
	}
	if written != asset.Size {
		_ = f.Close()
		return "", fmt.Errorf("安装包长度不符：清单声明 %d 字节，实际为 %d 字节", asset.Size, written)
	}
	expected, err := assetDigestBytesChecked(asset.Digest)
	if err != nil || subtle.ConstantTimeCompare(digest.Sum(nil), expected) != 1 {
		_ = f.Close()
		return "", errors.New("安装包 sha256 校验失败")
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	keep = true
	return archivePath, nil
}

type progressReader struct {
	r           io.Reader
	total, done int64
	fn          Progress
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.done += int64(n)
	p.fn(p.done, p.total)
	return n, err
}

func validateAssetMetadata(asset Asset) error {
	if asset.Size <= 0 || asset.Size > maxDownloadSize {
		return fmt.Errorf("安装包长度无效：%d", asset.Size)
	}
	if _, err := assetDigestBytesChecked(asset.Digest); err != nil {
		return err
	}
	u, err := url.Parse(asset.BrowserDownloadURL)
	if err != nil || !isOfficialAssetURL(u) {
		return errors.New("安装包下载地址无效")
	}
	return nil
}

func assetDigestBytesChecked(digest string) ([]byte, error) {
	algorithm, encoded, found := strings.Cut(strings.TrimSpace(digest), ":")
	if !found || !strings.EqualFold(algorithm, "sha256") || len(encoded) != sha256.Size*2 {
		return nil, errors.New("安装包缺少有效的 sha256 校验值")
	}
	value, err := hex.DecodeString(encoded)
	if err != nil || len(value) != sha256.Size {
		return nil, errors.New("安装包缺少有效的 sha256 校验值")
	}
	return value, nil
}

func isOfficialAssetURL(u *url.URL) bool {
	return isTrustedURL(u) && strings.HasPrefix(u.EscapedPath(), "/releases/")
}

func isTrustedHost(host string) bool {
	host = strings.ToLower(host)
	return host == "silta-updates.cn-nb2.rains3.com" || strings.HasSuffix(host, ".rains3.com")
}

func isTrustedURL(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.User == nil && (u.Port() == "" || u.Port() == "443") && isTrustedHost(u.Hostname())
}

func trustedClient(client *http.Client) *http.Client {
	copyClient := *client
	previous := client.CheckRedirect
	copyClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !isTrustedURL(req.URL) {
			return errors.New("请求重定向到不受信任的主机")
		}
		if previous != nil {
			return previous(req, via)
		}
		if len(via) >= 10 {
			return http.ErrUseLastResponse
		}
		return nil
	}
	return &copyClient
}

func macInstallTarget(executable string) (string, error) {
	clean := filepath.Clean(executable)
	if !filepath.IsAbs(executable) || clean != executable || clean == "/dev" || strings.HasPrefix(clean, "/dev/") {
		return "", errors.New("macOS 安装目标必须是应用包内的绝对路径")
	}
	if filepath.Base(clean) != "Silta" {
		return "", errors.New("macOS 安装目标必须是 Silta.app/Contents/MacOS/Silta")
	}
	macOSDir := filepath.Dir(clean)
	contentsDir := filepath.Dir(macOSDir)
	bundleDir := filepath.Dir(contentsDir)
	if filepath.Base(macOSDir) != "MacOS" || filepath.Base(contentsDir) != "Contents" || filepath.Base(bundleDir) != "Silta.app" {
		return "", errors.New("macOS 安装目标必须是 Silta.app/Contents/MacOS/Silta")
	}
	if filepath.Join(bundleDir, "Contents", "MacOS", "Silta") != clean {
		return "", errors.New("macOS 安装目标路径无效")
	}
	return bundleDir, nil
}

// Install stages a verified archive and starts a detached helper. The application must quit after this returns.
func Install(archivePath string, executable string, pid int) error {
	if pid <= 1 {
		return errors.New("无效的应用进程号")
	}
	if executable == "" {
		return errors.New("应用程序路径为空")
	}
	workDir, err := os.MkdirTemp("", "silta-install-*")
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(workDir)
		}
	}()
	payloadDir := filepath.Join(workDir, "payload")
	if err := os.Mkdir(payloadDir, 0o700); err != nil {
		return err
	}
	if err := extractArchive(archivePath, payloadDir, runtime.GOOS); err != nil {
		return err
	}

	var source, target string
	switch runtime.GOOS {
	case "darwin":
		source = filepath.Join(payloadDir, "Silta.app")
		target, err = macInstallTarget(executable)
		if err != nil {
			return err
		}
	case "linux":
		if !filepath.IsAbs(executable) || filepath.Clean(executable) != executable || filepath.Base(executable) != "silta" {
			return errors.New("Linux 安装目标必须是名为 silta 的绝对路径")
		}
		source = filepath.Join(payloadDir, "silta")
		target = executable
	default:
		return ErrNoAsset
	}
	script := filepath.Join(workDir, "install.sh")
	if err := os.WriteFile(script, []byte(installScript(source, target, pid, workDir, runtime.GOOS)), 0o700); err != nil {
		return err
	}
	cmd := exec.Command("/bin/sh", script)
	cmd.Dir = workDir
	if err := cmd.Start(); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func validateArchive(archivePath string) error {
	workDir, err := os.MkdirTemp("", "silta-validate-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(workDir)
	return extractArchive(archivePath, workDir, runtime.GOOS)
}

func extractArchive(archivePath, destination, goos string) (err error) {
	info, err := os.Lstat(destination)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("安装包目标目录无效")
	}
	entries, err := os.ReadDir(destination)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return errors.New("安装包目标目录必须为空")
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(destination)
		}
	}()

	switch goos {
	case "darwin":
		if !strings.HasSuffix(strings.ToLower(archivePath), ".zip") {
			return ErrNoAsset
		}
		err = extractMacZip(archivePath, destination)
	case "linux":
		if !strings.HasSuffix(strings.ToLower(archivePath), ".tar.gz") && !strings.HasSuffix(strings.ToLower(archivePath), ".tgz") {
			return ErrNoAsset
		}
		err = extractLinuxTarGz(archivePath, destination)
	default:
		return ErrNoAsset
	}
	if err != nil {
		return err
	}
	complete = true
	return nil
}

func extractMacZip(archivePath, destination string) error {
	archive, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer archive.Close()
	if len(archive.File) == 0 || len(archive.File) > maxArchiveEntries {
		return errors.New("安装包为空或包含过多文件")
	}
	seen := make(map[string]struct{}, len(archive.File))
	var expanded int64
	for _, entry := range archive.File {
		name, isDir, err := cleanArchivePath(entry.Name, entry.Mode().IsDir())
		if err != nil {
			return err
		}
		if name == "" || !strings.HasPrefix(name, "Silta.app/") && name != "Silta.app" {
			return fmt.Errorf("macOS 安装包包含非预期路径 %q", entry.Name)
		}
		if strings.HasPrefix(name, "__MACOSX/") || strings.Contains(name, "/__MACOSX/") || name == "__MACOSX" {
			return errors.New("macOS 安装包不能包含 __MACOSX")
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf("安装包包含重复路径 %q", name)
		}
		seen[name] = struct{}{}
		mode := entry.Mode()
		if mode&os.ModeSymlink != 0 || mode&os.ModeType != 0 && !mode.IsDir() && !mode.IsRegular() {
			return fmt.Errorf("安装包包含不支持的文件类型 %q", entry.Name)
		}
		if !isDir {
			if entry.UncompressedSize64 == 0 || entry.UncompressedSize64 > uint64(maxExpandedSize) {
				return fmt.Errorf("安装包文件长度无效 %q", entry.Name)
			}
			if expanded > maxExpandedSize-int64(entry.UncompressedSize64) {
				return errors.New("安装包解压后过大")
			}
			expanded += int64(entry.UncompressedSize64)
		}
	}
	for _, entry := range archive.File {
		name, isDir, _ := cleanArchivePath(entry.Name, entry.Mode().IsDir())
		fullPath := filepath.Join(destination, filepath.FromSlash(name))
		if isDir {
			if err := os.MkdirAll(fullPath, 0o755); err != nil {
				return err
			}
			continue
		}
		mode := os.FileMode(0o644)
		if entry.Mode()&0o111 != 0 {
			mode = 0o755
		}
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			return err
		}
		input, err := entry.Open()
		if err != nil {
			return err
		}
		output, err := os.OpenFile(fullPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			_ = input.Close()
			return err
		}
		written, copyErr := io.Copy(output, io.LimitReader(input, int64(entry.UncompressedSize64)+1))
		inputCloseErr := input.Close()
		outputCloseErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if inputCloseErr != nil {
			return inputCloseErr
		}
		if outputCloseErr != nil {
			return outputCloseErr
		}
		if written != int64(entry.UncompressedSize64) {
			return fmt.Errorf("安装包文件长度不符 %q", entry.Name)
		}
		if err := os.Chmod(fullPath, mode); err != nil {
			return err
		}
	}
	return validateMacPayload(filepath.Join(destination, "Silta.app"))
}

func validateMacPayload(appPath string) error {
	infoPath := filepath.Join(appPath, "Contents", "Info.plist")
	info, err := os.Stat(infoPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("macOS 安装包缺少有效的 Silta.app/Contents/Info.plist")
	}
	macOSDir := filepath.Join(appPath, "Contents", "MacOS")
	entries, err := os.ReadDir(macOSDir)
	if err != nil {
		return errors.New("macOS 安装包缺少 Silta.app/Contents/MacOS")
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return nil
		}
	}
	return errors.New("macOS 安装包没有可执行的应用程序文件")
}

func extractLinuxTarGz(archivePath, destination string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gz.Close()
	reader := tar.NewReader(gz)
	seen := make(map[string]struct{})
	rootEntries := make(map[string]bool)
	fileEntries := make(map[string]bool)
	foundSilta := false
	var expanded int64
	for count := 0; ; count++ {
		if count >= maxArchiveEntries {
			return errors.New("安装包包含过多文件")
		}
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		isDir := header.Typeflag == tar.TypeDir
		name, _, err := cleanArchivePath(header.Name, isDir)
		if err != nil {
			return err
		}
		root := strings.SplitN(name, "/", 2)[0]
		if root != "silta" && root != "icon.png" && root != "silta.desktop" && root != "silta.png" && root != ".mygo-files" {
			return fmt.Errorf("Linux 安装包包含不允许的路径 %q", header.Name)
		}
		if root != ".mygo-files" && name != root {
			return fmt.Errorf("Linux 安装包包含不允许的嵌套路径 %q", header.Name)
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf("安装包包含重复路径 %q", name)
		}
		seen[name] = struct{}{}
		rootEntries[root] = true

		if isDir {
			if root != ".mygo-files" {
				return fmt.Errorf("Linux 安装包中的 %q 必须是文件", name)
			}
			if err := os.MkdirAll(filepath.Join(destination, filepath.FromSlash(name)), 0o755); err != nil {
				return err
			}
			continue
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			return fmt.Errorf("Linux 安装包包含不支持的文件类型 %q", header.Name)
		}
		if header.Size < 0 || header.Size > maxExpandedSize || expanded > maxExpandedSize-header.Size {
			return errors.New("安装包解压后过大")
		}
		expanded += header.Size
		if root == "silta" {
			if header.Size == 0 || header.Mode&0o111 == 0 {
				return errors.New("Linux 安装包中的 silta 文件长度或权限无效")
			}
			foundSilta = true
		}
		fileEntries[name] = true
		outputPath := filepath.Join(destination, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if header.Mode&0o111 != 0 {
			mode = 0o755
		}
		output, err := os.OpenFile(outputPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		written, copyErr := io.Copy(output, io.LimitReader(reader, header.Size+1))
		closeErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if written != header.Size {
			return fmt.Errorf("安装包文件长度不符 %q", header.Name)
		}
		if err := os.Chmod(outputPath, mode); err != nil {
			return err
		}
	}
	for _, required := range []string{"silta", "icon.png", "silta.desktop", "silta.png", ".mygo-files"} {
		if !rootEntries[required] {
			return fmt.Errorf("Linux 安装包缺少根目录内容 %q", required)
		}
	}
	if !foundSilta || !fileEntries["silta"] {
		return errors.New("Linux 安装包缺少根目录下的可执行 silta 文件")
	}
	return nil
}

func cleanArchivePath(name string, directory bool) (string, bool, error) {
	if strings.ContainsRune(name, '\\') || strings.ContainsRune(name, '\x00') || strings.HasPrefix(name, "/") {
		return "", false, fmt.Errorf("安装包包含不安全路径 %q", name)
	}
	name = strings.TrimSuffix(name, "/")
	if name == "" || path.Clean(name) != name {
		return "", false, fmt.Errorf("安装包包含不安全路径 %q", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false, fmt.Errorf("安装包包含不安全路径 %q", name)
		}
	}
	return name, directory, nil
}

func installScript(source, target string, pid int, workDir, goos string) string {
	copyPayload := `parent="$(dirname "$target")"
	mkdir -p "$parent"
	install_dir="$(mktemp -d "$parent/.silta-update.XXXXXX")"
	stage="$install_dir/stage"
	backup="$install_dir/backup"
	/usr/bin/ditto "$source" "$stage"`
	restart := `/usr/bin/open "$target"`
	if goos == "linux" {
		copyPayload = `parent="$(dirname "$target")"
	mkdir -p "$parent"
	install_dir="$(mktemp -d "$parent/.silta-update.XXXXXX")"
	stage="$install_dir/stage"
	backup="$install_dir/backup"
	cp -p "$source" "$stage"`
		restart = `"$target" >/dev/null 2>&1 &
	launch_pid=$!
	sleep 0.5 || true
	if ! kill -0 "$launch_pid" 2>/dev/null; then wait "$launch_pid" || true; exit 24; fi`
	}
	return fmt.Sprintf(`#!/bin/sh
set -eu
source=%s
target=%s
work=%s
install_dir=''
stage=''
backup=''
had_target=0
installed=0
moved_old=0
preserve_install_dir=0
cleanup() {
  status=$?
  trap - EXIT HUP INT TERM
  if [ "$status" -ne 0 ]; then
    if [ "$moved_old" -eq 1 ]; then
      if rm -rf "$target"; then
        if mv "$backup" "$target"; then moved_old=0; else preserve_install_dir=1; fi
      else
        preserve_install_dir=1
      fi
    elif [ "$installed" -eq 1 ] && [ "$had_target" -eq 0 ]; then
      rm -rf "$target" || true
    fi
  fi
  if [ -n "$install_dir" ] && [ "$preserve_install_dir" -eq 0 ]; then rm -rf "$install_dir" || true; fi
  rm -rf "$work" || true
  exit "$status"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
while kill -0 %d 2>/dev/null; do sleep 0.2; done
%s
if [ -e "$target" ] || [ -L "$target" ]; then
  had_target=1
  mv "$target" "$backup"
  moved_old=1
fi
mv "$stage" "$target"
stage=''
installed=1
%s
if [ "$moved_old" -eq 1 ]; then
  moved_old=0
  rm -rf "$backup" || true
fi
`, shellQuote(source), shellQuote(target), shellQuote(workDir), pid, copyPayload, restart)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
