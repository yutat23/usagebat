# usagebat

[English](README.md) | [日本語](README.ja.md)

<img src="assets/usagebat.png" width="160" alt="usagebat pixel-art battery bat icon">

usagebat keeps the remaining Claude Code, Codex, Cursor, and Antigravity (Gemini) limits visible as a small pixel-art battery in the macOS menu bar or Windows system tray.

It shows remaining capacity, not usage: `100%` is full, and the battery drains as you work.

## Screenshots

### macOS

<img src="assets/screenshot_macos.png" width="904" alt="usagebat showing separate Claude Code and Codex limits in the macOS menu bar">

### Windows

<img src="assets/screenshot_windows.png" width="532" alt="usagebat showing a remaining limit in the Windows system tray">

### Battery designs

Choose a design in **Settings → Icon**. The gallery shows the designs available for your OS and the number of limits on display. Preview your limits on both light and dark backgrounds. The quick view and dashboard have a separate theme.

- **macOS** shows labelled gauges across the menu bar. Compact saves space. Side label puts the service and period beside an upright battery.
- **Windows** defaults to **Up to three**. Pick a ring or upright battery for one limit, or try rows of blocks or columns of batteries for two or three. Windows remembers the two designs separately. Multiple gauges omit numbers, with exact values in the tooltip and tray menu. Choose **Lowest remaining** to always use the single design.

See sample settings in Japanese for [macOS](assets/icon-macos-ja.png), [one Windows limit](assets/icon-windows-single-ja.png) or [multiple Windows limits](assets/icon-windows-stack-ja.png).

## Features

- Shows real 5-hour, weekly, or monthly limits when the service provides them
- Keeps services in separate cells, with independent period settings and icon visibility
- Detects installed CLIs automatically
- Shows reset times and token details in the tray menu
- Offers battery with percentage, battery-only, and percentage-only styles
- Changes from green to yellow below 50%, then red below 20%
- Adapts label and battery colors to light and dark system bars
- Can launch automatically when you sign in
- Supports multiple Claude Code and Codex profiles without mixing their limits
- Shows available Codex banked resets and their earliest known expiry
- Notifies once at 7 days and 24 hours before a banked reset expires
- Follows the OS language or can be fixed to English or Japanese

## Planning a session in 0.11.0

Left-click the battery for a quick view. Weekly reset dates, weekdays, local times and countdowns appear beside each account. A missing deadline stays unknown. Choose an account, pin the floating widget or open the dashboard.

On macOS and Windows, Quick view and the pinned widget open in usagebat’s own windows. Move or resize the widget and it remembers its position and size. On Windows, Quick view opens near the tray. Click outside it or press Esc to dismiss it. If WebView2 cannot start, usagebat opens the view in your default browser without pinning it.

See [Quick view](assets/quick-view-windows-ja.png) and the [pinned widget](assets/widget-windows-ja.png) on Windows with sample accounts in Japanese.

A tick on each five-hour and weekly bar shows how much would remain at an even pace. Green past the tick is extra headroom. Stripes show how far consumption is ahead. Click the bar to see usage and its projection. Click again, click outside or press Escape to close. The dashboard also shows the chart in **Reports**.

**Since start** uses the average through the latest reading, counting back five or 168 hours from reset regardless of working days. **Recent** uses observations over 20–35 minutes in this period. The dashed projection stops at 100% or reset.

