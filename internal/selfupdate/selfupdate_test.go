package selfupdate

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func newKey(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(public), private
}

func TestBuiltInKeyIsAnEd25519Key(t *testing.T) {
	key, err := base64.StdEncoding.DecodeString(PublicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		t.Fatalf("PublicKey is not a base64 Ed25519 public key: %v (%d bytes)", err, len(key))
	}
}

func TestSignatureCoversTheWholeList(t *testing.T) {
	public, private := newKey(t)
	sums := []byte("abc  ./usagebat_1.0.0_macOS_universal.zip\n")
	sig := Sign(sums, private)
	if err := Verify(sums, sig, public); err != nil {
		t.Fatalf("Verify of a good signature: %v", err)
	}
	if err := Verify(append([]byte("x"), sums...), sig, public); err == nil {
		t.Fatal("a changed list still verified")
	}
	other, _ := newKey(t)
	if err := Verify(sums, sig, other); err == nil {
		t.Fatal("a signature by another key verified")
	}
	if err := Verify(sums, []byte("not base64!"), public); err == nil {
		t.Fatal("a malformed signature verified")
	}
}

func TestChecksumReadsShasumOutput(t *testing.T) {
	sum := sha256.Sum256([]byte("archive"))
	line := hex.EncodeToString(sum[:])
	sums := []byte(line + "  ./usagebat_1.0.0_windows_amd64.zip\n" +
		strings.Repeat("0", 64) + " *usagebat_1.0.0_windows_arm64.zip\n")
	got, err := Checksum(sums, "usagebat_1.0.0_windows_amd64.zip")
	if err != nil || !bytes.Equal(got, sum[:]) {
		t.Fatalf("Checksum = %x, %v", got, err)
	}
	if _, err := Checksum(sums, "usagebat_1.0.0_windows_arm64.zip"); err != nil {
		t.Fatalf("binary-mode line: %v", err)
	}
	if _, err := Checksum(sums, "usagebat_0.9.0_windows_amd64.zip"); err == nil {
		t.Fatal("found a file the list does not have")
	}
}

func TestAssetNamesMatchTheReleaseScript(t *testing.T) {
	for _, tc := range []struct{ goos, goarch, want string }{
		{"darwin", "arm64", "usagebat_1.2.3_macOS_universal.zip"},
		{"darwin", "amd64", "usagebat_1.2.3_macOS_universal.zip"},
		{"windows", "amd64", "usagebat_1.2.3_windows_amd64.zip"},
		{"windows", "arm64", "usagebat_1.2.3_windows_arm64.zip"},
	} {
		if got, err := AssetName("1.2.3", tc.goos, tc.goarch); err != nil || got != tc.want {
			t.Errorf("AssetName(%s/%s) = %q, %v", tc.goos, tc.goarch, got, err)
		}
	}
	if _, err := AssetName("1.2.3", "linux", "amd64"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("linux: %v", err)
	}
}

