#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
umask 077

release_tag_pattern='^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'
if (($# > 1)) || [[ ${1:-} != '' && ${1:-} != --show-token ]]; then
  printf '%s\n' '使用方法 bash scripts/setup.sh [--show-token]' >&2
  exit 2
fi
docker compose version >/dev/null

if [[ ! -e .env && ${1:-} != --show-token ]]; then
  command -v openssl >/dev/null
  read -r -p '公開 HTTPS URL（ローカル使用は Enter）: ' origin
  if [[ -n "$origin" && ! "$origin" =~ ^https://[a-zA-Z0-9.-]+(:[0-9]+)?$ ]]; then
    printf '%s\n' 'https://hub.example.com の形式で入力してください。' >&2
    exit 1
  fi
  port=8080
  cookie=false
  if [[ -n "$origin" ]]; then
    read -r -p 'リバースプロキシからの転送先ポート [18080]: ' port
    port=${port:-18080}
    if [[ ! "$port" =~ ^[1-9][0-9]{0,4}$ ]] || ((port > 65535)); then
      printf '%s\n' 'ポートは 1 から 65535 の整数で指定してください。' >&2
      exit 1
    fi
    cookie=true
  fi

  read -r -p '配布元（Enter = ローカルビルド、v0.1.2 = GitHub Release、ghcr.io/... = GHCR）: ' source
  prefix=information-hub
  tag=local
  if [[ "$source" =~ $release_tag_pattern ]]; then
    tag=$source
  elif [[ "$source" =~ ^ghcr\.io/[a-z0-9._/-]+$ ]]; then
    prefix=$source
    read -r -p 'GHCR イメージタグ [latest]: ' tag
    tag=${tag:-latest}
    if [[ ! "$tag" =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]]; then
      printf '%s\n' 'GHCR のイメージタグを確認してください。' >&2
      exit 1
    fi
  elif [[ -n "$source" ]]; then
    printf '%s\n' 'GitHub Release のタグか GHCR のイメージ接頭辞を指定してください。' >&2
    exit 1
  fi

  db_password=$(openssl rand -hex 32)
  token=$(openssl rand -hex 32)
  (
    set -o noclobber
    {
      printf 'HUB_DB_PASSWORD=%s\nHUB_BOOTSTRAP_TOKEN=%s\n' "$db_password" "$token"
      printf 'HUB_IMAGE_PREFIX=%s\nHUB_IMAGE_TAG=%s\nHUB_PORT=%s\n' "$prefix" "$tag" "$port"
      printf 'HUB_PUBLIC_ORIGIN=%s\nHUB_SECURE_COOKIES=%s\n' "$origin" "$cookie"
    } > .env
  )
  printf '\n初回設定トークン\n%s\n\n' "$token"
fi

settings=$(docker compose -f compose.yaml config --environment)
setting() { printf '%s\n' "$settings" | sed -n "s/^$1=//p"; }
if [[ ${1:-} == --show-token ]]; then
  token=$(setting HUB_BOOTSTRAP_TOKEN)
  if [[ -n "$token" ]]; then
    printf '%s\n' "$token"
  else
    docker compose -f compose.yaml exec -T api sh -c 'cat "$HUB_BOOTSTRAP_TOKEN_FILE"'
  fi
  exit
fi

install_release_images() (
  arch=$(docker info --format '{{.OSType}}/{{.Architecture}}')
  if [[ "$arch" != linux/x86_64 && "$arch" != linux/amd64 ]]; then
    printf '%s\n' 'GitHub Release のイメージは Linux x86_64 向けです。' >&2
    exit 1
  fi
  asset="information-hub-$tag-linux-amd64.tar.gz"
  url="https://github.com/tomoya-asdf/information-hub/releases/download/$tag/$asset"
  dir=$(mktemp -d)
  trap 'rm -f -- "$dir/$asset" "$dir/$asset.sha256"; rmdir -- "$dir"' EXIT
  cd -- "$dir"
  curl -fLSs --retry 2 -O "$url"
  curl -fLSs --retry 2 -O "$url.sha256"
  if command -v sha256sum >/dev/null; then
    sha256sum -c "$asset.sha256"
  else
    shasum -a 256 -c "$asset.sha256"
  fi
  docker image load -i "$asset"
)

prefix=$(setting HUB_IMAGE_PREFIX)
tag=$(setting HUB_IMAGE_TAG)
prefix=${prefix:-information-hub}
tag=${tag:-local}
# Let Compose read COMPOSE_FILE from .env for prebuilt images.
compose_options=()
up_options=(-d --wait)
if [[ "$tag" == local && "$prefix" != ghcr.io/* ]]; then
  compose_options=(-f compose.yaml -f infra/compose/build.yaml)
  up_options+=(--build)
elif [[ "$prefix" == information-hub && "$tag" =~ $release_tag_pattern ]]; then
  if ! docker image inspect "$prefix-api:$tag" "$prefix-gateway:$tag" >/dev/null 2>&1; then
    install_release_images
  fi
  up_options+=(--no-build)
else
  up_options+=(--pull always)
fi
docker compose "${compose_options[@]}" up "${up_options[@]}"
origin=$(setting HUB_PUBLIC_ORIGIN)
port=$(setting HUB_PORT)
printf 'information-hub を開く %s\n' "${origin:-http://localhost:${port:-8080}}"
