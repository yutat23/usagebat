//go:build darwin

package selfupdate

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// bundle writes a minimal app bundle: a copy of a system tool as its
// executable, since a Mach-O binary keeps its signature inside itself as the
// release's does, and a resource naming which bundle it is. The executable
// is never run: macOS may refuse to start a re-signed system binary.
func bundle(t *testing.T, dir, marker string, sign bool) string {
	t.Helper()
	app := filepath.Join(dir, "usagebat.app")
	macOS := filepath.Join(app, "Contents", "MacOS")
	if err := os.MkdirAll(macOS, 0o755); err != nil {
		t.Fatal(err)
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>usagebat</string>
<key>CFBundleIdentifier</key><string>test.usagebat.selfupdate</string>
</dict></plist>
`
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	resources := filepath.Join(app, "Contents", "Resources")
	if err := os.MkdirAll(resources, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(resources, "marker"), []byte(marker), 0o644); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile("/usr/bin/true")
	if err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(filepath.Join(macOS, "usagebat"), body, 0o755); err != nil {
		t.Fatal(err)
	}
	if sign {
		if out, err := exec.Command("/usr/bin/codesign", "--force", "--deep", "-s", "-", app).CombinedOutput(); err != nil {
			t.Skipf("codesign unavailable: %v: %s", err, out)
		}
	}
	return app
}

// zipBundle archives a bundle the way the release script does.
func zipBundle(t *testing.T, dir string) string {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "release.zip")
	cmd := exec.Command("/usr/bin/ditto", "-c", "-k", "--keepParent", "--norsrc", filepath.Join(dir, "usagebat.app"), archive)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ditto: %v: %s", err, out)
	}
	return archive
}

// marker says which bundle is installed.
func marker(t *testing.T, app string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(app, "Contents", "Resources", "marker"))
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestInstallSwapsTheBundle(t *testing.T) {
	installed := bundle(t, t.TempDir(), "old", false)
	archive := zipBundle(t, filepath.Dir(bundle(t, t.TempDir(), "new", true)))

	if err := Install(archive, Target{Path: installed}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if got := marker(t, installed); got != "new" {
		t.Fatalf("installed app is %q, want the new one", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(installed))
	if len(entries) != 1 {
		t.Fatalf("left %d entries beside the app, want only the app", len(entries))
	}
}

func TestInstallRefusesABrokenSeal(t *testing.T) {
	installed := bundle(t, t.TempDir(), "old", false)
	source := filepath.Dir(bundle(t, t.TempDir(), "new", true))
	// Changing the executable after signing breaks the seal.
	exe := filepath.Join(source, "usagebat.app", "Contents", "MacOS", "usagebat")
	f, err := os.OpenFile(exe, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte("tampered"))
	f.Close()
	if err := Install(zipBundle(t, source), Target{Path: installed}); err == nil {
		t.Fatal("installed a bundle whose seal is broken")
	}
	if got := marker(t, installed); got != "old" {
		t.Fatalf("installed app is %q, want it untouched", got)
	}
}
