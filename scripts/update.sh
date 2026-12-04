#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
files=("$@")
config=$(docker compose "${files[@]}" config --images)
if [[ "$config" == *information-hub-api:local* ]]; then
  if ((${#files[@]} == 0)); then files=(-f compose.yaml -f infra/compose/build.yaml); fi
  docker compose "${files[@]}" up -d --build --wait
else
  docker compose "${files[@]}" pull
  docker compose "${files[@]}" up -d --wait
fi
