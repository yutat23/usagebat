//go:build !windows && !darwin

package tray

import "errors"

func preparePanels() func() { return func() {} }

func OpenPanel(string, bool) error { return errors.New("no native panel") }
