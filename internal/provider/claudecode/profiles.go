package claudecode

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yutat23/usagebat/internal/config"
)

// ProfileDir is the absolute configuration directory a profile reads, or ""
// when it cannot be worked out.
func ProfileDir(profile config.Profile) string {
	dir := resolveConfigDir(profile.Path)
	if dir == "" {
		return ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	return abs
}

// ProfileID is the source id a profile's readings carry.
func ProfileID(profile config.Profile) string {
	dir := ProfileDir(profile)
	if dir == "" {
		return ""
	}
	standard := profile.Path == "auto" || profile.Path == "" || isStandardClaudeDir(dir)
	return (&Provider{configDir: dir, defaultProfile: standard}).ID()
}

// Candidates lists the Claude configuration directories in the user's home
// directory: the standard one and any ~/.claude-* beside it, which is where
// CLAUDE_CONFIG_DIR conventionally points for a second account.
func Candidates() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || (name != ".claude" && !strings.HasPrefix(name, ".claude-")) {
			continue
		}
		out = append(out, "~/"+name)
	}
	sort.Strings(out)
	return out
}
