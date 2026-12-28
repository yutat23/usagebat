# usagebat 設計書

## 1. これは何か

Claude Code / Codex / Cursor / Antigravity（Gemini）の **利用上限（5時間・週次・月次）の残量** を、
macOS のメニューバー / Windows のタスクトレイに **ドット絵のバッテリー** として常駐表示するアプリ。

- 残量 100% = 満充電、使うほど減る（バッテリーの比喩をそのまま採用）
- アイコンに出すサービスと期間は設定画面で選択（既定はサービスごとの実在する最短枠）
- 左クリックでクイック表示、右クリックで従来のメニューを開く
- 表示スタイルは設定画面で「バッテリー＋%重ね」「バッテリーのみ」「%のみ」から選択

## 2. 用語

| 用語 | 意味 |
|---|---|
| ソース (source) | 計測対象のツール。`claude-code` / `codex` / `cursor` / `antigravity` |
| ウィンドウ (window) | 上限の集計期間。`5h` / `weekly` / `monthly` |
| used% | そのウィンドウで消費済みの割合 |
| remaining% | `100 - used%`。バッテリーに表示するのはこちら |
| 加重トークン | モデル係数・種別係数を掛けて正規化したトークン量（表示用の参考値） |

## 3. データ取得方式（重要）

**ソースごとに取得可能な情報の質が根本的に違う。** ここが本アプリ最大の設計上の制約。

### 3.1 Codex — 実測値が取れる

通常は Codex CLI の app server に `account/rateLimits/read` を要求し、CLIの
`/status` と同じライブスナップショットを取得する。`usedPercent`、
`windowDurationMins`、`resetsAt` をそのまま共通モデルへ写す。

互換フォールバックとして、Codex CLI がセッション記録
(`$CODEX_HOME/sessions/YYYY/MM/DD/rollout-*.jsonl`) の
`event_msg` イベントに、サーバーが返した **実際のレート制限情報** を書き出している。

```jsonc
{"timestamp":"2026-08-02T05:12:17.199Z","type":"event_msg","payload":{
  "type":"token_count",
  "info":{"total_token_usage":{"input_tokens":61097,"cached_input_tokens":49408,
          "output_tokens":402,"reasoning_output_tokens":119,"total_tokens":61499},
          "last_token_usage":{...},"model_context_window":258400},
  "rate_limits":{
    "limit_id":"codex","primary":{"used_percent":0.0,"window_minutes":43800,"resets_at":1788229667},
    "secondary":null,"credits":{"has_credits":false,"unlimited":false,"balance":null},
    "plan_type":"team"}}}
```

→ どちらも推定不要。ただしログの `resets_at` が過去なら、古い現在値として
表示せず、次のライブ取得を待つ。

`window_minutes` からウィンドウ種別を判定する（プランによって primary/secondary の割当が変わるため、
位置ではなく期間長で判定する）：

| window_minutes | 種別 |
|---|---|
| ≤ 720 (12h) | `5h` |
| ≤ 20160 (14d) | `weekly` |
| それ以上 (43800 ≒ 30.4d 等) | `monthly` |

**複数 CODEX_HOME 対応**: Codex は `CODEX_HOME` を切り替えることで仕事用・個人用のように
プロファイルを分けられる。この場合、**別ホーム = 別アカウント = 別枠の上限**である。

したがって次の方針を取る：

- 既定 `profiles: [{"path":"auto"}]` の `auto` は **`$CODEX_HOME`、無ければ `~/.codex` だけ**を指す。
  ディレクトリを探し回らない。ユーザーが名指ししていないホームを勝手に採用すると、
  **他人（別アカウント）の残量をメニューバーに出す**ことになりかねないため
- 複数使いたい場合は明示的に列挙する: `"profiles": [{"path":"~/.codex-work"}, {"path":"~/.codex-personal"}]`
- **列挙されたホームはそれぞれ独立したソースとして扱う。** 1つに畳んで「最も新しい記録を採用」
  としてしまうと、直近に使った方のアカウントの数字が他方の名前で出てしまう
- ホーム名は `~/.codex` なら `Codex`、それ以外は `Codex (~/.codex-work)` のようにパス付きで表示する
- `auto` で何も見つからず、かつ `~/.codex-*` が実在する場合は、
  「`~/.codex-work` を `sources.codex.profiles` に追加してください」とメニューに出す。
  黙って拾うのではなく、ユーザーに決めさせる

### 3.2 Claude Code — ローカル利用量キャッシュから実測値を取る

現在のClaude Codeは `~/.claude.json` の `cachedUsageUtilization` に、サービスから取得した
実際の利用率をキャッシュする：

```jsonc
"cachedUsageUtilization": {
  "fetchedAtMs": 1785654163063,
  "utilization": {
    "five_hour": { "utilization": 71, "resets_at": "2026-08-02T10:19:59Z" },
    "seven_day": { "utilization": 8, "resets_at": "2026-08-05T23:59:59Z" }
  }
}
```

