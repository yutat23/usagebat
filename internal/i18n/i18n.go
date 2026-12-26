// Package i18n contains usagebat's small, typed English/Japanese message
// catalog. Configuration keys and diagnostic strings intentionally stay in
// English; this package is for user-facing tray and notification text.
package i18n

import (
	"fmt"
	"strings"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/model"
)

const (
	Auto = "auto"
	EN   = "en"
	JA   = "ja"
)

type Printer struct{ lang string }

func New(setting string) Printer {
	lang := setting
	if lang == "" || lang == Auto {
		lang = systemLanguage()
	}
	if lang != JA {
		lang = EN
	}
	return Printer{lang: lang}
}

func (p Printer) Language() string { return p.lang }
func (p Printer) Japanese() bool   { return p.lang == JA }

var messages = map[string][2]string{
	"switcherTitle":           {"Codex Switcher", "Codex Switcher"},
	"switcherMode":            {"Separate accounts in ~/.codex", "~/.codex のアカウントを分ける"},
	"switcherDetail":          {"Read the selected account only. Match Switcher metadata with Codex locally. Shared session logs are excluded. Restart after adding or removing accounts.", "Switcherの登録情報とCodexのログイン先を端末内で照合し、選択中の残量だけを取得します。共有ログは集計しません。登録の追加・削除後はusagebatを再起動してください。"},
	"switcherOn":              {"Separate", "分ける"},
	"switcherOff":             {"By directory", "フォルダ単位"},
	"switcher.active":         {"In use", "使用中"},
	"switcher.inactive":       {"Inactive", "未選択"},
	"switcherAlias":           {"Display name in usagebat only", "usagebatでの表示名"},
	"switcherHome":            {"Names are set in the Codex Switcher section.", "表示名はCodex Switcher欄で設定します。"},
	"iconStyle":               {"Design", "デザイン"},
	"menuBarDesign":           {"macOS menu bar", "macOSのメニューバー"},
	"trayDesign":              {"Windows system tray", "Windowsのシステムトレイ"},
	"design.pixel":            {"Classic Pixel", "クラシック"},
	"design.minimal":          {"Minimal", "ミニマル"},
	"design.compact":          {"Compact", "コンパクト"},
	"design.blocks":           {"Blocks", "ブロック"},
	"design.side":             {"Side label", "横ラベル"},
	"design.vertical":         {"Upright", "縦型電池"},
	"design.ring":             {"Ring", "リング"},
	"design.columns":          {"Columns", "縦型電池"},
	"design.lcd":              {"Retro LCD", "レトロ液晶"},
	"popupAndDashboard":       {"Quick view and dashboard", "クイック表示とダッシュボード"},
	"modeBoth":                {"Battery + %", "バッテリー + %"},
	"modeBattery":             {"Battery only", "バッテリーのみ"},
	"modePercent":             {"% only", "%のみ"},
	"launchAtStartup":         {"Launch at startup", "OS起動時に自動起動"},
	"refreshNow":              {"Refresh now", "今すぐ更新"},
	"viewOnGitHub":            {"View on GitHub…", "GitHubで見る…"},
	"quotaBack":               {"Quota is available again (%.1f%% left).", "利用枠の回復を確認しました。残量 %.1f%%"},
	"quotaSoon":               {"At the recent pace, this limit may be reached at %s.", "直近のペースでは%sごろに上限に達する見込みです。"},
	"quotaSpike":              {"Consumption over the last ~15 minutes was %.1f× the preceding rate.", "直近約15分の消費ペースは、その前の約%.1f倍です。"},
	"quotaPace":               {"%.1f%% left this week. An even pace would be %.1f points per active day.", "週間残量 %.1f%%。稼働日あたりの目安は %.1f ポイントです。"},
	"popup":                   {"Quick view", "クイック表示"},
	"popupFocus":              {"Focus on one", "1件を詳しく表示"},
	"popupCompare":            {"Compare all", "全件を並べて表示"},
	"popupLayoutHint":         {"Compare quota bars and reset times for all accounts in one list.", "全件表示では、各アカウントの残量バーとリセット日時を一覧で確認できます。"},
	"dashboard":               {"Dashboard…", "ダッシュボード…"},
	"widget":                  {"Floating widget", "フローティングウィジェット"},
	"theme":                   {"Theme", "テーマ"},
	"settings":                {"Settings…", "設定…"},
	"settingsTitle":           {"usagebat", "usagebat"},
	"checkForUpdates":         {"Check for updates", "更新を確認する"},
	"upToDate":                {"Up to date", "最新です"},
	"chartRemaining":          {"Headroom over time", "残量の推移"},
	"chartTokens":             {"Token usage", "トークン消費量"},
	"chartActivity":           {"When you use it", "時間帯別の使用傾向"},
	"chartActivityUnit":       {"% of the limit used that hour", "その時間に減った残量%"},
	"chartsHistoryOff":        {"Charts need usage history, which is turned off. Turn it on under History.", "グラフには使用履歴が必要ですが、記録がオフです。「履歴」でオンにしてください。"},
	"chartsNoSeries":          {"Nothing has been recorded for the chosen periods yet.", "選んだ期間の記録はまだありません。"},
	"chartActivityHelp":       {"How much of the limit was used in each hour of the week, in local time, added up over the range — so a busy hour can pass 100%. Darker is more, on one scale shared by every service. Outlined cells are hours nothing was recorded for.", "曜日・時間帯（ローカル時刻）ごとに、表示範囲内で消費した制限の割合を合計したものです。そのため100%を超えることがあります。色が濃いほど多く、全サービス共通の尺度です。枠だけのマスは記録のない時間帯です。"},
	"chartRange":              {"Range", "表示範囲"},
	"statusNow":               {"Right now", "現在の残量"},
	"readingFrom":             {"Reading from %s", "%s時点の値"},
	"percentLeft":             {"%s left", "残り%s"},
	"summaryRemaining":        {"Now %.0f%% left; lowest %.0f%% at %s.", "現在の残り%.0f%%、最低は%.0f%%（%s）。"},
	"summaryTokens":           {"%s tokens in total; most in one interval %s at %s.", "合計%sトークン、最多は%s（%s）。"},
	"summaryHeat":             {"Heaviest use on %s around %d:00.", "最も使っているのは%s %d時台です。"},
	"chartsPending":           {"Charts appear once usagebat has collected a few hours of history.", "数時間ぶん記録するとグラフが表示されます。"},
	"recordHistory":           {"Record usage history on this machine", "使用履歴をこの端末に記録する"},
	"historyDetail":           {"Kept locally and pruned automatically; nothing is uploaded.", "ローカルにのみ保存し、古いものは自動削除します。外部送信はありません。"},
	"updateDetail":            {"Reads a release number from GitHub. Nothing about you is sent.", "GitHubからリリース番号のみ取得します。利用者の情報は送信しません。"},
	"chartNoData":             {"No data", "データなし"},
	"restart":                 {"Restart", "再起動"},
	"restartFailed":           {"Could not restart usagebat", "usagebatを再起動できませんでした"},
	"quit":                    {"Quit", "終了"},
	"language":                {"Language / 言語", "言語 / Language"},
	"systemDefault":           {"System default", "システム設定"},
	"english":                 {"English", "English"},
	"japanese":                {"日本語", "日本語"},
	"notifications":           {"Codex banked reset expiry alerts", "Codexのbanked reset期限切れ通知"},
	"limitAlerts":             {"Warn when a limit runs low", "残量が少なくなったら通知"},
	"weekly":                  {"Weekly", "週間"},
	"monthly":                 {"Monthly", "月間"},
	"noData":                  {"usagebat: no data", "usagebat：データなし"},
	"latestSession":           {"latest session", "最新セッション"},
	"input":                   {"in", "入力"},
	"output":                  {"out", "出力"},
	"cache":                   {"cache", "キャッシュ"},
	"weighted":                {"weighted", "加重"},
	"resetTitle":              {"Codex reset expires soon", "Codexのリセット期限が近づいています"},
	"save":                    {"Save", "保存"},
	"windowsLayout":           {"Limits to show", "表示する制限"},
	"layoutStack":             {"Up to three", "最大3件"},
	"layoutSingle":            {"Lowest remaining", "残量が最も少ない1件"},
	"stackHint":               {"With multiple limits, the icon shows gauges only. Hover over it for percentages.", "複数件のときはゲージだけを表示します。アイコンにマウスを合わせると残量の数値を確認できます。"},
	"refreshInterval":         {"Refresh interval", "更新間隔"},
	"notificationSettings":    {"Notifications", "通知"},
	"expiryThresholds":        {"Expiry warning times", "期限切れの通知タイミング"},
	"hoursListDetail":         {"Separated by commas (1–8760)", "カンマ区切り（1〜8760）"},
	"remainingThresholds":     {"Low-limit thresholds", "残量の通知しきい値"},
	"percentListDetail":       {"Remaining percentages, separated by commas (1–100)", "残量%をカンマ区切りで（1〜100）"},
	"historySettings":         {"History", "履歴"},
	"historyInterval":         {"Recording interval", "記録間隔"},
	"historyRetention":        {"Retention period", "保存期間"},
	"updateSettings":          {"Updates", "更新確認"},
	"updateInterval":          {"Check interval", "確認間隔"},
	"codexAccounts":           {"Codex accounts", "Codexアカウント"},
	"codexAccount":            {"Codex account", "Codexアカウント"},
	"claudeAccounts":          {"Claude Code accounts", "Claude Codeアカウント"},
	"claudeAccount":           {"Claude Code account", "Claude Codeアカウント"},
	"profilePath":             {"Profile directory", "プロファイルディレクトリ"},
	"profilePathDetail":       {"“auto” uses the standard CODEX_HOME", "「auto」は標準のCODEX_HOMEを使用"},
	"claudeProfilePathDetail": {"“auto” uses CLAUDE_CONFIG_DIR or ~/.claude", "「auto」はCLAUDE_CONFIG_DIRまたは~/.claudeを使用"},
	"profileLabel":            {"Display name", "表示名"},
	"profileLabelDetail":      {"Optional name shown in menus and charts", "メニューとグラフに表示する任意の名前"},
	"profileLabelPlaceholder": {"e.g. Work", "例: 仕事"},
	"profileShort":            {"Icon abbreviation", "アイコンの略称"},
	"profileShortDetail":      {"Optional, up to two characters", "任意、2文字まで"},
	"profileShortPlaceholder": {"e.g. W", "例: W"},
	"addAccount":              {"Add an account", "アカウントを追加"},
	"lightColors":             {"Light mode colors", "ライトモードの配色"},
	"darkColors":              {"Dark mode colors", "ダークモードの配色"},
	"colorGood":               {"Normal", "正常"},
	"colorWarn":               {"Warning", "警告"},
	"colorCritical":           {"Critical", "危険"},
	"colorUnknown":            {"Unknown", "不明"},
	"colorClaude":             {"Claude Code", "Claude Code"},
	"colorCodex":              {"Codex", "Codex"},
	"colorCursor":             {"Cursor", "Cursor"},
	"colorAntigravity":        {"Antigravity (Gemini)", "Antigravity（Gemini）"},
	"colorPeriod":             {"Period label", "期間ラベル"},
	"colorTextOnFill":         {"Text on fill", "塗りつぶし上の文字"},
	"colorThresholds":         {"Color thresholds", "配色のしきい値"},
	"warnBelow":               {"Warning below", "警告にする残量"},
	"criticalBelow":           {"Critical below", "危険にする残量"},
	"overview":                {"Overview", "概要"},
	"settingsNavigation":      {"Settings sections", "設定カテゴリ"},
	"saved":                   {"Saved", "保存しました"},
	"saveFailed":              {"Could not save", "保存できませんでした"},
	"sessionEnded": {"The settings page lost its connection to usagebat. Open it again from the menu (Settings…).",
		"usagebatとの接続が切れました。メニューの「設定…」から開き直してください。"},
	"refreshTimedOut": {"The refresh is taking longer than 30 seconds; it keeps running in the background.",
		"更新が30秒以内に終わりませんでした。バックグラウンドで続けています。"},
	"refreshed":                      {"Refreshed", "更新しました"},
	"opened":                         {"Opened", "開きました"},
	"fetching":                       {"Fetching…", "取得中…"},
	"moved":                          {"Moved", "移動しました"},
	"collectService":                 {"Read usage", "使用量を取得する"},
	"showInIcon":                     {"Show in the icon", "アイコンに表示する"},
	"periodsAuto":                    {"Automatic", "自動"},
	"periodsAutoNow":                 {"Now the shortest, %s", "いまは最短の%s"},
	"periodsManual":                  {"Choose", "手動で選ぶ"},
	"serviceNotFound":                {"Not found on this machine", "この端末では見つかりません"},
	"serviceNotFound.claude-code":    {"Install Claude Code and sign in with `claude`.", "Claude Codeをインストールし、`claude` でサインインしてください。"},
	"serviceNotFound.codex":          {"Install the Codex CLI and sign in with `codex login`.", "Codex CLIをインストールし、`codex login` でサインインしてください。"},
	"serviceNotFound.cursor":         {"Sign in with `agent login`, or set sources.cursor.apiKey in the config file.", "`agent login` でサインインするか、設定ファイルの sources.cursor.apiKey を設定してください。"},
	"serviceNotFound.antigravity":    {"Start Antigravity and sign in.", "Antigravityを起動してサインインしてください。"},
	"windowsLayoutDetail":            {"Single and multiple limits have separate designs.", "1件と複数件でデザインを別々に保存します。"},
	"refreshSettings":                {"Refreshing", "使用量の更新"},
	"lastRefreshed":                  {"Last refreshed at %s", "最終更新 %s"},
	"appSettings":                    {"App", "アプリ"},
	"added":                          {"Added", "追加しました"},
	"removed":                        {"Removed", "削除しました"},
	"add":                            {"Add", "追加"},
	"addDetected":                    {"Add %s (found on this machine)", "%s を追加（この端末で検出）"},
	"addByPath":                      {"Directory", "ディレクトリ"},
	"addByPathDetail":                {"The account's configuration directory", "アカウントの設定ディレクトリ"},
	"examplePlaceholder":             {"e.g. %s", "例: %s"},
	"confirmRemoveAccount":           {"Stop tracking %s? Nothing is deleted from disk.", "%s の追跡をやめますか？ディスク上のファイルは削除しません。"},
	"accountReading":                 {"Reading normally", "正常に取得できています"},
	"accountNoReading":               {"No reading yet — it appears after the next refresh", "まだ値がありません。次の更新で表示されます"},
	"serviceFound":                   {"Found on this machine", "この端末で見つかりました"},
	"cliPath":                        {"CLI path", "CLIのパス"},
	"cliPathDetail":                  {"Leave empty to find it on PATH", "空欄ならPATHから自動で探します"},
	"autoDetect":                     {"Detect automatically", "自動検出"},
	"timeout":                        {"Timeout", "タイムアウト"},
	"problem.duplicateProfile":       {"That directory is already an account", "そのディレクトリはすでに登録されています"},
	"problem.pathMissing":            {"There is no directory at that path", "そのパスにディレクトリがありません"},
	"problem.noSessions":             {"Codex has never been used with this directory (no sessions folder)", "このディレクトリではCodexが使われていません（sessionsフォルダがありません）"},
	"notificationsDetail":            {"Warns before an earned Codex reset expires unused", "獲得したCodexのリセットが未使用のまま期限切れになる前に通知します"},
	"limitAlertsDetail":              {"Watches the limits the icon draws", "アイコンに表示中の制限を監視します"},
	"testNotification":               {"Send a test notification", "テスト通知を送る"},
	"testNotificationSent":           {"Sent — check that it appeared", "送信しました。表示されたか確認してください"},
	"testNotificationTitle":          {"usagebat test notification", "usagebatのテスト通知"},
	"testNotificationBody":           {"Notifications from usagebat will look like this.", "usagebatからの通知はこのように表示されます。"},
	"notificationsUnavailable":       {"This copy of usagebat cannot show notifications", "このusagebatは通知を表示できません"},
	"notificationsUnavailableDetail": {"macOS only delivers notifications to the app bundle; start usagebat.app instead of the bare binary.", "macOSはアプリバンドルにのみ通知を届けます。バイナリ単体ではなくusagebat.appから起動してください。"},
	"historyFile":                    {"History file", "履歴ファイル"},
	"clearHistory":                   {"Delete recorded history", "記録した履歴を削除"},
	"confirmClearHistory":            {"Delete all recorded history? The charts start over.", "記録した履歴をすべて削除しますか？グラフは最初からになります。"},
	"updateChecking":                 {"Checking…", "確認中…"},
	"updateCheckFailed":              {"Could not check for updates", "更新を確認できませんでした"},
	"lastChecked":                    {"Last checked %s", "最終確認 %s"},
	"updateNotChecked":               {"Not checked yet", "まだ確認していません"},
	"checkNow":                       {"Check now", "今すぐ確認"},
	"checked":                        {"Checked", "確認しました"},
	"updateNow":                      {"Update now…", "今すぐアップデート…"},
	"updateInstallDetail":            {"Downloads the release from GitHub, checks its signature, replaces this copy and restarts usagebat.", "GitHubからリリースをダウンロードし、署名を確認してから入れ替え、usagebatを再起動します。"},
	"confirmUpdate":                  {"Install usagebat %s and restart?", "usagebat %s をインストールして再起動しますか？"},
	"updateStarted":                  {"Updating…", "アップデート中…"},
	"updateInstalling":               {"Installing the update…", "アップデートをインストール中…"},
	"updateInstallingDetail":         {"usagebat restarts by itself when it is done.", "完了するとusagebatが自動で再起動します。"},
	"updateFailed":                   {"The update could not be installed", "アップデートをインストールできませんでした"},
	"updateManualDetail":             {"This copy was not installed from a release, so it cannot update itself.", "このusagebatはリリース版からインストールされていないため、自動ではアップデートできません。"},
	"releaseNotes":                   {"Release notes", "リリースノート"},
	"iconPreview":                    {"Icon preview", "アイコンのプレビュー"},
	"iconSample":                     {"Icon preview with sample values", "アイコンのプレビュー（サンプル値）"},
	"resetColors":                    {"Restore the default colours", "既定の配色に戻す"},
	"confirmResetColors":             {"Restore the default %s?", "%sを既定に戻しますか？"},
	"reset":                          {"Restored", "戻しました"},
	"textContrast":                   {"Contrast of the figures on each fill", "塗りつぶし上の数字のコントラスト"},
	"textContrastLow":                {"below 3:1 is hard to read", "3:1未満は読みにくくなります"},
	"warnBelowDetail":                {"A gauge below this turns to the warning colour (1–100)", "残量がこれを下回ると警告色（1〜100）"},
	"criticalBelowDetail":            {"Below this it turns critical; lower than the warning (1–100)", "これを下回ると危険色。警告より小さく（1〜100）"},
	"chartTokensHelp":                {"Tokens used between one recorded sample and the next, counting input, output and cache reads and writes. Services that do not report tokens (such as Antigravity) have no chart here.", "記録と記録の間に使ったトークン数で、入力・出力・キャッシュの読み書きを含みます。トークン数を報告しないサービス（Antigravityなど）はここに表示されません。"},
	"iconSize":                       {"Menu bar icon size", "メニューバーのアイコンの大きさ"},
	"iconSizeSmall":                  {"Small", "小"},
	"iconSizeStandard":               {"Standard", "標準"},
	"iconSizeLarge":                  {"Large", "大"},
	"iconSizeLarger":                 {"Larger", "特大"},
	"cursorAPIKeySet":                {"An API key is set in the config file", "APIキーは設定ファイルで設定済みです"},
	"cursorAPIKeyUnset":              {"No API key — the agent login credential is used", "APIキーなし（agent loginの認証を使用）"},
	"cursorAPIKeyDetail":             {"Only needed where `agent login` cannot be used, such as a CLI inside WSL. Set sources.cursor.apiKey in the config file; it is never entered or shown here.", "WSL内のCLIなど `agent login` の認証を使えない場合だけ必要です。設定ファイルの sources.cursor.apiKey に記入してください（この画面では入力も表示もしません）。"},
	"problem.required":               {"Enter at least one value", "値を1つ以上入力してください"},
	"problem.color":                  {"Enter a color as #RRGGBB", "色は #RRGGBB の形式で入力してください"},
	"problem.layout":                 {"Unsupported icon layout or design", "このアイコンでは使えない配置またはデザインです"},
	"problem.pathEmpty":              {"The profile directory cannot be empty", "プロファイルディレクトリは空にできません"},
	"problem.abbreviation":           {"Use at most two characters", "2文字以内で入力してください"},
	"problem.lastProfile":            {"At least one account is required", "アカウントは1つ以上必要です"},
	"problem.lastSource":             {"The icon needs at least one service", "アイコンには1つ以上のサービスが必要です"},
	"problem.lastWindow":             {"At least one period has to stay selected", "期間は1つ以上選んでおく必要があります"},
	"problem.lastCollector":          {"At least one service has to stay enabled", "サービスは1つ以上有効にしておく必要があります"},

	// The settings page's sidebar and panels.
	"overviewSubtitle":            {"Where each account stands, and how it got there", "各アカウントの残量と、これまでの推移"},
	"navServices":                 {"Services", "サービス"},
	"navSettings":                 {"Settings", "設定"},
	"navIcon":                     {"Icon", "アイコン"},
	"navIconSubtitle":             {"Icon design, quick view and service order", "アイコンとクイック表示の設定、サービスの並び順"},
	"navNotifications":            {"Notifications", "通知"},
	"navNotificationsSubtitle":    {"When usagebat warns you", "usagebatが知らせるタイミング"},
	"navHistory":                  {"History", "履歴"},
	"navHistorySubtitle":          {"The usage record the charts are drawn from", "グラフのもとになる使用量の記録"},
	"navAppearance":               {"Appearance", "外観"},
	"navAppearanceSubtitle":       {"Colours of the icon and charts", "アイコンとグラフの配色"},
	"navGeneral":                  {"General", "一般"},
	"navGeneralSubtitle":          {"Language, startup, refreshing and updates", "言語・起動・更新間隔・アップデート"},
	"serviceSubtitle.claude-code": {"Read from the Claude Code CLI's /usage", "Claude Code CLIの /usage から取得します"},
	"serviceSubtitle.codex":       {"Read from the Codex CLI and its session logs", "Codex CLIとセッションログから取得します"},
	"serviceSubtitle.cursor":      {"Read from your Cursor account", "Cursorのアカウントから取得します"},
	"serviceSubtitle.antigravity": {"Read from the running Antigravity app", "起動中のAntigravityから取得します"},
	"healthOff":                   {"Off", "オフ"},
	"healthError":                 {"The last reading failed", "前回の取得に失敗しました"},
	"healthOK":                    {"Working", "正常"},
	"collectServiceDetail":        {"Off stops reading it entirely: no icon bar, alerts or history", "オフにすると取得自体を止めます（アイコン・通知・履歴の対象外）"},
	"serviceOffDetail":            {"Not being read. Turn it on below to use it.", "現在は取得していません。下のスイッチで有効にできます。"},
	"inTheIcon":                   {"In the icon", "アイコンでの表示"},
	"periods":                     {"Periods", "表示する期間"},
	"periodsShown":                {"Shown", "表示中"},
	"detected":                    {"Found on this machine", "この端末で検出"},
	"detectedDetail":              {"Click one to add it", "クリックで追加します"},
	"remove":                      {"Remove…", "削除…"},
	"moveEarlier":                 {"Move %s earlier", "%sを前へ"},
	"moveLater":                   {"Move %s later", "%sを後ろへ"},
	"connection":                  {"Connection", "接続"},
	"iconShows":                   {"Shows", "表示内容"},
	"serviceOrder":                {"Service order", "サービスの並び順"},
	"serviceOrderNote":            {"The icon, the menu and the overview all follow this order.", "アイコン・メニュー・概要のすべてがこの順に並びます。"},
	"orderShown":                  {"In the icon", "アイコンに表示中"},
	"orderHidden":                 {"Not in the icon", "アイコンには非表示"},
	"lightTheme":                  {"Light", "ライト"},
	"darkTheme":                   {"Dark", "ダーク"},
	"resetShort":                  {"Restore defaults", "既定に戻す"},
	"limitAlertsTitle":            {"Low limits", "残量の通知"},
	"bankedAlertsTitle":           {"Codex banked resets", "Codexのbanked reset"},
	"testNotificationDetail":      {"Check that notifications reach you", "通知が届くか確認できます"},
	"send":                        {"Send", "送信"},
	"retentionDetail":             {"Older samples are deleted; the charts reach back this far at most.", "これより古い記録は削除され、グラフもここまでしか遡れません。"},
	"clearHistoryDetail":          {"The charts start over", "グラフは最初からになります"},
	"delete":                      {"Delete…", "削除…"},
	"download":                    {"Download", "ダウンロード"},
	"advanced":                    {"Config file", "設定ファイル"},
	"configFile":                  {"Every setting, including the ones not on this page", "このページにない項目も含む、すべての設定"},
	"open":                        {"Open", "開く"},
	"refreshButton":               {"Refresh", "更新"},
	"nothingCollected":            {"No service is being read yet.", "まだ取得しているサービスがありません。"},
	"chartEnlarge":                {"Enlarge %s", "%sを拡大"},
	"close":                       {"Close", "閉じる"},
	"chartPeriods":                {"Periods", "期間"},
	"rangeDetail":                 {"%d–%d", "%d〜%d"},
	"unitSeconds":                 {"sec", "秒"},
	"unitMinutes":                 {"min", "分"},
	"unitHours":                   {"hours", "時間"},
	"unitHoursBefore":             {"hours before", "時間前"},
	"unitDays":                    {"days", "日"},
}

