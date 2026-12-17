#!/bin/sh
set -eu
cd "$(dirname "$0")"
if ! docker info >/dev/null 2>&1; then
  echo "Start Docker and check your connection to the Docker engine." >&2
  exit 1
fi
docker compose up --build --detach --wait
docker compose exec -T hub /cude dashboard
