# 運用手順

コマンドはプロジェクトルートで実行します。対象環境・Composeプロジェクトを確認し、公開環境は `compose.yaml`、使い捨てDBのテスト環境は `compose.test.yaml` で分離します。
2026年12月8日までの検証ではDocker Engineが未導入のため、コンテナ実行・Dockerでの復元試験は未確認です。実施済みの範囲は [検証記録](../testing/VERIFICATION.md) を参照してください。

## 初回公開

1. `.env` のDBパスワード2つ・`RATE_LIMIT_SECRET` を別々のランダム値にする。
2. ドメインとHTTPS終端を用意し、`PUBLIC_URL` を実際のオリジン、`COOKIE_SECURE=true`、`OPERATOR_CONTACT` を実際の運営者名・問い合わせ先にする。
3. `docker compose config --quiet`、`docker compose up --build -d` を実行する。APIとDBのポートはホストへ公開しない。
4. `docker compose ps` と `/api/health` を確認し、登録・育成・履歴・OGP・モバイル表示・HTTPSのCookie送受信を検証する。
5. バックアップと復元試験、期限切れデータ削除の実行方法・実行時刻を運用環境で設定する。

## 通常の更新

1. リリースするソース・ロックファイル・v1素材・環境変数の控えと、直前のリリースを保管する。環境変数は保護した保存先を使う。
2. 検証環境で `python tools/check.py --with-db`。DB変更があれば旧データからの移行と中断再開・再実行も確認する。
3. バックアップを取得し、別環境で復元できることを確認する。
4. `docker compose config --quiet` → `docker compose up --build -d` → `docker compose ps` を実行する。API起動時にスキーマ移行と初期データ同期を行う。
5. `/api/health`、ログイン、既存研究室の残数・予定時刻・履歴、画像を確認する。スモークは検証環境だけで実行する。

```powershell
docker compose logs --tail 100 backend frontend db
```

スキーマ互換性がある場合は、前リリースのソースと設定から同じボリュームを使って再ビルドできます。
互換性がない場合は旧コードへ戻すだけでは復旧できません。前方修正または検証済みバックアップからの復元を選び、復元地点以降の更新が失われることを確認して対応します。
通常の停止は `docker compose down` です。`down -v` は永続DBを削除するため、通常停止・更新には使用しません。

## 日常の確認と障害対応

| 状態 | 確認する箇所・対応 |
|---|---|
| 全体につながらない | Nginx・HTTPS終端、`docker compose ps`、`/nginx-health` |
| APIが503または起動しない | `/api/health`、DBのhealth、DB容量、接続設定・スキーマ変更権限 |
| 更新処理だけ403 | `PUBLIC_URL` とブラウザOrigin、HTTPS/Cookie設定、セッション再取得 |
| 409が出る | 別タブで使った選択肢・残数・更新済みセッションを再取得。同じ育成POSTの無条件再送は避ける |
| 429が続く | 過剰なアクセスと認証失敗、Nginxの接続元設定、`TRUST_PROXY` の前提を確認 |
| 素材や履歴の姿が欠ける | 配信済みv1素材、マニフェスト、素材・描画バージョン、ハッシュを確認 |

DBを直接書き換える前に、ログ・発生時刻・対象研究室・リリースを記録します。パスワード、Cookieトークン、DSNを共有ログへ貼り付けません。
現状はComposeのヘルスチェックが中心で、外部監視・自動通知・ダンプの自動保存は別途運用側で設定します。

## 期限切れデータの削除

デプロイ先のスケジューラーから原則毎日実行します。リポジトリにスケジュールの自動登録は含めていません。

```sh
docker compose exec -T backend /app/maintenance
```

期限切れセッションと24時間以上前のレート制限を、各実行で最大10,000行ずつ削除します。ログの件数を確認し、常に上限に達する場合は実行頻度を調整します。
生命体、研究室、参加情報、育成・進化履歴はこの処理では削除しません。

## バックアップ

```powershell
./tools/backup.ps1
```

Linux/macOSは `sh tools/backup.sh`。`backups/` にSQLを保存します。PowerShell版はコンテナ内でダンプし `docker compose cp` で取得するため、文字コード変換を避けられます。
成功メッセージ・ファイルサイズ・終了コードを確認します。アカウント情報を含むため保存先を保護し、暗号化した別媒体にも複製してください。保存頻度・保持日数は運用側で決めます。
初期設定のバイナリログ7日保持は、定期ダンプと復元試験を代替しません。

## 復元試験

まず別の空の検証環境を用意します。以下はその環境を選んでから実行します。既存テーブルがあるDBへ読み込むと内容を置き換えます。

```sh
docker compose cp backups/michica-YYYYMMDD-HHMMSS.sql db:/tmp/restore.sql
docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u"$MYSQL_USER" "$MYSQL_DATABASE" < /tmp/restore.sql'
docker compose exec -T db rm /tmp/restore.sql
```

該当するリリースのAPI・UI・素材を使って、ログイン、既存研究室、残数とタイマー、育成・進化履歴、過去の姿を確認します。
復元の所要時間、バックアップ日時、復元できたデータ、未確認範囲を検証記録に残します。

## 配信経路の確認

```sh
python tools/smoke.py --url http://localhost:8080
```

使い捨ての `example.test` アカウントと研究室を実際に作成します。ローカルまたは専用検証デプロイに対して実行してください。
公開URLでは実機Safari、SNSクローラーによるOGP取得、Web Share、HTTPSのSecure Cookieを確認します。

## Kubernetes での運用

初回配置、イメージ更新、Secret 保持、PVC、ログ、maintenance、dump は [Kubernetes 実行基盤](../../res/main/README.md) を参照してください。
Compose 用の既存ボリュームは流用・削除せず、Kubernetes 用の PVC を別に作成します。既存データが必要な場合はバックアップ・別環境での復元確認を経て移行します。
実施済みの範囲は [Kubernetes 対応記録](../testing/reports/2026-12-09-kubernetes.md) に記載しています。
