# テスト仕様書

更新日：2026年12月9日

MICHICAの自動テストの前提条件・操作・期待結果と、実行方法を記載します。実行結果とブラウザ確認の記録は [VERIFICATION.md](VERIFICATION.md) に分けています。

## 1. 構成と前提

| 層 | 実装ファイル | 実行環境 | 外部接続 |
|---|---|---|---|
| 通信処理 | `frontend/src/api.test.ts` | Vitest / jsdom | `fetch` をモック |
| 画面操作 | `frontend/src/App.test.tsx` | React Testing Library / user-event / jsdom | APIとCreature描画をモック |
| 育成ルール | `backend/internal/game/game_test.go`, `balance_test.go` | Go標準testing | DB不要。実際のactions.jsonを使用 |
| API入力・Cookie | `backend/internal/api/validation_test.go`, `password_test.go` | Go標準testing / httptest | DB不要 |
| API結合 | `backend/internal/api/integration_test.go`, `contracts_test.go`, `stock_test.go`, `password_test.go`, `sql_injection_test.go` | Go / httptest / 実MySQL 8.4 | 専用テストDBが必要 |
| 素材整合性 | `tools/verify-assets.py` | Python / Pillow | 実際のPNG・マニフェストを使用 |
| 配信経路の確認 | `tools/smoke.py` | Python標準ライブラリ | 起動済みNginx / API / MySQL |

