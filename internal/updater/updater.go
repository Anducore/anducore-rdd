// Package updater implements on-demand self-updates from GitHub Releases.
//
// The daemon polls the latest release periodically; clients see an
// UpdateInfo in /v1/status and trigger the apply via POST /v1/update.
// Applying stages the new binaries, then runs the new binary's own
// `apply-update` helper which waits for this process to exit, swaps the
// files and restarts the daemon.
package updater

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Repo is the GitHub releases source.
const Repo = "Anducore/anducore-rdd"

const apiURL = "https://api.github.com/repos/" + Repo + "/releases/latest"

// CheckInterval is how often the daemon re-checks for a release.
const CheckInterval = 24 * time.Hour

// Info describes the latest known release versus the running version.
type Info struct {
	Available bool      `json:"available"`
	Latest    string    `json:"latest,omitempty"`
	URL       string    `json:"url,omitempty"`       // release page for release notes
	AssetURL  string    `json:"asset_url,omitempty"` // download for this platform
	CheckedAt time.Time `json:"checked_at"`
	Err       string    `json:"error,omitempty"`
}

type release struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// assetName is the release artifact for this platform, e.g.
// rdd_windows_amd64.zip or rdd_linux_arm64.tar.gz.
func assetName() string {
	ext := "zip"
	if runtime.GOOS != "windows" {
		ext = "tar.gz"
	}
	return fmt.Sprintf("rdd_%s_%s.%s", runtime.GOOS, runtime.GOARCH, ext)
}

// Fetch queries GitHub for the latest release and fills the download
// URL for this platform's asset.
func Fetch(ctx context.Context, current string) (*Info, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "anducore-rdd/"+current)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return &Info{CheckedAt: time.Now()}, nil // repo has no releases yet
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github api: %s", resp.Status)
	}
	var rel release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	info := &Info{
		Latest:    strings.TrimPrefix(rel.TagName, "v"),
		URL:       rel.HTMLURL,
		CheckedAt: time.Now(),
	}
	for _, a := range rel.Assets {
		if a.Name == assetName() {
			info.AssetURL = a.BrowserDownloadURL
		}
	}
	info.Available = newer(info.Latest, current)
	return info, nil
}

// newer reports whether latest is a higher semver than current.
// A dev build like "0.1.0-dev" is a prerelease, so the release "0.1.0"
// is newer than it.
func newer(latest, current string) bool {
	lp, lc := parseSemver(latest), parseSemver(current)
	for i := 0; i < 3; i++ {
		if lp[i] != lc[i] {
			return lp[i] > lc[i]
		}
	}
	// equal numbers: a prerelease (dev) is older than the release
	return strings.Contains(current, "-") && !strings.Contains(latest, "-")
}

func parseSemver(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(strings.SplitN(v, "-", 2)[0], "v")
	parts := strings.SplitN(v, ".", 4)
	for i := 0; i < len(parts) && i < 3; i++ {
		fmt.Sscanf(parts[i], "%d", &out[i])
	}
	return out
}

// Apply downloads the release asset, verifies it against checksums.txt
// in the same release, extracts it to a staging dir inside dir and
// launches the new binary's apply-update helper. The caller should exit
// right after a successful Apply — the helper waits for that, swaps the
// files and restarts the daemon.
func Apply(ctx context.Context, info *Info, dir string, args []string) error {
	if info == nil || !info.Available || info.AssetURL == "" {
		return errors.New("no update available")
	}
	staging := filepath.Join(dir, "update-staging")
	os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return err
	}

	sumURL, err := checksumsURL()
	if err != nil {
		return err
	}
	if err := downloadAndExtract(ctx, info.AssetURL, sumURL, staging); err != nil {
		os.RemoveAll(staging)
		return err
	}

	// Launch the staged daemon's own apply-update helper, detached.
	helper := filepath.Join(staging, exeName("rdd-daemon"))
	if _, err := os.Stat(helper); err != nil {
		os.RemoveAll(staging)
		return fmt.Errorf("staged daemon missing: %w", err)
	}
	instDir := filepath.Dir(mustExe())
	cmd := exec.Command(helper, "apply-update",
		"--target", instDir,
		"--pid", fmt.Sprint(os.Getpid()),
		"--staging", staging)
	cmd.Args = append(cmd.Args, "--")
	cmd.Args = append(cmd.Args, args...)
	cmd.Dir = instDir
	detach(cmd)
	if err := cmd.Start(); err != nil {
		os.RemoveAll(staging)
		return fmt.Errorf("launch updater helper: %w", err)
	}
	return nil
}

// checksumsURL looks up the checksums.txt asset in the same release.
func checksumsURL() (string, error) {
	resp, err := http.Get(apiURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var rel release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return "", err
	}
	for _, a := range rel.Assets {
		if a.Name == "checksums.txt" {
			return a.BrowserDownloadURL, nil
		}
	}
	return "", errors.New("release has no checksums.txt")
}

// downloadAndExtract fetches asset (zip or tar.gz), verifies its
// sha256 against checksums.txt, and unpacks into staging.
func downloadAndExtract(ctx context.Context, assetURL, sumURL, staging string) error {
	sums, err := fetchChecksums(ctx, sumURL)
	if err != nil {
		return err
	}
	want, ok := sums[assetName()]
	if !ok {
		return fmt.Errorf("no checksum for %s", assetName())
	}

	req, err := http.NewRequestWithContext(ctx, "GET", assetURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", resp.Status)
	}

	tmp, err := os.CreateTemp("", "rdd-update-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), resp.Body); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("checksum mismatch: got %s want %s", got, want)
	}

	// Detect the actual archive format — don't trust the extension.
	hdr := make([]byte, 4)
	f, err := os.Open(tmp.Name())
	if err != nil {
		return err
	}
	f.Read(hdr)
	f.Close()
	switch {
	case hdr[0] == 'P' && hdr[1] == 'K':
		return unzip(tmp.Name(), staging)
	case hdr[0] == 0x1f && hdr[1] == 0x8b:
		return untargz(tmp.Name(), staging)
	default:
		return untar(tmp.Name(), staging) // plain tar (bsdtar quirk)
	}
}

func fetchChecksums(ctx context.Context, url string) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("checksums: %s", resp.Status)
	}
	out := map[string]string{}
	var line string
	for {
		if _, err := fmt.Fscanf(resp.Body, "%s", &line); err != nil {
			break
		}
		var name string
		if _, err := fmt.Fscanf(resp.Body, "%s", &name); err != nil {
			break
		}
		out[strings.TrimPrefix(name, "*")] = line
	}
	return out, nil
}

func unzip(src, dst string) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		p := filepath.Join(dst, filepath.Base(f.Name))
		rc, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(w, rc)
		w.Close()
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// exeName appends .exe on Windows.
func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

func mustExe() string {
	p, err := os.Executable()
	if err != nil {
		return "rdd-daemon" + exeSuffix()
	}
	return p
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
