package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/model"
)

func switcherFixture(t *testing.T) (string, *config.Codex) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("CODEX_HOME", "")
	home := filepath.Join(dir, ".codex")
	writeRollout(t, home, "2026-10-10", "rollout-test.jsonl", tokenCount(time.Now().Format(time.RFC3339), jsonBucket(66, 300, time.Now().Add(time.Hour).Unix()), ""))
	path := filepath.Join(dir, ".codex-switcher", "accounts.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	return path, &config.Codex{Enabled: true, Switcher: true, Profiles: []config.Profile{{Path: "~/.codex"}}, Path: os.Args[0]}
}

func writeSwitcher(t *testing.T, path, active string) {
	t.Helper()
	s := fmt.Sprintf(`{"version":1,"active_account_id":%q,"accounts":[{"id":"one","auth_mode":"chat_g_p_t","email":"one@example.org","auth_data":{"token":"secret"}},{"id":"two","auth_mode":"chat_g_p_t","email":"two@example.org"}]}`, active)
	if err := os.WriteFile(path, []byte(s), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSwitcherIsolation(t *testing.T) {
	path, cfg := switcherFixture(t)
	writeSwitcher(t, path, "one")
	cfg.Switcher = false
	normal := Providers(cfg)
	if len(normal) != 1 || normal[0].ActivityDir() == "" {
		t.Fatal("unexpected opt-in")
	}
	cfg.Switcher = true
	ps := Providers(cfg)
	if len(ps) != 2 || ps[0].ID() == ps[1].ID() || ps[0].ID() == normal[0].ID() {
		t.Fatal("source collision")
	}
	now := time.Now()
	calls := 0
	for _, p := range ps {
		if p.ActivityDir() != "" {
			t.Fatal("shared activity assigned to an account")
		}
		p.live = func(context.Context, string, string) (*rateLimits, error) {
			calls++
			return &rateLimits{Primary: &bucket{UsedPercent: 22, WindowMinutes: 300}}, nil
		}
	}
	read := func() string {
		t.Helper()
		var active string
		for _, p := range ps {
			st := p.Collect(now)
			raw, _ := json.Marshal(st)
			if strings.Contains(string(raw), "example.org") || strings.Contains(string(raw), "secret") || len(st.Tokens) > 0 {
				t.Fatal("shared data leaked")
			}
			if st.Switcher == "active" && st.Windows[model.Window5h].UsedPercent == 22 {
				active = p.ID()
			} else if st.Switcher != "inactive" || len(st.Windows) > 0 || !st.UpdatedAt.IsZero() {
				t.Fatalf("unexpected reading: %+v", st)
			}
		}
		return active
	}
	first := read()
	writeSwitcher(t, path, "two")
	second := read()
	if first == second || calls != 2 {
		t.Fatal(first, second, calls)
	}
	cfg.SwitcherLabels = map[string]string{second: "Home"}
	for _, p := range Providers(cfg) {
		if p.ID() == second && p.label != "Home" {
			t.Fatal("lost label")
		}
	}
	for _, p := range ps {
		if p.ID() != second {
			continue
		}
		p.live = func(context.Context, string, string) (*rateLimits, error) {
			writeSwitcher(t, path, "one")
			return &rateLimits{Primary: &bucket{UsedPercent: 12, WindowMinutes: 300}}, nil
		}
		if st := p.Collect(now); st.Err == "" || len(st.Windows) > 0 {
			t.Fatal("accepted switch in progress")
		}
		writeSwitcher(t, path, "two")
		p.live = nil
		if st := p.Collect(now); st.Err == "" || len(st.Windows) > 0 {
			t.Fatal("used shared rollout fallback")
		}
	}
}

func TestSwitcherHomeAlias(t *testing.T) {
	path, cfg := switcherFixture(t)
	writeSwitcher(t, path, "one")
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(ProfileHome(cfg.Profiles[0]), alias); err != nil {
		t.Skip(err)
	}
	cfg.Profiles = append([]config.Profile{{Path: alias}}, cfg.Profiles...)
	ps := Providers(cfg)
	if len(ps) != 2 || ps[0].store != path || ps[1].store != path {
		t.Fatal("shared home was counted twice or used the wrong store")
	}
}

func TestSwitcherInvalidStore(t *testing.T) {
	path, cfg := switcherFixture(t)
	for _, s := range []string{"", `{"version":1,"accounts":[]}`, `{"version":1,"accounts":[{"id":"a"},{"id":"a"}]}`, `{"version":1,"active_account_id":"one","masked_account_ids":["one"],"accounts":[{"id":"one","auth_mode":"chat_g_p_t"}]}`, `{"version":1,"active_account_id":"one","accounts":[{"id":"one","auth_mode":"chat_g_p_t","email":"x"},{"id":"two","auth_mode":"chat_g_p_t","email":"X"}]}`} {
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		for _, p := range Providers(cfg) {
			if st := p.Collect(time.Now()); st.Err == "" || len(st.Windows) > 0 {
				t.Fatal("unsafe fallback")
			}
		}
	}
}

func TestVerifySwitcherIdentity(t *testing.T) {
	for _, email := range []string{"one@example.org", "two@example.org", ""} {
		var buf bytes.Buffer
		dec := json.NewDecoder(strings.NewReader(fmt.Sprintf(`{"id":3,"result":{"account":{"type":"chatgpt","email":%q}}}`, email)))
		ok := verifyAccount(json.NewEncoder(&buf), dec, 3, emailKey("ONE@example.org"))
		if ok != (email == "one@example.org") || strings.Contains(buf.String(), "example.org") || !strings.Contains(buf.String(), `"refreshToken":false`) {
			t.Fatal("unexpected account/read")
		}
	}
}
