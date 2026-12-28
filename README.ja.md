# usagebat

[English](README.md) | [日本語](README.ja.md)

<img src="assets/usagebat.png" width="160" alt="usagebatのピクセルアート電池コウモリアイコン">

usagebatは、Claude Code・Codex・Cursor・Antigravity（Gemini）の残り利用枠を、macOSのメニューバーまたはWindowsのシステムトレイに小さなピクセルアート電池として表示します。

表示するのは使用率ではなく残量です。`100%`が満タンで、利用するほど電池が減っていきます。

## スクリーンショット

### macOS

<img src="assets/screenshot_macos.png" width="904" alt="macOSメニューバーにClaude CodeとCodexの制限を個別表示するusagebat">

### Windows

<img src="assets/screenshot_windows.png" width="532" alt="Windowsシステムトレイに残り利用枠を表示するusagebat">

### バッテリーのデザイン

**設定 → アイコン** で、現在のOSと表示件数に合うデザインを見本から選べます。上部のプレビューには選択中の制限をライト・ダーク両方の配色で表示します。クイック表示やダッシュボードのテーマは別に選べます。

- **macOS** ではサービス名と期間を添えて横に並べます。「コンパクト」は横幅を抑え、「横ラベル」は縦型電池の横にラベルを置きます。
- **Windows** の既定は「最大3件」です。1件ならリングや縦型電池など、2〜3件なら横バーや縦型電池の列などから選べます。1件用と複数件用のデザインは別々に保存します。複数件のときはゲージだけを表示し、正確な値はツールチップとトレイメニューで確認できます。「残量が最も少ない1件」を選ぶと、常に1件用のデザインを使います。

<img src="assets/icon-macos-ja.png" width="360" alt="macOSの横ラベルのプレビューと6種類のデザイン"> <img src="assets/icon-windows-single-ja.png" width="360" alt="Windowsの1件表示でリングを選択した例">

[Windowsで複数の利用枠を表示する場合のデザインを見る](assets/icon-windows-stack-ja.png)

## 主な機能

- サービスが提供する5時間・週間・月間の実測値を表示
- サービスごとにアイコン表示の有無と期間を選択
- インストール済みのCLIを自動検出
- リセット時刻とトークン詳細をメニューに表示
- ライト／ダークのシステムバーに合わせて配色を変更
- Codexのbanked reset所持数と最短期限を表示
- banked resetの期限7日前と24時間前に一度ずつ通知
- OS言語への自動追従、英語固定、日本語固定に対応
- ログイン時の自動起動とClaude Code／Codexの複数プロファイルに対応

## 0.11.0 の使い方

電池を左クリックすると**クイック表示**が開きます。週間枠のリセット日時は曜日・時刻・残り時間とともに表示します。一覧と固定表示では、アカウントを切り替えずに比較できます。日時は端末の現地時間で、サービスが時刻を返さない場合は「時刻不明」と表示します。「固定表示」で最前面に置き、「ダッシュボード」で分析できます。

macOSとWindowsでは、クイック表示と固定表示がusagebatの専用ウィンドウで開きます。固定表示は移動やサイズ変更ができ、次回も位置と大きさを復元します。Windowsのクイック表示はトレイの近くに開き、外側をクリックするかEscキーで閉じられます。WebView2を起動できない場合は既定のブラウザで開き、最前面には固定しません。

Windowsでの表示例は[クイック表示](assets/quick-view-windows-ja.png)と[固定表示](assets/widget-windows-ja.png)をご覧ください。

5時間・週間バーの縦線は、枠を時間で均等に使った場合の残量です。緑が線を超えた分は余裕、斜線は目安を先に使った分です。バーをクリックすると、使用量の実測と予想が開きます。再クリック、枠外のクリック、Escで閉じます。ダッシュボードの「履歴・レポート」でも確認できます。

「開始から」はリセットまでの残り時間から枠の開始時刻を求め、測定時点までの平均を延長します。週間は稼働曜日に関係なく168時間です。「直近」は同じ期間の直近20〜35分の記録から推定します。破線は100%またはリセットで止まります。

