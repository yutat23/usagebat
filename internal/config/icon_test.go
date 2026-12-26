package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIconStyleMigrationAndPersistence(t *testing.T) {
	setConfigHome(t, t.TempDir())
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := []byte(`{"version":12,"planner":{"theme":"compact","days":31},"icon":{"windowsLayout":"single","dotSize":1.4}}`)
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	i := cfg.IconGeometry()
	if cfg.Version != SchemaVersion || i.MacStyle != "compact" || i.WindowsStyle != "minimal" ||
		i.WindowsStackStyle != "compact" || i.WindowsLayout != "single" || i.DotSize != 1.4 {
		t.Fatalf("migrated version %d, icon %+v", cfg.Version, i)
	}
	for key, value := range map[string]string{
		MacStyleKey: "side", WindowsStyleKey: "ring", WindowsStackStyleKey: "columns", "planner.theme": "lcd",
	} {
		if err := cfg.SetEditableSetting(key, value); err != nil {
			t.Fatal(err)
		}
	}
	reloaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	i = reloaded.IconGeometry()
	if i.MacStyle != "side" || i.WindowsStyle != "ring" || i.WindowsStackStyle != "columns" ||
		reloaded.Planner.Theme != "lcd" || reloaded.Planner.Days != 31 {
		t.Fatalf("settings were not independent: %+v, %+v", i, reloaded.Planner)
	}
}

func TestInvalidIconStyles(t *testing.T) {
	cfg := Default()
	cfg.path = filepath.Join(t.TempDir(), "config.json")
	before := cfg.Icon
	for key, value := range map[string]string{MacStyleKey: "ring", WindowsStyleKey: "columns", WindowsStackStyleKey: "side"} {
		if err := cfg.SetEditableSetting(key, value); err == nil || cfg.Icon != before {
			t.Errorf("accepted %s=%s", key, value)
		}
	}
	cfg.Icon.MacStyle, cfg.Icon.WindowsStyle, cfg.Icon.WindowsStackStyle = "ring", "unknown", "side"
	cfg.normalise()
	if cfg.Icon != before {
		t.Fatalf("unsupported designs survived normalisation: %+v", cfg.Icon)
	}
}