互換フォールバックの特性：

| 項目 | 実測値 |
|---|---|
| トークン消費 | **0**（`num_turns: 0` / `total_cost_usd: 0` / `duration_api_ms: 0`。LLM ターンが発生しない） |
| 所要時間 | 約 1.1 秒（`--strict-mcp-config` なしでは約 2.0 秒。2.1.335 で実測） |
| 副作用 | セッションファイルは蓄積しない（`--no-session-persistence` でも明示する） |

キャッシュを一次データ源とし、`staleAfterSeconds` より古ければ採用しない。

`claude -p /usage --output-format json --strict-mcp-config --no-session-persistence` で実行する。
`/usage` は MCP サーバーを使わないが、指定しないとユーザーの MCP サーバーを起動し、
実行時間の半分近くがそこにかかる。これらのフラグを知らない古いCLIが `unknown option` で
起動を拒んだ場合は、フラグなしで一度だけ実行し直す。

現在のCLIは `/usage` に答える過程で `cachedUsageUtilization` を書き直す。そのため実行後は、
**実行開始以降に書かれたキャッシュ**（構造化JSON）とテキストの正規表現パース結果を併せて使う。
同じウィンドウが両方にあれば使用率の高い方を採る（テキストにはキャッシュにないモデル別の週次枠が
出ることがあり、効いている制約はそちらだから）。実行前からあった古いキャッシュはこの実行の回答
ではないので混ぜない。テキストの文言が変わってもキャッシュから値が取れ、どちらも認識できなければ
値なしとして扱う。

`sources.claudeCode.usageCommand` で設定：

```jsonc
"usageCommand": {
  "enabled": true,
  "path": "",                  // 空 = 自動検出
  "timeoutSeconds": 20,
  "minIntervalSeconds": 30,    // refreshSeconds と独立したスロットル
  "staleAfterSeconds": 900     // 直前の成功値を再利用してよい上限
}
```

**バイナリの解決**: メニューバーアプリを Finder から起動すると PATH が最小限になり
`~/.local/bin` が入らない。そのため `exec.LookPath` に加えて
`~/.local/bin/claude` / `~/.claude/local/claude` / `/opt/homebrew/bin/claude` /
`/usr/local/bin/claude`（Windows は `.exe`）を明示的に探索する。

**行のパース**: `<ラベル>: <N>% used · resets <日時>` を正規表現で拾い、
ラベルに `session` を含めば 5h、`week` なら weekly、`month` なら monthly に対応付ける。
同じウィンドウに複数バケット（例: `Current week (all models)` と `Current week (Opus)`）が
出た場合は**使用率が高い方**を採用する（実際に効く制約はそちら）。

**認識できない行は捨てる。** 出力フォーマットが変わったら「データなし」に落として
値なしとして扱う。読めない文字列から数字をひねり出して間違った残量を出すより良い。

**スロットルと劣化**: `minIntervalSeconds` 未満の再実行はスキップする（メニューの
「Refresh now」を連打してもプロセスが増えない）。実行に失敗した場合は
`staleAfterSeconds` 以内なら直前の成功値を再利用し、それを超えたら破棄して値なしとする。

### 3.3 Claude Code — 報告されない枠は推定しない

実測キャッシュは通常 5h と weekly を返す（プランによる）。標準の月次枠はないので、
**monthly をトランスクリプトから作り出さない**。将来キャッシュが実際に monthly グループを
返した場合のみ、実測枠として扱う。

**キャッシュも `/usage` も値を返さない枠は、推定せず `?` を表示する。**

0.6.0 より前は、トランスクリプトの加重トークンを**ユーザーが手で較正した上限値**と
比べて 5h / weekly を推定していた。これは廃止した。理由は2つある。

- 較正値も係数も Anthropic の非公開仕様に対する当て推量であり、実測と大きくずれた
  （実運用で「推定 0% 残 vs 実測 51% 残」という乖離が出た）
- サービスが正確な値を返すようになった今、**ユーザーに数値を較正させてまで
  推定を維持する理由がない**

トランスクリプトの走査自体は続ける。ただし用途は**期間ごとのトークン量の表示**だけで、
利用率の判断には一切使わない。

- 入力: `~/.claude/projects/**/*.jsonl` の `type:"assistant"` 行にある `message.usage`
  （`input_tokens` / `output_tokens` / `cache_creation_input_tokens` / `cache_read_input_tokens`）
  と `timestamp` / `message.model`
- 重複排除: `message.id` + `requestId` の組（セッション再開・サイドチェーンで同一行が複数ファイルに出る）
- 加重トークン: メニューと使用状況グラフに出す参考値
  ```
  weighted = modelWeight(model) × ( in×1 + out×5 + cacheCreate×1.25 + cacheRead×0.1 )
  modelWeight: opus=5, sonnet=1, haiku=0.2, その他=1
  ```