func (p Printer) T(key string) string {
	pair, ok := messages[key]
	if !ok {
		return key
	}
	if p.Japanese() {
		return pair[1]
	}
	return pair[0]
}

func (p Printer) WindowTitle(w model.Window) string {
	switch w {
	case model.Window5h:
		return "5h"
	case model.WindowWeekly:
		return p.T("weekly")
	case model.WindowMonthly:
		return p.T("monthly")
	}
	return string(w)
}

// FormatWindowReset keeps a weekly deadline unambiguous even on the day
// before a reset, when showing just the clock would hide a date change.
func (p Printer) FormatWindowReset(w model.Window, at, now time.Time) string {
	if w != model.WindowWeekly {
		return p.FormatReset(at, now)
	}
	if at.IsZero() {
		if p.Japanese() {
			return "リセット時刻不明"
		}
		return "Reset time unknown"
	}
	local := at.Local()
	minutes := int((at.Sub(now) + time.Minute - 1) / time.Minute)
	if p.Japanese() {
		weekday := japaneseDays[local.Weekday()]
		when := fmt.Sprintf("%d/%d（%s）%s", local.Month(), local.Day(), weekday, local.Format("15:04"))
		if !at.After(now) {
			return when + " 経過・更新待ち"
		}
		return when + " にリセット · あと" + p.countdown(minutes)
	}
	when := local.Format("Mon, Jan 2 15:04")
	if !at.After(now) {
		return when + " · awaiting update"
	}
	return "resets " + when + " · in " + p.countdown(minutes)
}

