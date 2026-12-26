// Package config loads, defaults and persists the user configuration.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yutat23/usagebat/internal/model"
)

// DisplayMode selects what the tray icon draws.
type DisplayMode string

const (
	ModeBoth    DisplayMode = "both"    // battery outline + fill + percent overlay
	ModeBattery DisplayMode = "battery" // battery only
	ModePercent DisplayMode = "percent" // digits only
)

// Valid reports whether m is a known mode.
func (m DisplayMode) Valid() bool {
	return m == ModeBoth || m == ModeBattery || m == ModePercent
}

// Title is the menu label for the mode.
func (m DisplayMode) Title() string {
	switch m {
	case ModeBoth:
		return "Battery + %"
	case ModeBattery:
		return "Battery only"
	case ModePercent:
		return "% only"
	}
	return string(m)
}

// SchemaVersion is the config layout this build writes. Bumping it makes
// migrate rewrite the file once, so an added setting appears with its default.
const SchemaVersion = 13

// Config is the on-disk configuration.
type Config struct {
	Planner        Planner     `json:"planner"`
	Version        int         `json:"version"`
	Language       string      `json:"language"`
	DisplayMode    DisplayMode `json:"displayMode"`
	DisplaySources []string    `json:"displaySources"`
	// ServiceOrder is the order services appear in everywhere: the icon, the
	// menu and the settings page. Unknown or missing ids are repaired on load.
	ServiceOrder  []string                `json:"serviceOrder"`
	DisplayLimits map[string]LimitDisplay `json:"displayLimits"`
	// AutoShortest and Windows are retained only to migrate v1-v3 configs.
	AutoShortest   bool          `json:"autoShortest,omitempty"`
	Windows        []string      `json:"windows,omitempty"`
	RefreshSeconds int           `json:"refreshSeconds"`
	Icon           Icon          `json:"icon"`
	Colors         Colors        `json:"colors"`
	Notifications  Notifications `json:"notifications"`
	UpdateCheck    UpdateCheck   `json:"updateCheck"`
	History        History       `json:"history"`
	Overview       Overview      `json:"overview"`
	Sources        Sources       `json:"sources"`

	path string
	mu   sync.Mutex
	// stamp is the file's modification time as of the last read or write we did
	// ourselves. It is guarded by mu together with Save, so a write in progress
	// can never be observed as somebody else's edit.
	stamp time.Time
}

type Notifications struct {
	BankedResetExpiry BankedResetExpiry `json:"bankedResetExpiry"`
	LimitThresholds   LimitThresholds   `json:"limitThresholds"`
}

// LimitThresholds warns when headroom drops past a percentage. Only the limits
// shown in the icon are watched: choosing what the icon shows is how the user
// says which limits they care about.
type LimitThresholds struct {
	Enabled bool `json:"enabled"`
	// Percents are remaining-percentage marks, e.g. 50 and 20.
	Percents []int `json:"percents"`
}

type BankedResetExpiry struct {
	Enabled        bool  `json:"enabled"`
	ThresholdHours []int `json:"thresholdHours"`
}

// UpdateCheck governs usagebat's only outbound network request. It ships off:
// everything else the app does is local, and asking GitHub for a release
// number is a choice the user gets to make.
type UpdateCheck struct {
	Enabled       bool `json:"enabled"`
	IntervalHours int  `json:"intervalHours"`
}

// History governs the samples the usage charts are drawn from. It stays on
// this machine; the charts have nothing to show without it, so it ships on.
type History struct {
	Enabled         bool `json:"enabled"`
	IntervalMinutes int  `json:"intervalMinutes"`
	RetentionDays   int  `json:"retentionDays"`
}

// Overview chooses what the settings page charts. It is independent of the
// icon: the icon is what to watch, the charts are what to look back at.
type Overview struct {
	// RangeDays is how far back the charts reach, at most the retention.
	RangeDays int `json:"rangeDays"`
	// Windows are the periods charted.
	Windows []string `json:"windows"`
}

// LimitDisplay independently selects periods for one service.
type LimitDisplay struct {
	AutoShortest bool     `json:"autoShortest"`
	Windows      []string `json:"windows"`
}

// Icon holds rendering geometry and the design for each tray shape.
type Icon struct {
	// DotSize is the logical size in points of one art dot (macOS).
	DotSize float64 `json:"dotSize"`
	// PixelScale is how many bitmap pixels one art dot becomes.
	PixelScale int `json:"pixelScale"`
	// WindowsLayout is "stack" (three mini bars) or "single" (one battery).
	WindowsLayout     string `json:"windowsLayout"`
	MacStyle          string `json:"macStyle"`
	WindowsStyle      string `json:"windowsStyle"`
	WindowsStackStyle string `json:"windowsStackStyle"`
}

// Colors holds the palette and the thresholds that pick between them.
type Colors struct {
	Light         ThemeColors `json:"light"`
	Dark          ThemeColors `json:"dark"`
	WarnBelow     float64     `json:"warnBelow"`
	CriticalBelow float64     `json:"criticalBelow"`

	// V1-V4 stored one palette for every system appearance. Keep these fields
	// readable so customized configs can be migrated to both theme palettes.
	LegacyGood       string `json:"good,omitempty"`
	LegacyWarn       string `json:"warn,omitempty"`
	LegacyCritical   string `json:"critical,omitempty"`
	LegacyUnknown    string `json:"unknown,omitempty"`
	LegacyLabel      string `json:"label,omitempty"`
	LegacyTextOnFill string `json:"textOnFill,omitempty"`
}

// ThemeColors is one complete palette for a light or dark system bar.
type ThemeColors struct {
	Good        string `json:"good"`
	Warn        string `json:"warn"`
	Critical    string `json:"critical"`
	Unknown     string `json:"unknown"`
	Claude      string `json:"claude"`
	Codex       string `json:"codex"`
	Cursor      string `json:"cursor"`
	Antigravity string `json:"antigravity"`
	Period      string `json:"period"`
	TextOnFill  string `json:"textOnFill"`
}

// Sources groups the per-provider settings.
type Sources struct {
	ClaudeCode  ClaudeCode  `json:"claudeCode"`
	Codex       Codex       `json:"codex"`
	Cursor      Cursor      `json:"cursor"`
	Antigravity Antigravity `json:"antigravity"`
}

// Antigravity configures the signed-in CLI quota reader.
type Antigravity struct {
	Enabled bool `json:"enabled"`
}

// ClaudeCode configures the local service-usage cache, the legacy /usage
// fallback, and the transcript scan behind the token tallies.
type ClaudeCode struct {
	Enabled      bool         `json:"enabled"`
	UsageCommand UsageCommand `json:"usageCommand"`
	// Profiles lists the Claude configuration directories to track. "auto"
	// resolves to $CLAUDE_CONFIG_DIR, or ~/.claude. Each directory represents
	// an independently authenticated account.
	Profiles []Profile `json:"profiles"`
	// UsageCacheFile is Claude Code's locally cached service usage response.
	// It is retained as a legacy override for the first profile.
	UsageCacheFile string `json:"usageCacheFile"`
	// ProjectsDir is retained as a legacy override for the first profile.
	ProjectsDir string `json:"projectsDir"`
	// WeeklyMode and MonthlyMode bound the periods the token tallies are summed
	// over. They no longer decide any percentage.
	WeeklyMode  string  `json:"weeklyMode"`  // rolling | calendar
	MonthlyMode string  `json:"monthlyMode"` // calendar | rolling
	Weights     Weights `json:"weights"`
}