`weeklyMode` / `monthlyMode` は、このトークン集計の期間境界を決めるためだけに残る。

### 3.4 Cursor — ダッシュボードAPIに直接聞くしかない

Cursorだけは**ローカルに読めるものが何もない**。利用率をキャッシュするファイルはなく、
`cursor-agent` にも使用量を表示するサブコマンドがない（`status` は認証状態のみ）。
したがって Cursor のダッシュボードAPIへ直接問い合わせる。本アプリで唯一、
**サービスの中身を取りに行くためにネットワークを使うプロバイダ**である。

```
POST https://api2.cursor.sh/aiserver.v1.DashboardService/GetCurrentPeriodUsage
POST https://api2.cursor.sh/aiserver.v1.DashboardService/GetPlanInfo
Authorization: Bearer <token>
Connect-Protocol-Version: 1
Body: {}
```

**CLIのコマンド名**: 公式には **`agent`**（`curl https://cursor.com/install -fsS | bash`、
Windows は `irm 'https://cursor.com/install?win32=true' | iex`）。
`cursor-agent` はバージョン付きインストール先 `~/.local/share/cursor-agent/versions/…` に
由来するエイリアスで、実体は同じバイナリ。**案内文は `agent login` に統一する。**

**認証情報の在り処はOSで違う。ここを取り違えたのが最初の実装のバグだった。**
**CLIがキーチェーンを使うのは macOS だけで、Windows と Linux は `auth.json` に書く。**
Windowsで資格情報マネージャーをどんな名前で探しても見つからなかったのはこのため。

| OS | 一次 | フォールバック |
|---|---|---|
| macOS | キーチェーン `security find-generic-password` | `~/.cursor/auth.json` |
| Windows | `%APPDATA%\Cursor\auth.json` | `advapi32.CredReadW` → `CredEnumerateW` |
| Linux | `$XDG_CONFIG_HOME/cursor/auth.json`（既定 `~/.config/cursor/auth.json`） | `secret-tool lookup` |

`auth.json` は `{"accessToken": "...", "refreshToken": "..."}` という形。読むのは
`accessToken` だけ。ファイルはあるが `accessToken` が無い状態は「ファイルが無い」とは
別の障害なので、メッセージも分ける。

キーチェーン側のサービス名は `cursor-access-token` / アカウント `cursor-user`。
**Windowsのエントリ名は決め打ちにしない。** ターゲット名はCLIがどのkeychainバインディングで
ビルドされたかで決まり、公開ドキュメントも無くプラットフォーム間で一致しない。
そのため既知名の直接読み取りは**速い経路**としてだけ残し、外れた場合は
`CredEnumerateW(NULL, CRED_ENUMERATE_ALL_CREDENTIALS, …)` で全件を列挙して名前で拾う。
なお `CredEnumerateW` 自身のフィルタは「前方一致 + `*`」しか対応しないため、
`*cursor*` のような指定はできない。

拾う条件は**「cursor を含み、かつ token または access を含む」**とする。
`cursor` だけで一致させると、URLに cursor を含むリポジトリのgitパスワードを拾って
**Cursorのサーバーへ送りかねない**。見つからないことより悪い失敗になる。

**どのOSでも `sources.cursor.apiKey` と `$CURSOR_API_KEY` を最優先で見る。** 保存場所が
未公開で環境差があり、WSLへ入れたCLIの資格情報はWindows側から原理的に見えない以上、
トークン探索に依存しない経路を必ず残す。

トークンは読むだけで、設定ファイル・履歴・ログのどこにも書かない。送信先はCursorのホストのみ。
**アカウントが無ければソース自体を出さない。** 判定は独立した2つの信号を見る。

1. 上表の一次またはフォールバックでトークンが取れるか。macOSのキーチェーン確認は
   `-w` を付けずに存在だけを見るので、Cursorを使っていない人に許可ダイアログは出ず、
   リクエストも発生しない
2. `~/.cursor/cli-config.json` に `authId` / `authInfo` があるか（＝ログイン済みの印）。
   このファイルに秘密情報は無く、トークンをディスクから読むことはない

**片方だけでも成立すれば表示する。** 資格情報の名前解決は上記のとおり壊れうる一方、
ログイン済みの印は壊れない。トークンが読めないときに黙って消えると利用者は手の打ちようが
ないが、「no Cursor credential; run `agent login`」の行が出れば直せる。

**ウィンドウの対応付け**: Cursorの枠は請求サイクル単位で、それより短い枠は返ってこない。
したがって `monthly` にのみ写し、`resetsAt` は `billingCycleEnd` とする。

**どの数値を使うか（重要）**: レスポンスには互いに一致しない数字が複数入っている。
実測した例では次の3つが同時に返った。