func (p Printer) countdown(minutes int) string {
	hours := minutes / 60
	if p.Japanese() {
		switch {
		case hours >= 24:
			return fmt.Sprintf("%d日%d時間", hours/24, hours%24)
		case hours > 0:
			return fmt.Sprintf("%d時間%02d分", hours, minutes%60)
		default:
			return fmt.Sprintf("%d分", minutes)
		}
	}
	switch {
	case hours >= 24:
		return fmt.Sprintf("%dd%dh", hours/24, hours%24)
	case hours > 0:
		return fmt.Sprintf("%dh%02dm", hours, minutes%60)
	default:
		return fmt.Sprintf("%dm", minutes)
	}
}

func (p Printer) FormatReset(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := t.Sub(now)
	local := t.Local()
	if d < 0 {
		if p.Japanese() {
			return "まもなくリセット"
		}
		return "resetting now"
	}
	if d >= 7*24*time.Hour {
		if p.Japanese() {
			return fmt.Sprintf("%d月%d日 %sにリセット", local.Month(), local.Day(), local.Format("15:04"))
		}
		return "resets " + local.Format("Jan 2 15:04")
	}
	when := local.Format("15:04")
	if d >= 24*time.Hour {
		when = local.Format("Mon 15:04")
		if p.Japanese() {
			when = japaneseWeekday(local)
		}
	}
	left := p.countdown(int(d / time.Minute))
	if p.Japanese() {
		return fmt.Sprintf("あと%sでリセット（%s）", left, when)
	}
	return fmt.Sprintf("resets in %s (%s)", left, when)
}

