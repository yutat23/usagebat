package codex

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/yutat23/usagebat/internal/config"
)

// ProfileHome is the absolute directory a profile reads, or "" when it
// cannot be worked out.
func ProfileHome(profile config.Profile) string {
	dir := profile.Path
	if dir == "" || dir == "auto" {
		def, err := defaultHome()
		if err != nil {
			return ""
		}
		dir = def
	}
	abs, err := filepath.Abs(expandHome(dir))
	if err != nil {
		return ""
	}
	return abs
}

// ProfileID is the source id a profile's readings carry, or "" when the
// directory holds no sessions and so produces none.
func ProfileID(profile config.Profile) string {
	home := ProfileHome(profile)
	if home == "" || !hasSessions(home) {
		return ""
	}
	return (&Provider{home: home}).ID()
}

// HasSessions reports whether a directory is a Codex home that has been used.
func HasSessions(dir string) bool { return hasSessions(expandHome(dir)) }

// Candidates lists the Codex homes in the user's home directory that have
// been used: the standard one and any ~/.codex-* beside it. They are offered,
// never adopted, because each is a separate account.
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
		if !e.IsDir() || (name != ".codex" && !strings.HasPrefix(name, ".codex-")) {
			continue
		}
		if hasSessions(filepath.Join(home, name)) {
			out = append(out, "~/"+name)
		}
	}
	sort.Strings(out)
	return out
}
