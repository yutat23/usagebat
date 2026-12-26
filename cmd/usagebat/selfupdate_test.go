package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/tray"
	"github.com/yutat23/usagebat/internal/update"
	"github.com/yutat23/usagebat/internal/webui"
)

// releaseBuild makes the app under test one that can install updates.
func releaseBuild(t *testing.T, err error) {
	t.Helper()
	previous, delay := selfUpdatable, restartDelay
	selfUpdatable = func() error { return err }
	restartDelay = 0
	t.Cleanup(func() { selfUpdatable, restartDelay = previous, delay })
}

func menuIDs(items []tray.Item) []string {
	var ids []string
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
}

func TestRestartAboveQuit(t *testing.T) {
	a := &app{cfg: config.Default()}
	for lang, title := range map[string]string{"ja": "再起動", "en": "Restart"} {
		menu := a.menu(a.cfg, &model.Snapshot{}, time.Now(), i18n.New(lang))
		restart := menu[len(menu)-2]
		if restart.ID != idRestart || restart.Title != title || restart.Disabled || menu[len(menu)-1].ID != idQuit {
			t.Fatalf("%s menu tail: %+v", lang, menu[len(menu)-2:])
		}
	}
}

func TestRestartWaitsForLaunchAndExcludesUpdates(t *testing.T) {
	releaseBuild(t, nil)
	backend := &stubBackend{}
	a := &app{cfg: config.Default(), backend: backend}
	a.latest.Store(&update.Release{Version: "9.9.9"})
	started, proceed := make(chan struct{}), make(chan struct{})
	a.updater.relaunch = func() error {
		close(started)
		<-proceed
		return nil
	}
	a.updater.install = func(context.Context, *update.Release) error {
		t.Error("started an update during restart")
		return errors.New("unexpected update")
	}
	done := make(chan struct{})
	go func() {
		a.onClick(idRestart)
		close(done)
	}()
	<-started
	a.onClick(idRestart)
	a.onClick(idInstallUpdate)
	if running, _ := a.updater.state(); running || backend.quitCount() != 0 {
		t.Error("update or quit while starting the new copy")
	}
	close(proceed)
	<-done
	a.onClick(idRestart)
	if got := backend.quitCount(); got != 1 {
		t.Fatalf("quit count = %d, want 1", got)
	}
}

func TestRestartFailureKeepsAppRunningAndAllowsRetry(t *testing.T) {
	backend := &stubBackend{}
	a := &app{cfg: config.Default(), backend: backend}
	failed := errors.New("cannot launch")
	a.updater.relaunch = func() error { return failed }
	if err := a.perform(idRestart); !errors.Is(err, failed) || backend.quitCount() != 0 {
		t.Fatalf("failed restart: err = %v, quits = %d", err, backend.quitCount())
	}
	a.updater.relaunch = func() error { return nil }
	if err := a.perform(idRestart); err != nil || backend.quitCount() != 1 {
		t.Fatalf("retry: err = %v, quits = %d", err, backend.quitCount())
	}
}

func TestUpdateOfferSitsAboveTheAppCommands(t *testing.T) {
	releaseBuild(t, nil)
	a := &app{cfg: config.Default()}
	snap := &model.Snapshot{UpdatedAt: time.Now()}
	p := i18n.New("en")

	if ids := menuIDs(a.menu(a.cfg, snap, time.Now(), p)); contains(ids, idInstallUpdate) {
		t.Fatalf("offered an update nobody found: %v", ids)
	}

	a.latest.Store(&update.Release{Version: "9.9.9", URL: "https://example.invalid/v9.9.9"})
	items := a.menu(a.cfg, snap, time.Now(), p)
	for i, item := range items {
		if item.ID != idInstallUpdate {
			continue
		}
		if i+1 >= len(items) || items[i+1].ID != idRefresh {
			t.Fatalf("the update offer is not just above Refresh: %v", menuIDs(items))
		}
		if item.Title != "Update to usagebat 9.9.9…" {
			t.Fatalf("title = %q", item.Title)
		}
		return
	}
	t.Fatalf("no update offer in %v", menuIDs(items))
}