var japaneseDays = [...]string{"日", "月", "火", "水", "木", "金", "土"}

func japaneseWeekday(t time.Time) string {
	return fmt.Sprintf("%s %s", japaneseDays[t.Weekday()], t.Format("15:04"))
}

func (p Printer) BankedResets(count int, expires time.Time, now time.Time) string {
	if !p.Japanese() {
		label := "reset"
		if count != 1 {
			label = "resets"
		}
		line := fmt.Sprintf("Banked %s  %d available", label, count)
		if !expires.IsZero() {
			line += " · expires " + p.relativeExpiry(expires, now)
		}
		return line
	}
	line := fmt.Sprintf("Banked reset  %d回利用可能", count)
	if !expires.IsZero() {
		line += " · " + p.relativeExpiry(expires, now) + "に期限切れ"
	}
	return line
}

func (p Printer) relativeExpiry(expires, now time.Time) string {
	d := expires.Sub(now)
	if d <= 0 {
		if p.Japanese() {
			return "期限切れ"
		}
		return "now"
	}
	if d < 48*time.Hour {
		h := int(d.Hours())
		if p.Japanese() {
			return fmt.Sprintf("あと%d時間", h)
		}
		return fmt.Sprintf("in %dh", h)
	}
	days := int(d.Hours() / 24)
	if p.Japanese() {
		return fmt.Sprintf("あと%d日", days)
	}
	return fmt.Sprintf("in %dd", days)
}

