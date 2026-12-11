# MICHICA（ミチカ）

**みんなで育てる、誰も未来の姿を知らない生命体。**

URLを合鍵に、ひとつの未知を共同で育てるブラウザゲームです。匿名で参加でき、届いた4つの選択肢からお世話を選びます。
卵から孵化し、育て方と偶然で姿が変わり続けます。死亡・最終進化・成長上限はありません。

React / TypeScript / Vite、Go REST API、MySQL 8.4 LTS、Nginxで構成しています。PNGとフォントを同梱しています。

## 起動

Docker EngineとCompose v2を用意し、ルートで実行します。

```powershell
# Windows / PowerShell 7
./tools/init-env.ps1
docker compose config --quiet
docker compose up --build -d
docker compose ps
```

Linux/macOSでは `.env.example` を `.env` にコピーし、DBパスワード2つと `RATE_LIMIT_SECRET` をそれぞれ別のランダム値に置き換えます。
`http://localhost:8080` を開きます。公式研究室は `http://localhost:8080/rooms/observatory`。

停止は `docker compose down`。DBは `mysql_data` ボリュームに残ります。`down -v` はDBを削除するため、通常の停止には使いません。
Dockerでの実行・復元試験を含む確認状況は [検証記録](docs/testing/VERIFICATION.md) を参照してください。

Kubernetes / K3s での起動は [Kubernetes 実行基盤](res/main/README.md) を参照してください。

## 遊び方

1. 初回はお世話4回分が溜まっています。残数があれば続けて使え、4時間ごとに1回分ずつ最大4回分まで回復します。
2. 登録すると自分たちの研究室を作れます。匿名の育成分は引き継がれます。
3. 「招待する」からURLを共有すると、同じ生命体を一緒に育てられます。
4. みんなのお世話が計3回になると孵化し、変化の前後の姿が履歴に残ります。

## 開発・保守

[ドキュメント一覧](docs/README.md) を入口に、目的ごとの文書を参照してください。

| 目的 | 文書 |
|---|---|
| 開発環境・検証コマンド | [ローカル開発](docs/development/SETUP.md) |
| ファイル構成・責務・ゲーム仕様 | [構成と責務](docs/architecture/OVERVIEW.md) |
| 機能・アクション・素材の追加 | [拡張と変更の手順](docs/development/CONTRIBUTING.md) |
| 環境変数・API | [設定](docs/reference/CONFIGURATION.md) / [API](docs/reference/API.md) |
| 更新・障害対応・バックアップ・復元 | [運用手順](docs/operations/RUNBOOK.md) |
| テスト仕様・実施結果 | [テスト仕様](docs/testing/TEST_SPEC.md) / [保守性整理の検証](docs/testing/reports/2026-12-09-maintainability.md) |

開発ルールは [AGENTS.md](AGENTS.md) にあります。依存を準備した後の共通チェックは次のコマンドです。

```sh
python tools/check.py
# 専用のTEST_DATABASE_DSNを設定した場合：
python tools/check.py --with-db
```

通常実行ではMySQL結合テストをスキップします。公開前は専用DBでの結合テストとPC・モバイルの表示を確認してください。
このPCに準備済みの `.runtime` 環境の扱いも [ローカル開発](docs/development/SETUP.md) にまとめています。