// UsageCommand configures polling of `claude -p /usage`.
type UsageCommand struct {
	Enabled bool `json:"enabled"`
	// Path is the CLI to run. Empty means auto-detect.
	Path           string `json:"path"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
	// MinIntervalSeconds throttles the subprocess independently of the refresh
	// interval, so repeated manual refreshes cannot spawn a process per click.
	MinIntervalSeconds int `json:"minIntervalSeconds"`
	// StaleAfterSeconds is when cached data should trigger a live /usage query.
	// A still-active cache may remain as a clearly aged fallback if that query
	// fails; an earlier good /usage result is discarded after the same period.
	StaleAfterSeconds int `json:"staleAfterSeconds"`
}

// Weights normalises raw token counts into a single comparable figure.
type Weights struct {
	Output        float64            `json:"output"`
	CacheCreation float64            `json:"cacheCreation"`
	CacheRead     float64            `json:"cacheRead"`
	Models        map[string]float64 `json:"models"`
}

// Codex configures the live Codex reader and rollout-log fallback.
type Codex struct {
	Switcher       bool              `json:"switcher,omitempty"`
	SwitcherLabels map[string]string `json:"switcherLabels,omitempty"`
	Enabled        bool              `json:"enabled"`
	// Path is the Codex CLI to run. Empty means auto-detect.
	Path           string `json:"path"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
	// Profiles lists the accounts to track. "auto" resolves to $CODEX_HOME, or
	// ~/.codex. Anything else is taken literally. Each one becomes its own
	// entry, because separate homes are separate accounts.
	Profiles []Profile `json:"profiles"`
	// Homes is the pre-v7 form, read once so an existing config migrates.
	Homes []string `json:"homes,omitempty"`
}

// Cursor configures the dashboard reader.
//
// Cursor has no local usage cache and no CLI command that prints a quota, so
// the figures can only come from Cursor's own dashboard API. The credential is
// the one `agent login` already stored — in the keychain on macOS, in auth.json
// on Windows and Linux; usagebat never writes it anywhere.
type Cursor struct {
	Enabled        bool `json:"enabled"`
	TimeoutSeconds int  `json:"timeoutSeconds"`
	// MinIntervalSeconds throttles the request independently of the refresh
	// interval, so repeated manual refreshes cannot hammer the dashboard.
	MinIntervalSeconds int `json:"minIntervalSeconds"`
	// StaleAfterSeconds is how long the last good reading may stand in for a
	// failed one before the source reports no figures instead.
	StaleAfterSeconds int `json:"staleAfterSeconds"`
	// APIKey overrides the keychain lookup, for machines where the CLI has not
	// been used to log in. Empty means $CURSOR_API_KEY, then the keychain.
	APIKey string `json:"apiKey"`
	// Endpoint overrides the API host. Empty means $CURSOR_API_ENDPOINT, then
	// Cursor's own.
	Endpoint string `json:"endpoint"`
}

// Profile is one account, with the name it is shown under.
type Profile struct {
	// Path is the profile directory. "auto" means the standard location.
	Path string `json:"path"`
	// Label names it in menus, charts and notifications. Empty falls back to
	// the directory name, which is usually a hash nobody can read.
	Label string `json:"label"`
	// Short is the one or two characters the icon has room for. Empty derives
	// one from Label.
	Short string `json:"short"`
}

// Editable is the user-facing subset of Config shown on the settings page.
// It is a detached copy so the browser renderer never races a setting write.
// Provider command tuning and token weights deliberately stay in config.json
// as advanced settings.
type Editable struct {
	RefreshSeconds int
	Icon           Icon
	Colors         Colors
	Notifications  Notifications
	UpdateCheck    UpdateCheck
	History        History
	ClaudeProfiles []Profile
	CodexProfiles  []Profile
	CodexSwitcher  bool
	// Connections are how each service is reached.
	ClaudeCLIPath string
	ClaudeTimeout int
	CodexCLIPath  string
	CodexTimeout  int
	CursorTimeout int
	// CursorAPIKeySet says whether a key is stored; the key itself never
	// leaves the config file.
	CursorAPIKeySet bool
}

// Icon returns the abbreviation to draw, at most two characters.
func (p Profile) Icon() string {
	source := p.Short
	if source == "" {
		source = p.Label
	}
	runes := []rune(source)
	if len(runes) > 2 {
		runes = runes[:2]
	}
	return string(runes)
}

// Default returns the shipped configuration.
func Default() *Config {
	return &Config{
		Version:        SchemaVersion,
		Planner:        Planner{Theme: "pixel", Days: 127},
		Language:       "auto",
		DisplayMode:    ModeBoth,
		DisplaySources: append([]string(nil), allDisplaySources...),
		ServiceOrder:   append([]string(nil), allDisplaySources...),
		Overview:       Overview{RangeDays: 7, Windows: []string{"5h", "weekly", "monthly"}},
		DisplayLimits: map[string]LimitDisplay{
			model.SourceClaudeCode: {AutoShortest: true, Windows: []string{"5h"}},
			model.SourceCodex:      {AutoShortest: true, Windows: []string{"5h"}},
			// Cursor only ever reports its billing cycle, so an explicit
			// selection of anything else would leave the cell permanently blank.
			model.SourceCursor:      {AutoShortest: true, Windows: []string{"monthly"}},
			model.SourceAntigravity: {AutoShortest: true, Windows: []string{"5h"}},
		},
		RefreshSeconds: 60,
		Icon: Icon{
			DotSize:           1.2,
			PixelScale:        2,
			WindowsLayout:     "stack",
			MacStyle:          "pixel",
			WindowsStyle:      "pixel",
			WindowsStackStyle: "pixel",
		},
		Colors: Colors{
			Light: ThemeColors{
				Good: "#15803D", Warn: "#A16207", Critical: "#BE123C",
				Unknown: "#52525B", Claude: "#A94F32", Codex: "#087567",
				Cursor: "#6D28D9", Antigravity: "#174EA6", Period: "#25272B", TextOnFill: "#F8FAFC",
			},
			Dark: ThemeColors{
				Good: "#4ADE80", Warn: "#FACC15", Critical: "#FB7185",
				Unknown: "#A1A1AA", Claude: "#E58A68", Codex: "#52C7B8",
				Cursor: "#A78BFA", Antigravity: "#8AB4F8", Period: "#F2F2F2", TextOnFill: "#101010",
			},
			WarnBelow:     50,
			CriticalBelow: 20,
		},
		Notifications: Notifications{
			BankedResetExpiry: BankedResetExpiry{
				Enabled: true, ThresholdHours: []int{168, 24},
			},
			LimitThresholds: LimitThresholds{
				Enabled: true, Percents: []int{50, 20},
			},
		},
		UpdateCheck: UpdateCheck{Enabled: false, IntervalHours: 24},
		History:     History{Enabled: true, IntervalMinutes: 5, RetentionDays: 30},
		Sources: Sources{
			ClaudeCode: ClaudeCode{
				Enabled:  true,
				Profiles: []Profile{{Path: "auto"}},
				UsageCommand: UsageCommand{
					Enabled:            true,
					TimeoutSeconds:     20,
					MinIntervalSeconds: 30,
					StaleAfterSeconds:  900,
				},
				WeeklyMode:  "rolling",
				MonthlyMode: "calendar",
				Weights: Weights{
					Output:        5,
					CacheCreation: 1.25,
					CacheRead:     0.1,
					Models: map[string]float64{
						"opus":   5,
						"sonnet": 1,
						"haiku":  0.2,
					},
				},
			},
			Codex: Codex{
				Enabled:        true,
				TimeoutSeconds: 15,
				Profiles:       []Profile{{Path: "auto"}},
			},
			Cursor: Cursor{
				Enabled:            true,
				TimeoutSeconds:     15,
				MinIntervalSeconds: 30,
				StaleAfterSeconds:  900,
			},
			Antigravity: Antigravity{Enabled: true},
		},
	}
}