func (p Printer) ResetNotification(count int, expires, now time.Time) (string, string) {
	remaining := p.relativeExpiry(expires, now)
	when := expires.Local()
	if p.Japanese() {
		body := fmt.Sprintf("banked reset %d回分が%sで期限切れになります\n期限：%d月%d日 %s",
			count, remaining, when.Month(), when.Day(), when.Format("15:04"))
		return p.T("resetTitle"), body
	}
	unit, verb := "reset", "expires"
	if count != 1 {
		unit, verb = "resets", "expire"
	}
	body := fmt.Sprintf("%d banked %s %s %s\nExpires %s", count, unit, verb, remaining,
		when.Format("Jan 2 at 15:04"))
	return p.T("resetTitle"), body
}

// LimitAlertDetail explains which limits are watched and at what marks.
func (p Printer) LimitAlertDetail(percents []int) string {
	marks := make([]string, 0, len(percents))
	for _, percent := range percents {
		marks = append(marks, fmt.Sprintf("%d%%", percent))
	}
	joined := strings.Join(marks, ", ")
	if p.Japanese() {
		return fmt.Sprintf("アイコンに表示している枠のみ。残り %s で通知します。", joined)
	}
	return fmt.Sprintf("Only the limits shown in the icon, at %s left.", joined)
}