```jsonc
"planUsage": {
  "includedSpend": 1008, "remaining": 992, "limit": 2000,   // 金額比だと 50.4% 使用
  "autoPercentUsed": 3.36, "apiPercentUsed": 0,
  "totalPercentUsed": 2.9217391304347826                     // = (3.36×100 + 0×15) / 115
},
"displayMessage": "You've used 14% of your included usage"    // どれとも一致しない
```

バッテリーに出すのは **`totalPercentUsed`** とする。そのうえで：

- **`includedSpend / limit` から百分率を作り直さない。** 上の例のとおり両者は50ポイント以上
  ずれる。別の尺度なので、フィールドが欠けたときの緩やかな代替にはならず、
  ただの誤った残量になる。`totalPercentUsed` が無ければ**枠なし**として扱う（§3.3 と同じ方針）
- **`displayMessage` はメニューの補足には出さない。** 3% と 14% が1行に並べば、
  Cursorが別々に持っている2つの数字ではなく、usagebat のバグに見える。
  百分率がまったく取れなかったとき（法人課金など）に限り、理由としてこの文言を出す
- `autoPercentUsed` / `apiPercentUsed` は内訳として `Detail` に持つ

**スロットルと劣化**: Claude の `/usage` と同じ考え方で、`minIntervalSeconds`（既定30秒）
未満の再取得はしない。失敗した場合は `staleAfterSeconds`（既定900秒）以内なら直前の成功値を
「前回の取得値」と明示して再利用し、超えたら破棄して値なしとする。
メニューの「今すぐ更新」はスロットルを無視して取りに行く。

**プロファイル**: 資格情報は1台につき1つで、2つ目のアカウントにするには
`agent login` をやり直して置き換えることになる。列挙するものが無いので、
Codex のような複数プロファイルは持たない。

### 3.5 ソースの優先順位

ウィンドウごとに次の順で決める：

1. ユーザーが明示的に更新を要求した場合は `/usage` を直接実行する
2. Claude Codeのローカル利用量キャッシュ
3. `/usage` が返した実測値またはその直前値（`staleAfterSeconds` 以内）
4. どれも無ければ `?`

すべてサービスの報告値であり、推定は存在しない。
トークン実数（in / out / cache / weighted）は 1〜4 のどれでも常に表示する。

### 3.6 ウィンドウ境界の決め方（Claude Code のトークン集計）

| ウィンドウ | 既定 | 備考 |
|---|---|---|
| `5h` | 直近アクティビティから遡る 5h ブロック | ccusage と同じ規則: 最初のエントリを時刻切り捨てしてブロック開始、5h 経過 or 5h 以上の無活動で新ブロック |
| `weekly` | ローリング 7 日 | 実際のリセット曜日はアカウント依存で不明なため。`calendar` + 曜日/時刻指定も可 |

### 3.7 Antigravity — CLI経由でGeminiの利用枠を取得

インストール済みの `agy` に `-p /usage --output-format json` を渡す。
Geminiのバケットから残量とリセット時刻を読み、実際に返った期間を表示する。
通常は取得結果を最大5分間再利用し、次のリセット時刻や手動更新に合わせて再取得する。
認証はCLIが管理する。

## 4. 表示設計

### 4.1 ドット絵バッテリー

すべての描画を **ドット（論理ピクセル）グリッド** 上で行い、最後に整数倍拡大する。
これにより拡大してもエッジがボケず、ドット絵の質感が保たれる。

バッテリースプライト（17 × 11 ドット）:

```
 0123456789...        ← x
0 ██████████████ ..    本体外枠 15 幅
1 █············█ ..
2 █············█ ..
3 █············█ ██    ← 端子 (2×5)
4 █············█ ██
5 █············█ ██
6 █············█ ██
7 █············█ ██
8 █············█ ..
9 █············█ ..
10██████████████ ..
```
- 内側 13 × 9 ドットが残量ゲージ領域。左から `remaining%` の比率で塗る
- 3×5 のピクセルフォントで `100` は 11 ドット幅 → 内側に左右 1 ドット余白で収まる

### 4.2 レイアウト（macOS: 横ストリップ）

既定のクラシックではラベルをバッテリーの**上**に置いて横幅を抑える。`side` は縦型電池の右にラベルと残量を配置し、`blocks` は残量を5個のブロックで示す。

```
 5H       WK       MO
▐███ 87▌ ▐██ 62▌ ▐█ 41▌
```
- セル = ラベル(3×5フォント2文字=7ドット) を 17 ドット幅の中央に配置
- セル高 = 5(ラベル) + 2(間隔) + 11(バッテリー) = 18 ドット
- アイコン全体 = 17×3 + 3×2(間隔) = 57 ドット幅 × 18 ドット高
- 論理サイズ 1pt/ドット → **57 × 18 pt**（メニューバー 22pt に収まる）、Retina では 2px/ドットで描画