// Path returns the config file location for this OS.
func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "usagebat", "config.json"), nil
}

// Load reads the config, creating it with defaults when absent. A malformed
// file is reported but does not stop startup: defaults are used instead.
func Load() (*Config, error) {
	cfg := Default()
	path, err := Path()
	if err != nil {
		// Callers keep running on a usable config; only persistence is lost.
		return cfg, err
	}
	cfg.path = path

	// Stamped before the read, so a file rewritten in between is picked up on
	// the next refresh rather than silently kept at its old contents.
	if fi, err := os.Stat(path); err == nil {
		cfg.stamp = fi.ModTime()
	}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return cfg, cfg.Save()
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		// Unmarshal applies every field it got through before failing, and the
		// normalisation below never runs on this path. A half-applied struct can
		// hold values no part of the app is prepared for — a zero refresh
		// interval, an unrenderable icon scale — so start over from the defaults.
		fresh := Default()
		fresh.path, fresh.stamp = path, cfg.stamp
		return fresh, fmt.Errorf("%s: %w", path, err)
	}
	migrated := cfg.migrate(data)
	cfg.normalise()
	if migrated {
		if err := cfg.Save(); err != nil {
			return cfg, fmt.Errorf("saving migrated config: %w", err)
		}
	}
	return cfg, nil
}

// migrate updates only values that are known to be an old shipped default.
// V4 made period selection independent per service. V5 added separate light
// and dark palettes. V6 added localization and reset-expiry notifications.
// V7 added the update check. V8 added independently named Claude profiles.
// V9 added Cursor. V10 added Antigravity. V11 added the service order and
// the overview's own chart selection; normalise fills both in. V13 separates
// the three icon designs from the quick view theme.
func (c *Config) migrate(data []byte) bool {
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil {
		return false
	}
	version := 0
	if encoded, ok := raw["version"]; ok {
		_ = json.Unmarshal(encoded, &version)
	}
	if version >= SchemaVersion {
		return false
	}
	if version < 4 {
		if version == 0 && sameStrings(c.Windows, []string{"5h", "weekly", "monthly"}) {
			c.Windows = []string{"5h"}
		}
		if version < 3 {
			c.AutoShortest = true
		}
		c.DisplayLimits = map[string]LimitDisplay{}
		for _, source := range allDisplaySources {
			c.DisplayLimits[source] = LimitDisplay{
				AutoShortest: c.AutoShortest,
				Windows:      append([]string(nil), c.Windows...),
			}
		}
		if c.Icon.DotSize <= 1.0 {
			c.Icon.DotSize = 1.2
		}
	}
	if version < 5 {
		c.migrateLegacyColors()
	}
	if version < 9 {
		// A source added after the config was written is not one the user chose
		// to hide, so it joins the icon selection rather than waiting to be
		// discovered in the settings.
		c.DisplaySources = append(c.DisplaySources, model.SourceCursor)
	}
	if version < 10 {
		c.DisplaySources = append(c.DisplaySources, model.SourceAntigravity)
	}
	if version < 13 {
		c.Icon.MacStyle = c.Planner.Theme
		c.Icon.WindowsStyle = c.Planner.Theme
		c.Icon.WindowsStackStyle = c.Planner.Theme
		// Compact and minimal drew the same single Windows gauge.
		if c.Icon.WindowsStyle == "compact" {
			c.Icon.WindowsStyle = "minimal"
		}
	}
	c.migrateCodexHomes()
	if len(c.Sources.ClaudeCode.Profiles) == 0 {
		c.Sources.ClaudeCode.Profiles = []Profile{{Path: "auto"}}
	}
	c.Version = SchemaVersion
	return true
}

// migrateCodexHomes turns the v6 list of directories into profiles. The label
// is left empty so the provider keeps naming them the way it always has;
// somebody who wants a readable name now has somewhere to put one.
func (c *Config) migrateCodexHomes() {
	if len(c.Sources.Codex.Profiles) > 0 || len(c.Sources.Codex.Homes) == 0 {
		return
	}
	for _, home := range c.Sources.Codex.Homes {
		c.Sources.Codex.Profiles = append(c.Sources.Codex.Profiles, Profile{Path: home})
	}
	c.Sources.Codex.Homes = nil
}

func (c *Config) migrateLegacyColors() {
	legacy := ThemeColors{
		Good: c.Colors.LegacyGood, Warn: c.Colors.LegacyWarn,
		Critical: c.Colors.LegacyCritical, Unknown: c.Colors.LegacyUnknown,
		Period: c.Colors.LegacyLabel, TextOnFill: c.Colors.LegacyTextOnFill,
	}
	// Preserve a user's custom V1-V4 palette. The old shipped palette is
	// replaced by the more legible theme-aware defaults.
	oldDefault := ThemeColors{
		Good: "#3DDC64", Warn: "#FFC63D", Critical: "#FF4C4C",
		Unknown: "#8E8E93", Period: "#8E8E93", TextOnFill: "#101010",
	}
	if legacy.Good != "" && legacy != oldDefault {
		c.Colors.Light = overlayTheme(c.Colors.Light, legacy)
		c.Colors.Dark = overlayTheme(c.Colors.Dark, legacy)
	}
	c.Colors.LegacyGood = ""
	c.Colors.LegacyWarn = ""
	c.Colors.LegacyCritical = ""
	c.Colors.LegacyUnknown = ""
	c.Colors.LegacyLabel = ""
	c.Colors.LegacyTextOnFill = ""
}

func overlayTheme(dst, src ThemeColors) ThemeColors {
	if src.Good != "" {
		dst.Good = src.Good
	}
	if src.Warn != "" {
		dst.Warn = src.Warn
	}
	if src.Critical != "" {
		dst.Critical = src.Critical
	}
	if src.Unknown != "" {
		dst.Unknown = src.Unknown
	}
	if src.Period != "" {
		dst.Period = src.Period
	}
	if src.TextOnFill != "" {
		dst.TextOnFill = src.TextOnFill
	}
	return dst
}

