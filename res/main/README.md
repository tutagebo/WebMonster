# Kubernetes 構成

Docker ComposeとK3sの性能比較では、同じイメージ・リソース上限・DB条件を生成する [比較実験用構成](../comparison/README.md) を使ってください。以下の通常起動手順とはプロジェクト・Namespaceを分けています。

研究用データの自動投入にはPython 3が必要です。中規模条件は `DEMO_USERS=1000 DEMO_DAYS=90 DEMO_SEED=42 DEMO_DATE=2026-12-02 bash res/main/start.sh` で初回から指定できます。Composeへの投入、固定シード、履歴の負荷測定は [テストデータの説明](../testdata/README.md) と [負荷測定の説明](loadtest/README.md) を参照してください。

既存のアプリ、Dockerfile、Compose、`.env`を変更せずに、このシステムを Kubernetes へ配置するための追加ファイルです。マニフェストと起動スクリプトは `res/main/`、研究用データの投入処理は `res/testdata/` に置いています。既存 Dockerfile をそのままビルドします。

小規模な予約サイト・ECサイトでも、共通の Web/API と、任意の MySQL・Ingress を組み合わせて使えます。初期構成は各1台です。Kubernetes 自体、Ingress Controller、ストレージはサイト間で共有し、サイトのリソースと認証情報は Namespace ごとに分離します。

## ディレクトリ

```text
main/
├── .gitignore                         # .local/ の秘密情報・作業ファイルを除外
├── README.md
├── start.sh                          # 単一ノードK3sへのビルド・配置・起動確認
├── secrets/
│   ├── app.env.example                # APIとDBの接続パスワード、管理者等の記入例
│   └── database.env.example           # DB rootパスワードの記入例
└── k8s/
    ├── base/                          # 共通: Web/API、Service、NetworkPolicy
    ├── components/
    │   ├── mysql/                     # 任意: MySQL、永続ストレージ、通信許可
    │   └── ingress/                   # 任意: TLS付き公開経路、通信許可
    ├── apps/powerid/                  # 本システムの環境変数、DB待機、称号取込
    └── overlays/
        ├── local/                     # powerid-local: HTTP、port-forward
        └── production/                # powerid: HTTPS、公開ドメイン、イメージ
```

公開時の経路は `HTTPS → 共有Ingress Controller → frontend:80 → api:8080 → db:3306` です。`/api/` の振り分けは既存 Nginx が行うので、ブラウザからは同一オリジンになります。API・DBを外部に公開する Service は作りません。ローカル用には Ingress を作りません。

## 前提と初期値

- Kubernetes 1.32以降と、そのクラスタでサポートされるバージョンの `kubectl`。Kustomize は `kubectl kustomize` / `kubectl apply -k` を使います。追加CRDやHelmは不要です。
- 本番の初期値は、K3sに付属する Traefik（IngressClass `traefik`、Namespace `kube-system`、Podラベル `app.kubernetes.io/name=traefik`、HTTPSエントリーポイント `websecure`）です。別のクラスタでも、後述の設定を合わせて使えます。Controllerのインストールや設定変更はここでは行いません。
- NetworkPolicyを実際に適用できるCNIが必要です。CoreDNSのPodラベルは `k8s-app=kube-dns` を想定します。NodeLocal DNSや別のDNSを使う場合は `base/network-policy.yaml` のDNS許可先を調整してください。
- ReadWriteOnce の動的プロビジョニングに対応する既定の StorageClass が必要です。DBの初期容量は10Giです。既定のStorageClassがなければ `volumeClaimTemplates[].spec.storageClassName` を指定してください。
- 本番は、クラスタから取得できるレジストリ上のAPI/Webイメージ、公開先へのDNS、ドメインに対応するTLS証明書が必要です。
- 通常時の3コンテナの requests 合計は CPU 225m・メモリ704Miです。OS、Kubernetes、Ingress、ビルド用のリソースは別途必要です。値は負荷に応じて調整してください。

以下のコマンドは、リポジトリのルートで実行する **bash / WSL** の例です。既存の `.env` を自動で読み込む処理はありません。`kubectl` の向き先を `kubectl config current-context` で確認してから実行してください。

## スクリプトでまとめて起動する

Linux / WSL上で、リポジトリ全体とDockerが用意されている場合に使えます。同じPCにある**単一ノードのK3s（標準containerd）**へ、`local` overlayを配置します。既存のDocker / Composeや本番overlayの設定は変更しません。

