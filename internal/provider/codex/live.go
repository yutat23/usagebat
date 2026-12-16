package codex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/hiddenprocess"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/version"
)

// liveRateLimits asks Codex's own app server for the same account snapshot the
// CLI uses for /status. Rollout files are intentionally only a fallback: the
// newest file can belong to a session that stopped before a limit reset.
func liveRateLimits(ctx context.Context, bin, home string) (*rateLimits, error) {
	return readLive(ctx, bin, home, nil)
}

func readLive(ctx context.Context, bin, home string, expected *[32]byte) (*rateLimits, error) {
	cmd := exec.CommandContext(ctx, bin, "app-server", "--stdio")
	hiddenprocess.Configure(cmd)
	cmd.Dir = os.TempDir()
	cmd.Env = withEnv(os.Environ(), "CODEX_HOME", home)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	// exec copies stderr on a goroutine of its own that only stops at Wait, so
	// the buffer needs a lock of its own.
	var stderr lockedBuffer
	cmd.Stderr = &stderr
	// A grandchild still holding stderr open must not keep Wait from
	// returning.
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}
	defer stop()
	// failed explains an error with what the server printed. The process is
	// stopped first: until Wait returns, what it wrote just before exiting
	// may still be in the pipe rather than in the buffer.
	failed := func(err error) error {
		stop()
		return appServerError(err, stderr.String())
	}

	enc := json.NewEncoder(stdin)
	dec := json.NewDecoder(bufio.NewReader(stdout))
	if err := enc.Encode(map[string]any{
		"id": 1, "method": "initialize",
		"params": map[string]any{
			"clientInfo": map[string]string{
				"name": "usagebat", "title": "usagebat", "version": version.String(),
			},
			"capabilities": map[string]any{},
		},
	}); err != nil {
		return nil, err
	}
	if _, err := waitResponse(dec, 1); err != nil {
		return nil, failed(err)
	}
	if err := enc.Encode(map[string]any{"method": "initialized", "params": map[string]any{}}); err != nil {
		return nil, err
	}
	if expected != nil && !verifyAccount(enc, dec, 3, *expected) {
		return nil, errors.New(switcherUnverified)
	}
	if err := enc.Encode(map[string]any{
		"id": 2, "method": "account/rateLimits/read", "params": nil,
	}); err != nil {
		return nil, err
	}
	result, err := waitResponse(dec, 2)
	if err != nil {
		return nil, failed(err)
	}
	if expected != nil && !verifyAccount(enc, dec, 4, *expected) {
		return nil, errors.New(switcherUnverified)
	}
	return parseLiveRateLimits(result)
}

// Bind both identity checks to the app-server process serving the reading.
// Never request proactive token refresh or send an identity over RPC.
func verifyAccount(enc *json.Encoder, dec *json.Decoder, id int, expected [32]byte) bool {
	if enc.Encode(map[string]any{"method": "account/read", "id": id, "params": map[string]bool{"refreshToken": false}}) != nil {
		return false
	}
	result, err := waitResponse(dec, id)
	var info struct{ Account struct{ Type, Email string } }
	return err == nil && json.Unmarshal(result, &info) == nil && info.Account.Type == "chatgpt" && strings.TrimSpace(info.Account.Email) != "" && emailKey(info.Account.Email) == expected
}

// lockedBuffer is a bytes.Buffer that tolerates being read while the writer
// goroutine is still appending to it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type rpcMessage struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func waitResponse(dec *json.Decoder, want int) (json.RawMessage, error) {
	for {
		var msg rpcMessage
		if err := dec.Decode(&msg); err != nil {
			if errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("Codex app server closed before response %d", want)
			}
			return nil, err
		}
		if strings.TrimSpace(string(msg.ID)) != fmt.Sprint(want) {
			continue
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("Codex app server: %s (%d)", msg.Error.Message, msg.Error.Code)
		}
		if len(msg.Result) == 0 || string(msg.Result) == "null" {
			return nil, fmt.Errorf("Codex app server returned no result")
		}
		return msg.Result, nil
	}
}

type liveWindow struct {
	UsedPercent       float64 `json:"usedPercent"`
	WindowDurationMin int     `json:"windowDurationMins"`
	ResetsAt          *int64  `json:"resetsAt"`
}

type liveSnapshot struct {
	LimitID   string      `json:"limitId"`
	PlanType  string      `json:"planType"`
	Primary   *liveWindow `json:"primary"`
	Secondary *liveWindow `json:"secondary"`
}

