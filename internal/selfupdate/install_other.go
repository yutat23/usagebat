//go:build !darwin && !windows

package selfupdate

import "fmt"

// Target is the installed copy an update replaces.
type Target struct {
	Path string
}

// Current reports that no release is built for this platform.
func Current() (Target, error) {
	return Target{}, fmt.Errorf("%w: no release is built for this platform", ErrUnsupported)
}

// Install is not available here.
func Install(string, Target) error { return ErrUnsupported }

// Relaunch is not available here.
func Relaunch(Target, int) error { return ErrUnsupported }

// CleanupOld has nothing to clean here.
func CleanupOld() {}