### 4.3 レイアウト（Windows: 正方形スタック）

Windows のタスクトレイアイコンは **正方形固定（16/20/24/32 px）でテキストを添えられない**。
横ストリップは物理的に不可能なので、正方形用レイアウトを別に持つ。

- `stack`（既定）では2〜3件を16×16ドットに配置する。4件以上なら残量の少ない3件を優先する。横バー、ブロック、縦型電池の列などから選べる。数値はツールチップとメニューで確認する。
- `single` では最も残量の少ない1件を表示する。`stack` でも1件しかない場合は同じデザインを使う。リング、縦型電池などを選べる。

ICO は 16/20/24/32 px のマルチサイズで出力し、DPI スケーリングに追従させる。

### 4.4 表示モード（ユーザー選択）

| モード | 内容 |
|---|---|
| `both`（既定） | バッテリー枠 + 塗り + 残量%を重ねる |
| `battery` | バッテリーのみ（数字なし） |
| `percent` | 数字のみ（`87%`）。枠を描かない |

表示モードはmacOSとWindowsの1件表示に適用する。`percent` では数字だけで区別できるデザインを提示し、ゲージ専用のデザインを選択中なら一時的に `pixel` を使う。Windowsの複数件表示では表示モードを隠す。設定のプレビューと実際のアイコンは同じ描画処理を使う。

設定バージョン13では従来の `planner.theme` から3つのデザインを引き継ぐ。Windowsの1件表示で同じ見た目だった `compact` は `minimal` にまとめる。移行後はクイック表示のテーマと独立して変更できる。

### 4.5 配色

メニューバー／タスクバーのライト・ダークをOSから判定し、テーマ別の配色を使う。
キャラクターの表情は使用量・残量によって変化させない。ツールを多く使ったことを
否定的に評価する印象を避け、残量の状態表現はバッテリー、数値、配色、グラフだけが担う。
サービス略号と期間は役割を分け、`CL`/`CX`/`CU` はサービス色、`5H`/`WK`/`MO`
はすべて同じ高コントラストな期間色で描く。

| 要素 | ライト | ダーク |
|---|---|---|
| Claude (`CL`) | `#A94F32` | `#E58A68` |
| Codex (`CX`) | `#087567` | `#52C7B8` |
| Cursor (`CU`) | `#6D28D9` | `#A78BFA` |
| 期間 (`5H/WK/MO`) | `#25272B` | `#F2F2F2` |
| accent（残量 ≥ 50%） | `#15803D` | `#4ADE80` |
| accent（残量 ≥ 20%） | `#A16207` | `#FACC15` |
| accent（残量 < 20%） | `#BE123C` | `#FB7185` |
| 不明（`?`） | `#52525B` | `#A1A1AA` |
| 数字（塗りの上） | `#F8FAFC` | `#101010` |

しきい値・色はすべて設定可能。

### 4.6 メニュー（右クリック）

```
Claude Code  —  reported by /usage      ← 見出し（無効項目）
  5h        51% left  ·  resets in 3h33m (19:19)
      in 229 · out 158.0K · cache 17.7M · weighted 15.2M
  Weekly    94% left  ·  resets in 3d17h (Thu 08:59)
      in 331 · out 228.4K · cache 22.2M · weighted 21.1M
──────────
Codex (~/.codex-work)  —  plan: team    ← ホームごとに独立した見出し
  Monthly  100% left  ·  resets Aug 30 12:47
      latest session: in 61.1K · out 402 · cache 49.4K
──────────
Cursor  —  live via Cursor · plan: Pro · on-demand $0.00 / $50.00
  Monthly   97% left  ·  resets Sep 7 14:39
──────────
今すぐ更新
設定…
再起動
終了
```

アイコンに出すサービスと期間、表示形式、言語は設定画面で選ぶ。トレイメニューは残量の確認用であり、設定のチェックボックスを並べると項目が残量表示より長くなる。

## 5. 実装方針

### 5.1 言語

実装言語は **Go**。理由:
- 単一バイナリで配布でき、常駐部分に追加のランタイムが不要
- macOS は cgo で Objective-C を直接叩ける／Windows は syscall のみで完結
- JSONL の逐次パースが速く、メモリフットプリントが小さい（常駐前提で重要）

UI文字列は英語と日本語を持ち、`language` が `auto` の場合はOSの優先言語を使う。
設定値、プロトコル名、プロバイダから返る生の診断文は互換性と調査のしやすさを優先して英語のままとする。

### 5.2 トレイ実装

**プラットフォームごとに別バックエンド**とし、共通インタフェース `tray.Backend` で抽象化する。

