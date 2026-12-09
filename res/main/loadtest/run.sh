#!/usr/bin/env bash
# Run from any directory; measurement results stay under main/.local/.
set -Eeuo pipefail
umask 077

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
MAIN_DIR="$(cd -- "$SCRIPT_DIR/.." && pwd)"
REPO_DIR="$(cd -- "$MAIN_DIR/../.." && pwd)"
K6_BIN=${K6_BIN:-k6}
if ! command -v "$K6_BIN" >/dev/null 2>&1; then
  printf 'k6 が必要です: https://grafana.com/docs/k6/latest/set-up/install-k6/\n' >&2
  exit 1
fi

RESOURCE_TARGET=${RESOURCE_TARGET:-none}
case "$RESOURCE_TARGET" in
  none|k8s|compose) ;;
  *) printf 'RESOURCE_TARGET は none / k8s / compose で指定してください。\n' >&2; exit 1 ;;
esac
export RESOURCE_TARGET
if [[ $RESOURCE_TARGET != none ]]; then
  command -v python3 >/dev/null 2>&1 || { printf '資源測定にはPython 3が必要です。\n' >&2; exit 1; }
  # Authenticate before sampling. The collector itself uses sudo -n.
  if [[ $RESOURCE_TARGET == k8s && -z ${RESOURCE_KUBECTL:-} ]] && command -v k3s >/dev/null 2>&1 && (( EUID != 0 )); then
    sudo -v
  fi
fi

RESULT_DIR=${LOADTEST_RESULT_DIR:-"$MAIN_DIR/.local/loadtest"}
RESULT_NAME=${LOADTEST_RESULT_NAME:-"$(date -u +%Y%m%dT%H%M%SZ)-$$"}
if [[ ! $RESULT_NAME =~ ^[a-zA-Z0-9][a-zA-Z0-9._-]*$ ]]; then
  printf 'LOADTEST_RESULT_NAME は英数字から始まる英数字・._-で指定してください。\n' >&2
  exit 1
fi
mkdir -p -- "$RESULT_DIR"
RESULT_DIR=$(cd -- "$RESULT_DIR" && pwd)
for suffix in json resources.json samples.jsonl conditions.json; do
  if [[ -e $RESULT_DIR/$RESULT_NAME.$suffix ]]; then
    printf '既存の結果を上書きできません: %s\n' "$RESULT_DIR/$RESULT_NAME.$suffix" >&2
    exit 1
  fi
done
export SUMMARY_JSON="$RESULT_DIR/$RESULT_NAME.json"
if [[ -n ${EXPERIMENT_CONDITIONS_FILE:-} ]]; then
  cp -- "$EXPERIMENT_CONDITIONS_FILE" "${SUMMARY_JSON%.json}.conditions.json"
fi
export REVISION=unknown WORKING_TREE=unknown
if git -C "$REPO_DIR" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  REVISION=$(git -C "$REPO_DIR" rev-parse HEAD)
  WORKING_TREE=clean
  if [[ -n $(git -C "$REPO_DIR" status --porcelain) ]]; then WORKING_TREE=dirty; fi
fi

cd -- "$REPO_DIR"
status=0
if [[ $RESOURCE_TARGET == none ]]; then
  "$K6_BIN" run "$SCRIPT_DIR/load.ts" "$@" || status=$?
else
  prefix=${SUMMARY_JSON%.json}
  python3 "$SCRIPT_DIR/monitor.py" \
    --summary "$prefix.resources.json" --samples "$prefix.samples.jsonl" \
    --k6-summary "$SUMMARY_JSON" -- "$K6_BIN" run "$SCRIPT_DIR/load.ts" "$@" || status=$?
  [[ ! -f $prefix.resources.json ]] || printf '資源・割り当て設定: %s\n' "$prefix.resources.json"
  [[ ! -f $prefix.samples.jsonl ]] || printf '資源の時系列: %s\n' "$prefix.samples.jsonl"
fi
if [[ -f $SUMMARY_JSON ]]; then
  printf '結果: %s\n' "$SUMMARY_JSON"
fi
exit "$status"
