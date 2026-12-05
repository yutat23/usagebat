//go:build windows

package selfupdate

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

// Target is the installed copy an update replaces: on Windows, the
// executable itself.
type Target struct {
	Path string
}

// Current is the running executable.
func Current() (Target, error) {
	exe, err := os.Executable()
	if err != nil {
		return Target{}, err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return Target{Path: exe}, nil
}

// Install replaces the executable with the one in the verified archive.
// Windows will not overwrite a running executable but will rename it, so
// the running one is moved aside to .old and the new one takes its name.
func Install(archive string, target Target) error {
	dir := filepath.Dir(target.Path)
	stage, err := os.MkdirTemp(dir, ".usagebat-update-*")
	if err != nil {
		return fmt.Errorf("preparing the update next to %s: %w", target.Path, err)
	}
	defer os.RemoveAll(stage)
	if err := extract(archive, "usagebat.exe", stage); err != nil {
		return err
	}
	staged := filepath.Join(stage, "usagebat.exe")

	old := target.Path + ".old"
	_ = os.Remove(old)
	if err := os.Rename(target.Path, old); err != nil {
		return fmt.Errorf("moving the current executable aside: %w", err)
	}
	if err := os.Rename(staged, target.Path); err != nil {
		if restore := os.Rename(old, target.Path); restore != nil {
			return fmt.Errorf("installing the update: %v; restoring the previous executable also failed: %v", err, restore)
		}
		return fmt.Errorf("installing the update: %w", err)
	}
	return nil
}

const (
	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
)

// Relaunch starts the new executable, which waits for the process pid to
// exit before it shows its icon.
func Relaunch(target Target, pid int) error {
	cmd := exec.Command(target.Path, "-wait-pid", strconv.Itoa(pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: detachedProcess | createNewProcessGroup,
		HideWindow:    true,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// CleanupOld removes the executable an earlier update moved aside, which
// could not be deleted while it was still running.
func CleanupOld() {
	if target, err := Current(); err == nil {
		_ = os.Remove(target.Path + ".old")
	}
}