- Under **Settings → Icon → Quick view** or dashboard **Preferences**, choose **Focus on one** (default) or **Compare all**. In the comparison list, click an account name to expand forecast details and recovery alerts.
- Pick a duration to check every reported limit. Recent estimates require at least three distinct readings spanning 20–35 minutes in one reset period and a measurable drop. Old history still works in charts. The battery continues to show service readings.
- Choose working days, Classic Pixel, Minimal, Compact or Retro LCD under **Preferences**. The bat reacts to refreshes, resets, clicks and the calendar independently of your balance.
- **Resets** can send a one-time notification once a new window has positive quota. Optional alerts cover projected depletion within 30 minutes, a ten-point weekly pacing gap and spikes in consumption. OS notification permission is required.
- **Work** records account-wide readings when a task starts and ends, including concurrent activity. Up to 200 tasks persist in `work.json` beside the config. Clear them separately in Work.
- **Activity** scans the last seven days of local Codex and Claude Code logs on request. Group token counts by project, session, agent, model, speed/tier or hour. Unreported metadata stays unknown.
- **Reports** replays up to 30 days, shows nearby activity after a scan and compares the last two seven-day periods. Review observed lows before reconsidering a plan. Gaps and prices are excluded.
- Export a computer's account IDs, windows, timestamps and balances to JSON. Import the file on another computer and select the matching account to fill gaps for this tab only. No recorded data is overwritten.

## Download

