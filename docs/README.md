# MICHICA ドキュメント

初めて触る場合は、[起動方法](../README.md) → [ローカル開発](development/SETUP.md) → [構成と責務](architecture/OVERVIEW.md) の順に確認してください。

| 目的 | 正本 |
|---|---|
| ローカル環境を準備・実行する | [SETUP](development/SETUP.md) |
| 画面・API・アクション・素材を追加する | [CONTRIBUTING](development/CONTRIBUTING.md) |
| コードの担当範囲とゲーム仕様を調べる | [OVERVIEW](architecture/OVERVIEW.md) |
| 保存データ・排他制御・DB移行を調べる | [DATA](architecture/DATA.md) |
| 環境変数を設定する | [CONFIGURATION](reference/CONFIGURATION.md) |
| APIの入口・公開型・エラーを調べる | [API](reference/API.md) |
| 素材の由来・ライセンスを調べる | [ASSETS](reference/ASSETS.md) |
| Kubernetes / K3s へ配置する | [Kubernetes 実行基盤](../res/main/README.md) |
| 公開、更新、監視、バックアップ、復元を行う | [RUNBOOK](operations/RUNBOOK.md) |
| テストの前提・操作・合格条件を確認する | [TEST_SPEC](testing/TEST_SPEC.md) |
| 実際に何を検証したか確認する | [検証記録](testing/VERIFICATION.md)、[保守性整理の記録](testing/reports/2026-12-09-maintainability.md) |
| 長期シミュレーションの数値を見る | [結果JSON](testing/reports/simulation-results.json) |

変更時は該当する正本を更新します。検証結果は実施日・環境・未確認範囲を付けて記録し、設計上の保証と区別してください。
ルート直下に残した旧文書名は互換リンクです。本文は移動先で管理します。