func fillTheme(dst, defaults ThemeColors) ThemeColors {
	if dst.Good == "" {
		dst.Good = defaults.Good
	}
	if dst.Warn == "" {
		dst.Warn = defaults.Warn
	}
	if dst.Critical == "" {
		dst.Critical = defaults.Critical
	}
	if dst.Unknown == "" {
		dst.Unknown = defaults.Unknown
	}
	if dst.Claude == "" {
		dst.Claude = defaults.Claude
	}
	if dst.Codex == "" {
		dst.Codex = defaults.Codex
	}
	if dst.Cursor == "" {
		dst.Cursor = defaults.Cursor
	}
	if dst.Antigravity == "" {
		dst.Antigravity = defaults.Antigravity
	}
	if dst.Period == "" {
		dst.Period = defaults.Period
	}
	if dst.TextOnFill == "" {
		dst.TextOnFill = defaults.TextOnFill
	}
	return dst
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// normalise repairs values that would otherwise break rendering.
func (c *Config) normalise() {
	if !c.Planner.valid() {
		c.Planner = Default().Planner
	}
	if c.Language != "auto" && c.Language != "en" && c.Language != "ja" {
		c.Language = "auto"
	}
	if !c.DisplayMode.Valid() {
		c.DisplayMode = ModeBoth
	}
	if c.RefreshSeconds < 5 {
		c.RefreshSeconds = 5
	}
	// A check every few minutes would be pointless and rude to GitHub.
	if c.UpdateCheck.IntervalHours < 1 {
		c.UpdateCheck.IntervalHours = 24
	}
	// One sample a minute is more detail than any chart can show, and it would
	// make the history file forty times bigger.
	if c.History.IntervalMinutes < 1 {
		c.History.IntervalMinutes = 5
	}
	if c.History.RetentionDays < 1 {
		c.History.RetentionDays = 30
	}
	// A config that names no profile still tracks the standard location; an
	// empty list would silently drop Codex off the icon.
	c.migrateCodexHomes()
	if len(c.Sources.ClaudeCode.Profiles) == 0 {
		c.Sources.ClaudeCode.Profiles = []Profile{{Path: "auto"}}
	}
	if len(c.Sources.Codex.Profiles) == 0 {
		c.Sources.Codex.Profiles = []Profile{{Path: "auto"}}
	}
	if c.Icon.DotSize <= 0 {
		c.Icon.DotSize = 1.2
	}
	if c.Icon.PixelScale < 1 {
		c.Icon.PixelScale = 2
	}
	if c.Icon.WindowsLayout != "stack" && c.Icon.WindowsLayout != "single" {
		c.Icon.WindowsLayout = "stack"
	}
	c.Icon.MacStyle = c.Icon.Style(MacStyleKey, ModeBoth)
	c.Icon.WindowsStyle = c.Icon.Style(WindowsStyleKey, ModeBoth)
	c.Icon.WindowsStackStyle = c.Icon.Style(WindowsStackStyleKey, ModeBoth)
	c.ServiceOrder = normaliseOrder(c.ServiceOrder)
	if c.Overview.RangeDays < 1 {
		c.Overview.RangeDays = 7
	}
	if c.Overview.RangeDays > c.History.RetentionDays {
		c.Overview.RangeDays = c.History.RetentionDays
	}
	if len(enabledWindows(c.Overview.Windows)) == 0 {
		c.Overview.Windows = []string{"5h", "weekly", "monthly"}
	}
	if len(c.EnabledDisplaySources()) == 0 {
		c.DisplaySources = append([]string(nil), Default().DisplaySources...)
	}
	d := Default()
	if c.DisplayLimits == nil {
		c.DisplayLimits = map[string]LimitDisplay{}
	}
	for _, source := range allDisplaySources {
		selection, ok := c.DisplayLimits[source]
		if !ok {
			c.DisplayLimits[source] = d.DisplayLimits[source]
			continue
		}
		if len(enabledWindows(selection.Windows)) == 0 {
			selection.Windows = []string{"5h"}
			c.DisplayLimits[source] = selection
		}
	}
	c.Colors.Light = fillTheme(c.Colors.Light, d.Colors.Light)
	c.Colors.Dark = fillTheme(c.Colors.Dark, d.Colors.Dark)
	if c.Colors.WarnBelow <= 0 {
		c.Colors.WarnBelow = d.Colors.WarnBelow
	}
	if c.Colors.CriticalBelow <= 0 {
		c.Colors.CriticalBelow = d.Colors.CriticalBelow
	}
	c.Notifications.BankedResetExpiry.ThresholdHours = normaliseThresholds(
		c.Notifications.BankedResetExpiry.ThresholdHours,
		d.Notifications.BankedResetExpiry.ThresholdHours,
	)
	// A remaining percentage above 100 can never be crossed and one at zero
	// fires when the limit is already spent, so neither is worth keeping.
	c.Notifications.LimitThresholds.Percents = normaliseThresholds(
		clampPercents(c.Notifications.LimitThresholds.Percents),
		d.Notifications.LimitThresholds.Percents,
	)
	if c.Sources.ClaudeCode.Weights.Output == 0 {
		c.Sources.ClaudeCode.Weights = d.Sources.ClaudeCode.Weights
	}
	uc := &c.Sources.ClaudeCode.UsageCommand
	if uc.TimeoutSeconds <= 0 {
		uc.TimeoutSeconds = d.Sources.ClaudeCode.UsageCommand.TimeoutSeconds
	}
	if uc.MinIntervalSeconds < 0 {
		uc.MinIntervalSeconds = d.Sources.ClaudeCode.UsageCommand.MinIntervalSeconds
	}
	if uc.StaleAfterSeconds <= 0 {
		uc.StaleAfterSeconds = d.Sources.ClaudeCode.UsageCommand.StaleAfterSeconds
	}
	if c.Sources.Codex.TimeoutSeconds <= 0 {
		c.Sources.Codex.TimeoutSeconds = d.Sources.Codex.TimeoutSeconds
	}
	cursor := &c.Sources.Cursor
	if cursor.TimeoutSeconds <= 0 {
		cursor.TimeoutSeconds = d.Sources.Cursor.TimeoutSeconds
	}
	if cursor.MinIntervalSeconds < 0 {
		cursor.MinIntervalSeconds = d.Sources.Cursor.MinIntervalSeconds
	}
	if cursor.StaleAfterSeconds <= 0 {
		cursor.StaleAfterSeconds = d.Sources.Cursor.StaleAfterSeconds
	}
}

func clampPercents(values []int) []int {
	var out []int
	for _, value := range values {
		if value > 0 && value <= 100 {
			out = append(out, value)
		}
	}
	return out
}

func normaliseThresholds(values, defaults []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, value := range values {
		if value <= 0 || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	if len(out) == 0 {
		out = append(out, defaults...)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	return out
}

var allDisplaySources = []string{model.SourceClaudeCode, model.SourceCodex, model.SourceCursor, model.SourceAntigravity}

// EnabledDisplaySources returns the provider families included in the tray
// icon. Collection and menu details remain enabled independently under Sources.
func (c *Config) EnabledDisplaySources() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.enabledDisplaySourcesLocked()
}

// enabledDisplaySourcesLocked returns the selections in a stable order: the
// known families first, in their canonical order, then any account named
// explicitly. An entry naming one account draws that account on its own
// instead of folding it into its family's figure.
func (c *Config) enabledDisplaySourcesLocked() []string {
	set := map[string]bool{}
	for _, id := range c.DisplaySources {
		set[id] = true
	}
	out := make([]string, 0, len(set))
	// Services in the user's order; each one's selected accounts follow it in
	// config order, since accounts have no canonical order to fall back on.
	for _, family := range normaliseOrder(c.ServiceOrder) {
		if set[family] {
			out = append(out, family)
			delete(set, family)
		}
		for _, id := range c.DisplaySources {
			if set[id] && familyOf(id) == family {
				out = append(out, id)
				delete(set, id)
			}
		}
	}
	return out
}

// familyOf strips the account off a source id: "codex:work-1a2b" is codex.
func familyOf(id string) string {
	family, _, _ := strings.Cut(id, ":")
	return family
}

// normaliseOrder keeps the known services once each, in the given order, and
// appends any that are missing in their default order.
func normaliseOrder(order []string) []string {
	known := map[string]bool{}
	for _, id := range allDisplaySources {
		known[id] = true
	}
	out := make([]string, 0, len(allDisplaySources))
	seen := map[string]bool{}
	for _, id := range order {
		if known[id] && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, id := range allDisplaySources {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

// Services returns the service ids in the user's order.
func (c *Config) Services() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return normaliseOrder(c.ServiceOrder)
}

// MoveService moves one service earlier (offset -1) or later (+1).
func (c *Config) MoveService(id string, offset int) error {
	c.mu.Lock()
	order := normaliseOrder(c.ServiceOrder)
	at := -1
	for i, candidate := range order {
		if candidate == id {
			at = i
		}
	}
	target := at + offset
	if at < 0 || target < 0 || target >= len(order) {
		c.mu.Unlock()
		return fmt.Errorf("cannot move service %q by %d", id, offset)
	}
	order[at], order[target] = order[target], order[at]
	c.ServiceOrder = order
	c.mu.Unlock()
	return c.Save()
}

// Collecting reports whether a service is read at all.
func (c *Config) Collecting(family string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.collectingLocked(family)
}

func (c *Config) collectingLocked(family string) bool {
	switch family {
	case model.SourceClaudeCode:
		return c.Sources.ClaudeCode.Enabled
	case model.SourceCodex:
		return c.Sources.Codex.Enabled
	case model.SourceCursor:
		return c.Sources.Cursor.Enabled
	case model.SourceAntigravity:
		return c.Sources.Antigravity.Enabled
	}
	return false
}

// ToggleCollecting turns reading a service on or off, keeping at least one.
// A service that is not read has nothing to draw, so it also leaves the icon
// for as long as it is off; turning it back on puts it back.
func (c *Config) ToggleCollecting(family string) error {
	c.mu.Lock()
	var flag *bool
	switch family {
	case model.SourceClaudeCode:
		flag = &c.Sources.ClaudeCode.Enabled
	case model.SourceCodex:
		flag = &c.Sources.Codex.Enabled
	case model.SourceCursor:
		flag = &c.Sources.Cursor.Enabled
	case model.SourceAntigravity:
		flag = &c.Sources.Antigravity.Enabled
	default:
		c.mu.Unlock()
		return fmt.Errorf("unknown service %q", family)
	}
	if *flag {
		others := 0
		for _, id := range allDisplaySources {
			if id != family && c.collectingLocked(id) {
				others++
			}
		}
		if others == 0 {
			c.mu.Unlock()
			return problem(ProblemLastCollector)
		}
	}
	*flag = !*flag
	c.keepIconPopulatedLocked()
	c.mu.Unlock()
	return c.Save()
}

// keepIconPopulatedLocked puts the first service being read into the icon
// when none of the services it draws is being read any more, so switching a
// service off cannot leave the icon blank.
func (c *Config) keepIconPopulatedLocked() {
	for _, id := range c.DisplaySources {
		if c.collectingLocked(familyOf(id)) {
			return
		}
	}
	for _, family := range normaliseOrder(c.ServiceOrder) {
		if c.collectingLocked(family) {
			c.DisplaySources = append(c.DisplaySources, family)
			return
		}
	}
}

// DisplayedAccounts reports, for one service with the given accounts, which
// of them the icon draws.
func (c *Config) DisplayedAccounts(family string, accounts []string) map[string]bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[string]bool{}
	for _, id := range c.DisplaySources {
		if id == family {
			for _, account := range accounts {
				out[account] = true
			}
		} else if familyOf(id) == family {
			out[id] = true
		}
	}
	return out
}

// ToggleDisplayAccount draws or hides one account of a service. Selecting the
// whole service is stored as the service id, so an account added later is
// drawn too; the selection collapses back to it once every account is on.
func (c *Config) ToggleDisplayAccount(account string, accounts []string) error {
	family := familyOf(account)
	c.mu.Lock()
	shown := map[string]bool{}
	whole := false
	var rest []string
	for _, id := range c.DisplaySources {
		switch {
		case id == family:
			whole = true
		case familyOf(id) == family:
			shown[id] = true
		default:
			rest = append(rest, id)
		}
	}
	if whole {
		for _, id := range accounts {
			shown[id] = true
		}
	}
	shown[account] = !shown[account]
	selected := []string{}
	for _, id := range accounts {
		if shown[id] {
			selected = append(selected, id)
		}
	}
	next := rest
	switch {
	case len(selected) == len(accounts):
		next = append(next, family)
	default:
		next = append(next, selected...)
	}
	if len(next) == 0 {
		c.mu.Unlock()
		return problem(ProblemLastSource)
	}
	c.DisplaySources = next
	c.mu.Unlock()
	return c.Save()
}

// OverviewSettings returns the chart selection.
func (c *Config) OverviewSettings() (int, []model.Window) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Overview.RangeDays, enabledWindows(c.Overview.Windows)
}

// ToggleOverviewWindow charts or stops charting one period, keeping one.
func (c *Config) ToggleOverviewWindow(w model.Window) error {
	c.mu.Lock()
	cur := enabledWindows(c.Overview.Windows)
	on := false
	for _, x := range cur {
		on = on || x == w
	}
	if on && len(cur) == 1 {
		c.mu.Unlock()
		return problem(ProblemLastWindow)
	}
	var next []string
	for _, x := range model.AllWindows {
		keep := false
		for _, y := range cur {
			keep = keep || x == y
		}
		if x == w {
			keep = !on
		}
		if keep {
			next = append(next, string(x))
		}
	}
	c.Overview.Windows = next
	c.mu.Unlock()
	return c.Save()
}

// ToggleDisplaySource includes or excludes a provider family from the icon,
// refusing to remove the last one so the icon always has a data source.
func (c *Config) ToggleDisplaySource(id string) error {
	c.mu.Lock()
	known := false
	for _, candidate := range allDisplaySources {
		known = known || candidate == id
	}
	if !known {
		c.mu.Unlock()
		return nil
	}
	cur := c.enabledDisplaySourcesLocked()
	on, others := false, 0
	for _, candidate := range cur {
		if familyOf(candidate) == id {
			on = true
		} else if c.collectingLocked(familyOf(candidate)) {
			// A service that is not read draws nothing, so it does not count.
			others++
		}
	}
	if on && others == 0 {
		c.mu.Unlock()
		return problem(ProblemLastSource)
	}
	// Turning a service off drops any of its accounts named one by one, too;
	// turning it on selects it whole.
	next := make([]string, 0, len(cur)+1)
	for _, selected := range cur {
		if familyOf(selected) != id {
			next = append(next, selected)
		}
	}
	if !on {
		next = append(next, id)
	}
	c.DisplaySources = next
	c.mu.Unlock()
	return c.Save()
}

// LimitSelection returns one service's automatic flag and explicit periods.
func (c *Config) LimitSelection(source string) (bool, []model.Window) {
	c.mu.Lock()
	defer c.mu.Unlock()
	selection, ok := c.DisplayLimits[source]
	if !ok {
		selection = LimitDisplay{AutoShortest: true, Windows: []string{"5h"}}
	}
	return selection.AutoShortest, enabledWindows(selection.Windows)
}

func enabledWindows(values []string) []model.Window {
	set := map[model.Window]bool{}
	for _, s := range values {
		if w, ok := model.ParseWindow(s); ok {
			set[w] = true
		}
	}
	out := make([]model.Window, 0, len(set))
	for _, w := range model.AllWindows {
		if set[w] {
			out = append(out, w)
		}
	}
	return out
}

// SetDisplayMode persists a new display mode.
func (c *Config) SetDisplayMode(m DisplayMode) error {
	c.mu.Lock()
	c.DisplayMode = m
	c.mu.Unlock()
	return c.Save()
}

// ToggleWindow enables or disables one explicit period for one service.
func (c *Config) ToggleWindow(source string, w model.Window) error {
	c.mu.Lock()
	selection, ok := c.DisplayLimits[source]
	if !ok {
		selection = LimitDisplay{AutoShortest: true, Windows: []string{"5h"}}
	}
	if selection.AutoShortest {
		selection.AutoShortest = false
		selection.Windows = []string{string(w)}
		c.DisplayLimits[source] = selection
		c.mu.Unlock()
		return c.Save()
	}
	selection.AutoShortest = false
	cur := enabledWindows(selection.Windows)
	on := false
	for _, x := range cur {
		if x == w {
			on = true
		}
	}
	if on && len(cur) == 1 {
		c.mu.Unlock()
		return problem(ProblemLastWindow)
	}
	next := make([]string, 0, len(model.AllWindows))
	for _, x := range model.AllWindows {
		keep := false
		for _, y := range cur {
			if x == y {
				keep = true
			}
		}
		if x == w {
			keep = !on
		}
		if keep {
			next = append(next, string(x))
		}
	}
	selection.Windows = next
	c.DisplayLimits[source] = selection
	c.mu.Unlock()
	return c.Save()
}

// SetAutoShortest switches one service to automatic limit selection.
func (c *Config) SetAutoShortest(source string, enabled bool) error {
	c.mu.Lock()
	selection, ok := c.DisplayLimits[source]
	if !ok {
		selection = LimitDisplay{Windows: []string{"5h"}}
	}
	selection.AutoShortest = enabled
	c.DisplayLimits[source] = selection
	c.mu.Unlock()
	return c.Save()
}

// Save writes the config atomically.
func (c *Config) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path == "" {
		p, err := Path()
		if err != nil {
			return err
		}
		c.path = p
	}
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, c.path); err != nil {
		return err
	}
	// Recorded under the same lock as the write itself: ExternallyModified can
	// then never catch the file between the rename and the stamp and mistake our
	// own save for a hand edit.
	if fi, err := os.Stat(c.path); err == nil {
		c.stamp = fi.ModTime()
	}
	return nil
}

