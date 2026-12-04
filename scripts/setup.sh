#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
umask 077

if [[ -e .env ]]; then
  printf '%s\n' '.env は作成済みです。構成変更には .env を編集してください。' >&2
  exit 1
fi
command -v openssl >/dev/null
docker compose version >/dev/null
read -r -p '公開オリジン（外部 HTTPS の場合に入力。ローカル使用は Enter）: ' origin
if [[ -n "$origin" && ! "$origin" =~ ^https://[a-zA-Z0-9.-]+(:[0-9]+)?$ ]]; then
  printf '%s\n' 'https://hub.example.com の形式で入力してください。' >&2
  exit 1
fi
read -r -p 'GHCR イメージの接頭辞（例 ghcr.io/org/information-hub。ローカルビルドは Enter）: ' prefix
tag=local
compose_options=(-f compose.yaml)
if [[ -n "$prefix" ]]; then
  if [[ ! "$prefix" =~ ^ghcr\.io/[a-z0-9._/-]+$ ]]; then printf '%s\n' 'GHCR のイメージ名を確認してください。' >&2; exit 1; fi
  read -r -p 'イメージタグ [latest]: ' tag
  tag=${tag:-latest}
  if [[ ! "$tag" =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]]; then printf '%s\n' 'イメージタグを確認してください。' >&2; exit 1; fi
else
  prefix=information-hub
  compose_options+=(-f infra/compose/build.yaml)
fi
read -r -p '同梱 n8n を起動しますか？ [y/N]: ' n8n
with_n8n=false
if [[ "$n8n" =~ ^[Yy]$ ]]; then
  with_n8n=true
  compose_options+=(--profile n8n)
fi
cookie=false
if [[ -n "$origin" ]]; then cookie=true; fi
db_password=$(openssl rand -hex 32)
token=$(openssl rand -hex 32)
n8n_secret=$(openssl rand -hex 32)
{
  printf 'HUB_DB_PASSWORD=%s\nHUB_BOOTSTRAP_TOKEN=%s\n' "$db_password" "$token"
  printf 'HUB_IMAGE_PREFIX=%s\nHUB_IMAGE_TAG=%s\n' "$prefix" "$tag"
  printf 'HUB_PUBLIC_ORIGIN=%s\nHUB_SECURE_COOKIES=%s\n' "$origin" "$cookie"
  printf 'N8N_ENCRYPTION_KEY=%s\n' "$n8n_secret"
  if [[ "$with_n8n" == true ]]; then printf 'COMPOSE_PROFILES=n8n\n'; fi
} > .env
printf '\n初回設定トークン\n%s\n\n' "$token"
if [[ "$tag" == local ]]; then docker compose "${compose_options[@]}" up -d --build --wait
else docker compose "${compose_options[@]}" up -d --pull always --wait; fi
printf '初回設定を開く %s\n' "${origin:-http://localhost:8080}"
if [[ "$with_n8n" == true ]]; then printf 'n8n を開く http://localhost:5678\n'; fi
