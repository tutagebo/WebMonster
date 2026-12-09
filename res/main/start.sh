#!/usr/bin/env bash
# Build and start main's local overlay on the K3s node running this script.
set -Eeuo pipefail
set +x
umask 077

MAIN_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd -- "$MAIN_DIR/../.." && pwd)"
STATE_DIR="$MAIN_DIR/.local/local"
NAMESPACE=powerid-local
PORT=8088
ADMIN_EMAIL=admin@example.com
INSTALL_K3S=false
PORT_FORWARD=true
SEED_DATA=true
WORK_DIR=''
PRIV=()

usage() {
  cat <<'HELP'
使い方: bash res/main/start.sh [オプション]

同じPCの単一ノードK3sへ、mainのlocal構成をビルド・配置します。
初回の秘密情報はmain/.local/local/へ生成し、以降は同じ値を使います。

  --install-k3s       K3sが未導入なら公式installerで導入する
                      （TraefikとServiceLBは無効。Dockerは別途必要）
  --admin-email EMAIL 初回管理者メール（既定: admin@example.com）
  --port PORT         localhostの受付ポート（既定: 8088）
  --no-seed           テストデータの初回投入を行わない
  --no-port-forward   Podの起動確認後に終了する
  -h, --help          この説明を表示する

通常はport-forwardを前面で実行します。Ctrl+Cで接続だけ終了します。
アプリとDBはK3s内で動作を続け、データも保持されます。
本番overlay、リモートクラスタ、複数ノードへの配置には対応しません。
HELP
}
log() { printf '[PowerID] %s\n' "$*"; }
die() { printf '[PowerID] エラー: %s\n' "$*" >&2; exit 1; }
need() { command -v "$1" >/dev/null 2>&1 || die "$1 が必要です。"; }
value_arg() { [[ $# -ge 2 && -n $2 ]] || die "$1 の値が必要です。"; }
cleanup() {
  if [[ -n $WORK_DIR && $WORK_DIR == "$STATE_DIR"/run.* ]]; then
    rm -rf -- "$WORK_DIR"
  fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'printf "[PowerID] 起動処理が失敗しました（行 %s）。DBやPVCは削除していません。\n" "$LINENO" >&2' ERR

while (( $# )); do
  case "$1" in
    --install-k3s) INSTALL_K3S=true; shift ;;
    --admin-email) value_arg "$@"; ADMIN_EMAIL=$2; shift 2 ;;
    --port) value_arg "$@"; PORT=$2; shift 2 ;;
    --no-seed) SEED_DATA=false; shift ;;
    --no-port-forward) PORT_FORWARD=false; shift ;;
    -h|--help) usage; exit 0 ;;
    *) die "不明な引数です: $1（--helpを参照）" ;;
  esac