// ExternallyModified reports whether the file changed since this config last
// read or wrote it, i.e. whether somebody edited it behind the app's back.
func (c *Config) ExternallyModified() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path == "" {
		return false
	}
	fi, err := os.Stat(c.path)
	if err != nil {
		return false
	}
	return fi.ModTime().After(c.stamp)
}

// MarkSeen accepts the file's current state without adopting its contents. It
// is what keeps an unparseable edit from being re-read, and re-reported, on
// every refresh.
func (c *Config) MarkSeen() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.path == "" {
		return
	}
	if fi, err := os.Stat(c.path); err == nil {
		c.stamp = fi.ModTime()
	}
}

// Mode, Palette and IconGeometry read the fields the renderer needs under the
// same lock the menu's click handlers write them with.
func (c *Config) Mode() DisplayMode {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.DisplayMode
}

func (c *Config) Palette() Colors {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Colors
}

func (c *Config) IconGeometry() Icon {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Icon
}

func (c *Config) LanguageSetting() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.Language
}

func (c *Config) SetLanguage(language string) error {
	if language != "auto" && language != "en" && language != "ja" {
		return nil
	}
	c.mu.Lock()
	c.Language = language
	c.mu.Unlock()
	return c.Save()
}

// EditableSettings returns the settings intended for ordinary desktop use.
func (c *Config) EditableSettings() Editable {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := Editable{
		RefreshSeconds: c.RefreshSeconds,
		Icon:           c.Icon,
		Colors:         c.Colors,
		Notifications:  c.Notifications,
		UpdateCheck:    c.UpdateCheck,
		History:        c.History,
		ClaudeProfiles: append([]Profile(nil), c.Sources.ClaudeCode.Profiles...),
		CodexSwitcher:  c.Sources.Codex.Switcher,
		CodexProfiles:  append([]Profile(nil), c.Sources.Codex.Profiles...),

		ClaudeCLIPath:   c.Sources.ClaudeCode.UsageCommand.Path,
		ClaudeTimeout:   c.Sources.ClaudeCode.UsageCommand.TimeoutSeconds,
		CodexCLIPath:    c.Sources.Codex.Path,
		CodexTimeout:    c.Sources.Codex.TimeoutSeconds,
		CursorTimeout:   c.Sources.Cursor.TimeoutSeconds,
		CursorAPIKeySet: strings.TrimSpace(c.Sources.Cursor.APIKey) != "",
	}
	out.Notifications.BankedResetExpiry.ThresholdHours = append([]int(nil),
		c.Notifications.BankedResetExpiry.ThresholdHours...)
	out.Notifications.LimitThresholds.Percents = append([]int(nil),
		c.Notifications.LimitThresholds.Percents...)
	return out
}