// LimitWarning announces that a limit is running low.
func (p Printer) LimitWarning(name string, w model.Window, remaining float64) (string, string) {
	window := p.WindowTitle(w)
	if p.Japanese() {
		return fmt.Sprintf("%s の残りが少なくなっています", name),
			fmt.Sprintf("%s枠の残りは %.0f%% です", window, remaining)
	}
	return fmt.Sprintf("%s is running low", name),
		fmt.Sprintf("%.0f%% left on the %s limit", remaining, window)
}

// Weekdays are the heatmap's row labels, Sunday first.
func (p Printer) Weekdays() [7]string {
	if p.Japanese() {
		return [7]string{"日", "月", "火", "水", "木", "金", "土"}
	}
	return [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
}

// ChartWhen is the timestamp on a chart readout, matching the axis labels.
func (p Printer) ChartWhen(t time.Time) string {
	return t.Format("1/2 15:04")
}

// ChartRemainingHover is the pointer readout on the headroom chart.
func (p Printer) ChartRemainingHover(t time.Time, remaining float64) string {
	if p.Japanese() {
		return fmt.Sprintf("%s · 残り%.0f%%", p.ChartWhen(t), remaining)
	}
	return fmt.Sprintf("%s · %.0f%% left", p.ChartWhen(t), remaining)
}

// ChartTokensHover is the pointer readout on the token-usage chart.
func (p Printer) ChartTokensHover(t time.Time, tokens string) string {
	return p.ChartWhen(t) + " · " + tokens
}

// ChartHeatHover reads out the formatted percentage, or an empty cell.
func (p Printer) ChartHeatHover(weekday string, hour int, percent string, observed bool) string {
	if !observed {
		if p.Japanese() {
			return fmt.Sprintf("%s %d時 · 記録なし", weekday, hour)
		}
		return fmt.Sprintf("%s %02d:00 · not recorded", weekday, hour)
	}
	if p.Japanese() {
		if percent == "" {
			return fmt.Sprintf("%s %d時 · なし", weekday, hour)
		}
		return fmt.Sprintf("%s %d時 · %s消費", weekday, hour, percent)
	}
	if percent == "" {
		return fmt.Sprintf("%s %02d:00 · none", weekday, hour)
	}
	return fmt.Sprintf("%s %02d:00 · %s used", weekday, hour, percent)
}

// Days names a number of days.
func (p Printer) Days(n int) string {
	if p.Japanese() {
		return fmt.Sprintf("%d日", n)
	}
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}

// UpdateAvailable says a newer release exists.
func (p Printer) UpdateAvailable(version string) string {
	if p.Japanese() {
		return fmt.Sprintf("バージョン %s があります", version)
	}
	return fmt.Sprintf("Version %s available", version)
}

// UpdateTo labels the menu item that installs a newer release.
func (p Printer) UpdateTo(version string) string {
	if p.Japanese() {
		return fmt.Sprintf("usagebat %s にアップデート…", version)
	}
	return fmt.Sprintf("Update to usagebat %s…", version)
}

func (p Printer) TranslateNote(note string) string {
	if !p.Japanese() {
		return note
	}
	replacements := []struct{ from, to string }{
		{"latest session", p.T("latestSession")},
		{"reported by Claude usage cache", "Claude使用量キャッシュから取得"},
		{"/usage (last good reading)", "/usage（前回の取得値）"},
		{"reported by /usage", "/usageから取得"},
		{"no figures reported", "取得値なし"},
		{"no figures: usage cache ", "取得値なし: 使用量キャッシュ "},
		{"no figures: /usage ", "取得値なし: /usage "},
		{"live via Codex", "Codexから取得"},
		{"rollout fallback", "ログから取得"},
		{"live via Cursor", "Cursorから取得"},
		{"live via Antigravity CLI", "Antigravity CLIから取得"},
		{"Cursor (last good reading)", "Cursor（前回の取得値）"},
		{"on-demand off", "従量課金 オフ"},
		{"on-demand ", "従量課金 "},
		{"plan: ", "プラン: "},
		{"unlimited credits", "クレジット無制限"},
	}
	for _, replacement := range replacements {
		note = strings.ReplaceAll(note, replacement.from, replacement.to)
	}
	return note
}

// Explain says why the settings page refused a change, in the reader's
// language. Errors that are not a config.Problem are internal and keep their
// English text.
func (p Printer) Explain(err error) string {
	if err == nil {
		return ""
	}
	pr, ok := config.AsProblem(err)
	if !ok {
		return err.Error()
	}
	ja := p.Japanese()
	switch pr.Code {
	case config.ProblemRange:
		if ja {
			return fmt.Sprintf("%v〜%vの範囲で入力してください", pr.Args...)
		}
		return fmt.Sprintf("Enter a value from %v to %v", pr.Args...)
	case config.ProblemThresholdOrder:
		if ja {
			return fmt.Sprintf("危険のしきい値（%v）は警告のしきい値（%v）より小さくしてください", pr.Args[1], pr.Args[0])
		}
		return fmt.Sprintf("The critical threshold (%v) has to be below the warning threshold (%v)", pr.Args[1], pr.Args[0])
	}
	if text := p.T("problem." + pr.Code); text != "problem."+pr.Code {
		return text
	}
	return err.Error()
}
