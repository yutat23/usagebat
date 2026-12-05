package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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

// dataSections is the Alerts & data tab: notifications, the local history and
// the update check.
func (a *app) dataSections(cfg *config.Config, p i18n.Printer, f fields) []webui.Section {
	editable := cfg.EditableSettings()
	// A field that only matters while its switch is on is shown but locked
	// while it is off, so the switch reads as the thing to change first.
	locked := func(row webui.Row, on bool) webui.Row {
		row.Disabled = !on
		return row
	}

	notifications := webui.Section{Title: p.T("notificationSettings")}
	if a.notificationsUnavailable.Load() {
		notifications.Rows = append(notifications.Rows, webui.Row{
			Kind: webui.KindStatus, Warn: true,
			Label: p.T("notificationsUnavailable"), Detail: p.T("notificationsUnavailableDetail"),
		})
	}
	banked := editable.Notifications.BankedResetExpiry
	limits := editable.Notifications.LimitThresholds
	notifications.Rows = append(notifications.Rows,
		webui.Row{ID: idNotifications, Label: p.T("notifications"), Detail: p.T("notificationsDetail"),
			Kind: webui.KindToggle, Checked: banked.Enabled},
		locked(f.input("notifications.bankedResetExpiry.thresholdHours", p.T("expiryThresholds"),
			joinInts(banked.ThresholdHours), "text", "", "", p.T("hoursListDetail")), banked.Enabled),
		webui.Row{ID: idLimitAlerts, Label: p.T("limitAlerts"), Detail: p.T("limitAlertsDetail"),
			Kind: webui.KindToggle, Checked: limits.Enabled},
		locked(f.input("notifications.limitThresholds.percents", p.T("remainingThresholds"),
			joinInts(limits.Percents), "text", "", "", p.T("percentListDetail")), limits.Enabled),
		webui.Row{ID: idTestNotification, Label: p.T("testNotification"), Kind: webui.KindAction,
			Done: p.T("testNotificationSent")},
	)

	recording := editable.History
	history := webui.Section{Title: p.T("historySettings")}
	history.Rows = append(history.Rows,
		webui.Row{ID: idHistory, Label: p.T("recordHistory"), Detail: p.T("historyDetail"),
			Kind: webui.KindToggle, Checked: recording.Enabled, Heavy: true},
		locked(f.input("history.intervalMinutes", p.T("historyInterval"), strconv.Itoa(recording.IntervalMinutes),
			"number", "1", "1440", p.T("minutesDetail")), recording.Enabled),
		locked(f.input("history.retentionDays", p.T("historyRetention"), strconv.Itoa(recording.RetentionDays),
			"number", "1", "3650", p.T("daysDetail")), recording.Enabled),
	)
	if a.recorder != nil && a.recorder.Path() != "" {
		size := a.recorder.Size()
		history.Rows = append(history.Rows,
			webui.Row{Kind: webui.KindStatus, Label: p.T("historyFile"),
				Detail: tildePath(a.recorder.Path()) + " · " + formatBytes(size)},
			webui.Row{ID: idClearHistory, Label: p.T("clearHistory"), Kind: webui.KindAction,
				Confirm: p.T("confirmClearHistory"), Done: p.T("removed"), Heavy: true, Disabled: size == 0},
		)
	}

	check := editable.UpdateCheck
	updates := webui.Section{Title: p.T("updateSettings")}
	updates.Rows = append(updates.Rows,
		webui.Row{ID: idUpdateCheck, Label: p.T("checkForUpdates"), Detail: p.T("updateDetail"),
			Kind: webui.KindToggle, Checked: check.Enabled},
		locked(f.input("updateCheck.intervalHours", p.T("updateInterval"), strconv.Itoa(check.IntervalHours),
			"number", "1", "168", p.T("hoursDetail")), check.Enabled),
	)
	if check.Enabled && a.updates != nil {
		updates.Rows = append(updates.Rows, a.updateStatus(p)...)
	}
	return []webui.Section{notifications, history, updates}
}

// updateStatus says what the last check found, and offers another.
func (a *app) updateStatus(p i18n.Printer) []webui.Row {
	var rows []webui.Row
	st := a.updates.Status()
	switch latest := a.latest.Load(); {
	case latest != nil:
		rows = append(rows, webui.Row{
			Label: p.UpdateAvailable(latest.Version), Kind: webui.KindAction, Href: latest.URL,
		})
	case st.Checking:
		rows = append(rows, webui.Row{Kind: webui.KindStatus, Label: p.T("updateChecking")})
	case st.Err != nil:
		rows = append(rows, webui.Row{Kind: webui.KindStatus, Warn: true,
			Label: p.T("updateCheckFailed"), Detail: st.Err.Error()})
	case !st.LastChecked.IsZero():
		rows = append(rows, webui.Row{Kind: webui.KindStatus, Label: p.T("upToDate"),
			Detail: fmt.Sprintf(p.T("lastChecked"), st.LastChecked.Local().Format("1/2 15:04"))})
	default:
		rows = append(rows, webui.Row{Kind: webui.KindStatus, Label: p.T("updateNotChecked")})
	}
	return append(rows, webui.Row{
		ID: idCheckUpdateNow, Label: p.T("checkNow"), Kind: webui.KindAction,
		Done: p.T("checked"), Disabled: st.Checking,
	})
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
		if a.recorder == nil {
			return true, nil
		}
		return true, a.recorder.Clear()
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
