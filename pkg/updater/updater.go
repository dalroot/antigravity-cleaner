package updater

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/dalroot/antigravity-cleaner/pkg/proxy"
)

const (
	RepoOwner = "dalroot"
	RepoName  = "antigravity-cleaner"
)

// ReleaseAsset represents a single downloadable binary release asset
type ReleaseAsset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	Size        int64  `json:"size"`
}

// GitHubRelease represents GitHub Releases API response
type GitHubRelease struct {
	TagName     string         `json:"tag_name"`
	Name        string         `json:"name"`
	Body        string         `json:"body"`
	PublishedAt string         `json:"published_at"`
	Assets      []ReleaseAsset `json:"assets"`
}

func getHTTPClient() *http.Client {
	var transport *http.Transport
	if proxy.IsSmartProxyEnabled() {
		if bestProxy, _ := proxy.GetBestProxy(); bestProxy != nil {
			if proxyURL, err := url.Parse(bestProxy.URL); err == nil {
				transport = &http.Transport{
					Proxy: http.ProxyURL(proxyURL),
					TLSClientConfig: &tls.Config{
						InsecureSkipVerify: false,
					},
				}
			}
		}
	}
	if transport == nil {
		transport = &http.Transport{}
	}

	return &http.Client{
		Transport: transport,
		Timeout:   20 * time.Second,
	}
}

// GetMatchingAssetName returns the expected asset filename for the host platform
func GetMatchingAssetName() string {
	osName := runtime.GOOS
	arch := runtime.GOARCH

	switch osName {
	case "windows":
		return "antigravity-cleaner-windows-amd64.exe"
	case "darwin":
		if arch == "arm64" {
			return "antigravity-cleaner-darwin-arm64"
		}
		return "antigravity-cleaner-darwin-amd64"
	case "linux":
		if arch == "arm64" {
			return "antigravity-cleaner-linux-arm64"
		}
		return "antigravity-cleaner-linux-amd64"
	default:
		return fmt.Sprintf("antigravity-cleaner-%s-%s", osName, arch)
	}
}

// CheckLatestRelease queries GitHub API for the latest release
func CheckLatestRelease(currentVersion string) (*GitHubRelease, bool, error) {
	client := getHTTPClient()
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", RepoOwner, RepoName)

	req, err := http.NewRequestWithContext(context.Background(), "GET", apiURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", "Antigravity-Cleaner-Updater/"+currentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("failed to contact update server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("update server returned status HTTP %d", resp.StatusCode)
	}

	var release GitHubRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return nil, false, fmt.Errorf("failed to parse release metadata: %w", err)
	}

	latestVer := strings.TrimPrefix(release.TagName, "v")
	curVer := strings.TrimPrefix(currentVersion, "v")

	hasUpdate := isNewerVersion(latestVer, curVer)
	return &release, hasUpdate, nil
}

// isNewerVersion returns true if latest is strictly newer than current (SemVer-aware).
func isNewerVersion(latest, current string) bool {
	lCore, lPre := splitVersion(latest)
	cCore, cPre := splitVersion(current)

	lParts := strings.Split(lCore, ".")
	cParts := strings.Split(cCore, ".")

	for i := 0; i < len(lParts) && i < len(cParts); i++ {
		var l, c int
		fmt.Sscanf(lParts[i], "%d", &l)
		fmt.Sscanf(cParts[i], "%d", &c)
		if l > c {
			return true
		}
		if l < c {
			return false
		}
	}
	if len(lParts) != len(cParts) {
		return len(lParts) > len(cParts)
	}

	// Core versions are equal: a stable release is newer than a prerelease.
	if lPre == cPre {
		return false
	}
	if lPre == "" {
		return true
	}
	if cPre == "" {
		return false
	}
	return comparePrerelease(lPre, cPre) > 0
}

func splitVersion(v string) (core, pre string) {
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, '-'); i >= 0 {
		return v[:i], v[i+1:]
	}
	return v, ""
}

func comparePrerelease(a, b string) int {
	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")
	for i := 0; i < len(aParts) && i < len(bParts); i++ {
		ap, bp := aParts[i], bParts[i]
		if ap == bp {
			continue
		}
		an, aNum := parseAllDigits(ap)
		bn, bNum := parseAllDigits(bp)
		switch {
		case aNum && bNum:
			if an < bn {
				return -1
			}
			return 1
		case aNum != bNum:
			if aNum {
				return -1
			}
			return 1
		default:
			if ap < bp {
				return -1
			}
			return 1
		}
	}
	if len(aParts) < len(bParts) {
		return -1
	}
	if len(aParts) > len(bParts) {
		return 1
	}
	return 0
}

func parseAllDigits(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, true
}