func TestACopyThatCannotUpdateLinksToTheRelease(t *testing.T) {
	releaseBuild(t, errors.New("built from source"))
	a := &app{cfg: config.Default(), updates: update.New()}
	a.latest.Store(&update.Release{Version: "9.9.9", URL: "https://example.invalid/v9.9.9"})
	ids := menuIDs(a.menu(a.cfg, &model.Snapshot{}, time.Now(), i18n.New("en")))
	if contains(ids, idInstallUpdate) || !contains(ids, idUpdatePage) {
		t.Fatalf("menu = %v, want a link instead of an install", ids)
	}
	rows := a.updateRows(i18n.New("en"))
	if len(rows) != 1 || rows[0].Href == "" || rows[0].ID == idInstallUpdate {
		t.Fatalf("settings rows = %+v, want only the link", rows)
	}
	if err := a.perform(idInstallUpdate); err == nil {
		t.Fatal("started an install this copy cannot do")
	}
}

func TestAnUpdateInstallsOnceThenRestarts(t *testing.T) {
	releaseBuild(t, nil)
	backend := &stubBackend{}
	a := &app{cfg: config.Default(), backend: backend, updates: update.New()}
	a.snap.Store(&model.Snapshot{UpdatedAt: time.Now()})
	a.latest.Store(&update.Release{Version: "9.9.9", URL: "https://example.invalid/v9.9.9"})
	proceed, calls := make(chan error), make(chan string, 4)
	a.updater.install = func(ctx context.Context, release *update.Release) error {
		calls <- release.Version
		return <-proceed
	}

	if err := a.perform(idInstallUpdate); err != nil {
		t.Fatal(err)
	}
	<-calls
	// A second click while the first is under way does nothing.
	if err := a.perform(idInstallUpdate); err != nil {
		t.Fatal(err)
	}
	if item, _ := a.updateItem(i18n.New("en")); !item.Disabled || item.ID != "" {
		t.Fatalf("menu item while installing = %+v, want it disabled", item)
	}
	if rows := a.updateRows(i18n.New("en")); !rows[0].Disabled {
		t.Fatalf("settings row while installing = %+v, want it disabled", rows[0])
	}
	a.updater.relaunch = func() error {
		t.Fatal("manual restart during installation")
		return nil
	}
	menu := a.menu(a.cfg, a.snap.Load(), time.Now(), i18n.New("en"))
	if item := menu[len(menu)-2]; item.ID != idRestart || !item.Disabled {
		t.Fatalf("restart while installing = %+v, want it disabled", item)
	}
	a.onClick(idRestart)

	proceed <- nil
	waitFor(t, func() bool { return backend.quitCount() == 1 })
	if len(calls) != 0 {
		t.Fatalf("installed %d more times", len(calls))
	}
}

func TestAFailedUpdateSaysWhyAndKeepsRunning(t *testing.T) {
	releaseBuild(t, nil)
	backend := &stubBackend{}
	a := &app{cfg: config.Default(), backend: backend, updates: update.New()}
	a.latest.Store(&update.Release{Version: "9.9.9", URL: "https://example.invalid/v9.9.9"})
	a.updater.install = func(context.Context, *update.Release) error {
		return errors.New("the release signature does not match")
	}
	if err := a.perform(idInstallUpdate); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { running, err := a.updater.state(); return !running && err != nil })
	if backend.quitCount() != 0 {
		t.Fatal("quit after a failed update")
	}
	rows := a.updateRows(i18n.New("en"))
	if rows[0].Kind != webui.KindStatus || !rows[0].Warn || rows[1].ID != idInstallUpdate || rows[1].Disabled {
		t.Fatalf("rows = %+v, want the failure and a way to try again", rows)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func waitFor(t *testing.T, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