Download the ZIP for your computer from [GitHub Releases](https://github.com/yutat23/usagebat/releases/latest).

| Platform | Release file |
|---|---|
| macOS, Apple Silicon or Intel | `usagebat_0.11.0_macOS_universal.zip` |
| Windows on an Intel or AMD processor | `usagebat_0.11.0_windows_amd64.zip` |
| Windows on ARM | `usagebat_0.11.0_windows_arm64.zip` |

Most Windows computers need the `amd64` build. Use `arm64` only for a Windows on ARM device.

At least one supported CLI must be installed and signed in:

- [Claude Code](https://code.claude.com/docs),
- [OpenAI Codex](https://developers.openai.com/codex/cli),
- [Cursor CLI](https://cursor.com/cli) (`agent login`), or
- [Antigravity CLI](https://antigravity.google/docs/getting-started?tab=cli) (`agy`)

### macOS

1. Unzip the download.
2. Move `usagebat.app` to `/Applications`.
3. Open it. usagebat has no Dock icon; look for its battery in the menu bar.

The v0.11.0 build is not notarized. If macOS blocks the first launch, Control-click the app, choose **Open**, then confirm. Move the app before enabling automatic startup so the saved path stays valid.

### Windows

1. Unzip the download to a permanent folder.
2. Run `usagebat.exe`.
3. Look for its battery in the system tray. It may initially be inside the hidden-icons menu.

The v0.11.0 executable is not code-signed, so Microsoft Defender SmartScreen may show a warning. Choose **More info** and **Run anyway** only if you downloaded it from this repository's release page.

## Using the tray menu

Right-click the battery on either platform. Control-click also works on macOS. The menu lets you:

- inspect every reported limit and its reset time;
- refresh immediately;
- open **Settings…** for an overview of every service and the usage charts, and to choose the icon style, language, service order, and which services and periods the icon draws;
- enable **Launch at startup**;
- enable banked-reset expiration notifications; and
- see the running version and open the project on GitHub.

Choose **Restart** just above **Quit** to relaunch usagebat. Restart is disabled while an update is being installed.

By default, usagebat selects the shortest limit each service actually reports. `CL5H` is Claude Code's 5-hour limit, `CXWK` is Codex's weekly limit, `CUMO` is Cursor's billing-cycle limit, and `AG5H` is Antigravity's Gemini 5-hour limit.

The icon follows the system bar appearance. `CL` uses terracotta, `CX` teal, `CU` violet, and `AG` blue. All period suffixes (`5H`, `WK`, and `MO`) share a neutral high-contrast color. Battery status colors also switch between light and dark variants so warning yellow and other details remain legible.

If Claude Code or Codex has multiple configured accounts, each account gets its own cell. A configured `short` replaces the generic `CL`/`CX` label, so work and personal profiles can appear as `CW` and `CP`. A single unnamed default profile keeps the compact service label:

```json
"displaySources": ["claude-code", "codex:codex-work-1a2b", "codex:codex-home-3c4d"],
"sources": {
  "claudeCode": {
    "profiles": [
      { "path": "~/.claude-work", "label": "Claude Work", "short": "CW" },
      { "path": "~/.claude-home", "label": "Claude Home", "short": "CH" }
    ]
  },
  "codex": {
    "profiles": [
      { "path": "~/.codex-work", "label": "Work", "short": "W" },
      { "path": "~/.codex-home", "label": "Home", "short": "H" }
    ]
  }
}
```

Cursor has no profile list: its credential store holds one account per machine, so signing in again replaces the previous account rather than adding one.

`short` is what the icon has room for; it replaces the `CL`/`CX` prefix, and the colour still says which service it is. The menu and the charts use `label`.
Profile order is shared by the icon, tray menu, and charts, and can be changed on each service's page in Settings. That page also offers any `~/.claude-*` or used `~/.codex-*` directory it finds as a one-click addition, and checks a typed path before saving it.

The macOS menu bar grows a cell per account. A Windows tray icon is sixteen dots square, so it draws at most three bars and keeps the most constrained ones; set `icon.windowsLayout` to `single` if you would rather always see just one.

## Where the numbers come from

### Codex

usagebat asks the Codex app server for the same live account limit snapshot used by Codex `/status`. These percentages and reset times are reported by the service and are not estimated.

If the installed Codex version cannot provide a live snapshot, usagebat can fall back to the newest rate-limit record in `$CODEX_HOME/sessions`. An expired record is never shown as a current value.

When the Codex app server provides earned rate-limit resets, usagebat shows the authoritative available count and the earliest detailed expiry. Expiration notifications never consume a reset and do not create a Codex session.

#### Multiple accounts in Codex Switcher

Choose **Settings → Codex → Codex Switcher → Separate** to opt in for a configured `~/.codex` home. Switch accounts as usual. The next refresh records the account marked **In use**. You can also click **Refresh**. Edit the display names in usagebat. Restart usagebat after adding, removing or masking accounts in Switcher.

- Each account has its own history, weekly reports, projections and alerts. Inactive accounts show their last recorded balance and timestamp when history is available. Old balances stay out of forecasts and alerts. Earlier directory-based history keeps its original ID.
- usagebat reads account metadata from `~/.codex-switcher/accounts.json` and asks the Codex CLI for the selected account only. It checks the login before and after the reading. Mismatches, duplicate email addresses and masked accounts are skipped. Shared session logs are excluded from quota fallback and per-account token analysis.
- usagebat leaves Switcher settings and sign-in files alone and never launches its web server. History uses a hash of the registration ID and stores no email addresses or authentication tokens. Separate Codex home directories continue to work as before.

### Claude Code

Current Claude Code versions cache service-reported utilization in `~/.claude.json`. usagebat reads the 5-hour and weekly figures, reset times, and any additional limits actually present in that cache. Additional profiles use their own `CLAUDE_CONFIG_DIR`, cache, and `projects` directory.

The cache is used directly while fresh. After 15 minutes, or when a cached reset time has passed, usagebat asks `claude -p "/usage" --output-format json` for a current reading. If that command is temporarily unavailable, a cached bucket whose reset time is still in the future remains visible with its age; a bucket is never carried past its reset time.

It can also ask `claude -p "/usage" --output-format json` directly, which is what **Refresh now** does: the cache is only as fresh as the last time Claude Code itself talked to the service, and a refresh you asked for is worth a live reading.

Every percentage comes from the service. A window it does not report is shown as `?` rather than guessed at, and usagebat does not invent a monthly Claude limit. The per-response token tallies in `~/.claude/projects` supply window totals and on-demand activity analysis.

### Cursor

Cursor caches no usage figure on disk and its CLI has no command that prints one, so usagebat asks Cursor's own dashboard API — `GetCurrentPeriodUsage` and `GetPlanInfo` — using the credential `agent login` already stored on this machine. usagebat only reads it: the token is never written to the config file, the history file, or the log, and it is sent nowhere but Cursor's own host.

The CLI's official command is `agent`; `cursor-agent` is an alias for the same binary left by its versioned install directory.

Where that credential lives depends on the platform, because the CLI only reaches for a keychain on macOS:

| Platform | Primary | Fallback |
|---|---|---|
| macOS | login keychain, via `security` | `~/.cursor/auth.json` |
| Windows | `%APPDATA%\Cursor\auth.json` | Credential Manager, via `advapi32` |
| Linux | `$XDG_CONFIG_HOME/cursor/auth.json` (default `~/.config/cursor/auth.json`) | `secret-tool` |

On Windows the Credential Manager entry name — when there is one — is chosen by whichever keychain binding the installed CLI was built against, is undocumented, and does not match the other platforms. usagebat therefore tries the names it knows and then enumerates the store, accepting an entry whose name contains both `cursor` and `token` or `access`. Both halves are required so that a saved git password for a repository with `cursor` in its URL is never mistaken for the token and sent to Cursor.

A CLI installed under WSL keeps its credential inside WSL, where a Windows build of usagebat cannot reach it at all. An API key is the way in that does not depend on finding it:

```json
"sources": { "cursor": { "apiKey": "key_..." } }
```

It is deliberately not on the settings page: a token belongs in the config file, not in a field on a local web server.

**No account means no requests.** Cursor appears in the menu only once you are signed in, judged by two independent signals: a credential found in either place above, or the `authId` marker the CLI writes to `~/.cursor/cli-config.json` (that file holds no secret). The macOS keychain check asks only whether the item exists and never reads its secret, so it cannot raise a permission prompt on a machine that does not use Cursor. Either signal is enough — if the token turns out to be unreadable, the menu says so on a row you can act on rather than dropping the service silently. Set `sources.cursor.enabled` to `false` to switch the source off entirely.

Cursor accounts per billing cycle and reports nothing shorter, so the figure lands on the monthly window with `billingCycleEnd` as its reset time. The percentage is the API's own `totalPercentUsed`, which is what the Cursor CLI shows. It is deliberately never reconstructed from `includedSpend` and `limit`: those are a different scale — a live account reading 2.9% carried an amount ratio of 50% — so a response without the percentage is reported as having no figure rather than being approximated into a wrong one.

Pay-as-you-go spending sits outside the included quota and cannot be folded into the same battery, so it is shown in the menu heading as `on-demand $0.00 / $50.00`.

Requests are throttled to one per `sources.cursor.minIntervalSeconds` (30 by default), which **Refresh now** bypasses. If a request fails, the last good reading stays visible, marked as such, for up to `staleAfterSeconds` (900 by default) before being discarded.

### Antigravity (Gemini)

Install and sign in to `agy`, then launch usagebat. It reads Gemini's reported 5-hour and weekly quotas and reset times from `agy -p /usage --output-format json` when the CLI provides them. Authentication stays with the CLI. The tray normally uses the latest reading for up to five minutes, and **Refresh now** runs a fresh query immediately. `sources.antigravity.enabled` controls collection.

## Checking usage from the command line

`usagebat status` prints what is left on every account usagebat reads. It is meant for scripts and for coding agents checking their own headroom, or another agent's, before they start a long task. They get the answer from usagebat instead of running each CLI themselves.

```sh
usagebat status                 # every account, as text
usagebat status claude          # one service: claude, codex, cursor or gemini
usagebat status codex --json    # the same as JSON, for programs
usagebat status --refresh       # read every service again first
```

```text
usagebat 0.11.0 · as of 2026-12-28 16:20 +09:00 (just now)

Claude Code [claude-code]
  5h       100% left
  weekly    43% left  resets 2027-01-02 08:20 +09:00 (in 4d16h)

codex [codex:.codex-ffd3254b]
  5h        94% left  resets 2026-12-28 16:46 +09:00 (in 26m)
  weekly    99% left  resets 2027-01-04 11:20 +09:00 (in 6d19h)
  banked resets: 2, earliest expires 2027-01-05 07:29 +09:00
```

The text is always in English and gives absolute times, so it reads the same whenever it is read. The JSON report has this shape:

- `version`: the report layout.
- `updatedAt`: when the figures were collected.
- `origin`: where this copy came from (see below).
- `accounts`: one entry per account. Each has an `id`, a `service`, a `name`, an `error` when its last read failed, and `limits`.
- Each limit has a `window` (`5h`, `weekly` or `monthly`), `known`, `remainingPercent`, `usedPercent` and `resetsAt`.
- Codex accounts can also carry `bankedResets`.

The command answers in one of three ways, and `origin` says which:

1. `app`: the running app answers at once over a local socket (`control.sock` beside the config file). With `--refresh`, it collects again first.
2. `file`: if the app is not answering, the command returns the report the app last saved (`status.json` beside the config file), as long as it is recent.
3. `direct`: otherwise the command reads the services itself, which can take a few seconds.

The command exits with status 1 when it cannot produce a report, or when no account matches the services asked for.

On macOS the command is the app's own binary, `~/Applications/usagebat.app/Contents/MacOS/usagebat`, or `usagebat` if you installed it with `go install`.

### Planning, shell prompts and MCP

```sh
usagebat recommend --duration 2h
usagebat recommend --duration 45m --json codex
usagebat prompt claude codex
usagebat mcp
```

The default is two hours. Durations range from 1 minute to 24 hours. A recommendation is `fits` if all reported limits cover the duration at recent rates, `short` if one may run out, and `unknown` if evidence is missing or a reset intervenes. No account changes are made.

Run the tray first. Both the one-line prompt and the read-only MCP server use cached reports. The prompt is silent without recent data. For [MCP](https://modelcontextprotocol.io/specification/2025-06-18/basic/transports), use the executable as the stdio command with arguments `["mcp"]`. The client receives account IDs and quota information via `usagebat_status` and `usagebat_recommend` (optional integer `minutes`).

## Configuration

Choose **Settings…** from the tray menu to edit the usual display, refresh,
notification, history, update, color, and Claude Code/Codex account settings. Changes are
validated, saved, and applied without restarting the app.

The underlying configuration file is created on first launch:

- macOS: `~/Library/Application Support/usagebat/config.json`
- Windows: `%AppData%\usagebat\config.json`

**Open config file…** remains available for advanced provider and CLI tuning.
Saved manual changes are also reloaded without restarting the app.

Common settings include:

| Setting | Purpose |
|---|---|
| `language` | `auto`, `en`, or `ja` |
| `displayMode` | `both`, `battery`, or `percent` on macOS or for one Windows limit |
| `displaySources` | Services included in the icon |
| `serviceOrder` | Order of the services in the icon, menu, and charts |
| `overview.rangeDays` / `overview.windows` | How far back the settings-page charts reach, and which periods they show |
| `displayLimits.claude-code` | Claude Code's automatic or explicit periods |
| `displayLimits.codex` | Codex's automatic or explicit periods |
| `displayLimits.cursor` | Cursor's automatic or explicit periods |
| `displayLimits.antigravity` | Antigravity Gemini's automatic or explicit periods |
| `refreshSeconds` | Refresh interval; 60 seconds by default |
| `icon.dotSize` | macOS menu-bar artwork size |
| `icon.macStyle` | `pixel`, `minimal`, `compact`, `blocks`, `side`, or `lcd` |
| `icon.windowsLayout` | `stack` or `single` on Windows |
| `icon.windowsStyle` | One limit on Windows — `pixel`, `minimal`, `blocks`, `vertical`, `ring`, or `lcd` |
| `icon.windowsStackStyle` | Multiple limits on Windows — `pixel`, `minimal`, `compact`, `blocks`, `columns`, or `lcd` |
| `colors.light` / `colors.dark` | Theme-specific battery, service-label, and period-label colors |
| `colors.warnBelow` / `colors.criticalBelow` | Remaining-percentage warning thresholds |
| `notifications.bankedResetExpiry` | Enable expiry alerts and set threshold hours |
| `history` | Local chart sampling interval and retention |
| `updateCheck` | Optional GitHub release checks and interval |
| `sources.claudeCode.usageCommand.path` | Explicit Claude executable path, if auto-detection fails |
| `sources.claudeCode.profiles` | Claude Code accounts to track, with their `CLAUDE_CONFIG_DIR` and display names |
| `sources.codex.path` | Explicit Codex executable path, if auto-detection fails |
| `sources.codex.profiles` | Codex accounts to track, with the names they are shown under |
| `sources.cursor.enabled` | Whether to read Cursor at all |
| `sources.cursor.apiKey` | Token to use instead of the OS credential store |
| `sources.cursor.minIntervalSeconds` | Shortest gap between dashboard requests |
| `sources.antigravity.enabled` | Whether to read Antigravity Gemini quotas |
| `notifications.limitThresholds` | Warn when headroom drops past a percentage |

The default theme palettes can be customized independently. Changes are picked up while usagebat is running:

```json
"colors": {
  "light": {
    "good": "#15803D", "warn": "#A16207", "critical": "#BE123C",
    "unknown": "#52525B", "claude": "#A94F32", "codex": "#087567",
    "cursor": "#6D28D9", "antigravity": "#174EA6", "period": "#25272B", "textOnFill": "#F8FAFC"
  },
  "dark": {
    "good": "#4ADE80", "warn": "#FACC15", "critical": "#FB7185",
    "unknown": "#A1A1AA", "claude": "#E58A68", "codex": "#52C7B8",
    "cursor": "#A78BFA", "antigravity": "#8AB4F8", "period": "#F2F2F2", "textOnFill": "#101010"
  },
  "warnBelow": 50,
  "criticalBelow": 20
}
```

### Banked-reset notifications

Notifications are enabled by default at seven days and 24 hours before the earliest known expiry:

```json
"notifications": {
  "bankedResetExpiry": {
    "enabled": true,
    "thresholdHours": [168, 24]
  }
}
```

Each reset and threshold is notified only once. Deduplication state is stored separately in `state.json`; changing languages does not resend an alert. macOS uses the app bundle icon and native User Notifications. Windows uses a native WinRT toast registered under the `usagebat` AppUserModelID and does not invoke PowerShell.

The Windows toast schema can only point at an icon file on disk, so usagebat writes `usagebat-toast-icon.png` next to `usagebat.exe`; deleting the program directory removes it too. If that directory is read-only, the icon goes to `%AppData%\usagebat\` instead.

### Multiple profiles

For Claude Code, `"auto"` uses `$CLAUDE_CONFIG_DIR`, or `~/.claude` when unset. For Codex it uses `$CODEX_HOME`, or `~/.codex`. Additional profiles can be configured on the service's page in Settings or in JSON:

```json
"codex": {
  "enabled": true,
  "path": "",
  "timeoutSeconds": 15,
  "profiles": [
    { "path": "~/.codex-work", "label": "Work", "short": "W" },
    { "path": "~/.codex-personal", "label": "Personal", "short": "P" }
  ]
}
```

Each home is shown as a separate account. usagebat deliberately does not scan arbitrary `.codex-*` directories because that could display a different account without the user selecting it.

Cursor is not part of this: its credential store holds a single account, so there is nothing to enumerate.

## Automatic startup

Enable **Launch at startup** in the tray menu. It creates a per-user LaunchAgent on macOS or a per-user Run entry on Windows, so administrator access is not required.

The registration points to the app's current location. If you move the app or executable later, disable and re-enable the option.

## Updates

Turn on **Check for updates** under **Settings → General** and usagebat asks GitHub, at the interval you choose, whether a newer release exists. When one does, the tray menu and the settings page offer **Update to usagebat X.Y.Z…**. Nothing is downloaded or restarted until you click it.

Clicking it downloads the release archive for your platform from GitHub, checks it, puts it in place of the running copy and restarts usagebat. The check has two parts:

- Every release's `SHA256SUMS.txt` is signed with an Ed25519 key that only the release workflow holds, and the matching public key is built into the app. An archive is installed only if that signature verifies and the archive matches its line in the list.
- On macOS, the new app's code signature must also verify before it replaces the old one.

On macOS the app bundle is replaced where it is, such as `~/Applications/usagebat.app`. On Windows `usagebat.exe` is replaced, and the previous copy is removed the next time usagebat starts. A failed update leaves the current copy as it was and says why on the settings page.

Copies built from source without a version cannot replace themselves; for those the offer links to the release page instead. Releases up to 0.7.1 predate the updater, so moving to 0.7.3 is a manual update; from 0.7.3 on, updates install from the menu.

## Privacy

usagebat has no analytics service and does not upload your transcripts or credentials. It reads local CLI state, asks the installed Codex CLI for account limit data, and — only when a Cursor credential exists — asks Cursor's dashboard API for your own plan usage. That Cursor token is read from the OS credential store, sent to Cursor's host alone, and never written to disk by usagebat. Authentication remains managed by Claude Code, Codex, and Cursor. Banked-reset deduplication uses a shortened hash. Recovery subscriptions and planner alerts store account IDs, windows and times. The latest figures are also kept in `status.json` beside the config file, readable only by you, for `usagebat status`. The socket it answers on is local to this machine and accepts no connections from the network. The update check, which is off until you turn it on, reads only the latest release number from GitHub; an update downloads only release files from GitHub, and only when you click it.

## Troubleshooting

Use the diagnostic dump to print the data usagebat currently sees and write the rendered icon:

```sh
# macOS or a source build
./usagebat -dump icon.png

# Windows
usagebat.exe -dump icon.ico
```

If a CLI is installed but absent from the menu, set its absolute executable path in the configuration file. Menu-bar apps often inherit a smaller `PATH` than an interactive terminal.

Banked-reset notifications only fire when a credit is genuinely near expiry, and each one is sent once. To see one on demand, send a test notification through the same path the real alert uses:

```sh
# Windows — also prints the toast registration Windows draws the icon from
usagebat.exe -notify-test

# macOS — notifications are delivered only from the installed app bundle
/Applications/usagebat.app/Contents/MacOS/usagebat -notify-test
```

## Building from source

Go 1.25 or newer is required.

### Install with Go

Run `make build` on macOS to build the current checkout as `build/usagebat`. The following command installs the latest published module instead.

```sh
go install github.com/yutat23/usagebat/cmd/usagebat@latest
```

The binary is normally written to `~/go/bin` on macOS or `%USERPROFILE%\go\bin` on Windows. This route is intended for developers:

- macOS requires Xcode Command Line Tools. To add the app identity and icon required by native notifications, install and launch a local app bundle after `go install`:

  ```sh
  usagebat install-app
  ```

  This creates or safely updates `~/Applications/usagebat.app`. Run the command again after upgrading with `go install`. The standalone binary still supports tray display and usage refresh, but not native User Notifications.
- Windows builds made by plain `go install` are not linked as a GUI subsystem application, so a console window may appear.
- Tagged `go install` builds derive their version from Go module metadata.

Running `usagebat` from an interactive terminal starts the tray app in the background and returns to the prompt. Use `usagebat --foreground` when you want the process to stay attached for debugging.

For the normal desktop experience, use the prebuilt release archive instead.

### Local build

```sh
make test
make bundle   # macOS app bundle
make windows  # Windows AMD64 executable
make icons    # regenerate macOS and Windows app-icon resources
```

See [DESIGN.md](DESIGN.md) for the data model, provider behavior, and platform implementation details.

## License

[MIT](LICENSE) © 2026 yutat23
