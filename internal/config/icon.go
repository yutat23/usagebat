package config

import "slices"

const (
	MacStyleKey          = "icon.macStyle"
	WindowsStyleKey      = "icon.windowsStyle"
	WindowsStackStyleKey = "icon.windowsStackStyle"
)

// IconStyles lists the distinct designs for the active shape and content.
// Percentage-only drawings have fewer choices because they omit the gauge.
func IconStyles(key string, mode DisplayMode) []string {
	switch key {
	case MacStyleKey:
		if mode == ModePercent {
			return []string{"pixel", "compact", "lcd"}
		}
		return []string{"pixel", "minimal", "compact", "blocks", "side", "lcd"}
	case WindowsStyleKey:
		if mode == ModePercent {
			return []string{"pixel", "minimal", "lcd"}
		}
		return []string{"pixel", "minimal", "blocks", "vertical", "ring", "lcd"}
	case WindowsStackStyleKey:
		return []string{"pixel", "minimal", "compact", "blocks", "columns", "lcd"}
	}
	return nil
}

func (i *Icon) styleField(key string) *string {
	switch key {
	case MacStyleKey:
		return &i.MacStyle
	case WindowsStyleKey:
		return &i.WindowsStyle
	case WindowsStackStyleKey:
		return &i.WindowsStackStyle
	}
	return nil
}

// Style resolves a gauge-only design to plain text in percentage mode.
// Switching back to a gauge restores the saved design.
func (i Icon) Style(key string, mode DisplayMode) string {
	if field := i.styleField(key); field != nil && slices.Contains(IconStyles(key, mode), *field) {
		return *field
	}
	return "pixel"
}

func (i *Icon) setStyle(key, value string) error {
	if !slices.Contains(IconStyles(key, ModeBoth), value) {
		return problem(ProblemLayout)
	}
	*i.styleField(key) = value
	return nil
}
