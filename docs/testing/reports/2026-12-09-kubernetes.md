# Kubernetes 対応・検証記録

実施日: 2026年12月9日（JST）
対象: MICHICA / `res/main` の Kubernetes 実行基盤

## できたこと

元の `res/main` は PowerID 向けでした。共通の Kustomize 構成を利用し、MICHICA 用に以下を実装しました。

- `apps/michica` と local / production overlay を用意し、Namespace とイメージ名を MICHICA 用に分離。
- 既存 Nginx に合わせて `frontend:80`（Pod 8080）→ `backend:8081`（API Deployment は `api`）→ `db:3306` の経路を構成。
- API の `DATABASE_DSN`、`PUBLIC_URL`、`RATE_LIMIT_SECRET`、v1 素材・HTML パス、ストック4回・4時間回復を設定。アプリ本体・ゲーム仕様・既存 Compose・ルート `.env` は変更していない。
- MySQL 8.4 の StatefulSet、10Gi の PVC、UTC・utf8mb4・binlog 7日保持を設定。既存データを削除する手順は追加していない。
- DB 待機の init container、DB を含む API readiness、TCP の startup / liveness、Nginx の `/nginx-health` を設定。
- API と Nginx を非 root・読み取り専用のルートファイルシステムで起動。Nginx の作業領域は emptyDir を使用。
- 通信を既定拒否し、DNS、frontend→API、API→DB、本番の Ingress Controller→frontend だけを許可。不要な外部 HTTPS 許可は削除。
- 起動スクリプトを移植。両 Dockerfile をルートコンテキストでビルドし、運営者情報のビルド引数を両方へ反映。秘密情報の初回生成・再利用、既存 DB と異なるパスワードや秘密情報紛失時の停止、毎回異なるイメージタグを維持。
- Docker 29 の containerd イメージ保存で発生した取り込みエラーに対応。対応する Docker では `docker save --platform` を使う。
- 本番 TLS / Traefik 用 overlay、日本語の起動・更新・バックアップ・確認手順、関連文書の入口を整備。
- `.local/` と `.tools/` を Docker ビルド対象から除外し、秘密情報をイメージへ含めない設定を追加。Bash スクリプトは Git 属性で LF を指定。

## 実際に確認できたこと

WSL Ubuntu / Docker Engine 29.8.1 上に、既存のサービスとは分離した k3d 5.8.3 の検証用クラスタ `michica-check` を作成しました。K3s は `v1.32.3+k3s1`、kubectl は `v1.32.3` / Kustomize `v5.5.0`。MySQL は使用した `mysql:8.4` イメージの 8.4.11 です。
ホストへの K3s サービス導入、通常の kubeconfig・current-context の変更、既存 Compose DB の変更は行っていません。

| 確認 | 結果・範囲 |
|---|---|
| API / frontend イメージのビルド | 両方成功。既存 Dockerfile を使用 |
| `bash -n res/main/start.sh` | 成功 |
| local / production の Kustomize 展開 | 両方成功 |
| 基盤テスト | 20件成功・SKIPなし。起動モック、DB待機、実 Kustomize の接続・秘密情報・Probe・NetworkPolicy 契約を確認 |
| Kubernetes の server dry-run | local / production 両方成功。本番の実公開確認ではない |
| 実クラスタへの配置 | local を配置し、DB・API・frontend の全 Pod が Ready、PVC が Bound |
| HTTP 配信経路 | `/nginx-health`、`/api/health`、公式研究室、v1 素材マニフェストが200 |
| ゲームのスモーク試験 | 登録→研究室作成→異なる3人で育成→孵化→進化履歴→OGP HTML / PNG を確認 |
| ストック | 同じ参加者が最初の4回を連続使用し、残数0。途中の育成で回復予定時刻が変わらず、予定が4時間以内であることを確認 |
| Origin | 異なる Origin からの更新を403で拒否 |
| NetworkPolicy の実効性 | 許可されていない検証 Pod から backend / frontend への接続が拒否。許可経路は上記スモークで成功 |
| DB Pod の再作成 | 同じ PVC で再起動。全参加者の残数・回復時刻と、育成履歴・進化履歴・セッション件数が一致 |
| DB 再起動中の API | API Pod の UID を維持し、コンテナ再起動0回。DB 復帰後に Ready |
| 画面テスト | 既存 Dockerfile の tests ステージで31件成功 |
| Go 単体・長期シミュレーション・実DB結合 | `compose.test.yaml` の専用 `michica_test` DB で成功。DB試験のSKIPなし |
| Go vet / gofmt | テスト用イメージ内で成功 |
| v1 素材検証 | Windows Python で成功。71パーツ、51行動参照、129 PNG の保存済みハッシュと一致 |

