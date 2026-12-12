package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/tray"
	"github.com/yutat23/usagebat/internal/webui"
)

// Rows only the settings page offers.
const (
	idTestNotification = "notify:test"
	idClearHistory     = "history:clear"
	idCheckUpdateNow   = "update-check:now"
)

// notificationSections is the Notifications panel: the two kinds of alert,
// each with the times it fires, and a way to see one.
func (a *app) notificationSections(cfg *config.Config, p i18n.Printer, f fields) []webui.Section {
	editable := cfg.EditableSettings()
	var out []webui.Section
	if a.notificationsUnavailable.Load() {
		out = append(out, webui.Section{Rows: []webui.Row{{
			Kind: webui.KindStatus, Warn: true,
			Label: p.T("notificationsUnavailable"), Detail: p.T("notificationsUnavailableDetail"),
		}}})
	}

	// A field that only matters while its switch is on is shown but locked
	// while it is off, so the switch reads as the thing to change first.
	limits := editable.Notifications.LimitThresholds
	percents := f.input("notifications.limitThresholds.percents", p.T("remainingThresholds"),
		joinInts(limits.Percents), "text", "", "", p.T("percentListDetail"))
	percents.Unit, percents.Disabled = "%", !limits.Enabled
	out = append(out, webui.Section{Title: p.T("limitAlertsTitle"), Rows: []webui.Row{
		{ID: idLimitAlerts, Label: p.T("limitAlerts"), Detail: p.T("limitAlertsDetail"),
			Kind: webui.KindToggle, Checked: limits.Enabled},
		percents,
	}})

	banked := editable.Notifications.BankedResetExpiry
	hours := f.input("notifications.bankedResetExpiry.thresholdHours", p.T("expiryThresholds"),
		joinInts(banked.ThresholdHours), "text", "", "", p.T("hoursListDetail"))
	hours.Unit, hours.Disabled = p.T("unitHoursBefore"), !banked.Enabled
	out = append(out, webui.Section{Title: p.T("bankedAlertsTitle"), Rows: []webui.Row{
		{ID: idNotifications, Label: p.T("notifications"), Detail: p.T("notificationsDetail"),
			Kind: webui.KindToggle, Checked: banked.Enabled},
		hours,
	}})

	return append(out, webui.Section{Rows: []webui.Row{{
		ID: idTestNotification, Label: p.T("testNotification"), Detail: p.T("testNotificationDetail"),
		Kind: webui.KindAction, Button: p.T("send"), Done: p.T("testNotificationSent"),
	}}})
}

// historySections is the History panel: whether usage is recorded, how
// often and for how long, and the file it goes to.
func (a *app) historySections(cfg *config.Config, p i18n.Printer, f fields) []webui.Section {
	recording := cfg.EditableSettings().History
	interval := f.number("history.intervalMinutes", p.T("historyInterval"), recording.IntervalMinutes,
		1, 1440, p.T("unitMinutes"), "")
	retention := f.number("history.retentionDays", p.T("historyRetention"), recording.RetentionDays,
		1, 3650, p.T("unitDays"), p.T("retentionDetail"))
	interval.Disabled, retention.Disabled = !recording.Enabled, !recording.Enabled
	out := []webui.Section{{Rows: []webui.Row{
		{ID: idHistory, Label: p.T("recordHistory"), Detail: p.T("historyDetail"),
			Kind: webui.KindToggle, Checked: recording.Enabled, Heavy: true},
		interval, retention,
	}}}

	if rec := a.historyRecorder(); rec != nil && rec.Path() != "" {
		size := rec.Size()
		out = append(out, webui.Section{Title: p.T("historyFile"), Rows: []webui.Row{
			{Kind: webui.KindStatus, Label: formatBytes(size), Detail: tildePath(rec.Path())},
			{ID: idClearHistory, Label: p.T("clearHistory"), Detail: p.T("clearHistoryDetail"),
				Kind: webui.KindAction, Button: p.T("delete"), Danger: true,
				Confirm: p.T("confirmClearHistory"), Done: p.T("removed"), Heavy: true, Disabled: size == 0},
		}})
	}
	return out
}

// updateRows say what the last check found, on the row that checks again.
// An update found is offered for installing instead, with its release notes
// beside it; a copy that cannot replace itself gets only the link.
func (a *app) updateRows(p i18n.Printer) []webui.Row {
	st := a.updates.Status()
	if latest := a.latest.Load(); latest != nil {
		notes := webui.Row{Label: p.T("releaseNotes"), Kind: webui.KindAction, Href: latest.URL, Button: p.T("open")}
		running, failed := a.updater.state()
		install := webui.Row{ID: idInstallUpdate, Label: p.UpdateAvailable(latest.Version),
			Detail: p.T("updateInstallDetail"), Kind: webui.KindAction, Button: p.T("updateNow"),
			Confirm: fmt.Sprintf(p.T("confirmUpdate"), latest.Version), Done: p.T("updateStarted")}
		switch err := selfUpdatable(); {
		case err != nil:
			notes.Label, notes.Detail = p.UpdateAvailable(latest.Version), p.T("updateManualDetail")
			notes.Button = p.T("download")
			return []webui.Row{notes}
		case running:
			install.Label, install.Detail, install.Disabled = p.T("updateInstalling"), p.T("updateInstallingDetail"), true
		case failed != nil:
			return []webui.Row{{Kind: webui.KindStatus, Warn: true, Label: p.T("updateFailed"),
				Detail: failed.Error()}, install, notes}
		}
		return []webui.Row{install, notes}
	}
	row := webui.Row{ID: idCheckUpdateNow, Kind: webui.KindAction, Button: p.T("checkNow"),
		Done: p.T("checked"), Disabled: st.Checking}
	switch {
	case st.Checking:
		row.Label = p.T("updateChecking")
	case st.Err != nil:
		row.Label, row.Detail, row.Warn = p.T("updateCheckFailed"), st.Err.Error(), true
	case !st.LastChecked.IsZero():
		row.Label = p.T("upToDate")
		row.Detail = fmt.Sprintf(p.T("lastChecked"), st.LastChecked.Local().Format("1/2 15:04"))
	default:
		row.Label = p.T("updateNotChecked")
	}
	return []webui.Row{row}
}

// applyDataRow handles the Alerts & data tab's own actions.
func (a *app) applyDataRow(id string) (handled bool, err error) {
	p := i18n.New(a.currentConfig().LanguageSetting())
	switch id {
	case idTestNotification:
		err := a.backend.Notify(tray.Notification{
			Title: p.T("testNotificationTitle"), Body: p.T("testNotificationBody"),
		})
		if errors.Is(err, tray.ErrNotificationsUnavailable) {
			a.notificationsUnavailable.Store(true)
			return true, errors.New(p.T("notificationsUnavailable"))
		}
		return true, err
	case idClearHistory:
		rec := a.historyRecorder()
		if rec == nil {
			return true, nil
		}
		return true, rec.Clear()
	case idCheckUpdateNow:
		if a.updates == nil || !a.updates.BeginNow(time.Now()) {
			return true, nil
		}
		a.checkForUpdate()
		if st := a.updates.Status(); st.Err != nil {
			return true, fmt.Errorf("%s: %v", p.T("updateCheckFailed"), st.Err)
		}
		return true, nil
	}
	return false, nil
}

// tildePath shortens a path under the home directory to start with ~.
func tildePath(path string) string {
	home, err := os.UserHomeDir()
	if err == nil && home != "" && strings.HasPrefix(path, home+string(filepath.Separator)) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

// formatBytes is a file size for people.
func formatBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