done
[[ $PORT =~ ^[0-9]{1,5}$ ]] || die 'ポート番号は1〜65535で指定してください。'
PORT=$((10#$PORT))
(( PORT >= 1 && PORT <= 65535 )) || die 'ポート番号は1〜65535で指定してください。'
[[ $ADMIN_EMAIL =~ ^[^[:space:]@]+@[^[:space:]@]+\.[^[:space:]@]+$ ]] || die '管理者メールアドレスの形式を確認してください。'
[[ $(uname -s) == Linux ]] || die 'LinuxまたはWSLのBashで実行してください。'
for tool in docker openssl awk flock mktemp; do need "$tool"; done
if $SEED_DATA; then need python3; fi
[[ -f $REPO_DIR/backend/Dockerfile && -f $REPO_DIR/frontend/Dockerfile ]] || die 'リポジトリ全体を配置してください。'
docker info >/dev/null 2>&1 || die 'Dockerへ接続できません。Dockerを起動し、実行権限を確認してください。'
if $PORT_FORWARD && command -v ss >/dev/null 2>&1; then
  [[ -z $(ss -H -ltn "sport = :$PORT") ]] || die "ポート $PORT は使用中です。--portで別の番号を指定してください。"
fi
if (( EUID != 0 )); then
  need sudo
  PRIV=(sudo)
  sudo -v
fi
if ! command -v k3s >/dev/null 2>&1 && ! $INSTALL_K3S; then
  die 'K3sがありません。専用PCで--install-k3sを付けるか、先にK3sを導入してください。'
fi
mkdir -p -- "$STATE_DIR"
chmod 700 "$MAIN_DIR/.local" "$STATE_DIR"
exec 9>"$STATE_DIR/.start.lock"
flock -n 9 || die '別のstart.shが実行中です。'
WORK_DIR=$(mktemp -d "$STATE_DIR/run.XXXXXXXX")
if ! command -v k3s >/dev/null 2>&1; then
  need curl
  log 'K3sを導入します（Traefik・ServiceLBは無効）。'
  curl --proto '=https' --tlsv1.2 -fsSL https://get.k3s.io -o "$WORK_DIR/install-k3s.sh"
  "${PRIV[@]}" env INSTALL_K3S_CHANNEL=stable sh "$WORK_DIR/install-k3s.sh" server \
    --disable=traefik --disable=servicelb
fi
K3S_BIN=$(command -v k3s)
# Pin the local kubeconfig, independent of KUBECONFIG/current-context.
KUBE=("${PRIV[@]}" "$K3S_BIN" kubectl --kubeconfig /etc/rancher/k3s/k3s.yaml --server https://127.0.0.1:6443)
kube() { "${KUBE[@]}" "$@"; }
log '同じPCのK3sの起動を確認します。'
ready=false
for (( attempt=0; attempt<60; attempt++ )); do
  if kube get --raw=/readyz >/dev/null 2>&1; then ready=true; break; fi
  sleep 2
done
$ready || die 'K3sへ接続できません。sudo systemctl status k3sで状態を確認してください。'
nodes=$(kube get nodes -o name)
[[ -n $nodes && $nodes != *$'\n'* ]] || die '単一ノードK3s専用です。複数ノードでは各ノードへのイメージ配布が必要です。'
kube wait --for=condition=Ready nodes --all --timeout=180s
storage=$(kube get storageclass -o go-template='{{range .items}}{{if or (eq (index .metadata.annotations "storageclass.kubernetes.io/is-default-class") "true") (eq (index .metadata.annotations "storageclass.beta.kubernetes.io/is-default-class") "true")}}{{.metadata.name}}{{"\n"}}{{end}}{{end}}')
[[ -n $storage ]] || die '既定のStorageClassが必要です。K3sのlocal-path等を確認してください。'
"${PRIV[@]}" "$K3S_BIN" ctr --address /run/k3s/containerd/containerd.sock --namespace k8s.io version >/dev/null 2>&1 || die 'K3s標準のcontainerdへ接続できません。--dockerで導入したK3sには対応しません。'
namespace_exists=$(kube get namespace "$NAMESPACE" --ignore-not-found -o name)
APP_SECRET="$STATE_DIR/app.env"
DB_SECRET="$STATE_DIR/database.env"
if [[ ! -f $APP_SECRET || ! -f $DB_SECRET ]]; then
  existing=''
  claims=''
  if [[ -n $namespace_exists ]]; then
    existing=$(kube -n "$NAMESPACE" get secret app-secrets database-secrets --ignore-not-found -o name)
    claims=$(kube -n "$NAMESPACE" get pvc -o name)
  fi
  [[ -z $existing && -z $claims ]] || die "既存Secret/PVCがあります。元のapp.envとdatabase.envを $STATE_DIR へ戻してください。"
  if [[ ! -f $APP_SECRET ]]; then
    {
      printf 'MYSQL_PASSWORD=%s\n' "$(openssl rand -hex 24)"
      printf 'BOOTSTRAP_ADMIN_EMAIL=%s\n' "$ADMIN_EMAIL"
      printf 'BOOTSTRAP_ADMIN_PASSWORD=%s\n' "$(openssl rand -hex 12)"
      printf 'WORKOUT_TOKEN_KEY=%s\n' "$(openssl rand -hex 32)"
      printf 'RESEND_API_KEY=\nRESEND_FROM_EMAIL=\n'
    } >"$WORK_DIR/app.env"
    mv -- "$WORK_DIR/app.env" "$APP_SECRET"
  fi
  if [[ ! -f $DB_SECRET ]]; then
    printf 'MYSQL_ROOT_PASSWORD=%s\n' "$(openssl rand -hex 24)" >"$WORK_DIR/database.env"
    mv -- "$WORK_DIR/database.env" "$DB_SECRET"
  fi
  log "初期認証情報を $STATE_DIR に保存しました。"
fi
chmod 600 "$APP_SECRET" "$DB_SECRET"

# Never source env files: kubectl reads the values literally, including quotes.
validate_env() {
  local file=$1 allowed=$2 line key number=0
  local -A found=()
  while IFS= read -r line || [[ -n $line ]]; do
    number=$((number + 1))
    line=${line%$'\r'}
    [[ $line =~ ^[[:space:]]*(#|$) ]] && continue
    [[ $line =~ ^[A-Z_][A-Z0-9_]*= ]] || die "$(basename "$file") の${number}行目はKEY=VALUE形式で記入してください。"
    key=${line%%=*}
    [[ " $allowed " == *" $key "* ]] || die "$(basename "$file") に未対応のキーがあります: $key"
    [[ ! ${found[$key]+present} ]] || die "$(basename "$file") の $key が重複しています。"
    found[$key]=1
    [[ $line != *CHANGE_ME* ]] || die "$(basename "$file") の記入例を実際の値へ変更してください。"
  done <"$file"
}
read_env() {
  awk -v key="$2" 'index($0, key "=") == 1 {sub(/\r$/, ""); print substr($0, length(key) + 2)}' "$1"
}
validate_env "$APP_SECRET" 'MYSQL_PASSWORD BOOTSTRAP_ADMIN_EMAIL BOOTSTRAP_ADMIN_PASSWORD WORKOUT_TOKEN_KEY RESEND_API_KEY RESEND_FROM_EMAIL'
validate_env "$DB_SECRET" 'MYSQL_ROOT_PASSWORD'
for key in MYSQL_PASSWORD BOOTSTRAP_ADMIN_EMAIL BOOTSTRAP_ADMIN_PASSWORD WORKOUT_TOKEN_KEY; do
  [[ -n $(read_env "$APP_SECRET" "$key") ]] || die "app.envの $key が空です。"
done
[[ -n $(read_env "$DB_SECRET" MYSQL_ROOT_PASSWORD) ]] || die 'database.envのMYSQL_ROOT_PASSWORDが空です。'
saved_email=$(read_env "$APP_SECRET" BOOTSTRAP_ADMIN_EMAIL)
[[ $saved_email =~ ^[^[:space:]@]+@[^[:space:]@]+\.[^[:space:]@]+$ ]] || die 'app.envの管理者メールアドレスを確認してください。'
admin_password=$(read_env "$APP_SECRET" BOOTSTRAP_ADMIN_PASSWORD)
# ASCII range matching must not depend on the host's locale collation rules.
(
  export LC_ALL=C
  [[ $admin_password =~ ^[!-~]{12,32}$ ]]
) || die '管理者パスワードは空白なしのASCII文字12〜32文字で指定してください。'
[[ $(read_env "$APP_SECRET" WORKOUT_TOKEN_KEY) =~ ^[[:xdigit:]]{64}$ ]] || die 'WORKOUT_TOKEN_KEYは64文字のhexで指定してください。'
resend_key=$(read_env "$APP_SECRET" RESEND_API_KEY)
resend_from=$(read_env "$APP_SECRET" RESEND_FROM_EMAIL)
[[ -n $resend_key && -n $resend_from || -z $resend_key && -z $resend_from ]] || die 'RESEND_API_KEYとRESEND_FROM_EMAILは両方設定するか、両方空にしてください。'
# Changing Secret values does not change the passwords inside an existing DB.
if [[ -n $namespace_exists ]]; then
  database_claim=$(kube -n "$NAMESPACE" get pvc data-db-0 --ignore-not-found -o name)
  for pair in app-secrets:MYSQL_PASSWORD database-secrets:MYSQL_ROOT_PASSWORD; do
    secret=${pair%%:*}
    key=${pair#*:}
    file=$APP_SECRET
    [[ $secret != database-secrets ]] || file=$DB_SECRET
    stored=$(kube -n "$NAMESPACE" get secret "$secret" --ignore-not-found -o "jsonpath={.data.$key}")
    [[ -z $database_claim || -n $stored ]] || die "既存PVCがありますが、Secret $secret の $key がありません。元のSecretを復元してください。"
    wanted=$(printf %s "$(read_env "$file" "$key")" | openssl base64 -A)
    [[ -z $stored || $stored == "$wanted" ]] || die "$key が既存Secretと異なります。DB内のパスワード変更とSecret更新を別途行ってください。"
  done
fi

# Unique tags avoid starting cached images after rebuilding the same local tag.
tag="local-$(date -u +%Y%m%d%H%M%S)-$(openssl rand -hex 3)"
api_image="powerid-api:$tag"
frontend_image="powerid-frontend:$tag"
log 'API・frontendのイメージをビルドします。'
docker build -t "$api_image" "$REPO_DIR/backend"
docker build -f "$REPO_DIR/frontend/Dockerfile" -t "$frontend_image" "$REPO_DIR"
log 'イメージを同じPCのK3sへ取り込みます。'
docker save "$api_image" "$frontend_image" | \
  "${PRIV[@]}" "$K3S_BIN" ctr --address /run/k3s/containerd/containerd.sock --namespace k8s.io images import -
cat >"$WORK_DIR/kustomization.yaml" <<YAML
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - ../../../k8s/overlays/local
images:
  - name: powerid-api
    newTag: $tag
  - name: powerid-frontend
    newTag: $tag
configMapGenerator:
  - name: app-config
    behavior: merge
    literals:
      - APP_ORIGIN=http://localhost:$PORT
YAML
secret_hash=$(openssl dgst -sha256 "$APP_SECRET" | awk '{print $NF}')
cat >>"$WORK_DIR/kustomization.yaml" <<YAML
patches:
  - target:
      kind: Deployment
      name: api
    patch: |-
      apiVersion: apps/v1
      kind: Deployment
      metadata:
        name: api
      spec:
        template:
          metadata:
            annotations:
              powerid.local/app-secrets-hash: "$secret_hash"
YAML
kube kustomize "$WORK_DIR" >"$WORK_DIR/resources.yaml"
log "Namespace $NAMESPACE へ配置します。"
kube apply -f "$MAIN_DIR/k8s/overlays/local/namespace.yaml"
kube -n "$NAMESPACE" create secret generic app-secrets --from-env-file="$APP_SECRET" \
  --dry-run=client -o yaml | kube apply --server-side --field-manager=powerid-start -f -
kube -n "$NAMESPACE" create secret generic database-secrets --from-env-file="$DB_SECRET" \
  --dry-run=client -o yaml | kube apply --server-side --field-manager=powerid-start -f -
kube apply --dry-run=server -f "$WORK_DIR/resources.yaml" >/dev/null
kube apply -f "$WORK_DIR/resources.yaml"
kube -n "$NAMESPACE" rollout status statefulset/db --timeout=900s
kube -n "$NAMESPACE" rollout status deployment/api --timeout=1500s
kube -n "$NAMESPACE" rollout status deployment/frontend --timeout=300s
if $SEED_DATA; then
  log '研究用のテストデータを確認・投入します（投入済みならスキップ）。'
  bash "$REPO_DIR/res/testdata/seed.sh" "${KUBE[@]}" -n "$NAMESPACE"
fi
log "起動しました。管理者メールと初期パスワード: $APP_SECRET"
if $PORT_FORWARD; then
  log "http://localhost:$PORT を開いてください。Ctrl+Cで接続を終了します。"
  kube -n "$NAMESPACE" port-forward service/frontend "$PORT:80" --address=127.0.0.1
else
  log "接続例: sudo k3s kubectl -n $NAMESPACE port-forward service/frontend $PORT:80 --address=127.0.0.1"
fi

