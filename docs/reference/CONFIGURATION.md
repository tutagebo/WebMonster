# 設定リファレンス

Composeはルートの `.env` を参照します。雛形は [.env.example](../../.env.example)、Windowsの作成補助は [init-env.ps1](../../tools/init-env.ps1) です。
Goを直接動かす場合は環境変数として設定します。読込元は [cmd/server/main.go](../../backend/cmd/server/main.go) です。

| 変数 | 初期値 / 内容 |
|---|---|
| `APP_NAME` | `MICHICA`。APIから返すサービス名 |
| `PUBLIC_URL` | `http://localhost:8080`。ブラウザで開く正確なオリジン。Origin検証・OGPに使用 |
| `PORT` | `8080`。Composeのホスト側公開ポート。変更時は `PUBLIC_URL` も合わせる |
| `MYSQL_DATABASE` | `michica`。Composeの初期DB |
| `MYSQL_USER` | `michica`。アプリ用DBユーザー |
| `MYSQL_PASSWORD` | 必須。アプリ用DBパスワード |
| `MYSQL_ROOT_PASSWORD` | 必須。管理用パスワード。アプリ用とは別の値 |
| `RATE_LIMIT_SECRET` | 必須。接続元ハッシュ用。運用時は32文字以上のランダム値 |
| `COOKIE_SECURE` | `false`。HTTPS公開時は `true` |
| `STOCK_LIMIT` | `4`。参加者×研究室の最大ストック数。正整数 |
| `RECOVERY_HOURS` | `4`。1回分が回復するまでの時間。正整数 |
| `RATE_LIMIT_PER_MINUTE` | `120`。接続元別API上限。認証処理は別枠10回/分も適用 |
| `OPERATOR_CONTACT` | 空。公開用の運営者名・問い合わせ先。Composeビルド時に反映 |

DSNに埋め込むパスワードにはランダムな英数字・hexを推奨します。初期化済みボリュームのDBパスワードは `.env` の変更だけでは切り替わりません。
`PUBLIC_URL` は末尾 `/` なし、パスなしで指定します。`COOKIE_SECURE` / `TRUST_PROXY` は文字列 `true` を有効値として扱います。

## APIを直接実行する場合

| 変数 | 初期値 / 内容 |
|---|---|
| `DATABASE_DSN` | 必須。`user:password@tcp(127.0.0.1:3306)/michica_dev?parseTime=true&loc=UTC&charset=utf8mb4` |
| `LISTEN_ADDR` | `:8081`。開発では `127.0.0.1:8081` を推奨 |
| `ACTIONS_FILE` | `data/actions.json`。起動時に読込 |
| `ASSETS_DIR` | `../frontend/public/assets/pixel-art/v1`。Goの画像合成用 |
| `FRONTEND_DIR` | `../frontend/dist`。研究室別HTMLと静的配信 |
| `TRUST_PROXY` | `false`。`true` では `X-Real-IP` を接続元として使用 |
| `VITE_OPERATOR_CONTACT` | フロントを直接ビルドする際の運営者情報 |

相対パスはAPIの作業ディレクトリ基準です。ネイティブ開発では `backend/` から起動します。
Composeでは `TRUST_PROXY=true` とコンテナ内の素材・HTMLパスを設定済みです。APIはNginx以外から直接アクセスできない構成で使用します。
運営者情報の変更はビルドが必要です。実行時の環境変数だけでは配信済みJSは変わりません。

## 検証用

- `TEST_DATABASE_DSN`：末尾 `_test` の専用DB。Go結合テストはデータ・スキーマを変更する。未指定はSKIP。
- `SIMULATION_REPORT`：Go長期シミュレーションのJSON出力先。実行ディレクトリからの相対パスまたは絶対パス。

ストック設定を運用途中で変える場合、残数の上限補正と既存 `refill_at` の扱いを検証環境で確認してください。現在の設定変更には全参加者の予定時刻を一括再計算する専用移行はありません。

## Kubernetes / K3s

[res/main](../../res/main/README.md) は `.env` を自動読込しません。`apps/michica/app.env` と `database-config` から ConfigMap を生成し、DB パスワードと `RATE_LIMIT_SECRET` は別途 Secret に入れます。
API の `DATABASE_DSN` は ConfigMap の DB 名・ユーザーと Secret のパスワードから構成します。root パスワードは MySQL にだけ渡します。
`start.sh --port` は `PUBLIC_URL=http://localhost:<port>` を生成します。本番 overlay の `PUBLIC_URL` と Ingress のホストを一致させ、`COOKIE_SECURE=true` を維持します。
`OPERATOR_CONTACT` は環境変数で起動スクリプトへ渡すビルド専用値です。両 Dockerfile へ反映します。