**設定 → アイコン → クイック表示** で「1件を詳しく表示」（既定）と「全件を並べて表示」を選べます。全件表示では、サービス名を押すと予測の詳細や回復通知の設定を開けます。ダッシュボードの「表示と通知」でも同じ設定を変更できます。

<img src="assets/popup-ja.png" width="360" alt="サンプル値での1件の詳細表示"> <img src="assets/popup-compare-ja.png" width="360" alt="サンプル値での全件の比較表示">

<img src="assets/pace-ja.png" width="360" alt="週間バーをクリックしたときの予想使用量"> <img src="assets/switcher-ja.png" width="360" alt="使用中と未選択のアカウントの表示例">

### 作業を始める前に

ダッシュボードで作業時間を選ぶと、各アカウントの全報告枠を確認します。今のペースが続いた場合に全枠が足りるものを「候補」とします。上限に達しそうな枠があればその旨を表示します。情報不足や途中のリセットで判断できないときは「判定保留」とします。サービスやアカウントは自動で切り替えません。

<img src="assets/dashboard-ja.png" width="960" alt="サンプル値で30分の作業を比較した画面">

- **直近のペースによる予測**には、同じ枠の異なる時刻の測定値が3点以上、20〜35分ぶん必要です。履歴の記録間隔は既定の5分を推奨します。キャッシュの再読、15分を超えた古い値、リセット前の記録を新しい測定として数えません。作業内容が変わると見通しも変わります。
- **表示と通知**でテーマと稼働曜日を選べます。週間枠はリセットまでの稼働日数で配分し、1日あたりの目安をパーセントポイントで表示します。コウモリは更新、リセット、クリックや季節に反応し、残量で表情は変わりません。
- **リセット予定**から枠ごとに回復通知を予約できます。予定時刻を過ぎ、新しい期間に残量があることを確認して一度だけ通知します。30分以内の上限到達予測、週間残量が目安を10ポイント以上下回ったとき、消費ペースの急増に対する追加通知は既定でオフです。OS側の通知許可も必要です。
- **作業記録**で名前を付けて開始し、終了を押すと前後の残量を比較できます。並行作業を含むアカウント全体の値です。設定ファイルと同じ場所の `work.json` に最大200件保存します。通常の履歴とは別に作業記録画面から消去できます。
- **活動分析**で「ローカル記録を読み込む」を押すと、直近7日間のCodex・Claude Codeのログを端末内で集計します。プロジェクト、セッション、エージェント、モデル、速度・枠、時間帯で確認できます。速度などが記録されていなければ不明とし、トークン数から枠の消費率は算出しません。
- **履歴・レポート**で過去30日以内の残量をたどり、活動分析を読み込んでいれば前後15分の活動と照合できます。直近7日間とその前の7日間、過去の最低残量を契約見直しの参考にできます。記録のない時間や契約金額は考慮しません。
- **複数PC**では片方で履歴を書き出し、もう片方で読み込みます。ファイルにはアカウントID、期間、時刻、残量が含まれます。同じアカウントを選ぶと空白を補えます。統合はそのタブ内だけで、元の履歴は変わりません。

## ダウンロード

