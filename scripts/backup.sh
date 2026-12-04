#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
umask 077
output=${1:-"information-hub-$(date -u +%Y%m%dT%H%M%SZ).dump"}
if [[ -e "$output" ]]; then printf '出力先が既に存在します %s\n' "$output" >&2; exit 1; fi
temp=$(mktemp "${output}.XXXXXX")
trap 'rm -f -- "$temp"' EXIT
docker compose exec -T db pg_dump -U hub -d hub --format=custom > "$temp"
ln -- "$temp" "$output"
printf 'バックアップを作成しました %s\n' "$output"