- **macOS: 自前 cgo + Objective-C**（`NSStatusItem` / `NSMenu`）
  既製の `fyne.io/systray` は内部で `[image setSize:NSMakeSize(16,16)]` と
  **16×16pt 固定**にしてしまい、横長ストリップが潰れる。4.2 のレイアウトが成立しないため自前実装する。
  UI 操作は必ずメインスレッドで行う。メインスレッド上の `NSTimer` から Go 側の
  tick 関数を呼び、そこで最新スナップショットを反映する（ロック競合と
  `dispatch_async` の非同期性を排除するため）。
- **Windows: `fyne.io/systray`**
  正方形アイコンしか許されないプラットフォームなので上記の制約が問題にならず、
  `Shell_NotifyIcon` 周りを自前実装する利益がない。
  クイック表示と固定表示はトレイのメッセージループと同じスレッドで Win32 ウィンドウを作り、
  WebView2 を埋め込む。表示要求が来るまで WebView2 は起動しない。
  クイック表示の高さは macOS と同じく中身に合わせ、240〜605 の範囲で伸縮する。
  ページからのメッセージはクイック表示だけで許可し、高さの数値以外は無視する。
  クイック表示はフォーカスを失うと閉じる。固定表示は最前面に置き、
  移動・リサイズ後の位置と大きさを `%LOCALAPPDATA%\usagebat\widget.json` に保存する。
  開き直しに備えて閉じた画面を10秒間だけ非表示で保持し、トレイ終了時は即座に解放する。
  WebView2 は専用のデータフォルダ `%LOCALAPPDATA%\usagebat\WebView2` と InPrivate モードを使い、
  起動できない場合は既定のブラウザで開く。

### 5.3 更新ループ

- 既定 60 秒間隔（設定可）でプロバイダを実行 → `Snapshot` を生成 → アトミックに差し替え
- プロバイダは**並列**に実行する。各サービスは独立しているので、更新にかかる時間は合計ではなく
  最も遅いプロバイダ（`agy` の約 4.6 秒）で決まる。1 回の更新では各プロバイダを 1 つの goroutine で
  1 回だけ呼び、全員が終わるまで次の更新を始めない。これにより、プロバイダが呼び出し間に持つ
  非同期化されていない状態に複数の goroutine が触れることはなく、同じサブプロセスが重複して
  起動することもない
- 300ms を過ぎても終わらないプロバイダがある間は、終わった分だけで途中経過を描く。未完了の
  プロバイダは前回の値を表示する（前回値がなければ表示しない）。キャッシュだけで済む通常の更新は
  300ms 以内に終わるので、途中経過で描き直すことはない。履歴の記録と通知は全員そろってから 1 回だけ行う
- ファイル読み込みは **追記分のみの増分読み** （path → offset/size/mtime をキャッシュ）。
  トランスクリプトは追記専用なので、常駐中の CPU コストはほぼゼロになる
- 走査対象は `monthly` のルックバック期間 + 余裕（既定 35 日）以内に更新されたファイルのみ

### 5.4 パッケージ構成

```
cmd/usagebat/main.go        エントリポイント（メインスレッド確保、更新ループ、メニュー配線）
internal/model/                  Snapshot / SourceStatus / WindowStatus など共通型
internal/config/                 設定の読み書き・既定値・保存先解決
internal/appbundle/              go install版からmacOS .appを安全に生成
internal/i18n/                   OS言語判定・英語／日本語カタログ
internal/notify/                 banked reset期限判定・永続的な重複防止
internal/provider/               Provider インタフェース
internal/provider/claudecode/    利用量キャッシュ・/usage・トークン集計
internal/provider/codex/         Codexライブ制限 + rollout jsonlフォールバック
internal/provider/cursor/        CursorダッシュボードAPI + OS資格情報ストア読み取り
internal/render/font.go          3×5 ピクセルフォント
internal/render/battery.go       スプライト描画 / ストリップ・スタックレイアウト
internal/render/ico.go           Windows 用 ICO エンコーダ（マルチサイズ）
internal/tray/                   Backend インタフェース + darwin(cgo) / windows 実装
```

### 5.5 設定ファイル

保存先は `os.UserConfigDir()` 基準:
- macOS: `~/Library/Application Support/usagebat/config.json`
- Windows: `%AppData%\usagebat\config.json`

初回起動時に既定値で自動生成する。

通知済み状態は同じディレクトリの `state.json` に分離して保存する。reset IDそのものは保存せず、
プロファイル・reset ID・期限から作った短いハッシュと通知済み閾値だけを保持する。

### 5.5.1 設定画面

設定画面はローカルのWebページ（127.0.0.1、トークン→Cookie）で、タブは5つ。

- **概要**: サービス・アカウントごとの現在の残量・リセット・最終取得時刻・エラーと復旧方法、
  今すぐ更新。グラフは `overview` の範囲と期間で、記録のある全系列をサービス順に描く。
  残量線は記録の空白（記録間隔の4倍か1時間の長い方）で切り、ヒートマップは全サービス共通の尺度で、
  記録のない時間帯は枠だけのマスにする。
