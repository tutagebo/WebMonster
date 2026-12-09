#!/usr/bin/env bash
# Repeat one condition, retaining each run's separate HTTP/resource JSON files.
set -Eeuo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPEAT_COUNT=${REPEATS:-3}
if [[ ! $REPEAT_COUNT =~ ^[1-9][0-9]?$ ]]; then
  printf 'REPEATS は1〜99の整数で指定してください。\n' >&2
  exit 1
fi
export REPEAT_COUNT
for (( REPEAT_INDEX=1; REPEAT_INDEX<=REPEAT_COUNT; REPEAT_INDEX++ )); do
  export REPEAT_INDEX
  printf '[PowerID] repeat %s/%s\n' "$REPEAT_INDEX" "$REPEAT_COUNT"
  bash "$SCRIPT_DIR/run.sh" "$@"
done