```bash
# K3sが導入済みの場合
bash res/main/start.sh

# 空いている専用PCなどへK3sの導入も行う場合
bash res/main/start.sh --install-k3s --admin-email admin@example.com
```

Dockerは事前に導入・起動し、実行ユーザーから`docker info`が成功する状態にしてください。Bash 4以降、OpenSSL、`flock`（Ubuntuではutil-linux）、必要に応じてsudoを使います。K3s導入オプションは公式installerを取得して実行し、K3sをsystemdサービスとして追加します。TraefikとServiceLBは無効にして導入するため、既存の80・443番の公開入口を追加しません。導入済みのK3sの設定は変更しません。K3s自体の導入はホストの通信設定も変更するので、実行先のPCを確認してください。

スクリプトは、クラスタの起動・単一ノード・既定StorageClassを確認し、初回の認証情報を生成、API / frontendをビルド、イメージをK3sへ取り込み、Secretとリソースを配置します。DB・API・frontendの起動完了後に研究用データを投入し、`http://localhost:8088`へのport-forwardを開始します。Kubernetes APIは同じPCの`https://127.0.0.1:6443`へ接続し、普段のkubectlのcurrent-contextには依存しません。

管理者メールと初期パスワードは`res/main/.local/local/app.env`に保存されます。DB root用は同じフォルダの`database.env`です。既定の管理者メールは`admin@example.com`なので、初回は`--admin-email`で利用するアドレスを指定できます。秘密情報のファイルは権限600で作り、ログには値を表示しません。再実行しても同じファイルとDBを利用します。メール送信は既定で無効です。

```bash
# 8088番を既存サービスが使用している場合（Originも自動で合わせます）
bash res/main/start.sh --port 18088

# 配置と起動確認だけで終了する場合
bash res/main/start.sh --no-port-forward

# オプション一覧
bash res/main/start.sh --help
```

通常実行中は接続を維持するためターミナルを開いておきます。Ctrl+Cでport-forwardを終了してもPodとDBは動作を続けます。コードを変更したらCtrl+Cで接続を終了してから再実行してください。毎回異なるイメージタグで配置するので、古いlocalタグのキャッシュを使うことを避けられます。別PCのブラウザーから確認する場合はSSHトンネル等でlocalhostのポートを転送します。常時公開するステージングのドメイン・Caddy連携は別途構成してください。

認証情報のファイルを失くした状態で既存Secret/PVCがある場合は、自動生成を停止します。バックアップした元のファイルを戻してください。既存のDB用PVCがあり、SecretまたはDBパスワードのキーが消失・空になっている場合も、ビルド・配置前に停止します。元のSecretを復元してください。DBパスワードが既存Secretと異なる場合も停止します。MySQL内のパスワード変更とSecret更新は、DBの運用手順に従って別途行ってください。初期管理者パスワードをファイルで変更しても、既存アカウントのパスワードは上書きされません。

`production` overlay、複数ノード、リモートK3s、K3sの`--docker`構成、独自APIポート・containerdソケットには対応しません。以下は手動で配置する場合の手順です。

## テストデータ

起動スクリプトは、APIの初期化・起動確認後に研究用データを自動投入します。既定ではテストユーザー100人、追加イベント10件、30日分の参加履歴3,000件・運動記録6,000件と、称号・コイン残高を用意します。既存の管理者や初期データは保持し、投入済みならスキップします。

一般ユーザーのログイン例は `demo00001@example.test` / `PowerID-Demo-1234` です。管理画面は初期管理者を使ってください。投入を省くには `bash res/main/start.sh` に `--no-seed` を付けます。

データ量の指定、起動済み環境への投入、内容・検証方法は [テストデータの説明](../testdata/README.md) を参照してください。

## 1. ローカルで起動する

既存サービスとポートが競合する場合は、port-forwardの左側を変更し、`apps/powerid/app.env` の `APP_ORIGIN` も同じポートに合わせてください。

### イメージを準備

```bash
docker build -t powerid-api:local backend
# 規約の正本を取り込むため、frontendはルートをビルドコンテキストにする
docker build -f frontend/Dockerfile -t powerid-frontend:local .
```

クラスタの各ノードからイメージが見える必要があります。Dockerのローカルイメージは、別のコンテナランタイムや別ノードへ自動では共有されません。