// DownloadAndSelfUpdate replaces the current running binary with the latest release
func DownloadAndSelfUpdate(release *GitHubRelease, progressCb func(downloaded, total int64)) error {
	assetName := GetMatchingAssetName()
	var targetAsset *ReleaseAsset
	for _, a := range release.Assets {
		if a.Name == assetName {
			targetAsset = &a
			break
		}
	}

	if targetAsset == nil {
		return fmt.Errorf("no matching binary asset found for %s (%s)", assetName, release.TagName)
	}

	currentExe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to resolve current executable: %w", err)
	}
	currentExe, err = filepath.EvalSymlinks(currentExe)
	if err != nil {
		return fmt.Errorf("failed to resolve executable symlinks: %w", err)
	}

	exeDir := filepath.Dir(currentExe)
	tmpFile := filepath.Join(exeDir, fmt.Sprintf(".antigravity-cleaner-%s.tmp", release.TagName))

	// Download binary
	client := getHTTPClient()
	req, err := http.NewRequestWithContext(context.Background(), "GET", targetAsset.DownloadURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Antigravity-Cleaner-Updater")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to download binary asset: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download server returned HTTP %d", resp.StatusCode)
	}

	out, err := os.OpenFile(tmpFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return fmt.Errorf("cannot create temporary update file: %w", err)
	}

	var downloaded int64
	buf := make([]byte, 32*1024)
	for {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := out.Write(buf[:n]); wErr != nil {
				if cErr := out.Close(); cErr != nil {
					_ = os.Remove(tmpFile)
					return fmt.Errorf("write error: %v (close error: %w)", wErr, cErr)
				}
				_ = os.Remove(tmpFile)
				return wErr
			}
			downloaded += int64(n)
			if progressCb != nil {
				progressCb(downloaded, targetAsset.Size)
			}
		}
		if rErr != nil {
			if rErr == io.EOF {
				break
			}
			if cErr := out.Close(); cErr != nil {
				_ = os.Remove(tmpFile)
				return fmt.Errorf("read error: %v (close error: %w)", rErr, cErr)
			}
			_ = os.Remove(tmpFile)
			return rErr
		}
	}
	if cErr := out.Close(); cErr != nil {
		_ = os.Remove(tmpFile)
		return fmt.Errorf("failed to close update file: %w", cErr)
	}

	// Verify SHA-256 checksum against release checksums.txt before replacing binary
	if err := verifyReleaseChecksum(client, release, assetName, tmpFile); err != nil {
		_ = os.Remove(tmpFile)
		return fmt.Errorf("update integrity verification failed: %w", err)
	}

	// Ensure executable permissions
	_ = os.Chmod(tmpFile, 0755)

	// Replace binary safely
	if runtime.GOOS == "windows" {
		oldFile := currentExe + ".old"
		_ = os.Remove(oldFile)
		if err := os.Rename(currentExe, oldFile); err != nil {
			_ = os.Remove(tmpFile)
			return fmt.Errorf("failed to replace binary on Windows (in-use lock): %w", err)
		}
		if err := os.Rename(tmpFile, currentExe); err != nil {
			_ = os.Rename(oldFile, currentExe)
			return fmt.Errorf("failed to commit new binary: %w", err)
		}
		syncSiblingExecutable(currentExe, exeDir, "agc.exe")
		syncSiblingExecutable(currentExe, exeDir, "antigravity-cleaner.exe")
	} else {
		// POSIX atomic replacement
		if err := os.Rename(tmpFile, currentExe); err != nil {
			_ = os.Remove(tmpFile)
			return fmt.Errorf("failed to replace binary in-place: %w", err)
		}
		syncSiblingExecutable(currentExe, exeDir, "agc")
	}

	return nil
}

// syncSiblingExecutable keeps copied alias binaries (such as agc.exe on Windows) in sync after self-update.
func syncSiblingExecutable(srcExe, dir, siblingName string) {
	dst := filepath.Join(dir, siblingName)
	if filepath.Clean(dst) == filepath.Clean(srcExe) {
		return
	}
	fi, err := os.Lstat(dst)
	if err != nil {
		return
	}
	// If it's already a symlink, it automatically points to the updated binary.
	if fi.Mode()&os.ModeSymlink != 0 {
		return
	}
	data, err := os.ReadFile(srcExe)
	if err != nil {
		return
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0755); err != nil {
		_ = os.Remove(tmp)
		return
	}
	if runtime.GOOS == "windows" {
		old := dst + ".old"
		_ = os.Remove(old)
		_ = os.Rename(dst, old)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
	}
}

// verifyReleaseChecksum downloads checksums.txt from the release and verifies the SHA-256 hash of filePath.
func verifyReleaseChecksum(client *http.Client, release *GitHubRelease, assetName, filePath string) error {
	var checksumURL string
	for _, a := range release.Assets {
		if a.Name == "checksums.txt" {
			checksumURL = a.DownloadURL
			break
		}
	}
	if checksumURL == "" {
		return fmt.Errorf("checksums.txt not found in release %s", release.TagName)
	}

	req, err := http.NewRequestWithContext(context.Background(), "GET", checksumURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Antigravity-Cleaner-Updater")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to download checksums.txt: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("checksums.txt download returned HTTP %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return fmt.Errorf("failed to read checksums.txt: %w", err)
	}

	var expected string
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && filepath.Base(fields[1]) == assetName {
			expected = strings.ToLower(fields[0])
			break
		}
	}
	if expected == "" {
		return fmt.Errorf("no SHA-256 entry for %s in checksums.txt", assetName)
	}

	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if actual != expected {
		return fmt.Errorf("SHA-256 mismatch for %s: expected %s, got %s", assetName, expected, actual)
	}
	return nil
}