[GitHub Releases](https://github.com/yutat23/usagebat/releases/latest) から、お使いの環境に合うZIPをダウンロードしてください。

| 環境 | ファイル |
|---|---|
| macOS（Apple Silicon / Intel） | `usagebat_0.11.0_macOS_universal.zip` |
| Windows Intel / AMD | `usagebat_0.11.0_windows_amd64.zip` |
| Windows on ARM | `usagebat_0.11.0_windows_arm64.zip` |

Claude Code・Codex・Cursor CLI（`agent login`）・[Antigravity CLI](https://antigravity.google/docs/getting-started?tab=cli)（`agy`）のいずれかがインストールされ、ログイン済みである必要があります。

### macOS

1. ZIPを展開します。
2. `usagebat.app`を`/Applications`へ移動します。
3. アプリを開き、メニューバーの電池を確認します。Dockには表示されません。

現在の配布物は公証されていません。初回起動をブロックされた場合は、Controlキーを押しながらアプリをクリックして「開く」を選択してください。

### Windows

1. ZIPを常設するフォルダーへ展開します。
2. `usagebat.exe`を実行します。
3. システムトレイの電池を確認します。最初は隠れているアイコン内に入る場合があります。

現在の配布物はコード署名されていません。Microsoft Defender SmartScreenが表示された場合は、このリポジトリのReleaseから取得したファイルであることを確認してから実行してください。

## メニュー

macOS・Windowsとも電池を右クリックします。macOSではControl＋クリックでも開けます。メニューから次を変更できます。

- 各サービスの残量とリセット時刻の確認
- 今すぐ更新
- 「設定…」から、アイコンの表示形式、言語、アイコンに出すサービスと期間を選択
- OS起動時の自動起動
- banked reset期限通知のON/OFF
- 実行中のバージョン確認とGitHubへのリンク
- 「再起動」でusagebatを起動し直す（アップデートの適用中は選択不可）
- 終了

既定では、各サービスが実際に報告する最短の制限を選択します。`CL5H`はClaude Codeの5時間枠、`CXWK`はCodexの週間枠、`CUMO`はCursorの請求サイクル枠、`AG5H`はAntigravityのGemini 5時間枠です。

アイコンはシステムバーの外観に追従します。`CL`はClaudeのテラコッタ、`CX`はCodexのティール、`CU`はCursorのバイオレットで、期間の`5H`／`WK`／`MO`はすべて同じ高コントラスト色です。

Claude CodeまたはCodexに複数アカウントを設定すると、アカウントごとに別セルで表示します。`short`を設定すると、汎用の`CL`／`CX`の代わりに`CW`・`CP`のような略称を描きます。名前を付けていない標準アカウントが1つだけの場合は、従来どおりのサービス略称で表示します。

```json
"displaySources": ["claude-code", "codex:codex-work-1a2b"],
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

Cursorにプロファイル設定はありません。資格情報ストアが持つアカウントは1台につき1つで、別アカウントにするには`agent login`をやり直して置き換えることになるためです。

`short`はアイコンに描く1〜2文字で、`CL`/`CX`の代わりに表示されます（サービスの区別は色が担います）。メニューとグラフには`label`を使います。
プロファイルの並び順はアイコン・トレイメニュー・グラフで共通です。設定画面の各サービスのページから変更できます。

macOSのメニューバーはアカウントの数だけ横に伸びます。Windowsのトレイアイコンは16ドット四方しかないため、**最大3本まで**とし、超える場合は残量の少ないものを優先します。常に1つだけ見たい場合は`icon.windowsLayout`を`single`にしてください。

## 値の取得元

### Codex

Codex CLIのapp-serverへ`account/rateLimits/read`を要求し、Codex `/status`と同じライブ利用枠を取得します。利用率、リセット時刻、banked reset所持数と明細はサービス報告値で、推定ではありません。

ライブ取得に対応していないCodexでは、`$CODEX_HOME/sessions`内の最新記録へフォールバックします。ただし、フォールバックではbanked reset情報を取得できません。

#### Codex Switcherで複数アカウントを使う場合

**設定 → Codex → Codex Switcher → 分ける** で有効にします（既定はオフ）。対象は設定済みの `~/.codex` です。Switcherで普段どおり選択すると、次の更新から「使用中」のアカウントに残量を記録します。「更新」で手動取得もできます。表示名はusagebat側で変更できます。Switcherで登録を追加・削除したり、マスクを変更したりした後は、電池を右クリックして「再起動」を選んでください。

- アカウントごとに履歴、週間レポート、予想と通知を分けます。未選択のアカウントには履歴に残る前回の残量と記録時刻を表示します。現在の予想や通知の判定には使いません。導入前の履歴は元のIDで残ります。
- `~/.codex-switcher/accounts.json` から登録情報を読み、選択中のアカウントだけをCodex CLIに問い合わせます。取得前後にログイン先を照合し、不一致、同じメールアドレスの複数登録、マスクされた登録は記録しません。共有ログは残量の代替取得やアカウント別のトークン集計に使いません。
- usagebatはSwitcherの設定や認証ファイルを書き換えず、SwitcherのWebサーバーも起動しません。履歴の識別には登録IDのハッシュを使います。メールアドレスや認証トークンを履歴に保存しません。別々のCodexホームを指定する従来の方法も引き続き使えます。

### Claude Code

現在のClaude Codeが`~/.claude.json`へ保存する利用率キャッシュから、5時間・週間枠とリセット時刻を取得します。追加プロファイルは、それぞれの`CLAUDE_CONFIG_DIR`、利用率キャッシュ、`projects`ディレクトリを使用します。

キャッシュが15分以内ならそのまま使用し、15分を超えた場合や記録されたリセット時刻を過ぎた場合は、`claude -p "/usage" --output-format json`で最新値を取得します。このコマンドが一時的に失敗しても、リセット前のキャッシュは取得時刻を明示して表示します。リセット時刻を過ぎた枠を以前の値のまま表示することはありません。

**表示する利用率はすべてサービスの報告値です。** 報告されない期間は推定せず`?`と表示します。Claudeの月次枠を勝手に作ることもしません。`~/.claude/projects`のトークン集計は引き続き読みますが、期間ごとのトークン量と、明示的に開いた活動分析に使います。

### Cursor

Cursorは利用率をディスク上のどこにもキャッシュせず、CLIにも使用量を表示するコマンドがありません。そのためCursorのダッシュボードAPI（`GetCurrentPeriodUsage` / `GetPlanInfo`）へ直接問い合わせます。認証には`agent login`がこの端末へ保存済みの認証情報を使います。usagebatはこれを**読むだけ**で、設定ファイル・履歴ファイル・ログのいずれにも書かず、送信先もCursorのホストのみです。

CLIの公式コマンド名は`agent`です。`cursor-agent`はバージョン付きインストール先に由来するエイリアスで、実体は同じバイナリです。

**認証情報の保存場所はOSによって違います。CLIがキーチェーンを使うのはmacOSだけです。**

| OS | 一次 | フォールバック |
|---|---|---|
| macOS | ログインキーチェーン（`security`） | `~/.cursor/auth.json` |
| Windows | `%APPDATA%\Cursor\auth.json` | 資格情報マネージャー（`advapi32`直接呼び出し。PowerShellは起動しません） |
| Linux | `$XDG_CONFIG_HOME/cursor/auth.json`（既定 `~/.config/cursor/auth.json`） | `secret-tool` |

Windowsの資格情報マネージャーのエントリ名は（存在する場合）CLIがどのkeychainバインディングでビルドされたかで決まり、ドキュメント化されておらず他プラットフォームとも一致しません。そこで既知の名前を試したうえで、外れた場合はストアを列挙し、名前に`cursor`と（`token`または`access`）の**両方**を含むエントリだけを採用します。両方を必須にしているのは、URLに`cursor`を含むリポジトリのgitパスワードをトークンと取り違えてCursorへ送ってしまわないためです。

WSLへ入れたCLIは資格情報をWSL内に保存するので、Windowsビルドのusagebatからは原理的に見えません。その場合はAPIキーを設定してください。

```json
"sources": { "cursor": { "apiKey": "key_..." } }
```

設定画面には意図的に置いていません。トークンはローカルWebサーバーの入力欄ではなく設定ファイルに置くべきものだからです。

**アカウントが無ければリクエストは一切発生しません。** Cursorがメニューに現れるのはログイン済みのときだけで、判定は独立した2つの信号（上表のいずれかで認証情報が取れるか、または CLI が `~/.cursor/cli-config.json` に書く `authId` の印。このファイルに秘密情報はありません）で行います。macOSのキーチェーン確認は項目の存在だけを見てシークレットを読まないため、Cursorを使っていない端末で許可ダイアログが出ることもありません。どちらか一方でも成立すれば表示します。トークンが読めなかった場合は、黙って消えるのではなく対処できるメッセージを行として表示します。完全に無効化するには`sources.cursor.enabled`を`false`にしてください。

Cursorの枠は請求サイクル単位で、それより短い枠は返ってきません。したがって月間枠として扱い、リセット時刻は`billingCycleEnd`になります。利用率はAPIの`totalPercentUsed`（Cursor CLIが表示するものと同じ値）です。`includedSpend`と`limit`から作り直すことは意図的にしていません。両者は別の尺度で、実測では`totalPercentUsed`が2.9%のときに金額比は50%でした。フィールドが欠けた場合は近い値を推定せず、**値なし**として報告します。

従量課金分は含まれる枠の外側にあり、同じバッテリーには畳めないため、メニューの見出しに`on-demand $0.00 / $50.00`のように表示します。

リクエストは`sources.cursor.minIntervalSeconds`（既定30秒）に1回までスロットルされます。「今すぐ更新」はこれを無視して取得します。取得に失敗した場合は`staleAfterSeconds`（既定900秒）以内に限り、直前の成功値を「前回の取得値」と明示したうえで表示し続けます。

### Antigravity（Gemini）

`agy`をインストールしてログインし、usagebatを起動します。`agy -p /usage --output-format json`が返すGeminiの5時間枠・週間枠の残量とリセット時刻を読み取ります。認証にはCLIのログイン状態が使われます。通常は最大5分間、直近の取得結果を使い、「今すぐ更新」ではその場で取得します。取得の有無は`sources.antigravity.enabled`で設定できます。

## banked resetの期限通知

既定では、期限7日前と24時間前に一度ずつ通知します。

```json
"notifications": {
  "bankedResetExpiry": {
    "enabled": true,
    "thresholdHours": [168, 24]
  }
}
```

通知はresetを消費せず、Codexセッションも作成しません。複数の通知段階を過ぎた状態で起動した場合は、最も緊急な通知を1件だけ表示します。macOSではusagebatアプリのアイコン、Windowsでは`usagebat`のAppUserModelIDに登録したアイコンを使用します。

Windowsのトーストはディスク上の画像ファイルしか参照できないため、`usagebat.exe`と同じディレクトリに`usagebat-toast-icon.png`を書き出します。プログラムのディレクトリを削除すれば一緒に消えます。そのディレクトリに書き込めない場合のみ`%AppData%\usagebat\`に置きます。

通知は期限が実際に迫ったときにしか発火せず、同じ内容は一度しか送られません。動作確認したいときは、実際の通知と同じ経路でテスト通知を送れます。

```sh
# Windows — アイコンの取得元になっているトースト登録情報も表示します
usagebat.exe -notify-test

# macOS — 通知はインストール済みのアプリバンドルからのみ配信されます
/Applications/usagebat.app/Contents/MacOS/usagebat -notify-test
```

## コマンドラインから残量を確認する

`usagebat status` は、usagebatが取得している全アカウントの残量を出力します。スクリプトやコーディングエージェントが、長い作業の前に自分や他のエージェントの残り使用量を確かめる用途を想定しています。各CLIを自分で実行しなくても、usagebatに聞けば答えが返ります。

```sh
usagebat status                 # 全アカウントをテキストで
usagebat status claude          # サービスを指定（claude / codex / cursor / gemini）
usagebat status codex --json    # 同じ内容をJSONで
usagebat status --refresh       # 先に全サービスを取得し直す
```

テキストは常に英語です。時刻はタイムゾーン付きの絶対時刻なので、いつ読んでも同じ意味になります。JSONは次の形です。

- `version`：レポートの形式の版
- `updatedAt`：取得時刻
- `origin`：どこから得た値か（下記）
- `accounts`：アカウントごとの配列。各要素は `id`・`service`・`name`・`limits` を持ち、前回の取得に失敗していれば `error` も持ちます。
- `limits` の各要素：`window`（`5h` / `weekly` / `monthly`）・`known`・`remainingPercent`・`usedPercent`・`resetsAt`
- Codexのアカウントは `bankedResets` も持つことがあります。

答え方は次の3通りで、どれだったかは `origin` に入ります。

1. `app`：常駐中のアプリが、設定ファイルと同じ場所のローカルソケット（`control.sock`）ですぐに答えます。`--refresh` を付けると、取得し直してから答えます。
2. `file`：アプリが応答しないときは、アプリが最後に保存したレポート（設定ファイルと同じ場所の `status.json`）が新しければ、それを返します。
3. `direct`：どちらも使えないときは、コマンド自身が各サービスを取得します。数秒かかることがあります。

レポートを作れなかったとき、または指定したサービスに当てはまるアカウントがないときは、終了コード1で終わります。

macOSでは、アプリ本体の `~/Applications/usagebat.app/Contents/MacOS/usagebat`、または `go install` で入れた `usagebat` を使います。

### 作業時間の判定、プロンプト、MCP

```sh
usagebat recommend --duration 2h
usagebat recommend --duration 45m --json codex
usagebat prompt claude codex
usagebat mcp
```

`recommend` は1分〜24時間を指定でき、既定は2時間です。`fits` は候補、`short` は上限到達の可能性あり、`unknown` は判定保留です。`prompt` はシェル向けの1行を返します。直近の保存値がない場合は何も表示しません。

[MCP](https://modelcontextprotocol.io/specification/2025-06-18/basic/transports)クライアントのstdioサーバーに実行ファイルを指定し、引数を `["mcp"]` とします。`usagebat_status` と `usagebat_recommend`（引数 `minutes`）を利用できます。プロンプトとMCPは保存済みレポートを使うため、先に常駐アプリを起動してください。MCPクライアントにはアカウントIDと利用枠の情報が渡ります。

## 設定

トレイメニューの「設定…」から、表示、更新間隔、通知、履歴、更新確認、配色、Claude Code／Codexアカウントを設定できます。Cursorはアカウント設定を持たないため、この画面には現れません。変更内容は検証後に保存され、再起動せず反映されます。

設定ファイルは初回起動時に作成されます。

- macOS：`~/Library/Application Support/usagebat/config.json`
- Windows：`%AppData%\usagebat\config.json`

プロバイダやCLIの詳細設定には「設定ファイルを開く…」を使用できます。手動で保存した変更も再起動せず反映されます。

主な設定：

| 設定 | 内容 |
|---|---|
| `language` | `auto`、`en`、`ja` |
| `displayMode` | macOSとWindowsの1件表示で `both`、`battery`、`percent` |
| `icon.macStyle` | `pixel`、`minimal`、`compact`、`blocks`、`side`、`lcd` |
| `icon.dotSize` | macOSのメニューバーでの表示サイズ |
| `icon.windowsLayout` | `stack`（最大3件）または `single`（残量が最も少ない1件） |
| `icon.windowsStyle` | Windowsの1件表示で `pixel`、`minimal`、`blocks`、`vertical`、`ring`、`lcd` |
| `icon.windowsStackStyle` | Windowsの複数件表示で `pixel`、`minimal`、`compact`、`blocks`、`columns`、`lcd` |
| `displaySources` | アイコンに表示するサービス |
| `displayLimits` | サービスごとの期間選択 |
| `refreshSeconds` | 更新間隔。既定60秒、最小5秒 |
| `colors.light` / `colors.dark` | テーマ別配色 |
| `notifications.bankedResetExpiry` | 期限通知と通知タイミング |
| `history` | ローカル履歴の記録間隔と保存期間 |
| `updateCheck` | 任意のGitHub更新確認と確認間隔 |
| `sources.claudeCode.profiles` | 追跡するClaude Codeアカウント、`CLAUDE_CONFIG_DIR`、表示名 |
| `sources.codex.profiles` | 追跡するCodexアカウントと表示名 |
| `sources.cursor.enabled` | Cursorを読むかどうか |
| `sources.cursor.apiKey` | OS資格情報ストアの代わりに使うトークン |
| `sources.cursor.minIntervalSeconds` | ダッシュボードへの最短リクエスト間隔 |
| `sources.antigravity.enabled` | Antigravity（Gemini）の利用枠を読むかどうか |
| `notifications.limitThresholds` | 残量が閾値を割ったときの通知 |

## 自動起動

メニューの「OS起動時に自動起動」を有効にしてください。管理者権限は不要です。アプリを移動した場合は、一度無効にしてから再度有効にしてください。

## アップデート

**設定 → 一般** で **更新を確認する** をオンにすると、指定した間隔でGitHubに新しいリリースがあるか問い合わせます。見つかると、トレイメニューと設定ページに **usagebat X.Y.Z にアップデート…** が表示されます。クリックするまで、ダウンロードも再起動もしません。

クリックすると、お使いの環境向けのリリースをGitHubからダウンロードし、検証したうえで実行中のものと入れ替えて、usagebatを再起動します。検証は次の2段階です。

- 各リリースの `SHA256SUMS.txt` は、リリース用ワークフローだけが持つEd25519鍵で署名されています。対応する公開鍵はアプリに組み込まれており、署名が一致し、かつアーカイブが一覧のハッシュと一致した場合にだけインストールします。
- macOSでは、さらに新しいアプリのコード署名が有効であることを確認してから入れ替えます。

macOSではアプリ本体（`~/Applications/usagebat.app` など）をその場で入れ替えます。Windowsでは `usagebat.exe` を入れ替え、古いファイルは次回起動時に削除します。失敗した場合は今のまま動き続け、理由を設定ページに表示します。

バージョンを持たないソースビルドは自分自身を入れ替えられないため、代わりにリリースページへのリンクを表示します。0.7.1以前には自動アップデート機能がないため、0.7.3へは手動で更新してください。0.7.3以降はメニューからアップデートできます。

## プライバシー

usagebatには分析サービスがなく、履歴や認証情報を外部へ送信しません。ローカルのCLI状態を読み、Codex CLIへ利用枠を問い合わせ、**Cursorの資格情報が存在する場合に限り**Cursorのダッシュボードへ自分のプラン利用状況を問い合わせます。そのトークンはOSの資格情報ストアから読むだけで、送信先はCursorのホストのみ、usagebatがディスクへ書き出すことはありません。認証はClaude Code・Codex・Cursorが管理します。banked resetの重複防止には短いハッシュを使います。回復予約と追加通知にはアカウントID・対象枠・時刻を保存します。`usagebat status` 用に、最新の値を設定ファイルと同じ場所の `status.json` に保存します。このファイルは本人しか読めません。応答に使うソケットはこの端末内だけのもので、ネットワークからの接続は受け付けません。アップデートの確認は既定でオフで、オンにした場合もGitHubから最新のリリース番号を読むだけです。アップデートはクリックしたときだけ、GitHubからリリースのファイルのみをダウンロードします。

## ソースからのビルド

Go 1.25以降が必要です。macOSでこの作業ツリーをビルドするには `make build` を実行します。下記の `go install` は公開済みの最新版を取得します。

```sh
go install github.com/yutat23/usagebat/cmd/usagebat@latest
```

通常のデスクトップ利用には、macOSの`.app`やWindows GUIサブシステム設定を含むRelease版を推奨します。

macOSで`go install`した場合は、次のコマンドで通知に必要なアプリ識別情報とアイコンを持つローカルアプリをインストールできます。

```sh
usagebat install-app
```

`~/Applications/usagebat.app`が安全に作成または更新され、そのまま起動します。`go install`で更新した後は、このコマンドをもう一度実行してください。単体バイナリのままでもトレイ表示や利用枠の更新はできますが、ネイティブ通知は利用できません。

```sh
make test
make bundle
make windows
```

## ライセンス

[MIT](LICENSE) © 2026 yutat23