- **一般**: サービスごとに「取得する」「アイコンに表示」（アカウント別も）、自動／手動の期間選択、
  並び替え。取得を1つ以上、アイコンを1サービス以上残す。報告のない期間は選択肢に出さない。
- **アカウント**: `~/.claude-*` と使用済みの `~/.codex-*` を候補として提示し、ワンクリックで追加。
  パスは存在・重複・（Codexは）sessionsの有無を確認してから保存する。CLIパスとタイムアウトもここ。
  CursorのAPIキーは設定ファイル専用で、画面には設定の有無しか出さない。
- **通知とデータ**: 親スイッチがオフの間は配下の入力を無効化。テスト通知、履歴ファイルの場所・サイズ・削除、
  更新確認の状態（確認中・失敗・最終確認）と今すぐ確認。
- **外観**: ライト／ダーク両方のアイコンプレビュー、HEX入力、既定に戻す、塗りつぶし上の文字のコントラスト。

変更は一件ずつ順に送り、拒否は理由（`config.Problem`）を表示言語で返す。グラフを変えない変更では
グラフを除いた軽いページを取り直し、プロバイダの再構築は取得設定が変わったときだけ行う。

### 5.6 banked reset期限通知

- Codex app-serverの `account/rateLimits/read` が返す所持数を正とし、明細で分かる最短期限を対象にする
- 既定閾値は168時間（7日）と24時間。reset・閾値ごとに一度だけ通知する
- 複数閾値を過ぎた状態で起動した場合は最も緊急な通知を1件だけ出し、該当済み閾値をまとめて記録する
- 通知は案内のみでbanked resetを消費せず、Codexセッションも作成しない
- macOSはUser Notifications、WindowsはWinRT Toastを直接使い、シェルやPowerShellを起動しない
- 明細または期限を取得できないフォールバック状態では、誤通知を避けるため通知しない

### 5.7 残量しきい値通知の重複防止

アイコンに出している枠だけを対象に、枠ごと・しきい値ごとに一度だけ通知する。

**重複防止キーにリセット時刻を含めない。** 同じ枠でも取得元によってリセット時刻の表現が
違う（Claudeのキャッシュは RFC3339 で秒まで、`/usage` は分まで、Codexは残り秒数からの逆算）。
キーに含めると、キャッシュ期限切れや手動更新で取得元が切り替わるたびに「別の枠」と見なされ、
同じ通知が繰り返される。

キーは **ソース + ウィンドウ** のみとし、「どの枠に対して通知したか」は状態側に
`windowResetsAt` として持つ。枠が入れ替わったかは、**新しく報告されたリセット時刻が
記録済みのそれより5分以上先か**で判定する。実際の枠更新は最短でも5時間動くので取りこぼさず、
数十秒のずれは吸収できる。

1回の判定で同じキーのイベントを2つ作らない。通知は配信できて初めて記録されるので、
同じバッチ内の重複はそのまま通知2件になる。

## 6. 設定スキーマ（既定値）

```jsonc
{
  "version": 13,
  "planner": { "theme": "pixel", "compareAccounts": false, "days": 127, "forecast": false, "spike": false, "weekly": false },
  "language": "auto",              // auto | en | ja
  "displayMode": "both",           // both | battery | percent
  "displaySources": ["claude-code", "codex", "cursor", "antigravity"],
  // アイコン・メニュー・概要グラフでのサービスの並び順
  "serviceOrder": ["claude-code", "codex", "cursor", "antigravity"],
  "displayLimits": {
    "claude-code": { "autoShortest": true, "windows": ["5h"] },
    "codex": { "autoShortest": true, "windows": ["5h"] },
    // Cursorは請求サイクル枠しか返さないので、明示指定の既定もmonthly
    "cursor": { "autoShortest": true, "windows": ["monthly"] },
    "antigravity": { "autoShortest": true, "windows": ["5h"] }
  },
  "refreshSeconds": 60,
  "icon": {
    "dotSize": 1.2,                // 1 ドットあたりの pt（macOS）
    "pixelScale": 2,               // 描画時の px/ドット
    "windowsLayout": "stack",      // stack | single
    "macStyle": "pixel",          // pixel | minimal | compact | blocks | side | lcd
    "windowsStyle": "pixel",      // pixel | minimal | blocks | vertical | ring | lcd
    "windowsStackStyle": "pixel"  // pixel | minimal | compact | blocks | columns | lcd
  },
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
    "warnBelow": 50, "criticalBelow": 20
  },
  "notifications": {
    "bankedResetExpiry": {
      "enabled": true,
      "thresholdHours": [168, 24]
    },
    "limitThresholds": {
      "enabled": true,
      "percents": [50, 20]
    }
  },
  "updateCheck": { "enabled": false, "intervalHours": 24 },
  "history": { "enabled": true, "intervalMinutes": 5, "retentionDays": 30 },
  // 概要タブのグラフ。アイコンの選択とは独立（アイコンは監視対象、グラフは振り返り）
  "overview": { "rangeDays": 7, "windows": ["5h", "weekly", "monthly"] },
  "sources": {
    "claudeCode": {
      "enabled": true,
      "profiles": [{ "path": "auto", "label": "", "short": "" }],
      "usageCacheFile": "",        // 第1プロファイル用の旧形式上書き
      "projectsDir": "",           // 第1プロファイル用の旧形式上書き
      "weeklyMode": "rolling",     // rolling | calendar
      // キャッシュ期限切れ・手動更新時のライブ取得。トークン消費ゼロ。
      "usageCommand": { "enabled": true, "path": "", "timeoutSeconds": 20,
                        "minIntervalSeconds": 30, "staleAfterSeconds": 900 },
      "weights": { "output": 5, "cacheCreation": 1.25, "cacheRead": 0.1,
                   "models": { "opus": 5, "sonnet": 1, "haiku": 0.2 } }
    },
    "codex": {
      "enabled": true,
      "path": "",                 // 空 = Codex CLIを自動検出
      "timeoutSeconds": 15,
      "profiles": [{ "path": "auto", "label": "", "short": "" }]
    },
    "cursor": {
      "enabled": true,
      "timeoutSeconds": 15,
      "minIntervalSeconds": 30,   // refreshSeconds と独立したスロットル
      "staleAfterSeconds": 900,   // 直前の成功値を再利用してよい上限
      "apiKey": "",               // 空 = $CURSOR_API_KEY、次にOS資格情報ストア
      "endpoint": ""              // 空 = $CURSOR_API_ENDPOINT、次にCursorの既定
    },
    "antigravity": { "enabled": true }
  }
}
```