// SetEditableSetting validates and persists one value from the settings page.
func (c *Config) SetEditableSetting(key, value string) error {
	value = strings.TrimSpace(value)
	if key == "planner.compareAccounts" {
		if value != "true" && value != "false" {
			return fmt.Errorf("invalid quick view layout")
		}
		prefs := c.Preferences()
		prefs.CompareAccounts = value == "true"
		return c.SetPlanner(prefs)
	}
	if key == "planner.theme" {
		prefs := c.Preferences()
		prefs.Theme = value
		return c.SetPlanner(prefs)
	}
	c.mu.Lock()
	var err error
	switch key {
	case "refreshSeconds":
		var parsed int
		parsed, err = boundedInt(value, 5, 3600)
		if err == nil {
			c.RefreshSeconds = parsed
		}
	case "icon.dotSize":
		var parsed float64
		parsed, err = boundedFloat(value, 0.8, 2)
		if err == nil {
			c.Icon.DotSize = parsed
		}
	case "icon.windowsLayout":
		if value != "stack" && value != "single" {
			err = problem(ProblemLayout)
		} else {
			c.Icon.WindowsLayout = value
		}
	case MacStyleKey, WindowsStyleKey, WindowsStackStyleKey:
		err = c.Icon.setStyle(key, value)
	case "colors.warnBelow":
		var parsed float64
		parsed, err = boundedFloat(value, 1, 100)
		if err == nil && c.Colors.CriticalBelow >= parsed {
			err = problem(ProblemThresholdOrder, parsed, c.Colors.CriticalBelow)
		}
		if err == nil {
			c.Colors.WarnBelow = parsed
		}
	case "colors.criticalBelow":
		var parsed float64
		parsed, err = boundedFloat(value, 1, 100)
		if err == nil && parsed >= c.Colors.WarnBelow {
			err = problem(ProblemThresholdOrder, c.Colors.WarnBelow, parsed)
		}
		if err == nil {
			c.Colors.CriticalBelow = parsed
		}
	case "notifications.bankedResetExpiry.thresholdHours":
		var parsed []int
		parsed, err = positiveIntList(value, 1, 8760)
		if err == nil {
			c.Notifications.BankedResetExpiry.ThresholdHours = parsed
		}
	case "notifications.limitThresholds.percents":
		var parsed []int
		parsed, err = positiveIntList(value, 1, 100)
		if err == nil {
			c.Notifications.LimitThresholds.Percents = parsed
		}
	case "history.intervalMinutes":
		var parsed int
		parsed, err = boundedInt(value, 1, 1440)
		if err == nil {
			c.History.IntervalMinutes = parsed
		}
	case "history.retentionDays":
		var parsed int
		parsed, err = boundedInt(value, 1, 3650)
		if err == nil {
			c.History.RetentionDays = parsed
			// The charts cannot reach back past what is kept.
			if c.Overview.RangeDays > parsed {
				c.Overview.RangeDays = parsed
			}
		}
	case "overview.rangeDays":
		var parsed int
		parsed, err = boundedInt(value, 1, c.History.RetentionDays)
		if err == nil {
			c.Overview.RangeDays = parsed
		}
	case "claude.cliPath":
		c.Sources.ClaudeCode.UsageCommand.Path = value
	case "codex.switcher":
		if value != "true" && value != "false" {
			err = fmt.Errorf("invalid switcher option")
		} else {
			c.Sources.Codex.Switcher = value == "true"
		}
	case "codex.cliPath":
		c.Sources.Codex.Path = value
	case "claude.timeoutSeconds":
		var parsed int
		parsed, err = boundedInt(value, 5, 300)
		if err == nil {
			c.Sources.ClaudeCode.UsageCommand.TimeoutSeconds = parsed
		}
	case "codex.timeoutSeconds":
		var parsed int
		parsed, err = boundedInt(value, 5, 300)
		if err == nil {
			c.Sources.Codex.TimeoutSeconds = parsed
		}
	case "cursor.timeoutSeconds":
		var parsed int
		parsed, err = boundedInt(value, 5, 300)
		if err == nil {
			c.Sources.Cursor.TimeoutSeconds = parsed
		}
	case "updateCheck.intervalHours":
		var parsed int
		parsed, err = boundedInt(value, 1, 168)
		if err == nil {
			c.UpdateCheck.IntervalHours = parsed
		}
	default:
		err = c.setEditableColorOrProfile(key, value)
	}
	c.mu.Unlock()
	if err != nil {
		return err
	}
	return c.Save()
}