例: 既存のkindクラスタを利用する場合は `kind load docker-image powerid-api:local powerid-frontend:local --name <クラスタ名>`。K3sを利用する場合は、レジストリへpushしてlocal overlayの `images` を変更するか、`docker save ... | sudo k3s ctr images import -` で対象ノードごとに取り込んでください。生成されるタグは `local` なので imagePullPolicy の既定値は `IfNotPresent` です。同じタグで再ビルドした場合は、各ノードへ再取り込みしてDeploymentを再起動します。本番は更新ごとに異なるタグ／digestを使ってください。

### Secretを準備

```bash
mkdir -p res/main/.local/local
cp res/main/secrets/app.env.example res/main/.local/local/app.env
cp res/main/secrets/database.env.example res/main/.local/local/database.env
chmod 600 res/main/.local/local/*.env
# エディタで2ファイルのCHANGE_MEとメールアドレスを置き換える
# WORKOUT_TOKEN_KEYの生成例: openssl rand -hex 32
```

`BOOTSTRAP_ADMIN_PASSWORD` は半角英数字・記号12〜32文字、空白なしです。`WORKOUT_TOKEN_KEY` は64文字のhexです。コピーした記入例のままでは起動しません。`MYSQL_PASSWORD` と `MYSQL_ROOT_PASSWORD` は別々の十分長い乱数にしてください。`--from-env-file` は引用符も値に含めるため、値を引用符で囲まないでください。

`RESEND_API_KEY` と `RESEND_FROM_EMAIL` は両方空ならパスワード再設定メールが無効、両方設定すれば有効です。筋トレ連携の鍵は再デプロイでも同じ値を保管してください。`app-secrets` はAPIとMySQL、`database-secrets` はMySQLだけが参照し、frontendには秘密情報を渡しません。

```bash
kubectl apply -f res/main/k8s/overlays/local/namespace.yaml
kubectl -n powerid-local create secret generic app-secrets \
  --from-env-file=res/main/.local/local/app.env --dry-run=client -o yaml | kubectl apply -f -
kubectl -n powerid-local create secret generic database-secrets \
  --from-env-file=res/main/.local/local/database.env --dry-run=client -o yaml | kubectl apply -f -

kubectl apply -k res/main/k8s/overlays/local
kubectl -n powerid-local rollout status statefulset/db --timeout=900s
kubectl -n powerid-local rollout status deployment/api --timeout=1500s
kubectl -n powerid-local rollout status deployment/frontend --timeout=300s
kubectl -n powerid-local port-forward service/frontend 8088:80 --address=127.0.0.1
```

`http://localhost:8088` で開きます。Originの検証があるため、`127.0.0.1` を使う場合は `APP_ORIGIN` もその表記に合わせてください。

MySQLの実際のSQL実行が成功するまでinit containerが待機します。続いて既存APIがマイグレーション・管理者作成・称号取込を行います。DBの一時停止でAPIを再起動し続けないよう、APIのreadinessはDB接続を含む `/api/health`、livenessとstartupはAPIのTCPポートです。Nginxは `/health` を使います。

DB待機は1回のinit container実行につき実時間で最大600秒です。MySQLクライアントが応答しない場合も終了させ、停止しなければ5秒後に強制終了します。APIのstartup probeは最大300秒、Deploymentの進行期限はこれらとイメージ取得・スケジューリングの余裕を含め1200秒です。起動スクリプトと手動手順の待機時間はDBが900秒、APIが1500秒です。init containerは失敗時に再実行されますが、期限を超えた場合は起動確認が失敗します。

## 2. HTTPSで公開する

### 環境に合わせるファイル

| 設定 | ファイル・項目 |
|---|---|
| API / Webイメージ | `k8s/overlays/production/kustomization.yaml` の `images` |
| 公開Origin・Secure Cookie | 同ファイルの `app-config`。既定は `https://bnbn.nattoufu.com` / `true` |
| 公開ドメイン・TLS Secret名 | `k8s/overlays/production/ingress-patch.yaml` |
| IngressClass | `k8s/components/ingress/ingress.yaml` の値をoverlayからpatch |
| ControllerのNamespace・Podラベル | `k8s/components/ingress/network-policy.yaml` の値をoverlayからpatch |
| Nginxが信頼するController送信元CIDR | `k8s/overlays/production/00-real-ip.conf`。既定はK3sの `10.42.0.0/16` |
| DB容量・StorageClass・リソース量 | StatefulSet / Deploymentをoverlayからpatch |

