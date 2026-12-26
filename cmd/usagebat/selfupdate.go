package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/selfupdate"
	"github.com/yutat23/usagebat/internal/tray"
	"github.com/yutat23/usagebat/internal/update"
	"github.com/yutat23/usagebat/internal/version"
)

// idInstallUpdate downloads, checks and installs the release the last check
// found, then restarts into it.
const idInstallUpdate = "update:install"

// installTimeout bounds a whole update, download included.
const installTimeout = 15 * time.Minute

// restartDelay gives the settings page a moment to read its answer before
// the server goes away with the app.
var restartDelay = 500 * time.Millisecond

// An update and a manual restart must never launch competing copies.
type installer struct {
	mu         sync.Mutex
	running    bool
	restarting bool
	err        error
	// install does the work. It is a field so tests can stand in for the
	// network and the file system.
	install  func(ctx context.Context, release *update.Release) error
	relaunch func() error
}

// state reports whether an update is being installed and why the last one
// failed, if it did.
func (in *installer) state() (running bool, err error) {
	in.mu.Lock()
	defer in.mu.Unlock()
	return in.running, in.err
}

// relaunchCurrent works for local builds too. Standalone executables on
// macOS have no bundle for Launch Services to open.
func relaunchCurrent() error {
	target, err := selfupdate.Current()
	if errors.Is(err, selfupdate.ErrUnsupported) {
		return launchDetached("-wait-pid", strconv.Itoa(os.Getpid()))
	}
	if err != nil {
		return err
	}
	return selfupdate.Relaunch(target, os.Getpid())
}

func (a *app) restart() error {
	a.updater.mu.Lock()
	if a.updater.running || a.updater.restarting {
		a.updater.mu.Unlock()
		return nil
	}
	a.updater.restarting = true
	a.updater.mu.Unlock()

	relaunch := a.updater.relaunch
	if relaunch == nil {
		relaunch = relaunchCurrent
	}
	if err := relaunch(); err != nil {
		a.updater.mu.Lock()
		a.updater.restarting = false
		a.updater.mu.Unlock()
		p := i18n.New(a.currentConfig().LanguageSetting())
		_ = a.backend.Notify(tray.Notification{Title: p.T("restartFailed"), Body: err.Error()})
		return err
	}
	// Leave the guard set until the tray loop has actually stopped.
	a.backend.Quit()
	return nil
}

// selfUpdatable says whether this copy can replace itself, and why not. It
// is a variable so tests can stand in for a release build.
var selfUpdatable = releaseCanUpdate

func releaseCanUpdate() error {
	if !version.Released() {
		return fmt.Errorf("%w: it was built from source without a version", selfupdate.ErrUnsupported)
	}
	_, err := selfupdate.Current()
	return err
}

// installRelease is the real update: download into a temporary directory,
// verify, swap the installed copy, and start the new one. The new one waits
// for this process to exit before it puts its icon up.
func installRelease(ctx context.Context, release *update.Release) error {
	target, err := selfupdate.Current()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "usagebat-update-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	archive, err := selfupdate.NewFetcher().Fetch(ctx, release.Version, dir)
	if err != nil {
		return err
	}
	if err := selfupdate.Install(archive, target); err != nil {
		return err
	}
	if err := selfupdate.Relaunch(target, os.Getpid()); err != nil {
		return fmt.Errorf("%w: %v", errInstalledNotRestarted, err)
	}
	return nil
}

// errInstalledNotRestarted is an update that is in place but could not be
// started; the next launch runs it.
var errInstalledNotRestarted = errors.New("the update is installed but could not be started")

// startInstall begins installing the release the last check found. It
// returns at once: the download takes longer than a click should wait, and
// the menu and the settings page show the progress.
func (a *app) startInstall() error {
	release := a.latest.Load()
	if release == nil {
		return nil
	}
	if err := selfUpdatable(); err != nil {
		return err
	}
	a.updater.mu.Lock()
	if a.updater.running || a.updater.restarting {
		a.updater.mu.Unlock()
		return nil
	}
	a.updater.running, a.updater.err = true, nil
	a.updater.mu.Unlock()
	a.redrawMenu()
	go a.finishInstall(release)
	return nil
}

func (a *app) finishInstall(release *update.Release) {
	ctx, cancel := context.WithTimeout(context.Background(), installTimeout)
	defer cancel()
	install := a.updater.install
	if install == nil {
		install = installRelease
	}
	err := install(ctx, release)
	if err == nil {
		log.Printf("updated to %s; restarting", release.Version)
		time.Sleep(restartDelay)
		a.backend.Quit()
		return
	}
	log.Printf("update to %s: %v", release.Version, err)
	a.updater.mu.Lock()
	a.updater.running, a.updater.err = false, err
	a.updater.mu.Unlock()
	a.redrawMenu()
	p := i18n.New(a.currentConfig().LanguageSetting())
	_ = a.backend.Notify(tray.Notification{Title: p.T("updateFailed"), Body: err.Error()})
}

// redrawMenu puts the menu up again with the figures already on screen, for
// a change that is not about usage.
func (a *app) redrawMenu() {
	snap := a.snap.Load()
	if snap == nil {
		return
	}
	cfg := a.currentConfig()
	p := i18n.New(cfg.LanguageSetting())
	a.backend.SetMenu(a.menu(cfg, snap, time.Now(), p))
}

// menu is the tray menu with the update offer, if there is one, above the
// app's own commands.
func (a *app) menu(cfg *config.Config, snap *model.Snapshot, now time.Time, p i18n.Printer) []tray.Item {
	items := buildMenu(cfg, snap, now, p)
	if running, _ := a.updater.state(); running {
		for i := range items {
			if items[i].ID == idRestart {
				items[i].Disabled = true
				break
			}
		}
	}
	offer, ok := a.updateItem(p)
	if !ok {
		return items
	}
	for i, item := range items {
		if item.ID == idRefresh {
			out := append([]tray.Item{}, items[:i]...)
			out = append(out, offer)
			return append(out, items[i:]...)
		}
	}
	return items
}

// updateItem is the menu's update offer: install it here when this copy
// can, open the release page when it cannot.
func (a *app) updateItem(p i18n.Printer) (tray.Item, bool) {
	latest := a.latest.Load()
	if latest == nil {
		return tray.Item{}, false
	}
	if running, _ := a.updater.state(); running {
		return tray.Item{Title: p.T("updateInstalling"), Disabled: true}, true
	}
	if selfUpdatable() != nil {
		return tray.Item{ID: idUpdatePage, Title: p.UpdateAvailable(latest.Version), Tooltip: latest.URL}, true
	}
	return tray.Item{ID: idInstallUpdate, Title: p.UpdateTo(latest.Version), Tooltip: latest.URL}, true
}

// idUpdatePage opens the release a check found, for a copy that cannot
// install it itself.
const idUpdatePage = "update:open"

// openUpdatePage opens the release notes of the release the check found.
func (a *app) openUpdatePage() error {
	if latest := a.latest.Load(); latest != nil {
		return openPath(latest.URL)
	}
	return nil
}