type liveResetCredit struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	GrantedAt int64  `json:"grantedAt"`
	ExpiresAt *int64 `json:"expiresAt"`
	Title     string `json:"title"`
}

type liveResetCredits struct {
	AvailableCount int               `json:"availableCount"`
	Credits        []liveResetCredit `json:"credits"`
}

func parseLiveRateLimits(data []byte) (*rateLimits, error) {
	var response struct {
		RateLimits          *liveSnapshot            `json:"rateLimits"`
		RateLimitsByLimitID map[string]*liveSnapshot `json:"rateLimitsByLimitId"`
		RateLimitResets     *liveResetCredits        `json:"rateLimitResetCredits"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, fmt.Errorf("parsing Codex rate limits: %w", err)
	}
	snapshot := response.RateLimits
	if byID := response.RateLimitsByLimitID["codex"]; byID != nil {
		snapshot = byID
	}
	if snapshot == nil {
		return nil, fmt.Errorf("Codex returned no account rate limits")
	}
	convert := func(w *liveWindow) *bucket {
		if w == nil {
			return nil
		}
		return &bucket{
			UsedPercent: w.UsedPercent, WindowMinutes: w.WindowDurationMin, ResetsAt: w.ResetsAt,
		}
	}
	rl := &rateLimits{
		LimitID: snapshot.LimitID, PlanType: snapshot.PlanType,
		Primary: convert(snapshot.Primary), Secondary: convert(snapshot.Secondary),
	}
	if response.RateLimitResets != nil {
		resets := &model.RateLimitResetCredits{AvailableCount: response.RateLimitResets.AvailableCount}
		for _, credit := range response.RateLimitResets.Credits {
			item := model.RateLimitResetCredit{
				ID: credit.ID, Status: credit.Status, Title: credit.Title,
			}
			if credit.GrantedAt > 0 {
				item.GrantedAt = time.Unix(credit.GrantedAt, 0)
			}
			if credit.ExpiresAt != nil && *credit.ExpiresAt > 0 {
				item.ExpiresAt = time.Unix(*credit.ExpiresAt, 0)
			}
			resets.Credits = append(resets.Credits, item)
		}
		rl.RateLimitResets = resets
	}
	return rl, nil
}

func appServerError(err error, stderr string) error {
	if detail := strings.TrimSpace(stderr); detail != "" {
		// Stderr can contain several warning lines; the first one is enough for
		// diagnostics and keeps the tray menu readable.
		if i := strings.IndexByte(detail, '\n'); i >= 0 {
			detail = detail[:i]
		}
		return fmt.Errorf("%w: %s", err, detail)
	}
	return err
}

func withEnv(env []string, key, value string) []string {
	prefix := strings.ToUpper(key) + "="
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if strings.HasPrefix(strings.ToUpper(entry), prefix) {
			continue
		}
		out = append(out, entry)
	}
	return append(out, key+"="+value)
}

// resolveBinary also checks common GUI-invisible locations because tray apps
// usually inherit a smaller PATH than an interactive terminal.
func resolveBinary(configured string) (string, error) {
	if configured != "" {
		if strings.ContainsAny(configured, `/\\`) {
			if isExecutable(configured) {
				return configured, nil
			}
			return "", fmt.Errorf("%s is not executable", configured)
		}
		if p, err := exec.LookPath(configured); err == nil {
			return p, nil
		}
	}
	if p, err := exec.LookPath("codex"); err == nil {
		return p, nil
	}
	for _, candidate := range wellKnownPaths() {
		if isExecutable(candidate) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("codex CLI not found; set sources.codex.path")
}

// Available reports whether the Codex CLI needed for live account readings is
// installed. Old rollout files alone do not make an uninstalled service appear
// in the tray.
func Available(cfg *config.Codex) bool {
	_, err := resolveBinary(cfg.Path)
	return err == nil
}

func wellKnownPaths() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	if runtime.GOOS == "windows" {
		return []string{
			filepath.Join(home, ".local", "bin", "codex.exe"),
			filepath.Join(home, "AppData", "Roaming", "npm", "codex.cmd"),
			filepath.Join(home, "AppData", "Local", "Programs", "codex", "codex.exe"),
		}
	}
	return []string{
		filepath.Join(home, ".local", "bin", "codex"),
		"/opt/homebrew/bin/codex",
		"/usr/local/bin/codex",
	}
}

func isExecutable(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	return runtime.GOOS == "windows" || fi.Mode()&0o111 != 0
}

func liveTimeout(seconds int) time.Duration {
	if seconds <= 0 {
		seconds = 15
	}
	return time.Duration(seconds) * time.Second
}