`00-real-ip.conf` を既存 Nginx に追加マウントし、アプリのファイルを変更せずに実クライアントIPをAPIへ渡します。信頼するCIDRはControllerの実際の送信元に絞り、NetworkPolicyの許可先と合わせてください。クラスタCIDRが異なると利用者を同じプロキシIPとして数えることがあるため、公開前に実IPが正しく扱われることを確認してください。前段にCDNやLoadBalancerがある場合、その転送ヘッダーの信頼設定もController側で合わせてください。

このoverlayはTraefikの `websecure` のみで公開します。HTTPからHTTPSへの転送が必要な場合は共有Controller側に設定してください。他のControllerを使う場合は、Traefik用annotationを取り除き、そのControllerのHTTPS強制設定に置き換えます。Controllerのアクセスログにもトークンを含むURLやクエリをそのまま記録しない設定が必要です。

公開ドメインの初期値は既存SEOのURLと一致させています。既存HTML・SEO・サイトマップのURLは `APP_ORIGIN` では書き換わりません。本システムを別ドメインへ移す場合、その対応には別途既存アプリの変更が必要です。

### ビルド・配置

以下のレジストリ名とタグは実際の値に置き換え、同じ値をoverlayの `images` に設定します。マルチアーキテクチャが必要な場合は対象ノードに合うイメージを用意してください。

```bash
docker build -t registry.example.com/powerid/api:20261126-1 backend
docker build -f frontend/Dockerfile -t registry.example.com/powerid/frontend:20261126-1 .
docker push registry.example.com/powerid/api:20261126-1
docker push registry.example.com/powerid/frontend:20261126-1

mkdir -p res/main/.local/production
cp res/main/secrets/app.env.example res/main/.local/production/app.env
cp res/main/secrets/database.env.example res/main/.local/production/database.env
chmod 600 res/main/.local/production/*.env
# 環境ごとに異なる認証情報を設定する

kubectl apply -f res/main/k8s/overlays/production/namespace.yaml
kubectl -n powerid create secret generic app-secrets \
  --from-env-file=res/main/.local/production/app.env --dry-run=client -o yaml | kubectl apply -f -
kubectl -n powerid create secret generic database-secrets \
  --from-env-file=res/main/.local/production/database.env --dry-run=client -o yaml | kubectl apply -f -

# 公開ドメインに対応する証明書と秘密鍵を用意する
kubectl -n powerid create secret tls site-tls \
  --cert=res/main/.local/production/fullchain.pem \
  --key=res/main/.local/production/privkey.pem --dry-run=client -o yaml | kubectl apply -f -

# 生成結果と、対象クラスタ側での検証
kubectl kustomize res/main/k8s/overlays/production
kubectl apply --dry-run=server -k res/main/k8s/overlays/production
kubectl apply -k res/main/k8s/overlays/production
kubectl -n powerid rollout status statefulset/db --timeout=900s
kubectl -n powerid rollout status deployment/api --timeout=1500s
kubectl -n powerid rollout status deployment/frontend --timeout=300s
```

プライベートレジストリを使う場合は、同じNamespaceにpull用Secretを別途作成し、API/Webの `spec.template.spec.imagePullSecrets` をoverlayで指定します。

DNSを公開入口へ向け、HTTPS、ログイン、利用者ごとの認証試行制限、必要なら再設定メールを確認してください。証明書の取得・更新は共有cert-manager等の運用に組み込むか、期限前に `site-tls` を更新します。この構成は証明書を自動発行しません。

## 負荷測定

TypeScript / k6 の測定コードを [loadtest/README.md](loadtest/README.md) に用意しています。
公開イベント一覧、フロントのHTML配信、両方の混合負荷をRPS指定で測定できます。

```bash
RATE=5 DURATION=1m bash res/main/loadtest/run.sh

# K3sのCPU・メモリ・requests/limitsも一緒に保存（Python 3・Metrics APIが必要）
RESOURCE_TARGET=k8s RATE=10 DURATION=1m bash res/main/loadtest/run.sh

# Composeを18088番で起動している場合
RESOURCE_TARGET=compose BASE_URL=http://127.0.0.1:18088 \
  RATE=10 DURATION=1m bash res/main/loadtest/run.sh
```