// zipOf builds an archive; a name ending in / is a directory and a value
// starting with "link:" is a symbolic link.
func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range files {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		switch {
		case strings.HasSuffix(name, "/"):
			header.SetMode(os.ModeDir | 0o755)
		case strings.HasPrefix(body, "link:"):
			header.SetMode(os.ModeSymlink | 0o777)
			body = strings.TrimPrefix(body, "link:")
		default:
			header.SetMode(0o755)
		}
		f, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// release serves one release the way GitHub does, signed with private.
type release struct {
	version string
	archive []byte
	sums    []byte
	sig     []byte
	// overrides replaces a file's body, to tamper with it after signing.
	overrides map[string][]byte
}

func newRelease(t *testing.T, version string, archive []byte, private ed25519.PrivateKey) *release {
	t.Helper()
	asset, err := AssetName(version, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	sum := sha256.Sum256(archive)
	sums := []byte(fmt.Sprintf("%x  ./%s\n", sum, asset))
	return &release{version: version, archive: archive, sums: sums, sig: Sign(sums, private),
		overrides: map[string][]byte{}}
}

func (r *release) serve(t *testing.T) *httptest.Server {
	t.Helper()
	asset, _ := AssetName(r.version, runtime.GOOS, runtime.GOARCH)
	files := map[string][]byte{SumsName: r.sums, SignatureName: r.sig, asset: r.archive}
	for name, body := range r.overrides {
		files[name] = body
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		name, ok := strings.CutPrefix(req.URL.Path, "/v"+r.version+"/")
		body, found := files[name]
		if !ok || !found || body == nil {
			http.NotFound(w, req)
			return
		}
		w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server
}

func fetcherFor(server *httptest.Server, public string) *Fetcher {
	return &Fetcher{Base: server.URL, PublicKey: public, Client: server.Client()}
}

func TestFetchInstallsOnlyWhatTheKeySigned(t *testing.T) {
	public, private := newKey(t)
	archive := zipOf(t, map[string]string{"usagebat.exe": "new"})

	t.Run("good", func(t *testing.T) {
		r := newRelease(t, "1.0.0", archive, private)
		path, err := fetcherFor(r.serve(t), public).Fetch(context.Background(), "1.0.0", t.TempDir())
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		got, _ := os.ReadFile(path)
		if !bytes.Equal(got, archive) {
			t.Fatal("the downloaded archive differs from the published one")
		}
	})
	t.Run("archive swapped", func(t *testing.T) {
		r := newRelease(t, "1.0.0", archive, private)
		asset, _ := AssetName("1.0.0", runtime.GOOS, runtime.GOARCH)
		r.overrides[asset] = zipOf(t, map[string]string{"usagebat.exe": "evil"})
		dir := t.TempDir()
		if _, err := fetcherFor(r.serve(t), public).Fetch(context.Background(), "1.0.0", dir); err == nil {
			t.Fatal("installed an archive that does not match its checksum")
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("left %d files behind", len(entries))
		}
	})
	t.Run("list re-signed by someone else", func(t *testing.T) {
		_, stranger := newKey(t)
		r := newRelease(t, "1.0.0", archive, stranger)
		if _, err := fetcherFor(r.serve(t), public).Fetch(context.Background(), "1.0.0", t.TempDir()); err == nil {
			t.Fatal("accepted a list signed by another key")
		}
	})
	t.Run("unsigned", func(t *testing.T) {
		r := newRelease(t, "1.0.0", archive, private)
		r.overrides[SignatureName] = nil
		if _, err := fetcherFor(r.serve(t), public).Fetch(context.Background(), "1.0.0", t.TempDir()); err == nil {
			t.Fatal("accepted a release without a signature")
		}
	})
	t.Run("older release under a newer name", func(t *testing.T) {
		// A list signed for 0.9.0 names 0.9.0's archive; served as 1.0.0 it
		// has no line for 1.0.0's.
		old := newRelease(t, "0.9.0", archive, private)
		r := newRelease(t, "1.0.0", archive, private)
		r.overrides[SumsName], r.overrides[SignatureName] = old.sums, old.sig
		if _, err := fetcherFor(r.serve(t), public).Fetch(context.Background(), "1.0.0", t.TempDir()); err == nil {
			t.Fatal("accepted another release's checksum list")
		}
	})
}

func TestFetchRefusesPlainHTTP(t *testing.T) {
	public, private := newKey(t)
	r := newRelease(t, "1.0.0", zipOf(t, map[string]string{"usagebat.exe": "new"}), private)
	secure := r.serve(t)
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, secure.URL+req.URL.Path, http.StatusFound)
	}))
	t.Cleanup(plain.Close)
	redirector := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, plain.URL+req.URL.Path, http.StatusFound)
	}))
	t.Cleanup(redirector.Close)

	f := NewFetcher()
	f.Base, f.PublicKey = redirector.URL, public
	f.Client.Transport = redirector.Client().Transport
	if _, err := f.Fetch(context.Background(), "1.0.0", t.TempDir()); err == nil ||
		!strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("followed a redirect to plain HTTP: %v", err)
	}
}

func TestExtractStaysInsideItsDirectory(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"parent":  {"usagebat.app/../../evil": "x"},
		"link":    {"usagebat.app/Contents/MacOS/usagebat": "link:/bin/sh"},
		"nothing": {"other/file": "x"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			archive := filepath.Join(dir, "a.zip")
			if err := os.WriteFile(archive, zipOf(t, files), 0o600); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, "out")
			if err := os.Mkdir(out, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := extract(archive, "usagebat.app/", out); err == nil {
				t.Fatal("extracted an archive it should have refused")
			}
			if _, err := os.Stat(filepath.Join(dir, "evil")); err == nil {
				t.Fatal("wrote outside the target directory")
			}
		})
	}
}

func TestExtractKeepsTheExecutableBit(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.zip")
	files := map[string]string{
		"usagebat.app/":                        "",
		"usagebat.app/Contents/MacOS/usagebat": "#!/bin/sh\n",
		"LICENSE.txt":                          "ignored",
	}
	if err := os.WriteFile(archive, zipOf(t, files), 0o600); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := extract(archive, "usagebat.app/", out); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(out, "usagebat.app", "Contents", "MacOS", "usagebat"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("mode = %v, want executable", info.Mode())
	}
	if _, err := os.Stat(filepath.Join(out, "LICENSE.txt")); err == nil {
		t.Fatal("extracted a file outside the prefix")
	}
}
