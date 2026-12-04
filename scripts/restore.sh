#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
file=${1:-}
if [[ ! -f "$file" ]]; then printf '%s\n' '使用方法 bash scripts/restore.sh <バックアップ.dump>' >&2; exit 1; fi
docker compose exec -T db pg_restore --list < "$file" >/dev/null
read -r -p '現在の information-hub データベースを置き換えます。restore と入力して続行: ' confirmation
confirmation=${confirmation%$'\r'}
[[ "$confirmation" == restore ]] || exit 1
running=$(docker compose ps --status running -q api)
if [[ -n "$running" ]]; then
  docker compose stop api
  trap 'docker compose start api' EXIT
fi
docker compose exec -T db pg_restore -U hub -d hub --clean --if-exists --no-owner --single-transaction --exit-on-error < "$file"
printf '%s\n' 'データベースを復元しました。'