## 7. アイコンに出す値の集約

既定の `autoShortest` では、サービスごとに実在する最短枠を1つ選び、別セルで表示する。
たとえばClaudeの5h枠は `CL5H`、Codex Teamの月次枠は `CXMO`、Cursorの請求サイクル枠は
`CUMO`、AntigravityのGemini 5h枠は `AG5H` となる。
Codexに複数アカウントがある場合は、アカウントごとに別セルで表示する。
設定された `short` を `CX` の代わりに描き、アカウントを見分けられるようにする。
アイコンに表示するサービスは設定で選べる。
固定期間も `displayLimits` によりサービスごとに独立し、Claudeを5h、Codexをmonthlyのように
別々に指定できる。
バッテリーとして意味があるのは「あと何ができるか」なので、最も逼迫した制約が正しい。
ソース別の内訳はメニューで見せる。

## 8. 0.8.0 の予測と作業記録

- 現在の残量は引き続き各サービスの報告値だけを使う。履歴の各枠に測定時刻 `o` とリセット時刻 `x`（Unix秒）を加えた。過去の記録はチャートに利用できる。推定時は同一アカウント・同一枠の異なる測定時刻を3点以上使い、20〜35分間の減少ペースを計算する。残量増加、測定間隔が16分超、リセット時刻の差が2分超の場合は、そこから前を使わない。
- `internal/insights` の判定をダッシュボード、CLI、MCP、通知で共用する。指定時間内に上限到達の見込みがある場合を `short`、全報告枠に根拠がある場合を `fits`、その他を `unknown` とする。稼働曜日は日曜日を最下位ビットとした7ビットで保持する。
- 追加の通知は既定で無効。急増は直近約15分で3ポイント以上かつその前の観測区間の平均ペースの3倍以上。回復は予約した枠のリセット時刻を過ぎてから、次の期間に残量があることを確認する。送信が受理されたときに予約を消す。
- クイック表示の残量タブは `planner.compareAccounts` が true なら全アカウントの残量バーとリセット日時を同じ形式で並べる。既定の false では選択した1件を詳しく表示する。設定とダッシュボードは同じ値を読み書きする。
- 表示は既存の認証付きループバックサーバー上の `/planner/` 配下にまとめる。クイック表示と固定表示には macOS で WKWebView、Windows で WebView2 を使う。ダッシュボードは既定のブラウザで開く。右クリックのメニューは独立している。マスコットの反応は残量に依存しない。
- 作業記録は `work.json` に最大200件。開始・終了時は操作後の再取得を待つ。活動分析は要求時だけ各アカウントの直近7日分を読み、最大192 MiB・3万件・15秒で打ち切る。テキスト本文を返さず、計測できたトークン数と明示された属性を返す。別PCの履歴の取り込みと統合はブラウザのメモリ内だけで行う。
- `usagebat mcp` は stdio に限定し、`prompt` と同様に保存済みのレポートを読む。外部CLIを再帰的に起動しない。

## 9. スコープ外

- Linux 対応（`tray.Backend` の実装を足せば入る構造にはする）
- 未報告の枠を合成すること、トークン数から利用枠の割合を逆算すること
