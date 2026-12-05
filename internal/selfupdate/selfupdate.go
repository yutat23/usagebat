// Package selfupdate replaces a release build of usagebat with a newer
// release, when the user asks it to.
//
// The release's checksum list is signed with an Ed25519 key held by the
// release workflow, and the public half is built into the app. A download
// is installed only if that signature checks and the file matches its line
// in the list, so a release that was swapped on GitHub, or a download that
// was tampered with on the way, is refused rather than run.
package selfupdate

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// PublicKey verifies release signatures. Its private half is the
// USAGEBAT_SIGNING_KEY secret of the release workflow.
const PublicKey = "Ucb2a/xACvuMDq/T9s+OazSu+nRqmdL1PVTMINcCCpA="

// DefaultBase is where release files are downloaded from.
const DefaultBase = "https://github.com/yutat23/usagebat/releases/download"

// Names of the files beside every release's archives.
const (
	SumsName      = "SHA256SUMS.txt"
	SignatureName = SumsName + ".sig"
)

// Limits on what a download may weigh. The real files are a few hundred
// bytes and a few tens of megabytes.
const (
	maxListBytes    = 64 << 10
	maxArchiveBytes = 256 << 20
)

// ErrUnsupported is a copy of usagebat that cannot replace itself: one built
// from source, or one that is not where a release puts it.
var ErrUnsupported = errors.New("this copy of usagebat cannot update itself")

// AssetName is the release archive for a platform.
func AssetName(version, goos, goarch string) (string, error) {
	switch {
	case goos == "darwin":
		return fmt.Sprintf("usagebat_%s_macOS_universal.zip", version), nil
	case goos == "windows" && (goarch == "amd64" || goarch == "arm64"):
		return fmt.Sprintf("usagebat_%s_windows_%s.zip", version, goarch), nil
	}
	return "", fmt.Errorf("%w: no release is built for %s/%s", ErrUnsupported, goos, goarch)
}

// Sign signs a checksum list. It is what the release workflow runs.
func Sign(sums []byte, key ed25519.PrivateKey) []byte {
	sig := ed25519.Sign(key, sums)
	return []byte(base64.StdEncoding.EncodeToString(sig) + "\n")
}

// Verify checks a checksum list against its signature.
func Verify(sums, signature []byte, publicKey string) error {
	key, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return errors.New("the built-in release key is malformed")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("the release signature is malformed")
	}
	if !ed25519.Verify(ed25519.PublicKey(key), sums, sig) {
		return errors.New("the release signature does not match; the files were not published by usagebat")
	}
	return nil
}

// Checksum finds a file's SHA-256 in a list written by shasum.
func Checksum(sums []byte, name string) ([]byte, error) {
	scanner := bufio.NewScanner(bytes.NewReader(sums))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 {
			continue
		}
		file := strings.TrimPrefix(strings.TrimPrefix(fields[1], "*"), "./")
		if file != name {
			continue
		}
		sum, err := hex.DecodeString(fields[0])
		if err != nil || len(sum) != sha256.Size {
			return nil, fmt.Errorf("the checksum of %s is malformed", name)
		}
		return sum, nil
	}
	return nil, fmt.Errorf("the release does not list %s", name)
}

// Fetcher downloads and verifies release archives.
type Fetcher struct {
	Base      string
	PublicKey string
	Client    *http.Client
}

// NewFetcher downloads from GitHub and checks against the built-in key.
func NewFetcher() *Fetcher {
	return &Fetcher{Base: DefaultBase, PublicKey: PublicKey, Client: &http.Client{
		Timeout: 10 * time.Minute,
		// GitHub sends release downloads on to its storage host. Every hop
		// has to stay on HTTPS.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return errors.New("refusing a download redirected away from HTTPS")
			}
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}}
}

// Fetch downloads the archive for this platform of the given release into
// dir and returns its path, once its signature and checksum have checked.
func (f *Fetcher) Fetch(ctx context.Context, version, dir string) (string, error) {
	asset, err := AssetName(version, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return "", err
	}
	base := strings.TrimRight(f.Base, "/") + "/v" + version + "/"
	sums, err := f.get(ctx, base+SumsName, maxListBytes)
	if err != nil {
		return "", err
	}
	signature, err := f.get(ctx, base+SignatureName, maxListBytes)
	if err != nil {
		return "", fmt.Errorf("the release is not signed, so it cannot be installed automatically: %w", err)
	}
	if err := Verify(sums, signature, f.PublicKey); err != nil {
		return "", err
	}
	want, err := Checksum(sums, asset)
	if err != nil {
		return "", err
	}

	path := filepath.Join(dir, asset)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	err = f.download(ctx, base+asset, io.MultiWriter(out, hash), maxArchiveBytes)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
		return "", err
	}
	if !bytes.Equal(hash.Sum(nil), want) {
		os.Remove(path)
		return "", fmt.Errorf("%s does not match its published checksum", asset)
	}
	return path, nil
}

func (f *Fetcher) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	var buf bytes.Buffer
	if err := f.download(ctx, url, &buf, limit); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (f *Fetcher) download(ctx context.Context, url string, w io.Writer, limit int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "usagebat-updater")
	resp, err := f.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading %s: %s", filepath.Base(url), resp.Status)
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if n > limit {
		return fmt.Errorf("%s is larger than any release file should be", filepath.Base(url))
	}
	return nil
}
