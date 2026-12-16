package codex

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/model"
)

// The Switcher store also holds credentials. Only decode the metadata needed
// to match an account. Never forward the file, its contents or parser errors.
type switcherStore struct {
	Version  int      `json:"version"`
	Active   string   `json:"active_account_id"`
	Masked   []string `json:"masked_account_ids"`
	Accounts []struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Mode  string `json:"auth_mode"`
	} `json:"accounts"`
}

type switcherAccount struct {
	source    string
	emailHash [32]byte
	active    bool
}

const switcherUnavailable = "Check Codex Switcher accounts and restart usagebat"
const switcherUnverified = "Could not verify the active Codex Switcher account"

// SwitcherHome returns the standard path even if a profile uses a directory
// alias or different casing. Always locate the store relative to the user.
func SwitcherHome(home string) string {
	user, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	standard := filepath.Join(user, ".codex")
	if home == standard {
		return standard
	}
	a, errA := os.Stat(home)
	b, errB := os.Stat(standard)
	if errA == nil && errB == nil && os.SameFile(a, b) {
		return standard
	}
	return ""
}

func emailKey(email string) [32]byte {
	return sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
}

func switcherAccounts(path string) ([]switcherAccount, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New(switcherUnavailable)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New(switcherUnavailable)
	}
	defer f.Close()
	const maxSize = 8 << 20
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSize {
		return nil, errors.New(switcherUnavailable)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	defer clear(data)
	var store switcherStore
	if err != nil || len(data) > maxSize || json.Unmarshal(data, &store) != nil || store.Version != 1 {
		return nil, errors.New(switcherUnavailable)
	}
	masked := map[string]bool{}
	for _, id := range store.Masked {
		masked[id] = true
	}
	ids := map[string]bool{}
	counts := map[[32]byte]int{}
	for _, a := range store.Accounts {
		if a.ID == "" || ids[a.ID] {
			return nil, errors.New(switcherUnavailable)
		}
		ids[a.ID] = true
		counts[emailKey(a.Email)]++
	}
	if !ids[store.Active] {
		return nil, errors.New(switcherUnavailable)
	}
	var out []switcherAccount
	for _, a := range store.Accounts {
		if masked[a.ID] || a.Mode != "chat_g_p_t" {
			continue
		}
		sum := sha256.Sum256([]byte(a.ID))
		key := emailKey(a.Email)
		// account/read cannot distinguish workspaces sharing one email.
		if strings.TrimSpace(a.Email) == "" || counts[key] != 1 {
			key = [32]byte{}
		}
		out = append(out, switcherAccount{source: fmt.Sprintf("codex:sw-%x", sum[:12]), emailHash: key, active: store.Active == a.ID})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].source < out[j].source })
	return out, nil
}

func switcherProviders(home string, cfg *config.Codex) []*Provider {
	path := filepath.Join(filepath.Dir(home), ".codex-switcher", "accounts.json")
	accounts, err := switcherAccounts(path)
	if err != nil || len(accounts) == 0 {
		return []*Provider{{label: "Codex Switcher", hint: switcherUnavailable}}
	}
	var out []*Provider
	for i, account := range accounts {
		short := fmt.Sprintf("%02d", i+1)
		if i < 9 {
			short = fmt.Sprintf("C%d", i+1)
		}
		label := cfg.SwitcherLabels[account.source]
		if label == "" {
			label = fmt.Sprintf("Codex %d", i+1)
		}
		p := &Provider{home: home, path: cfg.Path, timeoutSeconds: cfg.TimeoutSeconds, label: label,
			short: short, switcher: &account, store: path}
		p.live = func(ctx context.Context, bin, home string) (*rateLimits, error) {
			return readLive(ctx, bin, home, &account.emailHash)
		}
		out = append(out, p)
	}
	return out
}

// Re-read the selection on each side of the same app-server session. A
// switch in flight or an unrecognised identity must leave a gap in history.
func (p *Provider) selected() (bool, error) {
	accounts, err := switcherAccounts(p.store)
	if err == nil {
		for _, a := range accounts {
			if a.source == p.ID() && a.emailHash == p.switcher.emailHash && a.emailHash != ([32]byte{}) {
				return a.active, nil
			}
		}
	}
	return false, errors.New(switcherUnverified)
}

func (p *Provider) collectSwitcher(now time.Time) model.SourceStatus {
	st := model.SourceStatus{ID: p.ID(), Name: p.label, Short: p.short}
	active, err := p.selected()
	if err != nil {
		st.Err = switcherUnverified
		return st
	}
	if !active {
		st.Switcher = "inactive"
		return st
	}
	live := p.collect(now)
	if ok, err := p.selected(); err != nil || !ok || live.Err != "" {
		st.Err = switcherUnverified
		return st
	}
	live.Switcher = "active"
	return live
}
