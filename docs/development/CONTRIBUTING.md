# 拡張と変更の手順

作業ルールは [AGENTS.md](../../AGENTS.md)、各モジュールの担当は [構成と責務](../architecture/OVERVIEW.md) にあります。
既存の公開URL・API・保存データとの互換性を確認し、変更する機能のディレクトリに実装を追加してください。

## 画面・APIを追加する

1. 画面は `frontend/src/features/<機能>/` に置き、`App.tsx` のルートへ登録する。画面タイトルも `app/AppLayout.tsx` で確認する。
2. その機能だけの部品・フックは同じディレクトリに置く。複数の画面が使うUIは `components/` に置く。
3. 通信は `api.ts` を使用し、公開型を `types.ts` に追加する。Cookie/CSRFやエラー変換を画面に複製しない。
4. APIは `internal/api/router.go` に入口を追加し、担当するファイルへ処理を置く。認証・所有者権限・入力制約をサーバーで検証する。
5. 育成ルールは `internal/game/` に置く。DBが必要な更新はトランザクションの境界を維持し、[ロック順](../architecture/DATA.md) に従う。
6. 対応する操作・エラー・権限を既存テストか追加テストで確認し、[API一覧](../reference/API.md) と [テスト仕様](../testing/TEST_SPEC.md) を更新する。

研究室の定期取得・時計補正・回復・育成送信は `features/rooms/useRoomCare.ts` に集約しています。
タイマー、履歴タブ、ページ送りを変更した場合は、遅れた応答、二重送信、回復境界の既存テストを確認してください。

## アクションを追加する

編集の正本は `backend/data/actions.json` です。`store.LoadActions` がIDの重複・重み・初期状態の抽選可能性を検証します。
再起動後の新しい抽選から反映され、すでに提示済みのセットは当時の定義を使います。

主な項目は `id`、`name`、`description`、`category`、`weight`、`condition`、`effects`、`icon`、`animation`、`reaction`、`mood`、`mutationBoost`。
条件は `hatched`、`minDays`、`minTotal`、`organ`、`month`、`param/minValue` に対応します。どの状態でも重複しない4択と負または未知の刺激を残してください。
公開APIへの変換は `game.PublicAction` に集約し、内部効果を公開しません。

`tools/asset-generator/actions.py` は初期カタログの再生成用です。通常更新では実行しません。再生成が必要な場合はPython側にも変更を反映し、JSONの差分を確認してください。
素材参照は `python tools/verify-assets.py`、抽選・長期変化はGoテストで確認します。

## 素材・描画形式を追加する

v1は64×64の透過パーツを128×128に合成し、最近傍法で拡大します。5基準色を12パレットに置換し、マニフェストでアンカー・互換ID・重なり順を管理します。
既存の生成器は `python tools/asset-generator/generate.py` ですが、公開済みv1を変更するために実行しません。

新形式は `frontend/public/assets/pixel-art/v2/` と新しい生成・描画実装に追加します。Goの遺伝子検証・進化・OGPとReactの合成を同じバージョンへ対応させます。
現在のレンダラーはv1専用です。新形式追加時に素材・描画バージョンで振分け、過去の履歴は旧レンダラーを使うようにしてください。
検証器も新バージョンに対応させ、v1のハッシュは維持します。通常検証で `--record` を指定しません。
由来とフォントの扱いは [ASSETS](../reference/ASSETS.md) を参照してください。

## 変更と文書の対応

| 変更 | 更新する正本 |
|---|---|
| ディレクトリ、責務、主要な依存 | [OVERVIEW](../architecture/OVERVIEW.md)、[AGENTS](../../AGENTS.md) |
| 環境変数、起動方法 | [CONFIGURATION](../reference/CONFIGURATION.md)、[SETUP](SETUP.md)、`.env.example`、Compose |
| APIの入口、型、入力・権限制約 | [API](../reference/API.md)、`types.ts`、関連テスト |
| 保存形式、移行、排他 | [DATA](../architecture/DATA.md)、[RUNBOOK](../operations/RUNBOOK.md) |
| ゲーム仕様・回復・抽選・進化 | [OVERVIEW](../architecture/OVERVIEW.md)、[TEST_SPEC](../testing/TEST_SPEC.md) |
| Kubernetes 構成・起動スクリプト | [res/main](../../res/main/README.md)、基盤テスト、[RUNBOOK](../operations/RUNBOOK.md)、[CONFIGURATION](../reference/CONFIGURATION.md) |
| 公開、更新、復旧、定期保守 | [RUNBOOK](../operations/RUNBOOK.md) |
| 試験手順・実施結果 | [TEST_SPEC](../testing/TEST_SPEC.md) / `docs/testing/reports/` |

`python tools/check.py` で通常確認し、リリース前には `--with-db` とPC・モバイル表示を確認します。
リンクだけを確認する場合は `python tools/check-docs.py`。対象はREADME・AGENTS・docs内の相対ファイルリンクです。外部URLと見出しアンカーは検査対象外です。
