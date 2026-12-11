# MICHICA の Kubernetes 実行基盤

MICHICA を、既存の Dockerfile からビルドして K3s / Kubernetes に配置します。アプリ本体・Compose・ルートの `.env` はそのまま利用できます。
実施結果と未確認事項は [対応・検証記録](../../docs/testing/reports/2026-12-09-kubernetes.md) にあります。

## 構成と前提

```text
ブラウザ → [本番: HTTPS / 共有 Ingress] → frontend:80 (Pod:8080)
                                       → backend:8081 (API Pod)
                                       → db:3306 (MySQL 8.4 / PVC 10Gi)
```

`frontend` の Nginx が `/api/`・`/og/`・研究室別 HTML を `backend:8081` に転送します。API の Deployment 名は `api`、Service 名は `backend` です。API・DB は内部専用の Service です。

- Kubernetes 1.32 以降、対応する kubectl と組込 Kustomize、NetworkPolicy を実装する CNI を使用します。検証版は記録を参照してください。
- ReadWriteOnce の動的割当に対応する既定の StorageClass が必要です。未設定なら MySQL の `volumeClaimTemplates[].spec.storageClassName` を overlay で指定します。
- Docker、Bash 4 以降、OpenSSL、util-linux の `flock`、必要に応じて sudo を用意します。コマンドはリポジトリルートから Linux / WSL の Bash で実行します。
- 通常時の requests 合計は CPU 225m・メモリ704Mi。Kubernetes 自体・Ingress・イメージビルドは別枠です。値は各 manifest で調整します。
- 本番はイメージレジストリ、公開ドメイン・DNS、TLS 証明書、共有 Ingress Controller が別途必要です。

```text
res/main/
├── start.sh                       # 同じ PC の単一ノード K3s へ配置
├── secrets/*.env.example          # 実値を含まない Secret の雛形
├── tests/                         # 起動・DB待機・マニフェストの検証
├── .local/                        # 生成する秘密情報（Git/Docker 対象外）
└── k8s/
    ├── base/                      # API、Nginx、Service、NetworkPolicy
    ├── components/mysql/          # MySQL、PVC、DB 通信許可
    ├── components/ingress/        # TLS 入口と Controller 通信許可
    ├── apps/michica/              # 環境変数、DSN、DB 待機
    └── overlays/{local,production}/
```

元の PowerID 向け管理者作成・称号取込・研究データ投入は MICHICA に使用しません。`res/testdata/`・`res/comparison/`・`res/main/loadtest/` は旧 PowerID 用資料として残してあり、MICHICA の起動・検証には使いません。

## 単一ノード K3s で起動

```bash
# 先に docker info が成功することを確認
bash res/main/start.sh --port 18088
# http://localhost:18088 を開く（8088 が空いていれば --port を省略可能）

# K3s が未導入の専用 PC に導入する場合のみ
bash res/main/start.sh --install-k3s --port 18088

# 配置と起動待機だけで終了
bash res/main/start.sh --no-port-forward --port 18088
```

`--install-k3s` は公式 installer を取得し、ホストに systemd サービス・ネットワーク設定を追加します。Traefik と ServiceLB は無効で導入します。既存 K3s の設定は変更しません。本番 Ingress はこのオプションで用意されません。

スクリプトは `/etc/rancher/k3s/k3s.yaml` と `https://127.0.0.1:6443` を明示し、普段の kubectl の current-context を使いません。単一ノード・標準 containerd・既定 StorageClass を確認し、両イメージをルートコンテキストでビルドし、Docker が対応していれば `docker save --platform` でサーバーのプラットフォームだけを書き出し、毎回異なるタグで取り込んでから `michica-local` Namespace へ配置します。

初回は `res/main/.local/local/app.env`（`MYSQL_PASSWORD`・`RATE_LIMIT_SECRET`）と `database.env`（`MYSQL_ROOT_PASSWORD`）を権限600で生成します。再実行では同じ値と PVC を使います。MICHICA に初期管理者はありません。ブラウザから匿名参加・通常のアカウント登録を行います。

ルートの `.env` は自動で読み込みません。運営者情報を埋め込む場合は `OPERATOR_CONTACT='運営者名・問い合わせ先' bash res/main/start.sh --port 18088` のように渡します。API に含まれる HTML と Nginx の両方へ同じビルド引数を渡します。

DB 用 Secret とファイルのパスワードが違う場合、または既存 Secret/PVC があるのにファイルを失った場合は停止します。元のファイル・Secret を復元してください。Secret の書換えだけでは MySQL 内のパスワードは変わりません。値は引用せず、48〜128文字の hex を指定します。`.local/` のバックアップは別の保護した保存先へ保管します。

