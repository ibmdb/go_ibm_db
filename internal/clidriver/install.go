package clidriver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	primaryURL  = "https://public.dhe.ibm.com/ibmdl/export/pub/software/data/db2/drivers/odbc_cli/"
	fallbackURL = "https://github.com/ibmdb/db2drivers/raw/main/clidriver/"
)

// pins holds the default version and SHA-256 of the archive for each platform.
// The hashes are of the versioned archives published under primaryURL, so the
// mutable fallback location can only serve identical content.
var pins = map[string]struct{ version, sha256 string }{
	"darwin/amd64":  {"v11.5.9", "8422b3ec74564ab737fc7a3caf173ab378d4654d1f2093bfca7db0a93ce154d8"},
	"darwin/arm64":  {"v12.1.4", "188adacc6a6efd2381f5315bac16b42f0c719ea8c2fce0a1f7a8950e68f84011"},
	"linux/amd64":   {"v12.1.4", "77b754d19be2cd5c55f6feb8bd951c2b17aa6646289944855612c5a2ac555f55"},
	"linux/ppc64le": {"v12.1.4", "5b4268eed8251ae95c7cf1037e29e0066d2ec11a4b8753e7911dac98fce686a3"},
	"linux/s390x":   {"v12.1.4", "caa4fcd703ba7807dc4c71f6f6f6d92f6e5f6f29762fabe64e82d3878de34506"},
	"windows/amd64": {"v12.1.4", "28748e451e628c41a49676548439c980f02155890d4126342c167fed27a0d63f"},
	"windows/386":   {"v12.1.4", "35d746da85d3165aec267ea4974ba66ea1be5f7c2de3610bd8c49d72eae1682e"},
}

// ArchiveName returns the CLI driver archive for a supported architecture.
func ArchiveName(goos, goarch string) (string, error) {
	if goos == "darwin" {
		switch goarch {
		case "amd64":
			return "macos64_odbc_cli.tar.gz", nil
		case "arm64":
			return "macarm64_odbc_cli.tar.gz", nil
		}
		return "", fmt.Errorf("no CLI driver archive is published for %s/%s", goos, goarch)
	}
	if goos == "windows" {
		switch goarch {
		case "amd64":
			return "ntx64_odbc_cli.zip", nil
		case "386":
			return "nt32_odbc_cli.zip", nil
		}
		return "", fmt.Errorf("no CLI driver archive is published for %s/%s", goos, goarch)
	}
	if goos != "linux" {
		return "", fmt.Errorf("automatic CLI driver download is not implemented for %s/%s", goos, goarch)
	}
	switch goarch {
	case "amd64":
		return "linuxx64_odbc_cli.tar.gz", nil
	case "ppc64le":
		return "ppc64le_odbc_cli.tar.gz", nil
	case "s390x":
		return "s390x64_odbc_cli.tar.gz", nil
	}
	return "", fmt.Errorf("no CLI driver archive is published for %s/%s", goos, goarch)
}

// downloadSource describes where to fetch the archive and how to verify it.
type downloadSource struct {
	urls   []string
	sha256 string
}

func resolveSource(archive string) (downloadSource, error) {
	return resolveSourceFor(runtime.GOOS, runtime.GOARCH, archive)
}

func resolveSourceFor(goos, goarch, archive string) (downloadSource, error) {
	var src downloadSource
	custom := os.Getenv(EnvDownloadURL)
	if custom == "" {
		if legacy := os.Getenv(EnvLegacyURL); legacy != "" {
			Warn("%s is deprecated, use %s instead", EnvLegacyURL, EnvDownloadURL)
			custom = legacy
		}
	}
	version := os.Getenv(EnvDownloadVersion)
	override := strings.ToLower(strings.TrimSpace(os.Getenv(EnvDownloadSHA256)))
	pin, pinned := pins[goos+"/"+goarch]
	if !pinned {
		return src, fmt.Errorf("no pinned CLI driver archive for %s/%s", goos, goarch)
	}
	if custom == "" && version == "" {
		version = pin.version
	}
	if custom == "" && version == pin.version && override == "" {
		override = pin.sha256
	}
	if override == "" {
		return src, fmt.Errorf("%s is required for a custom CLI driver URL or version", EnvDownloadSHA256)
	}

	switch {
	case custom != "":
		src.urls = []string{custom}
	default:
		src.urls = []string{primaryURL + version + "/" + archive, fallbackURL + version + "/" + archive}
	}
	for _, u := range src.urls {
		if err := requireHTTPS(u); err != nil {
			return src, err
		}
	}

	src.sha256 = override
	return src, nil
}

func requireHTTPS(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid download URL %q: %w", raw, err)
	}
	if u.Scheme != "https" {
		return fmt.Errorf("download URL %q must use https", raw)
	}
	return nil
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return requireHTTPS(req.URL.String())
		},
	}
}