フロントエンドはNode.js 22、バックエンドはGo 1.25を前提とします。依存バージョンは `package-lock.json` と `go.sum` に記録しています。テストランナーの説明は [Vitest公式ガイド](https://v4.vitest.dev/guide/) を参照してください。

画面テストは実際のReactコンポーネントをMemoryRouter内で動かし、ボタンの操作・表示・送信内容を確認します。Canvasやブラウザのレイアウトはjsdomでは検証しません。起動処理は `main.tsx`、ルーティングは `App.tsx`、共通レイアウトと状態は `app/`、各画面と育成処理は `features/` に分けています。

## 2. 実行方法

### DBなしで実行

依存を準備済みなら、ルートで `python tools/check.py` を使えます。文書リンク・Go書式・以下の画面テストとビルド・Goテストとvet・素材検証を順番に実行します。
専用DBを設定したリリース確認は `python tools/check.py --with-db`。通常実行では環境変数にDSNが残っていてもDB試験をスキップします。
分割後のカバレッジは `App.tsx` と `app/`・`components/`・`features/`・`lib/`・`api.ts` が対象です。Canvas合成とCSSは含めません。

プロジェクトルートからPowerShellで実行します。

```powershell
Push-Location frontend
npm ci
npm test
npm run build
Pop-Location

Push-Location backend
Remove-Item Env:TEST_DATABASE_DSN -ErrorAction SilentlyContinue
go test ./... -v -count=1
go vet ./...
Pop-Location
```

`npm test` は31件を1回実行して終了します。`npm run test:watch` は変更を監視します。Goは単体テストと長期シミュレーションを実行し、DB結合テストを `SKIP` と表示します。**DBテストのSKIPは、結合テストの合格には含めません。**

### 実MySQLの結合テスト

空の専用DB（例：`michica_test`）と、そのDBだけを操作できるユーザーを準備します。接続ユーザーには、テーブル作成・変更とデータの読込・追加・更新・削除の権限が必要です。

```powershell
Push-Location frontend
npm run build
Pop-Location

Push-Location backend
$env:TEST_DATABASE_DSN='testing:test-password@tcp(127.0.0.1:3306)/michica_test?parseTime=true&loc=UTC&charset=utf8mb4'
go test ./... -v -count=1
Pop-Location
```

接続情報は手元のテストDBに合わせます。OGPの結合テストが本番HTMLを読み込むため、先にフロントエンドをビルドしてください。

- `TEST_DATABASE_DSN` 未指定：DB結合テストを明示的にスキップ。
- 不正なDSN、またはDB名が `_test` で終わらない場合：DB初期化前に失敗。
- 各fixtureは対象DBのアプリテーブルを初期化し、公式研究室を作成。テスト用データは実行後にも残ります。
- 同じDBを使うテストを別プロセスから同時実行しないでください。DB結合テストでは `t.Parallel()` を使用しません。
- `-count=1` でGoのテスト結果キャッシュを使わず実行します。

### Docker Composeで実行

```sh
docker compose -f compose.test.yaml up --build --abort-on-container-exit --exit-code-from tests
docker compose -f compose.test.yaml down -v
```

`michica-tests` 専用プロジェクトのMySQLを使用します。テスト用イメージのビルドでフロントエンドのテストと本番ビルドを行い、その後Goテストを実行します。前半が失敗するとイメージのビルドが失敗します。後半はGoテストの終了コードを返します。

2026年12月9日に専用Compose環境でコンテナ内の試験を実行し成功しました。実施環境とKubernetesの確認範囲は [対応記録](reports/2026-12-09-kubernetes.md) を参照してください。

### 対象を絞って実行・レポートを作成

```powershell
Push-Location frontend
npm test -- src/App.test.tsx
npm run test:coverage
Pop-Location

Push-Location backend
go test ./internal/api -run TestMySQLContracts -v -count=1
go test ./... '-coverpkg=./internal/...' '-coverprofile=coverage.out' -count=1
go tool cover '-html=coverage.out' -o coverage.html
$env:SIMULATION_REPORT='../docs/testing/reports/simulation-results.json'
go test ./internal/game -run TestTenYearSimulation -v -count=1
Remove-Item Env:SIMULATION_REPORT
Pop-Location
```

API結合テストを絞る場合もDSNが必要です。PowerShellではパスを含む `-coverpkg=...`・`-coverprofile=...`・`-html=...` を上記のように引用符で囲みます。フロントエンドのHTMLレポートは `frontend/coverage/index.html`、JSON集計は `frontend/coverage/coverage-summary.json` です。集計対象は `api.ts`・`App.tsx`・`app/`・`components/`・`features/`・`lib/`。Canvas・CSS・起動処理を含むアプリ全体の網羅率ではありません。

## 3. フロントエンドの仕様（31件）

### 通信処理：`api.test.ts`（13件）

各テストでCSRF状態を初期化し、モックしたHTTP応答を返します。

| ID | 操作・入力 | 期待結果 |
|---|---|---|
| F-API-01 | 研究室をGET | `/api/` 配下へ送信し、Cookie指定が `same-origin`、応答JSONを返す |
| F-API-02〜04 | CSRFを更新後、POST / PATCH / DELETE | 最新CSRFとJSONのContent-Type・本文を送る |
| F-API-05〜10 | HTTP 400 / 401 / 403 / 409 / 429 / 500 | サーバーの理由とステータスを持つエラーを返す |
| F-API-11 | HTTP 503で理由なし | `APIError` と日本語の代替メッセージを返す |
| F-API-12 | HTTP 502でHTML本文 | JSON解析例外を露出せず、日本語の通信エラーを返す |
| F-API-13 | fetchがネットワーク例外 | Promiseを失敗させ、成功したデータとして返さない |

### 画面操作：`App.test.tsx`（18件）

共通前提は匿名セッション・4択・最大4ストック・4時間ごとに1回分回復です。残数があれば続けて使え、日付では回復しません。API応答の順番はテストで制御し、実際の待ち時間なしで通信の競合を再現します。

| ID | 前提・操作 | 期待結果 |
|---|---|---|
| F-UI-01 | 初期接続が失敗し「もう一度接続する」を押す | エラーから復旧し、CSRFを設定して研究室を表示 |
| F-UI-02 | 応答保留中に選択肢をダブルクリックし、その後成功を返す | 正しいofferId/actionIdでPOSTは1回。送信中は全4択を無効化。成功後は反応・残り3回を表示し、次のお世話をすぐ選べる |
| F-UI-03 | 別タブで使い切ったことを示す409エラーを返す | エラーを残し、再取得したストック0・回復待ちを反映 |
| F-UI-04 | ストック0を表示 | 4択を隠し、次の1回分までのタイマーを表示 |
| F-UI-05 | 匿名でお気に入りを押す | ログイン案内を表示し、お気に入りAPIには送信しない |
| F-UI-06 | 研究室取得が見つからないエラー | 画面に取得エラーを表示 |
| F-UI-07 | 進化→お世話→進化の順に切り替える | それぞれの型の記録だけを表示し、描画が壊れない |
| F-UI-08 | 選択中の進化タブを再度押す | 表示済みの記録が消えない（今回修正した不具合の回帰テスト） |
| F-UI-09 | 進化の応答を保留し、お世話へ切り替えた後で進化が返る | 古い応答で表示・続きのカーソルを上書きしない |
| F-UI-10 | 切り替え前の通信が遅れて失敗する | 古いエラーを現在のタブに表示しない |
| F-UI-11 | 「もっと前の記録を読む」を押す | `before` にカーソルを送り、記録を末尾に追加。末尾に達したらボタンを消す |
| F-UI-12 | 時刻を進めず4回操作 | 残り4→3→2→1→0。毎回新しいofferIdと反応を表示。残数がある間は連続使用でき、0回で4択を隠す |
| F-UI-13〜14 | 登録 / ログイン画面で空白・全角英数字・日本語・9文字・絵文字を入力して送信 | 半角英数字・記号10〜72文字の案内を表示。各入力が不正となりAPIへ送信しない。入力上限は72文字 |
| F-UI-15〜16 | 登録 / ログイン画面で半角英数字と半角記号全32種類を含むパスワードを入力して送信 | 大文字・小文字を変えず正しい本文を送信。セッションを再取得して研究員手帳へ移動 |
| F-UI-17〜18 | 残り0回 / 1回で回復時刻に到達。端末時計を2030年、サーバーを2026年に設定 | 初期表示は04:00:00。回復時刻に自動取得して1回 / 2回に増え、4択が有効。次の4時間タイマーを表示 |

`F-UI-03` はAPI関数をモックするため、画面ではエラー処理と再取得を確認します。HTTP 409そのものの扱いは `F-API-08` とGoの結合テストで確認します。

## 4. Go単体テストの仕様

### API入力：`validation_test.go`

| テスト関数 | 入力・操作 | 期待結果 |
|---|---|---|
| `TestDecode`（12条件） | 正常JSON、charset指定、末尾空白 | 正常にデコード |
| 同上 | Content-Typeなし、フォーム形式 | HTTP 415相当のエラー |
| 同上 | 壊れたJSON、不明フィールド、2個目の値、末尾不正文字、型不正、空本文、8KiB超 | HTTP 400相当のエラー |
| `TestRoomInput`（8条件） | 空白除去、日本語で名前60・生命体名40・説明600文字 | 正常。前後空白を除去し、文字数をバイト数と混同しない |
| 同上 | 空の名前、空の生命体名、各上限超過、NUL | 入力を拒否 |
| `TestSessionCookie` | Secure設定をfalse / trueにしてCookie生成 | 名前・値・Path・HttpOnly・SameSite=Lax・180日期限が一致し、Secureは設定を反映 |

### パスワード：`password_test.go`

ゲームのパスワードはASCII 0x21〜0x7Eの半角英数字・記号、10〜72文字とします。引用符・バックスラッシュ・セミコロンなどを含む半角記号32種類も有効です。空白・制御文字は許可しません。入力をトリム・全角変換・小文字化せず、不正な文字はそのまま拒否します。既存形式を受け入れる互換処理は設けません。

| テスト関数 | 入力・操作 | 期待結果 |
|---|---|---|
| `TestPasswordPolicy`（22条件） | 英数字混在・英小文字のみ・英大文字のみ・数字のみ・72文字・記号・ハイフン・アンダースコア | 有効 |
| 同上 | 空、9文字、73文字、空白、改行、タブ、NUL、日本語、全角英字、全角数字、アクセント付き文字、絵文字 | 無効。前後の空白も拒否 |
| `TestAuthRejectsInvalidPassword`（2経路） | 登録 / ログイン処理へ末尾空白入りを直接渡す | DBアクセスやパスワード照合の前にHTTP 400相当で拒否 |
| `TestPasswordASCII`（ASCII全128文字） | 各ASCII文字を10文字並べて検証 | 0x21〜0x7Eのみ有効。全32種類の半角記号を許可し、空白・制御文字・DELを拒否 |

### 育成：`game_test.go`, `balance_test.go`

| テスト関数 | 前提・操作 | 期待結果 |
|---|---|---|
| `TestAllowance`（10条件） | 満タン・残数あり・午前0時・4時間直前/ちょうど・8/12/16時間・長期放置・回復端数 | 残数が正なら即時使用可能。4時間ごとに1つ、最大4まで回復。満タンでタイマーなし。日付リセットなし |
| `TestStockConsumption` | 1時間ずつずらして4回消費、4時間直前/ちょうど、長期放置後に満タンから消費 | 途中消費で回復時刻を延期しない。空なら拒否。満タンで回復停止し、次の消費から新しい4時間を開始 |
| `TestMergeStock` | 両者が一部消費・片側満タン・片側0・両側満タンを統合 | 消費分を合算し最大4。満タン未満では遅い回復時刻を維持 |
| `TestChoicesAndConditions` | 固定乱数で4,000回抽選。器官・性格・累計・日齢・季節の条件を変更 | 毎回重複なし4択、負または未知を1つ以上含む。公開JSONに内部の分類・効果・重み・条件・変異補正を含めない。条件付き行動の解放条件が一致 |
| `TestHatchAndReadaptation` | 3回のお世話、その後お肉100回→なでる200回 | 3回目に孵化。後の行動に応じて筋力傾向が減り、親愛傾向が増える |
| `TestCrowdDoesNotAccelerateWithoutTime` | 同一時刻に10,000回、その後6時間経過 | 同一時刻では孵化以外の変異を進めず、6時間後は変異可能 |
| `TestExclusiveNegativeAdaptation` | 正の刺激または負の刺激をそれぞれ3,000回 | 防御的な限定形態は正の刺激だけでは現れず、負の刺激では到達可能 |
| `TestTenYearSimulation` | 固定PCG乱数で4方針×10年×365日×1日4回 | 全58,400回で遺伝子が有効、パラメータが有限かつ絶対値100以内。各方針で1,000以上の記録上の遺伝子変化、最終年も100回以上変化。角・目・口の変化頻度に方針差が出る |

長期シミュレーションは時間を進めた育成エンジンの検証です。実時間で10年間稼働した結果や、多人数の分散負荷試験を示すものではありません。

## 5. 実MySQL結合テストの仕様

共通fixtureは公式研究室と独立したCookie Jarを作成します。時刻は当日のJST 06:00を基準に注入し、テスト内で進めます。HTTP通信・セッション・トランザクション・行ロック・JSON保存は実装をそのまま使います。

### `TestMySQLContracts`（9シナリオ）

| ID / サブテスト名 | 操作 | 期待結果 |
|---|---|---|
| DB-01 `anonymous permissions` | 匿名で手帳取得・作成・更新・お気に入り追加/解除 | すべて401 |
| DB-02 `origin and CSRF rejection does not consume offer` | 異なる/欠落Origin、欠落/偽造CSRFで育成 | すべて403。選択肢が維持され、その後の正規育成は成功 |
| DB-03 `simultaneous first room access keeps one offer` | 同じ参加者が未閲覧の研究室を12並列GET | 全応答のofferIdが一致し、参加レコードは1行 |
| DB-04 `midnight preserves stock and timer` | 23時に4回消費→午前0時→翌3時直前/ちょうど | 午前0時でも0回。4時間ちょうどに1回分だけ回復。使うと再び0回、次はさらに4時間後 |
| DB-05 `registered nonowner and favorites` | 登録した別の人が更新。お気に入りを2回追加→手帳→解除 | 更新403、owner=false。重複登録せず手帳に1件。解除後は手帳から消える |
| DB-06 `login merges stock without resetting recovery` | アカウントで1回→2時間後に匿名端末で1回→ログイン | 残り2回をすぐ使用可能。進行中タイマーは遅い方を維持し、既存端末も同じ残数 |
| DB-07 `session rotation and invalid login` | 登録、ログアウト、存在する/しないメールで誤パスワード | 登録でCookieとCSRFが変わり旧セッションを削除。両方の誤ログインは同じ401理由。認証状態にならない |
| DB-08 `history pagination and public fields` | お世話履歴23件を準備し、20件＋続きを取得 | ID降順で20件・3件に分割し重複なし。末尾next=0。公開フィールドはid/name/reaction/animation/atのみ |
| DB-09 `rate limit persists and recovers next minute` | 分間上限2で連続取得→ハンドラー再生成→1分進める | 上限超過429・Retry-After=60。再生成後も制限継続。次の分は200。no-store/nosniff/DENYヘッダーあり |

### `TestMySQLStock`（5シナリオ）

| ID / サブテスト名 | 操作 | 期待結果 |
|---|---|---|
| DB-T01 `official and private rooms recover one at a time` | 公式・作成ルームで各4回連続消費→4時間直前/ちょうど→8時間→2回連続消費→長時間放置 | 初回4、4時間で1、8時間で2。残数はすぐ使用可能。未消費の4択を維持。最大4、満タンから使うと新しい4時間。1日4回の上限なし |
| DB-T02 `consumption reload and restart preserve timer` | 1回消費→1時間後に1回消費→5回閲覧→登録→ハンドラー再生成→ログアウト→回復時刻 | 残り2回と最初の回復時刻を維持。予定時刻に3回へ増える |
| DB-T03 `one recovered charge cannot be consumed twice` | 全消費→4時間後の1回分を16並列で消費 | 成功1件・残り409。残数0、累計5回、次はさらに4時間後 |
| DB-T04 `legacy migration` | 専用DBで旧スキーマと残り3/0相当を再現し、Store.Openを2回実行→午前0時→4時間後 | データを保って新列へ移行。繰り返しても変化なし。残り3は即時利用可、0は午前0時でも0、4時間で1。新規は満タン |
| DB-T05 `interrupted legacy migration` | 新列だけが追加された未完了の移行を再現 | 未変換のNULL行を移行し、通常の移行と同じ残数・タイマーになる |

### `TestMySQLPasswordPolicy`

| ID | 操作 | 期待結果 |
|---|---|---|
| DB-P01 | 改行・空白・日本語・全角英数字・9文字・73文字を登録 / ログインAPIへ送信 | 全12リクエストが400で日本語の入力規則を返す。不正入力で登録アカウントを作らない |
| DB-P02 | 10文字 / 72文字の半角英数字で登録→ログアウト→ログイン | 両方とも登録201・ログイン200 |
| DB-P03 | 同じアカウントのパスワードの大文字を小文字に変えてログイン | 401となり、大文字・小文字を区別する |

### `TestMySQLSQLInjection`

アカウント・セッション・研究室・履歴・OGPの入力値を扱うSQLは `?` と引数でパラメータ化されています。お気に入り処理のSQL切り替えやスキーマ・保守処理のSQLはコード内の固定定義です。記号の削除やパスワードのエスケープ変換をSQL対策として使いません。

| ID | 操作 | 期待結果 |
|---|---|---|
| DB-SQL01 | SQL風の表示名と、引用符・バックスラッシュ等を含むパスワードで登録 | 登録201。記号を含むパスワードをそのまま照合できる |
| DB-SQL02 | DROP / UPDATE文のような文字列を研究室名・紹介文等として作成・更新 | 文字列のまま保存・取得。登録アカウント数と研究室数を維持し、既存の表示名が改変されない |
| DB-SQL03 | OR条件のようなメール、別人の記号入りパスワード、SQL風の研究室ID | 誤ログイン401・匿名を維持。存在しない研究室404。認証・検索条件を回避できない |
| DB-SQL04 | 記号入りパスワードで正しい本人のメールにログイン | 200で本人だけにログイン |

### `TestMySQLService`（一連のシナリオ）

| ID | 操作 | 期待結果 |
|---|---|---|
| DB-S01 | 異なる2人で同じ研究室を取得・再読込 | 人ごとに異なるofferId。同じ人は再読込で維持。4択の内部情報を非公開 |
| DB-S02 | 選択肢外の行動・偽造CSRF | 400 / 403 |
| DB-S03 | 同じ人の育成を16並列、消費済みを再送 | 成功は1回のみ、残りは409。再送409 |
| DB-S04 | 別の人が育成 | 成功し、研究室の累計に両者の分を反映 |
| DB-S05 | 匿名から登録し、研究室を作成・更新・お気に入り追加 | ストック3回を維持。研究室は分離。匿名の管理401、所有者の更新成功 |
| DB-S06 | 異なる3人が公式研究室で育成 | 孵化し、進化前後の遺伝子を履歴に保存 |
| DB-S07 | APIハンドラーを作り直して取得 | DB保存された未消費のofferIdが維持される |
| DB-S08 | 4時間ずつ進めて育成を繰り返す | 回復した分を反映し、残数があれば直前に育成していても使用可能 |
| DB-S09 | 孵化後に育成を続け、最初の履歴と比較 | 過去のスナップショットは不変 |
| DB-S10 | 匿名から既存アカウントへログイン→統合後の残り3回を消費→ログアウト | 残り3回を連続使用でき、0回と進行中のタイマーをログアウト後も維持 |
| DB-S11 | 異なる8人が同じ研究室を並列育成 | 全員成功し累計に欠落なし |
| DB-S12 | 6身体×12条件をGo合成器で描画 | 全72条件を128px幅でエラーなく合成 |
| DB-S13 | OGP PNGを取得 | PNGとして読め、1200×630px |

「ハンドラー再生成」は同じDBを使うHTTPサーバーの再生成です。OS再起動やMySQLプロセス自体の再起動を自動テスト内で行うものではありません。

## 6. 素材・配信経路・手動確認

| 対象 | コマンド・操作 | 合格条件 |
|---|---|---|
| 素材 | `python tools/verify-assets.py`（Pillow必要） | 全71パーツが64×64・アルファ0/255。51行動の素材参照が有効。目数・アンカー互換IDが正しく、129 PNGのSHA-256が保存済みv1と一致 |
| 配信経路 | `python tools/smoke.py --url http://localhost:8080` | 実配信を通して登録→作成→3人育成→孵化→履歴→4回連続消費→0回と4時間以内のタイマー→OGPが成功 |
| PC・モバイル | Chrome PCと393×852相当で研究室を操作 | 4択・反応・ストック回復表示・履歴の前後画像・タブ往復が正常。モバイルのお世話ショートカットが機能 |

スモーク試験は使い捨ての `example.test` アカウントと研究室を実際に作ります。専用の検証環境に対して実行してください。素材検証で `--record` を使うと期待ハッシュを書き換えるため、通常の確認では指定しません。

## 7. 合格基準と範囲

- フロントエンド全31件、Go単体・長期シミュレーション、実DBシナリオが成功すること。DBシナリオのSKIPがある場合は「単体のみ確認」と記録すること。
- TypeScript / Viteビルドと `go vet` が成功すること。
- 素材を変更した場合は素材検証と実描画も確認すること。
- カバレッジは未検証箇所を探す指標として使い、現時点ではパーセントによる合否閾値を設けないこと。

画面テストは認証フォーム・研究室編集フォーム・共有ダイアログ・表示設定の全操作を網羅していません。React側Canvas合成の画素比較、CSSレイアウト、実機Safari、HTTPSのSecure Cookie送受信、SNSクローラー、バックアップ復元、分散負荷・障害注入試験は、この自動テスト一式の範囲外です。実施状況は検証記録を参照してください。

## 8. Kubernetes 実行基盤

[res/main の検証手順](../../res/main/README.md) で、Bash 構文、local / production の Kustomize 展開、`res/main/tests/` の20件を実行します。Python 3、PyYAML、kubectl が必要です。
起動スクリプトのテストは Docker / K3s / sudo をモック化します。実クラスタへの配置・NetworkPolicy の実効性・PVC の再接続・HTTPS・アプリの配信経路は別途実機で確認し、[結果記録](reports/2026-12-09-kubernetes.md) に実施範囲を分けて残します。