k6 を事前に導入してください。資源記録を有効にすると、コンテナのCPU・メモリ時系列と開始・終了時の割り当て設定を、k6結果と同じ実行IDで保存します。結果と測定条件は `res/main/.local/loadtest/` にJSONで保存します。
既定では `start.sh` の localhost:8088 に接続します。別PCからの測定方法と、port-forward経由の測定上の違いは測定用READMEを参照してください。

## 更新・バックアップ・データ保持

- APIは `Recreate` なので更新時に短い停止が発生します。起動時マイグレーションのため旧版と新版の並行稼働を避けています。APIが持つ認証試行制限はメモリ内にあるので、単純なHPA追加や複数replica運用は前提にしていません。
- ConfigMapにはKustomizeのハッシュが付き、設定・称号ファイルの変更で対象Podが更新されます。Secretの変更は環境変数に自動反映されないため、必要なDeploymentを `kubectl rollout restart` してください。
- MySQLのユーザー名・DB名・パスワードの環境変数は**空のデータ領域の初期化時だけ**使われます。既存PVCに対しSecretを書き換えてもDBユーザーのパスワードは変わりません。変更時はDB内のユーザー変更とSecret更新を合わせて実施します。管理者の初期パスワードも既存アカウントを上書きしません。
- MySQLは単一インスタンスです。PVC保持はバックアップや可用性を保証しません。定期的なクラスタ外へのバックアップと復元確認が必要です。商用の予約・決済で求める可用性に応じて、後述の外部DBへ置き換えてください。
- StatefulSet削除・scale時はPVCを保持します。ただしNamespaceやPVC自体の削除、StorageClassのreclaim policyによってはデータを失います。データを残す運用ではNamespaceとPVCを削除しないでください。
- 既存Composeの `mysql_data` は自動移行しません。KubernetesのDBは新しいデータ領域です。既存データを使う場合は停止時間を確保し、Compose側から取得したバックアップを新DBへ復元してからAPIを起動します。

更新前の論理バックアップ例です。出力をGitへ追加せず、取得後に別ストレージへ保管してください。

```bash
mkdir -p res/main/.local/backups
chmod 700 res/main/.local/backups
kubectl -n powerid exec db-0 -- sh -ec \
  'MYSQL_PWD="$MYSQL_PASSWORD" exec mysqldump --user="$MYSQL_USER" --single-transaction --no-tablespaces --set-gtid-purged=OFF --databases "$MYSQL_DATABASE"' \
  > "res/main/.local/backups/powerid-$(date -u +%Y%m%dT%H%M%SZ).sql"
# コマンドの終了コードとファイル内容を確認する
```

復元時は対象を確認し、まずAPIを停止して、**復元先用のDB**へ取り込んでください。SQLの適用は復元先のデータを上書きする可能性があります。

```bash
kubectl -n powerid scale deployment/api --replicas=0
kubectl -n powerid wait --for=delete pod -l app.kubernetes.io/component=api --timeout=120s
kubectl -n powerid exec -i db-0 -- sh -ec \
  'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql --user=root' \
  < res/main/.local/backups/restore.sql
# 復元が成功したことを確認してから起動する
kubectl -n powerid scale deployment/api --replicas=1
kubectl -n powerid rollout status deployment/api --timeout=1500s
```

アプリのイメージだけを戻してもDBスキーマは戻りません。更新前バックアップと、戻すバージョンの互換性を確認して復旧してください。

称号取込は `k8s/apps/powerid/titles.json` を編集して `apply -k` します。初期値は `[]` なので既存 `imports/titles.json` の内容は自動で取り込みません。利用する場合は、その内容をこの新規ファイルにコピーしてください。

確認用コマンド:

```bash
kubectl -n powerid get pods,services,ingress,pvc
kubectl -n powerid logs deployment/api
kubectl -n powerid logs deployment/api -c wait-for-database
kubectl -n powerid logs db-0
kubectl -n powerid get events --sort-by=.lastTimestamp
```

## 別の予約サイト・ECサイトへ流用する

共有するのは `base/` と `components/`、サイトごとに用意するのは `apps/<サイト名>/` と `overlays/<サイト名>-<環境>/` です。PowerIDを経由せず `base/` を参照すれば、このシステムの称号・管理者・ワールド連携設定は入りません。