実DB試験は既存の `michica-tests` 専用 Compose プロジェクトを使用し、Kubernetes で起動したアプリ用 DB とも分離しました。
HTTP スモークには検証用の `example.test` アカウントと研究室を使用しました。

## できなかったこと・未確認のこと

| 項目 | 理由・残る作業 |
|---|---|
| ネイティブ K3s の導入・`start.sh` 全工程の実機実行 | この PC にはホストの K3s が未導入。ホストへサービスを追加せず、Docker 内の K3s でマニフェストと実動作を確認した。スクリプトの Docker / sudo / K3s 呼出しはモックで検証 |
| インターネットへの本番公開 | 実ドメイン・レジストリ・証明書・共有 Ingress は未指定。production は記入例を設定し、展開と server dry-run まで実施。実値へ置換し、DNS・TLS・実IP・Secure Cookie を確認する必要がある |
| 共通チェック `python tools/check.py` | 開始時から `tools/check.py` が存在せず実行不可。補助コードは Git 対象外の `.tools/` にある。上表の個別試験を実施したが、共通チェック成功とは扱わない |
| 文書リンク検査の全件合格 | ローカル `.tools/check-docs.py` を使用。既存の `docs/reference/CONFIGURATION.md` → `tools/init-env.ps1` が存在せず失敗。今回追加した文書リンクは解決できることを別途確認 |
| WSL の素材検証 | `.runtime/python` 内の Pillow が Windows 用で、WSL から `_imaging` を読み込めない。Windows Python で同じ検証器を実行し成功 |
| 実ブラウザの PC / モバイル・Safari | HTTP / API を確認したが、画面操作やレイアウトのブラウザ確認は未実施 |
| Compose からの既存データ移行 | 自動移行しない。必要なら dump / 別環境での復元確認を行ってから移す。今回、既存 DB・ボリュームは削除していない |
| バックアップ復元・障害切替・複数ノード・性能測定 | 手順は記載したが未実施。DB は1台で、ノード障害に対する冗長化は含まない |
| PowerID 固有の付属機能 | `res/testdata`、`res/comparison`、`res/main/loadtest` は MICHICA 未対応。管理者・称号・コイン・筋トレ用データを投入しない |

## 起動・確認の方法

配布用の手順は [res/main/README.md](../../../res/main/README.md) にまとめています。
既存の単一ノード K3s なら、リポジトリルートで次を実行します。

```bash
bash res/main/start.sh --port 18088
```

K3s 未導入の専用 PC へホストサービスとして導入する場合だけ `--install-k3s` を追加します。現在この PC で動いている検証環境は k3d であり、このコマンドの接続先とは異なります。

今回の検証環境は `http://localhost:18088` に port-forward しています。既存サービスの8088番は変更していません。転送が終了した場合は、この PC で以下を実行します。

```bash
.runtime/k8s-tools/kubectl --kubeconfig .runtime/k8s-tools/kubeconfig \
  -n michica-local port-forward service/frontend 18088:80 --address=127.0.0.1
```

検証クラスタと PVC は確認用に保持しています。停止する場合は `.runtime/k8s-tools/k3d cluster stop michica-check`、再開は `cluster start michica-check` です。`cluster delete` は検証 DB を失う可能性があるため通常停止には使いません。

実行ログはローカル用の `.runtime/k8s-unit.log`、`k8s-app-tests.log`、`k8s-smoke.log`、`k8s-network.log`、`k8s-production-validation.log` などへ保存しました。認証情報は Git 対象外の `res/main/.local/verification/` にあり、この文書には実値を記載していません。
