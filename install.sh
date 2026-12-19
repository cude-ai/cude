#!/usr/bin/env bash
# Install the management CLI only. No shell profiles or services are modified.
set -euo pipefail
umask 077
install_cude_cli() {
  local bin target actual expected
  bin=${CUDE_BIN_DIR:-"$HOME/.local/bin"}
  [[ "$bin" == /* ]] || { echo "CUDE_BIN_DIR must be absolute." >&2; return 1; }
  mkdir -p "$bin"
  target="$bin/cude"
  if [[ -L "$target" || ( -e "$target" && ! -f "$target" ) ]] || { [[ -f "$target" ]] && ! grep -q '^# Cude management CLI\.' "$target"; }; then
    echo "An unmanaged file already exists at $target. Select a different CUDE_BIN_DIR." >&2
    return 1
  fi
  stage=$(mktemp "$bin/.cude.XXXXXXXX")
  trap 'rm -f -- "$stage"' EXIT
  if [[ $# == 2 && $1 == --source ]]; then
    cp "$2/internal/relay/manager.sh" "$stage"
  elif [[ $# == 0 ]]; then
    curl -fsS --proto '=https' --max-time 60 https://raw.githubusercontent.com/cude-ai/cude/v0.28.0-preview.7/internal/relay/manager.sh -o "$stage"
  else
    echo "Usage: bash install.sh [--source DIR]" >&2
    return 1
  fi
  expected=2133b594e8199b47752d576b0cbe267f2e2b374e99e924cfd7908f3312d9bffe
  if command -v sha256sum >/dev/null; then actual=$(sha256sum "$stage"); else actual=$(shasum -a 256 "$stage"); fi
  if [[ "${actual%% *}" != "$expected" ]]; then
    echo "CLI checksum mismatch. No changes were made to the installed CLI." >&2
    return 1
  fi
  bash -n "$stage"
  chmod 700 "$stage"
  mv -f "$stage" "$target"
  echo "Installed $target"
  "$target" version
  case ":$PATH:" in
    *":$bin:"*) ;;
    *) printf 'For this shell, run export PATH=%q:$PATH\n' "$bin" ;;
  esac
  echo "Run cude help for Hub and Runner commands."
  echo "Personal use only. See https://github.com/cude-ai/cude/blob/main/LICENSE"
}
install_cude_cli "$@"