func (c *Config) setEditableColorOrProfile(key, value string) error {
	if id, ok := strings.CutPrefix(key, "codex.switcherLabels."); ok {
		suffix, ok := strings.CutPrefix(id, "codex:sw-")
		if !ok || len(suffix) != 24 || strings.Trim(suffix, "0123456789abcdef") != "" || len([]rune(value)) > 64 || strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("invalid Switcher label")
		}
		if c.Sources.Codex.SwitcherLabels == nil {
			c.Sources.Codex.SwitcherLabels = map[string]string{}
		}
		if value == "" {
			delete(c.Sources.Codex.SwitcherLabels, id)
		} else {
			c.Sources.Codex.SwitcherLabels[id] = value
		}
		return nil
	}
	parts := strings.Split(key, ".")
	if len(parts) == 3 && parts[0] == "colors" {
		if !validHexColor(value) {
			return problem(ProblemColor)
		}
		var theme *ThemeColors
		switch parts[1] {
		case "light":
			theme = &c.Colors.Light
		case "dark":
			theme = &c.Colors.Dark
		default:
			return fmt.Errorf("unknown color theme %q", parts[1])
		}
		switch parts[2] {
		case "good":
			theme.Good = value
		case "warn":
			theme.Warn = value
		case "critical":
			theme.Critical = value
		case "unknown":
			theme.Unknown = value
		case "claude":
			theme.Claude = value
		case "codex":
			theme.Codex = value
		case "cursor":
			theme.Cursor = value
		case "antigravity":
			theme.Antigravity = value
		case "period":
			theme.Period = value
		case "textOnFill":
			theme.TextOnFill = value
		default:
			return fmt.Errorf("unknown color %q", parts[2])
		}
		return nil
	}
	if len(parts) == 4 && (parts[0] == "claude" || parts[0] == "codex") && parts[1] == "profiles" {
		name := "Codex"
		profiles := &c.Sources.Codex.Profiles
		if parts[0] == "claude" {
			name = "Claude"
			profiles = &c.Sources.ClaudeCode.Profiles
		}
		index, err := strconv.Atoi(parts[2])
		if err != nil || index < 0 || index >= len(*profiles) {
			return fmt.Errorf("invalid %s profile index %q", name, parts[2])
		}
		profile := &(*profiles)[index]
		switch parts[3] {
		case "path":
			if value == "" {
				return problem(ProblemPathEmpty)
			}
			profile.Path = value
		case "label":
			profile.Label = value
		case "short":
			if len([]rune(value)) > 2 {
				return problem(ProblemAbbreviation)
			}
			profile.Short = value
		default:
			return fmt.Errorf("unknown %s profile field %q", name, parts[3])
		}
		return nil
	}
	return fmt.Errorf("unknown editable setting %q", key)
}

// ResetThemeColors puts one theme's colours back to the shipped ones.
func (c *Config) ResetThemeColors(theme string) error {
	d := Default().Colors
	c.mu.Lock()
	switch theme {
	case "light":
		c.Colors.Light = d.Light
	case "dark":
		c.Colors.Dark = d.Dark
	default:
		c.mu.Unlock()
		return fmt.Errorf("unknown color theme %q", theme)
	}
	c.mu.Unlock()
	return c.Save()
}

