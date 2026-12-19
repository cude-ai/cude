#!/usr/bin/env bash
# Cude management CLI. Shared by the stand-alone installer and the native executable.
set -euo pipefail
umask 077
version=0.28.0-preview.6
upgrade_from=0.27.0-preview.8
home=${CUDE_HOME:-"$HOME/.local/share/cude"}
repo=cude-ai/cude
fail() { printf 'cude: %s\n' "$*" >&2; exit 1; }
usage() {
  cat <<'HELP'
Cude · Personal, non-commercial use only. Organizations need prior written permission.
  cude version | update [--version VERSION]
  cude verify FILE [--commit SHA]
  cude jobs --hub URL [--op list]  (dashboard key on stdin, requires native Runner)
  cude hub install | update [--source DIR]
  cude hub rollback
  cude hub start | stop | restart | status | dashboard | version
  cude hub diagnostics [--organization ID]
  cude hub bot [--organization ID] list | set | remove | check | status  (JSON on stdin except list)
  cude runner install --hub URL [--official] [--concurrency N] [--capabilities LIST] [--share-executions] [--worktree-repo github:123=/path/to/clone] [--tools LIST] [--interactive-login] [--name NAME] [--data DIR]
  cude runner update [--official] | rollback | start [--pair] [--share-executions] | version
  cude runner auth [--data DIR] TOOL
  cude runner diagnostics [--data DIR]
  cude runner executions [--data DIR] [--runner ID] [--project ID] [--task ID] [--limit N]
  cude runner bundle --repo /path/to/clone --out /path/to/new.bundle [--data DIR] < plan.json
The agent alias runs the same commands as runner. Use one CUDE_HOME per installation.
HELP
}
case "$home" in /*) ;; *) fail "CUDE_HOME must be absolute" ;; esac
case "${1:-help}" in
  help|-h|--help) usage; exit ;;
  version|--version) echo "cude $version"; exit ;;
  jobs) shift; exec "$home/runner/cude" jobs "$@" ;;
  hub|runner|agent|verify|update) target=$1; shift ;;
  *) usage >&2; exit 2 ;;
esac
mkdir -p "$home"
[[ ! -L "$home" && -O "$home" && "$home" != / && "$home" != "$HOME" ]] || fail "Choose a dedicated private CUDE_HOME."
work=
lock=
cleanup() {
  if [[ -n "$lock" ]]; then rmdir "$lock" || true; fi
  if [[ -n "$work" ]]; then rm -rf -- "$work"; fi
}
exclusive() {
  mkdir "$1/.changing" 2>/dev/null || fail "Installation busy. Check for an interrupted operation at $1/.changing."
  lock=$1/.changing
}
save() {
  printf '%s\n' "$2" > "$work/value" || return 1
  mv -f "$work/value" "$1"
}
trap cleanup EXIT
trap 'exit 143' TERM
work=$(mktemp -d "$home/.install.XXXXXXXX")
github() {
  command -v gh >/dev/null || fail "Install and authenticate GitHub CLI for verified releases or use a reviewed --source checkout."
  GH_HOST=github.com GH_PROMPT_DISABLED=1 gh "$@"
}
verify_file() {
  local asset=$1 tag=$2 revision=${3:-}
  if [[ "$asset" != /* ]]; then asset="$PWD/$asset"; fi
  [[ -f "$asset" && ! -L "$asset" ]] || fail "Expected a regular release file."
  if [[ -z "$revision" ]]; then revision=$(github api "repos/$repo/commits/$tag" --jq .sha); fi
  [[ "$revision" =~ ^[a-f0-9]{40}$ ]] || fail "Expected a full source commit."
  github attestation verify "$asset" --repo "$repo" --deny-self-hosted-runners \
    --signer-workflow "$repo/.github/workflows/distribution.yml" \
    --source-ref "refs/tags/$tag" --source-digest "$revision" || fail "Release provenance verification failed."
}
download_verified() {
  github release download "$1" --repo "$repo" --pattern "$2" --dir "$work"
  verify_file "$work/$2" "$1"
}
if [[ "$target" == verify ]]; then
  [[ $# == 1 || ( $# == 3 && $2 == --commit && -n "$3" ) ]] || fail "Usage: cude verify FILE [--commit SHA]"
  verify_file "$1" "v$version" "${3:-}"
  exit
fi
if [[ "$target" == update ]]; then
  if [[ $# == 0 ]]; then
    tag=$(github api "repos/$repo/releases" --jq '[.[] | select(.draft == false)][0].tag_name')
  elif [[ $# == 2 && $1 == --version ]]; then
    tag=v$2
  else
    fail "Usage: cude update [--version VERSION]"
  fi
  [[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-preview\.[0-9]+)?$ ]] || fail "Invalid release version."
  awk -v old="$version" -v new="${tag#v}" 'BEGIN {
    split(old,a,/[.-]/); split(new,b,/[.-]/)
    for (i=1;i<=3;i++) if (a[i]+0!=b[i]+0) exit (a[i]+0>b[i]+0)
    if (!b[4]) exit 0
    exit (!a[4] || a[5]+0>b[5]+0)
  }' || fail "For a downgrade, follow the coordinated rollback guide."
  download_verified "$tag" install.sh
  # The installer pins the manager digest even when given a local snapshot.
  download_verified "$tag" manager.sh
  mkdir -p "$work/internal/relay"
  mv "$work/manager.sh" "$work/internal/relay/manager.sh"
  bash "$work/install.sh" --source "$work"
  exit
fi
op=${1:-help}
if [[ $# -gt 0 ]]; then shift; fi
case "$op" in help|--help|-h) usage; exit ;; esac
if [[ "$target" == hub ]]; then
  hub="$home/hub"
  mkdir -p "$hub"
  [[ ! -L "$hub" && -O "$hub" ]] || fail "Expected an owned Hub directory."
  envfile="$hub/hub.env"
  if [[ ! -f "$envfile" ]]; then
    : > "$envfile"
    if [[ -n "${CUDE_PORT:-}" ]]; then
      [[ "$CUDE_PORT" =~ ^[0-9]{1,5}$ ]] || fail "Invalid CUDE_PORT."
      printf 'CUDE_PORT=%s\n' "$CUDE_PORT" > "$envfile"
    fi
  fi
  source_dir=
  case "$op" in
    install|update)
      if [[ $# == 2 && $1 == --source ]]; then
        source_dir=$(cd "$2" && pwd -P)
        shift 2
      fi ;;
    diagnostics)
      diagnostics_org=default
      if [[ $# == 2 && $1 == --organization && $2 =~ ^[0-9a-f]{24}$ ]]; then diagnostics_org=$2; shift 2; fi ;;
    bot)
      bot_prefix=
      if [[ $# == 3 && $1 == --organization && $2 =~ ^[0-9a-f]{24}$ ]]; then bot_prefix="o/$2/"; shift 2; fi
      [[ $# == 1 ]] || fail "Usage: cude hub bot [--organization ID] list | set | remove | check | status"
      case "$1" in list|set|remove|check|status) bot_op=$1 ;; *) fail "Unknown bot command." ;; esac
      [[ "$bot_op" == list || ! -t 0 ]] || fail "Pass a private JSON document through standard input."
      shift ;;
    rollback|start|stop|restart|status|dashboard|version) ;;
    *) fail "Unknown hub command. See cude help." ;;
  esac
  [[ $# == 0 ]] || fail "Unexpected arguments. See cude help."
  docker info >/dev/null 2>&1 || fail "Start Docker and check access to the engine."
  docker compose version >/dev/null || fail "Docker Compose v2 is required."
  current="$hub/current"
  pending="$hub/pending"
  case "$op" in
    install|update|rollback|start|stop|restart) exclusive "$hub" ;;
  esac
  case "$op" in
    install|update|start|restart) [[ ! -e "$pending" ]] || fail "Unfinished upgrade. Check status and run cude hub rollback." ;;
  esac
  # A stable project name preserves the existing Compose volume across source upgrades.
  project=${COMPOSE_PROJECT_NAME:-cude}
  if [[ -s "$hub/project" ]]; then
    saved=$(cat "$hub/project")
    [[ -z "${COMPOSE_PROJECT_NAME:-}" || "$saved" == "$project" ]] || fail "Choose another CUDE_HOME for a different Compose project."
    project=$saved
  fi
  compose() {
    local override="${src%/app}/image.yaml"
    if [[ -f "$override" ]]; then set -- -f "$override" "$@"; fi
    docker compose --project-name "$project" --project-directory "$src" --env-file "$envfile" -f "$src/compose.yaml" "$@"
  }
  load_source() {
    local relative
    src=$(cat "$1") || return 1
    relative=${src#"$hub"/}
    [[ "$src" == "$hub/$relative" && "$relative" =~ ^source\.[a-zA-Z0-9]{8}/app$ &&
       ! -L "${src%/app}" && ! -L "$src" && -f "$src/compose.yaml" ]] || fail "Invalid managed Hub directory."
  }
  compatible() {
    local installed
    installed=$(sed -n 's/^version=//p' "$src/internal/relay/manager.sh")
    [[ "$installed" == "$version" || "$installed" == "$upgrade_from" ]] ||
      fail "Unsupported transition. See the coordinated upgrade and restore guide."
  }
  ready() {
    local expected running
    expected=$(sed -n 's/^version=//p' "$src/internal/relay/manager.sh") || return 1
    running=$(compose exec -T hub /cude version) || return 1
    [[ "$running" == "cude $expected" ]] || return 1
    compose exec -T hub /cude hub-diagnostics default | grep -Fq '"Ready":true'
  }
  recover() {
    local from=$1
    load_source "$from" || return 1
    compatible
    # Leave newer images and data volumes intact. Never rebuild a rollback target.
    compose config --quiet && compose up --no-build --detach --wait && ready || return 1
    save "$current" "$src" || return 1
    rm -f -- "$from" || return 1
    echo "Restored $(compose exec -T hub /cude version). Verify all organizations and Runners before resuming work."
  }
  if [[ "$op" == rollback ]]; then
    from="$hub/previous"
    if [[ -f "$pending" ]]; then from=$pending; fi
    [[ -s "$from" ]] || fail "No saved Hub version to restore."
    if [[ "$from" != "$pending" ]]; then
      load_source "$from"
      compatible
      mv "$from" "$pending"
    fi
    recover "$pending" || fail "Could not verify the saved Hub. Keep work paused and check the coordinated backup."
    compose exec -T hub /cude dashboard
    exit
  fi
  if [[ $op == install || $op == update ]]; then
    [[ $op != update || -s "$current" ]] || fail "Run cude hub install first."
    [[ $op != install || ! -e "$current" ]] || fail "Hub already installed. Use cude hub update."
    previous=
    if [[ -s "$current" ]]; then
      load_source "$current"
      compatible
      previous=$src
    fi
    mkdir "$work/src"
    if [[ -n "$source_dir" ]]; then
      (cd "$source_dir" && tar --exclude=.env --exclude='.env.*' --exclude=node_modules --exclude=ui/dist --exclude=ui/preview --exclude=.git -cf - .dockerignore Dockerfile LICENSE PERMISSIONS.md compose.yaml go.mod go.sum package.json package-lock.json cmd internal legal packages ui database assets/brand) | tar -xf - -C "$work/src"
    else
      download_verified "v$version" cude-bundle.tar.gz
      tar -xzf "$work/cude-bundle.tar.gz" --strip-components=1 -C "$work/src"
      [[ "$(cat "$work/src/distribution/VERSION")" == "$version" ]] || fail "Unexpected bundle version."
      cp "$work/src/Dockerfile.release" "$work/src/Dockerfile"
    fi
    [[ -f "$work/src/compose.yaml" && -f "$work/src/Dockerfile" && -f "$work/src/LICENSE" ]] || fail "Incomplete hub source."
    grep -Fxq "version=$version" "$work/src/internal/relay/manager.sh" || fail "Use the management CLI matching the requested Hub source."
    chmod 644 "$work/src/database/01-role.sql" "$work/src/database/pg_hba.conf"
    src=$(mktemp -d "$hub/source.XXXXXXXX")
    mv "$work/src" "$src/app"
    # Give each build its own tag so Compose cannot replace the last known good image.
    printf 'services:\n  hub:\n    image: cude-managed:%s\n    pull_policy: never\n' "${src##*.}" > "$src/image.yaml"
    src="$src/app"
    compose config --quiet
    save "$hub/project" "$project"
    if [[ -n "$previous" ]]; then save "$pending" "$previous"; fi
    if ! compose up --build --detach --wait || ! ready; then
      if [[ -n "$previous" ]]; then
        recover "$pending" || fail "Upgrade and recovery failed. Keep work paused and run cude hub rollback after checking status."
        fail "Upgrade failed. The previous Hub passed recovery checks."
      fi
      fail "Hub setup failed. Check the Compose project before retrying."
    fi
    save "$current" "$src"
    if [[ -n "$previous" ]]; then mv -f "$pending" "$hub/previous"; fi
    echo "Hub ready. Private settings: $envfile"
    compose exec -T hub /cude dashboard
    exit
  fi
  [[ -s "$current" ]] || fail "Run cude hub install first."
  load_source "$current"
  case "$op" in
    start) compose up --detach --wait; compose exec -T hub /cude dashboard ;;
    restart) compose up --force-recreate --detach --wait; compose exec -T hub /cude dashboard ;;
    stop) compose stop ;;
    status) compose ps ;;
    diagnostics) compose exec -T hub /cude hub-diagnostics "$diagnostics_org" ;;
    bot) compose exec -T hub /cude bot-control "$bot_prefix$bot_op" ;;
    version|dashboard) compose exec -T hub /cude "$op" ;;
  esac
  exit
fi

runner="$home/runner"
mkdir -p "$runner"
[[ -O "$runner" && ! -L "$runner" ]] || fail "Expected an owned Runner directory."
binary="$runner/cude"
digest() {
  local sum
  if command -v sha256sum >/dev/null; then sum=$(sha256sum < "$1"); else sum=$(shasum -a 256 < "$1"); fi
  printf '%s\n' "${sum%% *}"
}
case "$op" in
  install|update|rollback)
    exclusive "$runner"
    [[ ! -L "$binary" && ( ! -e "$binary" || -f "$binary" ) ]] || fail "Invalid managed Runner executable." ;;
esac
if [[ $op == rollback ]]; then
  [[ $# == 0 && -f "$runner/previous" && -x "$binary" && -f "$runner/args" && -s "$runner/hub" ]] || fail "No saved Runner to restore."
  previous=$(cat "$runner/previous")
  [[ "$previous" =~ ^[0-9a-f]{64}$ ]] || fail "Invalid saved Runner checksum."
  backup="$runner/cude.$previous"
  [[ -f "$backup" && ! -L "$backup" ]] || fail "Missing saved Runner."
  cp "$backup" "$work/cude"
  [[ "$(digest "$work/cude")" == "$previous" ]] || fail "Saved Runner checksum mismatch."
  chmod 700 "$work/cude"
  "$work/cude" runner version
  mv -f "$work/cude" "$binary"
  rm -f -- "$runner/previous" "$backup"
  echo "Saved Runner restored. Verify the Hub version before restarting."
  exit
fi
if [[ $op == install || $op == update ]]; then
  official=false
  if [[ -e "$runner/official" ]]; then official=true; fi
  if [[ $op == install ]]; then
    [[ $# -ge 2 && $1 == --hub ]] || fail "Usage: cude runner install --hub URL [flags]"
    url=${2%/}
    shift 2
    [[ "$url" =~ ^https://[a-zA-Z0-9._-]+(:[0-9]+)?(/o/[a-f0-9]{24})?$ || "$url" =~ ^http://(127\.0\.0\.1|localhost)(:[0-9]+)?(/o/[a-f0-9]{24})?$ ]] || fail "Use a trusted HTTPS hub origin or loopback HTTP."
    if [[ -f "$runner/hub" && "$(cat "$runner/hub")" != "$url" ]]; then fail "Choose another CUDE_HOME and --data directory for another hub."; fi
    printf '%s\n' "$url" > "$work/hub"
    : > "$work/args"
    : > "$work/repositories"
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --concurrency|--capabilities|--tools|--name|--data|--project|--github|--gitlab|--gitlab-host|--azure|--worker|--cf-account)
          [[ $# -ge 2 && -n "$2" && $2 != --* ]] || fail "Missing value for $1."
          if [[ $1 == --project || $1 == --data ]]; then [[ $2 == /* ]] || fail "Use an absolute path for $1."; fi
          printf '%s\0%s\0' "$1" "$2" >> "$work/args"; shift 2 ;;
        --worktree-repo)
          [[ $# -ge 2 && $2 =~ ^(github|gitlab):[1-9][0-9]{0,18}=/ && ${2#*=} != *:* && $2 != *$'\n'* && $2 != *$'\r'* ]] || fail "Use a repository ID and an absolute clone path."
          if grep -Fqx -- "${2%%=*}" "$work/repositories"; then fail "Specify each repository only once."; fi
          printf '%s\n' "${2%%=*}" >> "$work/repositories"
          printf '%s\0%s\0' "$1" "$2" >> "$work/args"; shift 2 ;;
        --official) official=true; shift ;;
        --interactive-login|--share-executions) printf '%s\0' "$1" >> "$work/args"; shift ;;
        *) fail "Unexpected runner option. See cude help." ;;
      esac
    done
  else
    if [[ $# == 1 && $1 == --official ]]; then official=true; shift; fi
    [[ $# == 0 && -s "$runner/hub" && -f "$runner/args" ]] || fail "Run cude runner install --hub URL first."
    url=$(cat "$runner/hub")
  fi
  case "$(uname -s)" in Darwin) os=darwin ;; Linux) os=linux ;; *) fail "Supported platforms are macOS and Linux." ;; esac
  case "$(uname -m)" in arm64|aarch64) arch=arm64 ;; x86_64|amd64) arch=amd64 ;; *) fail "Unsupported machine architecture." ;; esac
  file=cude-$os-$arch
  curl -fsS --max-time 30 --max-filesize 128 "$url/downloads/VERSION" -o "$work/version"
  [[ "$(cat "$work/version")" == "$version" ]] || fail "Hub and management CLI versions must match."
  curl -fsS --max-time 60 --max-filesize 4096 "$url/downloads/SHA256SUMS" -o "$work/sums"
  expected=$(awk -v file="$file" '$2==file {print $1}' "$work/sums")
  [[ "$expected" =~ ^[0-9a-f]{64}$ ]] || fail "A unique runner checksum is required."
  curl -fsS --max-time 240 --max-filesize 134217728 "$url/downloads/$file" -o "$work/$file"
  [[ "$(digest "$work/$file")" == "$expected" ]] || fail "Runner checksum mismatch. The current runner was preserved."
  if [[ $official == true ]]; then verify_file "$work/$file" "v$version"; fi
  chmod 700 "$work/$file"
  [[ "$("$work/$file" runner version)" == "cude $version" ]] || fail "Unexpected Runner version."
  if [[ -x "$binary" ]]; then
    previous=$(digest "$binary")
    if [[ "$previous" != "$expected" ]]; then
      cp "$binary" "$work/backup"
      mv -f "$work/backup" "$runner/cude.$previous"
      save "$runner/previous" "$previous"
    fi
  fi
  if [[ $official == true ]]; then save "$runner/official" required; fi
  mv -f "$work/$file" "$binary"
  if [[ $op == install ]]; then
    mv "$work/hub" "$runner/hub"
    mv "$work/args" "$runner/args"
    echo "Runner installed. Run cude runner start to pair and stay connected."
  else
    echo "Runner updated. Restart the runner when its current work has finished."
  fi
  exit
fi
[[ -x "$binary" && -s "$runner/hub" && -f "$runner/args" ]] || fail "Run cude runner install --hub URL first."
cleanup
trap - EXIT
case "$op" in
  start)
    extra=()
    while [[ $# -gt 0 ]]; do
      case "$1" in
        --pair|--share-executions) extra+=("$1"); shift ;;
        --concurrency|--capabilities)
          [[ $# -ge 2 && -n "$2" && $2 != --* ]] || fail "Missing value for $1."
          extra+=("$1" "$2"); shift 2 ;;
        *) fail "Usage: cude runner start [--pair] [--share-executions] [--concurrency N] [--capabilities LIST]" ;;
      esac
    done
    set -- ${extra[@]+"${extra[@]}"}
    args=(--hub "$(cat "$runner/hub")")
    while IFS= read -r -d '' item; do args+=("$item"); done < "$runner/args"
    exec "$binary" runner join "${args[@]}" "$@" ;;
  executions|diagnostics)
    args=(runner "$op")
    if [[ -f "$runner/args" ]]; then
      while IFS= read -r -d '' item; do
        if [[ "$item" == --data ]] && IFS= read -r -d '' dir; then args+=(--data "$dir"); fi
      done < "$runner/args"
    fi
    exec "$binary" "${args[@]}" "$@" ;;
  auth|version|join|bundle) exec "$binary" runner "$op" "$@" ;;
  *) fail "Unknown runner command. See cude help." ;;
esac