通常は port-forward が前面で動きます。Ctrl+C は接続だけを止め、Pod と PVC は残ります。接続だけ再開する場合:

```bash
sudo k3s kubectl -n michica-local port-forward service/frontend 18088:80 --address=127.0.0.1
```

`PUBLIC_URL` は実際に開くオリジンと一致させます。既定の `localhost` と `127.0.0.1` は別 Origin です。スクリプトは `--port` に合わせて `PUBLIC_URL` を生成します。

## 既存 Kubernetes へ手動配置

最初に `kubectl config current-context` で対象を確認します。イメージはすべての対象ノードから利用できるようにレジストリへ push するか、kind/k3d/K3s の取り込み手段で配布してください。

```bash
docker build -f backend/Dockerfile -t michica-api:local .
docker build -f frontend/Dockerfile -t michica-frontend:local .
# 例: 単一ノードのネイティブ K3s
# Docker API 1.48+ の例。対象ノードと同じプラットフォームを指定
docker save --platform linux/amd64 michica-api:local michica-frontend:local | sudo k3s ctr images import -

umask 077
mkdir -p res/main/.local/local
# 初回だけ実行。既存のファイルがあれば上書きせず再利用する
cp -n res/main/secrets/app.env.example res/main/.local/local/app.env
cp -n res/main/secrets/database.env.example res/main/.local/local/database.env
# CHANGE_ME を別々の乱数に置換（例: openssl rand -hex 24 / 32）

kubectl apply -f res/main/k8s/overlays/local/namespace.yaml
kubectl -n michica-local create secret generic app-secrets \
  --from-env-file=res/main/.local/local/app.env --dry-run=client -o yaml | \
  kubectl apply --server-side --field-manager=michica-deploy -f -
kubectl -n michica-local create secret generic database-secrets \
  --from-env-file=res/main/.local/local/database.env --dry-run=client -o yaml | \
  kubectl apply --server-side --field-manager=michica-deploy -f -
kubectl apply --dry-run=server -k res/main/k8s/overlays/local
kubectl apply -k res/main/k8s/overlays/local
kubectl -n michica-local rollout status statefulset/db --timeout=900s
kubectl -n michica-local rollout status deployment/api --timeout=1500s
kubectl -n michica-local rollout status deployment/frontend --timeout=300s
kubectl -n michica-local port-forward service/frontend 8088:80 --address=127.0.0.1
```

この手動例は `http://localhost:8088` 用です。ポートを変えるなら `apps/michica/app.env` の `PUBLIC_URL` も合わせます。同じタグの再ビルドでは全対象ノードへ再配布し `rollout restart deployment/api deployment/frontend` が必要です。通常の更新は異なるタグまたは digest を使って overlay の images を更新してください。Secret 更新時も API の再起動が必要です。

## HTTPS で公開

`production` は `michica` Namespace と共有 Traefik（IngressClass `traefik`、Namespace `kube-system`、Pod ラベル `app.kubernetes.io/name=traefik`、`websecure`）を想定しています。

| 設定 | 変更先 |
|---|---|
| 取得可能な API / frontend イメージと固定タグ・digest | `overlays/production/kustomization.yaml` の `images` |
| 公開 Origin と Secure Cookie | 同ファイルの `PUBLIC_URL`、`COOKIE_SECURE=true` |
| 公開ホスト・証明書名 | `overlays/production/ingress-patch.yaml` の `michica.example.com`、`site-tls` |
| IngressClass、Controller の Namespace・Pod ラベル | `components/ingress/` を overlay で patch |
| Nginx が信頼する Controller の送信元 CIDR | `overlays/production/00-real-ip.conf`（既定 K3s Pod CIDR `10.42.0.0/16`） |
| DB 容量、StorageClass、resources | StatefulSet / Deployment を overlay で patch |

`registry.example.com` と `michica.example.com` は記入例です。実環境の値に置換してから配置します。

```bash
docker build -f backend/Dockerfile -t <registry>/michica/api:<tag> .
docker build -f frontend/Dockerfile -t <registry>/michica/frontend:<tag> .
docker push <registry>/michica/api:<tag>
docker push <registry>/michica/frontend:<tag>
# production overlay の images を上と一致させる

kubectl apply -f res/main/k8s/overlays/production/namespace.yaml
# local と同じ方法で、本番専用の app-secrets / database-secrets を -n michica に作成
kubectl -n michica create secret tls site-tls --cert=<fullchain.pem> --key=<privkey.pem> \
  --dry-run=client -o yaml | kubectl apply --server-side --field-manager=michica-deploy -f -
kubectl apply --dry-run=server -k res/main/k8s/overlays/production
kubectl apply -k res/main/k8s/overlays/production
# 上記と同じ rollout status を -n michica で確認する
```