// AddClaudeProfile appends a separately authenticated Claude configuration.
func (c *Config) AddClaudeProfile(path string) error {
	return c.addProfile(&c.Sources.ClaudeCode.Profiles, path)
}

// addProfile appends an account directory, refusing a blank path and one
// that is already listed. Whether the directory exists is for the caller,
// which can look at the disk, to check.
func (c *Config) addProfile(profiles *[]Profile, path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return problem(ProblemPathEmpty)
	}
	c.mu.Lock()
	for _, existing := range *profiles {
		if sameProfilePath(existing.Path, path) {
			c.mu.Unlock()
			return problem(ProblemDuplicateProfile)
		}
	}
	*profiles = append(*profiles, Profile{Path: path})
	c.mu.Unlock()
	return c.Save()
}

func sameProfilePath(a, b string) bool {
	norm := func(p string) string {
		if p == "" || p == "auto" {
			return "auto"
		}
		return filepath.Clean(p)
	}
	return norm(a) == norm(b)
}

// RemoveClaudeProfile removes one profile while retaining at least one source.
func (c *Config) RemoveClaudeProfile(index int) error {
	c.mu.Lock()
	if index < 0 || index >= len(c.Sources.ClaudeCode.Profiles) {
		c.mu.Unlock()
		return fmt.Errorf("invalid Claude profile index %d", index)
	}
	if len(c.Sources.ClaudeCode.Profiles) == 1 {
		c.mu.Unlock()
		return problem(ProblemLastProfile)
	}
	c.Sources.ClaudeCode.Profiles = append(c.Sources.ClaudeCode.Profiles[:index],
		c.Sources.ClaudeCode.Profiles[index+1:]...)
	c.mu.Unlock()
	return c.Save()
}

// MoveClaudeProfile changes its order everywhere profiles are displayed.
func (c *Config) MoveClaudeProfile(index, offset int) error {
	c.mu.Lock()
	target := index + offset
	if index < 0 || index >= len(c.Sources.ClaudeCode.Profiles) ||
		target < 0 || target >= len(c.Sources.ClaudeCode.Profiles) {
		c.mu.Unlock()
		return fmt.Errorf("cannot move Claude profile %d by %d", index, offset)
	}
	c.Sources.ClaudeCode.Profiles[index], c.Sources.ClaudeCode.Profiles[target] =
		c.Sources.ClaudeCode.Profiles[target], c.Sources.ClaudeCode.Profiles[index]
	c.mu.Unlock()
	return c.Save()
}

// AddCodexProfile appends a Codex home.
func (c *Config) AddCodexProfile(path string) error {
	return c.addProfile(&c.Sources.Codex.Profiles, path)
}

// RemoveCodexProfile removes one profile while retaining at least one source.
func (c *Config) RemoveCodexProfile(index int) error {
	c.mu.Lock()
	if index < 0 || index >= len(c.Sources.Codex.Profiles) {
		c.mu.Unlock()
		return fmt.Errorf("invalid Codex profile index %d", index)
	}
	if len(c.Sources.Codex.Profiles) == 1 {
		c.mu.Unlock()
		return problem(ProblemLastProfile)
	}
	c.Sources.Codex.Profiles = append(c.Sources.Codex.Profiles[:index],
		c.Sources.Codex.Profiles[index+1:]...)
	c.mu.Unlock()
	return c.Save()
}

// MoveCodexProfile changes the display order shared by providers, the tray
// menu, icon cells and charts.
func (c *Config) MoveCodexProfile(index, offset int) error {
	c.mu.Lock()
	target := index + offset
	if index < 0 || index >= len(c.Sources.Codex.Profiles) ||
		target < 0 || target >= len(c.Sources.Codex.Profiles) {
		c.mu.Unlock()
		return fmt.Errorf("cannot move Codex profile %d by %d", index, offset)
	}
	c.Sources.Codex.Profiles[index], c.Sources.Codex.Profiles[target] =
		c.Sources.Codex.Profiles[target], c.Sources.Codex.Profiles[index]
	c.mu.Unlock()
	return c.Save()
}

func boundedInt(value string, min, max int) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < min || n > max {
		return 0, problem(ProblemRange, min, max)
	}
	return n, nil
}

func boundedFloat(value string, min, max float64) (float64, error) {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || n < min || n > max {
		return 0, problem(ProblemRange, min, max)
	}
	return n, nil
}

func positiveIntList(value string, min, max int) ([]int, error) {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == '\u3001' || r == ' ' || r == '\t'
	})
	if len(fields) == 0 {
		return nil, problem(ProblemRequired)
	}
	values := make([]int, 0, len(fields))
	for _, field := range fields {
		n, err := boundedInt(field, min, max)
		if err != nil {
			return nil, err
		}
		values = append(values, n)
	}
	return normaliseThresholds(values, values), nil
}

func validHexColor(value string) bool {
	if len(value) != 7 || value[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(value[1:], 16, 24)
	return err == nil
}

func (c *Config) BankedResetNotifications() BankedResetExpiry {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.Notifications.BankedResetExpiry
	out.ThresholdHours = append([]int(nil), out.ThresholdHours...)
	return out
}

func (c *Config) ToggleBankedResetNotifications() error {
	c.mu.Lock()
	c.Notifications.BankedResetExpiry.Enabled = !c.Notifications.BankedResetExpiry.Enabled
	c.mu.Unlock()
	return c.Save()
}

func (c *Config) LimitThresholdSettings() LimitThresholds {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.Notifications.LimitThresholds
	out.Percents = append([]int(nil), out.Percents...)
	return out
}

func (c *Config) ToggleLimitThresholds() error {
	c.mu.Lock()
	c.Notifications.LimitThresholds.Enabled = !c.Notifications.LimitThresholds.Enabled
	c.mu.Unlock()
	return c.Save()
}

func (c *Config) UpdateCheckSettings() UpdateCheck {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.UpdateCheck
}

func (c *Config) HistorySettings() History {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.History
}

func (c *Config) ToggleHistory() error {
	c.mu.Lock()
	c.History.Enabled = !c.History.Enabled
	c.mu.Unlock()
	return c.Save()
}

func (c *Config) ToggleUpdateCheck() error {
	c.mu.Lock()
	c.UpdateCheck.Enabled = !c.UpdateCheck.Enabled
	c.mu.Unlock()
	return c.Save()
}

// FilePath is the resolved config path.
func (c *Config) FilePath() string { return c.path }

// SourcesFingerprint changes whenever something the providers are built from
// changes, and only then. The app compares it across an edit to decide whether
// the providers — and the caches they hold — have to be rebuilt.
func (c *Config) SourcesFingerprint() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	data, err := json.Marshal(struct {
		Sources Sources
		Order   []string
	}{c.Sources, normaliseOrder(c.ServiceOrder)})
	if err != nil {
		// Unreachable for these plain fields; rebuilding is the safe answer.
		return time.Now().String()
	}
	return string(data)
}