// Download fetches rawURL into a new file at dst and verifies its SHA-256 when
// wantSHA256 is non-empty.
// On any failure dst is removed.
func Download(ctx context.Context, client *http.Client, rawURL, wantSHA256, dst string) (err error) {
	if err := requireHTTPS(rawURL); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("fetching %s: %w", rawURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading %s: HTTP %d", rawURL, resp.StatusCode)
	}

	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(dst)
		}
	}()

	h := sha256.New()
	if _, err = io.Copy(io.MultiWriter(f, h), resp.Body); err != nil {
		return fmt.Errorf("saving %s: %w", rawURL, err)
	}
	if wantSHA256 == "" {
		return nil
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != strings.ToLower(wantSHA256) {
		return fmt.Errorf("SHA-256 mismatch for %s: expected %s, got %s", rawURL, wantSHA256, got)
	}
	return nil
}

// Install downloads the CLI driver for the current platform into dest.
func Install(ctx context.Context, dest string) error {
	return install(ctx, dest, false)
}

// Reinstall downloads the CLI driver and replaces dest only after the new copy
// is verified and extracted; a failed download leaves dest untouched.
func Reinstall(ctx context.Context, dest string) error {
	return install(ctx, dest, true)
}

func install(ctx context.Context, dest string, replace bool) error {
	archive, err := ArchiveName(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	src, err := resolveSource(archive)
	if err != nil {
		return err
	}
	return installFrom(ctx, newHTTPClient(), src, dest, replace)
}

func installFrom(ctx context.Context, client *http.Client, src downloadSource, dest string, replace bool) error {
	dest = filepath.Clean(dest)
	if err := checkOwned(dest, replace); err != nil {
		return err
	}
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	work, err := os.MkdirTemp(parent, ".clidriver-install-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	archivePath := filepath.Join(work, "archive")
	var lastErr error
	for _, u := range src.urls {
		Warn("WARNING: downloading the Db2 CLI driver from %s to %s (automatic runtime downloads can be disabled with %s=0; provision it in advance with the installer or %s)", u, dest, EnvAutoDownload, EnvHome)
		if lastErr = Download(ctx, client, u, src.sha256, archivePath); lastErr == nil {
			break
		}
	}
	if lastErr != nil {
		return lastErr
	}

	extracted := filepath.Join(work, "x")
	if err := extractArchive(archivePath, extracted); err != nil {
		return err
	}

	// The published archives contain a single top-level "clidriver" directory.
	root := filepath.Join(extracted, "clidriver")
	if !Valid(root) {
		return fmt.Errorf("archive does not contain %s", filepath.Join("clidriver", "lib", LibName()))
	}

	if err := os.WriteFile(filepath.Join(root, markerFile), []byte("managed by go_ibm_db\n"), 0o644); err != nil {
		return err
	}

	if replace {
		if err := checkOwned(dest, true); err != nil {
			return err
		}
		return swapDir(root, dest, filepath.Join(work, "previous"))
	}
	if Valid(dest) {
		return nil // another process finished first
	}
	if err := checkOwned(dest, false); err != nil {
		return err
	}
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	if err := os.Rename(root, dest); err != nil {
		if Valid(dest) {
			return nil
		}
		return err
	}
	return nil
}

// markerFile is written into every directory this package installs.
const markerFile = ".go_ibm_db_install"

// checkOwned refuses to delete or replace a directory that is not empty and was
// not created by a previous install, so that a wrong -dir value can never
// destroy unrelated data. A CLI driver tree without the marker (for example an
// existing Db2 installation) is accepted only when it is not being replaced;
// installFrom then leaves it untouched.
func checkOwned(dest string, replace bool) error {
	info, err := os.Lstat(dest)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s exists and is not a directory", dest)
	}
	if _, err := os.Lstat(filepath.Join(dest, markerFile)); err == nil {
		return nil
	}
	if Valid(dest) {
		if replace {
			return fmt.Errorf("refusing to replace %s: it was not installed by go_ibm_db; remove it manually", dest)
		}
		return nil
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	return fmt.Errorf("refusing to install into %s: it is not empty and does not look like a Db2 CLI driver directory; choose an empty or new directory", dest)
}

// swapDir moves root to dest, keeping any existing dest in backup until the move succeeds.
func swapDir(root, dest, backup string) error {
	hadOld := false
	if _, err := os.Lstat(dest); err == nil {
		if err := os.Rename(dest, backup); err != nil {
			return fmt.Errorf("cannot replace %s (is it in use?): %w", dest, err)
		}
		hadOld = true
	}
	if err := os.Rename(root, dest); err != nil {
		if hadOld {
			if rerr := os.Rename(backup, dest); rerr != nil {
				return fmt.Errorf("replacing %s: %w; restoring the previous install also failed: %v", dest, err, rerr)
			}
		}
		return err
	}
	return nil
}

// Ensure resolves the CLI driver, downloading it into the default directory when
// it is missing and automatic downloads are enabled.
func Ensure(ctx context.Context) (Resolution, error) {
	r := Resolve()
	if r.Lib != "" {
		return r, nil
	}
	if r.HomeInvalid {
		return r, NotFoundError(r, nil)
	}
	if !AutoDownloadEnabled() {
		return r, NotFoundError(r, fmt.Errorf("%s=0 disables automatic download", EnvAutoDownload))
	}
	dest, err := DefaultDir()
	if err != nil {
		return r, NotFoundError(r, err)
	}
	if err := Install(ctx, dest); err != nil {
		return r, NotFoundError(r, err)
	}
	return Resolve(), nil
}
