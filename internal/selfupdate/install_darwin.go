//go:build darwin

package selfupdate

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Target is the installed copy an update replaces: on macOS, the app
// bundle the running executable lives in.
type Target struct {
	Path string
}

// Current is the installed copy of the running app. A binary that is not
// inside an app bundle, such as one from go install, is not one.
func Current() (Target, error) {
	exe, err := os.Executable()
	if err != nil {
		return Target{}, err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	macOS := filepath.Dir(exe)
	contents := filepath.Dir(macOS)
	bundle := filepath.Dir(contents)
	if filepath.Base(macOS) != "MacOS" || filepath.Base(contents) != "Contents" || !strings.HasSuffix(bundle, ".app") {
		return Target{}, fmt.Errorf("%w: it is not running from an app bundle", ErrUnsupported)
	}
	return Target{Path: bundle}, nil
}

// Install replaces the bundle with the one in the verified archive. The new
// bundle is unpacked beside the old one, so the swap is two renames on one
// volume, and the old one is put back if the second rename fails.
func Install(archive string, target Target) error {
	parent := filepath.Dir(target.Path)
	stage, err := os.MkdirTemp(parent, ".usagebat-update-*")
	if err != nil {
		return fmt.Errorf("preparing the update next to %s: %w", target.Path, err)
	}
	defer os.RemoveAll(stage)
	if err := extract(archive, "usagebat.app/", stage); err != nil {
		return err
	}
	staged := filepath.Join(stage, "usagebat.app")
	// The release is signed ad hoc as a whole; a bundle that no longer
	// matches its own seal would be refused by macOS at launch anyway.
	if out, err := exec.Command("/usr/bin/codesign", "--verify", "--deep", "--strict", staged).CombinedOutput(); err != nil {
		return fmt.Errorf("the new app's code seal is broken: %v: %s", err, strings.TrimSpace(string(out)))
	}

	backup := filepath.Join(stage, "previous.app")
	if err := os.Rename(target.Path, backup); err != nil {
		return fmt.Errorf("moving the current app aside: %w", err)
	}
	if err := os.Rename(staged, target.Path); err != nil {
		if restore := os.Rename(backup, target.Path); restore != nil {
			return fmt.Errorf("installing the update: %v; restoring the previous app also failed: %v", err, restore)
		}
		return fmt.Errorf("installing the update: %w", err)
	}
	return nil
}

// Relaunch starts the installed app once the process pid has exited.
// Launch Services starts it, so it keeps the identity notifications are
// tied to.
func Relaunch(target Target, pid int) error {
	return exec.Command("/usr/bin/open", "-n", target.Path, "--args", "-wait-pid", strconv.Itoa(pid)).Run()
}

// CleanupOld removes what an earlier update left behind. Nothing is left
// on macOS: the staging directory goes with the update.
func CleanupOld() {}
