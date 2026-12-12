//go:build !windows && !darwin

package tray

import "errors"

func OpenPanel(string, bool) error { return errors.New("no native panel") }
