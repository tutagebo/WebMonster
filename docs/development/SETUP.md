# ローカル開発

Node.js 22、Go 1.25、Python 3.10以上、MySQL 8.4を使用します。素材検証にはPillowが必要です。コンテナ運用はDocker EngineとCompose v2を使用します。
依存は [package-lock.json](../../frontend/package-lock.json) と [go.sum](../../backend/go.sum) に固定されています。

## コンテナで実行

プロジェクトルートで実行します。

```powershell
./tools/init-env.ps1
docker compose config --quiet
docker compose up --build -d
docker compose ps
```

`http://localhost:8080`、公式研究室は `/rooms/observatory` です。停止は `docker compose down`。DBは `mysql_data` ボリュームに残ります。
Linux/macOSでは `.env.example` を `.env` へコピーし、3つのシークレットを別々のランダム値に置き換えます。値の意味は [設定一覧](../reference/CONFIGURATION.md) を参照してください。

## APIとViteを別々に実行

開発用MySQLと空の `michica_dev` DB、そのDBを操作できるユーザーを用意します。Goは `.env` を自動読込しないため、プロセスの環境変数に設定します。

```powershell
# ターミナル1：プロジェクトルートから
$env:DATABASE_DSN='user:password@tcp(127.0.0.1:3306)/michica_dev?parseTime=true&loc=UTC&charset=utf8mb4'
$env:RATE_LIMIT_SECRET='local-development-only-replace-this-value'
$env:PUBLIC_URL='http://localhost:5173'
$env:LISTEN_ADDR='127.0.0.1:8081'
Set-Location backend
go run ./cmd/server
```

```powershell
# ターミナル2：プロジェクトルートから
Set-Location frontend
npm ci
npm run dev
```

`http://localhost:5173` を開きます。Viteが `/api` と `/og` を8081へ転送します。変更は画面へ反映されます。Goはソース変更後に再起動してください。
研究室別のOGP HTML、Nginxのヘッダーと配信経路はComposeで確認します。

## 共通チェック

```powershell
python -m pip install -r tools/asset-generator/requirements.txt
python tools/check.py
```

リンク検査、Goの書式、画面テスト、本番ビルド、`go vet`、Go単体・シミュレーション、素材検証を実行します。
通常実行では既存の `TEST_DATABASE_DSN` があってもDB試験をスキップします。リリース時は専用テストDBを指定します。

```powershell
$env:TEST_DATABASE_DSN='testing:password@tcp(127.0.0.1:3306)/michica_test?parseTime=true&loc=UTC&charset=utf8mb4'
python tools/check.py --with-db
```

DB名は末尾 `_test` 必須です。試験はテーブル内データを初期化し、旧形式への変更も行います。アプリのDBを使わないでください。
環境と期待結果の詳細は [テスト仕様書](../testing/TEST_SPEC.md) を参照してください。

## このPCに準備済みのネイティブ環境

`.runtime/` にMySQL・Nginx・APIバイナリが準備済みの場合だけ、`./tools/start-local.ps1` と `./tools/start-local.ps1 -Stop` を使えます。他のPCにはこの環境を配布しません。
このスクリプトは保存済みの `server-next.exe` と `frontend/dist` を利用し、自動ビルドしません。ソース更新後は停止してから次を実行し、再起動します。

```powershell
./tools/start-local.ps1 -Stop
Push-Location frontend
npm run build
Pop-Location
Push-Location backend
go build -o ../.runtime/server-next.exe ./cmd/server
Pop-Location
./tools/start-local.ps1
```

準備済み環境はローカル開発用資格情報を使用します。公開運用は [RUNBOOK](../operations/RUNBOOK.md) のCompose構成を使用してください。

## Kubernetes / K3s で実行

[res/main の手順](../../res/main/README.md) を使用します。既存の単一ノード K3s なら `bash res/main/start.sh --port 18088` で、ビルド・Secret 初回生成・配置・起動待機・localhost 接続を行います。
このコマンドは Compose と異なる Namespace / PVC を使い、ルートの `.env` は読み込みません。ホストへ K3s を新規導入する場合の条件と影響も同手順を確認してください。