プライベートレジストリでは同じ Namespace に pull Secret を用意し、API / frontend の `imagePullSecrets` を指定します。DNS、TLS の取得・更新、HTTP→HTTPS リダイレクト、Controller の転送ヘッダー信頼設定は共有基盤側で用意します。URL 内の招待識別子などを共有アクセスログに残さない設定も確認してください。

Nginx では送信元を Controller の実際の CIDR に絞って信頼します。前段に CDN / LoadBalancer がある場合は Controller 側でも実 IP を検証します。公開前にクライアント別レート制限、Origin/CSRF、Secure Cookie を実経路で確認してください。

## DB、更新、運用

- MySQL は Compose と同じ utf8mb4 / `utf8mb4_0900_ai_ci`、UTC、binlog 7日保持。DB ユーザーは `michica`。API は root の Secret を受け取りません。
- API の init container は SQL 実行成功を最大600秒待ちます。API 起動時に既存のスキーマロック・移行・アクション同期・公式研究室作成を実行します。API 更新は `Recreate` で短時間停止を伴います。
- API の readiness は DB 疎通を含む `/api/health`、startup / liveness は TCP 8081。DB 一時停止だけで API を再起動し続けません。Nginx は `/nginx-health` を確認します。
- デフォルト通信拒否から DNS、frontend→API、API→DB、本番の Controller→frontend だけを許可します。API の外部 HTTPS 通信は不要です。DNS は CoreDNS の `k8s-app=kube-dns` を想定しています。
- `data-db-0` PVC を再利用します。StatefulSet の削除・縮退時には PVC を保持しますが、Namespace / PVC 自体の削除はデータ削除につながります。通常の停止は Deployment と StatefulSet の replicas を0にし、再開時は1に戻します。
- Compose の既存 DB は自動移行しません。必要ならバックアップを取得し、別の検証 DB で復元確認後に移行します。[DB 設計](../../docs/architecture/DATA.md) と [運用手順](../../docs/operations/RUNBOOK.md) を参照してください。

```bash
kubectl -n michica-local get pods,svc,pvc
kubectl -n michica-local logs deployment/api --tail=100
kubectl -n michica-local exec deployment/api -- /app/maintenance

# dump は秘密情報を含むため保護する。復元は別の検証環境で確認する
umask 077
mkdir -p backups
kubectl -n michica-local exec statefulset/db -- sh -ec \
  'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump -u"$MYSQL_USER" --single-transaction --no-tablespaces "$MYSQL_DATABASE"' \
  > "backups/michica-k8s-$(date -u +%Y%m%d-%H%M%S).sql"
```

日次の maintenance 実行、バックアップ保存・監視・復元試験は運用側へ組み込んでください。自動スケジュールや DB 冗長化はこの構成には含みません。

## 検証

```bash
bash -n res/main/start.sh
kubectl kustomize res/main/k8s/overlays/local > /tmp/michica-local.yaml
kubectl kustomize res/main/k8s/overlays/production > /tmp/michica-production.yaml
# Python 3 + PyYAML。kubectl を PATH に置くか以下で指定
MICHICA_TEST_KUBECTL="$(command -v kubectl)" \
  python3 -m unittest discover -s res/main/tests -v
```

20件のテストで、起動オプション、パスに空白がある場合、両 Dockerfile のルートコンテキスト、秘密情報再利用・消失・変更拒否、DB 待機の成功・再試行・タイムアウト、展開後のポート・Probe・通信許可・公開設定を確認します。kubectl がない場合のマニフェスト検証は SKIP であり成功に含めません。

アプリの結合試験は末尾 `_test` の専用 DB だけを使用します。配置後のスモーク試験は専用環境で [TEST_SPEC](../../docs/testing/TEST_SPEC.md) に従って実行します。今回できたこと・できなかったことの記録は [こちら](../../docs/testing/reports/2026-12-09-kubernetes.md) です。

構成の参照元: [Kustomize](https://kubernetes.io/docs/tasks/manage-kubernetes-objects/kustomization/)、[Probe](https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/)、[環境変数の展開](https://kubernetes.io/docs/tasks/inject-data-application/define-interdependent-environment-variables/)、[K3s 要件](https://docs.k3s.io/installation/requirements)。