1. `apps/<サイト名>/kustomization.yaml` で `../../base` を参照します。DBが必要なら `../../components/mysql` を追加します。
2. `app-config` のConfigMapを生成し、各環境のNamespaceに `app-secrets` を別途作成します。MySQL componentを使う場合は `database-config`（`MYSQL_DATABASE` / `MYSQL_USER` / `TZ`）、`app-secrets.MYSQL_PASSWORD`、`database-secrets.MYSQL_ROOT_PASSWORD` も必要です。
3. Web/APIのイメージ、ポート、ヘルスチェック、ユーザーID、書込み領域、リソース量、起動前処理をそのアプリに合わせてpatchします。baseは80番のNginx系Webと8080番のAPIを想定しています。APIに必要なHTTP listen設定やDB接続設定も明示してください。
4. overlayでサイト専用の `namespace` とそのNamespaceリソースを指定します。必要なら共有Ingress componentを追加し、ドメイン・TLS Secret・Controllerとの接続条件をpatchします。同じNamespaceに別サイトを置く構成ではありません。サイトラベルを付ける場合は、この構成と同様に labels.includeSelectors を false、includeTemplates を true にし、DNSやControllerのPod selectorへサイトラベルが入らないようにしてください。`api` / `db` / `frontend` というService名はNamespaceごとに使えます。
5. 予約・決済メール等の外部通信、Webhookの入口、画像アップロードの保存先を合わせます。baseの通信許可はDNS・Web→API・API→HTTPS、MySQL componentはAPI→DBです。Redisや外部DB等は宛先とポートの許可を追加してください。APIのHTTPS送信許可は宛先を限定していないので、必要ならCNIのFQDN制御等で絞ります。

画像アップロードがあるサイトでは、現在のread-only設定に合わせ、オブジェクトストレージや専用PVCとマウントを追加します。決済の秘密鍵・メールの認証情報は `app-secrets` または専用Secretに置きます。共通baseへサイト固有の資格情報は書きません。

外部のマネージドDBを使う場合はMySQL componentを外し、APIの接続先・TLS設定とNetworkPolicyの送信先を設定します。PowerID profileを複製する場合はDB待機init containerの接続先・認証方式も変更するか、置き換えてください。MySQLのroot用SecretとPVCは不要になります。本システムが `DATABASE_DSN` を優先する点も利用できます。

## 検証

起動スクリプトは、クラスタやDockerを実際に操作しないモック試験で確認できます。Python 3を使い、実行用フォルダは一時ディレクトリに作ります。

```bash
bash -n res/main/start.sh
python3 res/main/tests/test_start.py
python3 res/main/tests/test_database_wait.py
# kubectlを指定すると、一時overlayの生成も実際のKustomizeで検証します
POWERID_TEST_KUBECTL="$(command -v kubectl)" python3 res/main/tests/test_start.py
```

`test_database_wait.py` はGNU `timeout`を使い、mainとk3s-simpleのDB待機について即時成功・再試行後の成功・接続不可・クライアント無応答を短い制限時間で確認します。実DBには接続しません。


クラスタなしで生成できます。Secretは別途作成するため、生成結果に実際の認証情報は入りません。

```bash
kubectl kustomize res/main/k8s/overlays/local > /tmp/powerid-local.yaml
kubectl kustomize res/main/k8s/overlays/production > /tmp/powerid-production.yaml
# kubeconformを別途導入している場合
kubeconform -strict -summary -kubernetes-version 1.35.0 /tmp/powerid-local.yaml /tmp/powerid-production.yaml
```

作成時にkubectl 1.35.0 / Kustomize 5.7.1 / kubeconform 0.7.0で、localの17リソース・productionの20リソースと、別サイトとして共通構成を使う17リソースを検証しました。DNS・Ingressのselector、Namespace、参照先の整合性も確認しています。既存Dockerfileのビルドと、分離した一時Docker環境でDB初期化・API起動・Nginxの権限とプロキシ・管理者ログイン・バックアップを確認しました。実クラスタへの適用は行っていません。

実クラスタのAdmission、CNI、ストレージ、証明書、DNSは対象環境で確認してください。

参考:
- [Kubernetes: Kustomize](https://kubernetes.io/docs/tasks/manage-kubernetes-objects/kustomization/)
- [Kubernetes: NetworkPolicy](https://kubernetes.io/docs/concepts/services-networking/network-policies/)
- [Kubernetes: StatefulSetとPVC保持](https://kubernetes.io/docs/concepts/workloads/controllers/statefulset/)
- [Traefik: Kubernetes Ingress](https://doc.traefik.io/traefik/reference/routing-configuration/kubernetes/ingress/)
