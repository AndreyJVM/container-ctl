#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

LAB_PREFIX="cctl-lab-"
LAB_NET="${LAB_PREFIX}net"
LAB_VOL="${LAB_PREFIX}vol"
LAB_OOM="${LAB_PREFIX}oom"
LAB_CLASH="${LAB_PREFIX}clash"
LAB_NOLIMITS="${LAB_PREFIX}nolimits"
LAB_LXC="${LAB_PREFIX}lxc"
LAB_EXPORT_DIR="/tmp/cctl-lab-exports"
LAB_IMAGE="${LAB_IMAGE:-alpine:latest}"
LAB_LXC_IMAGE="${LAB_LXC_IMAGE:-images:alpine/3.20}"

usage() {
  cat <<'EOF'
Usage: test/live-lab/lab.sh <up|status|down>

Commands:
  up      Build ./container-ctl if missing, create /tmp/cctl-lab-exports (0700),
          and start strictly scoped cctl-lab-* test resources.
  status  Show current cctl-lab-* resources and the launch command.
  down    Stop and remove all cctl-lab-* resources and /tmp/cctl-lab-exports.
EOF
}

detect_oci_runtime() {
  if [ -n "${LAB_RUNTIME:-}" ]; then
    case "$LAB_RUNTIME" in
      docker|podman)
        if command -v "$LAB_RUNTIME" >/dev/null 2>&1; then
          printf '%s\n' "$LAB_RUNTIME"
          return 0
        fi
        printf 'Error: requested LAB_RUNTIME=%s was not found in PATH.\n' "$LAB_RUNTIME" >&2
        return 1
        ;;
      *)
        printf 'Error: unsupported LAB_RUNTIME=%s (expected docker or podman).\n' "$LAB_RUNTIME" >&2
        return 1
        ;;
    esac
  fi

  if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
    printf 'docker\n'
    return 0
  fi
  if command -v podman >/dev/null 2>&1 && podman info >/dev/null 2>&1; then
    printf 'podman\n'
    return 0
  fi
  if command -v docker >/dev/null 2>&1; then
    printf 'docker\n'
    return 0
  fi
  if command -v podman >/dev/null 2>&1; then
    printf 'podman\n'
    return 0
  fi
  return 1
}

detect_lxc_backend() {
  if command -v incus >/dev/null 2>&1; then
    printf 'incus\n'
    return 0
  fi
  if command -v lxc >/dev/null 2>&1; then
    printf 'lxd\n'
    return 0
  fi
  if command -v lxc-ls >/dev/null 2>&1; then
    printf 'classic\n'
    return 0
  fi
  return 1
}

list_lab_containers() {
  local runtime="$1"
  "$runtime" ps -a --format '{{.Names}}' 2>/dev/null | grep -E "^${LAB_PREFIX}" || true
}

list_lab_networks() {
  local runtime="$1"
  "$runtime" network ls --format '{{.Name}}' 2>/dev/null | grep -E "^${LAB_PREFIX}" || true
}

list_lab_volumes() {
  local runtime="$1"
  "$runtime" volume ls --format '{{.Name}}' 2>/dev/null | grep -E "^${LAB_PREFIX}" || true
}

cleanup_oci_containers() {
  local runtime="$1"
  local containers
  containers="$(list_lab_containers "$runtime")"
  if [ -z "$containers" ]; then
    return 0
  fi
  while IFS= read -r name; do
    [ -n "$name" ] || continue
    "$runtime" rm -f "$name" >/dev/null 2>&1 || true
  done <<< "$containers"
}

wait_for_exit() {
  local runtime="$1"
  local name="$2"
  local max_seconds="$3"
  local i=0
  while [ "$i" -lt "$max_seconds" ]; do
    local state
    state="$("$runtime" inspect --format '{{.State.Status}}' "$name" 2>/dev/null || true)"
    if [ "$state" = "exited" ] || [ "$state" = "dead" ]; then
      return 0
    fi
    sleep 1
    i=$((i + 1))
  done
  return 0
}

lxc_arch() {
  local machine
  machine="$(uname -m)"
  case "$machine" in
    x86_64)  printf 'amd64\n' ;;
    aarch64) printf 'arm64\n' ;;
    armv7l)  printf 'armhf\n' ;;
    *)       printf '%s\n' "$machine" ;;
  esac
}

lxc_up() {
  local backend
  backend="$(detect_lxc_backend || true)"
  if [ -z "$backend" ]; then
    printf '[SKIP] No LXC CLI (incus/lxc/lxc-ls) found; skipping %s.\n' "$LAB_LXC"
    return 0
  fi

  case "$backend" in
    incus)
      if ! incus info >/dev/null 2>&1; then
        printf '[SKIP] incus daemon is unavailable or lacks permissions; skipping %s.\n' "$LAB_LXC"
        return 0
      fi
      if incus info -- "$LAB_LXC" >/dev/null 2>&1; then
        incus start -- "$LAB_LXC" >/dev/null 2>&1 || true
      elif ! incus launch "$LAB_LXC_IMAGE" "$LAB_LXC" >/dev/null 2>&1; then
        printf '[SKIP] Failed to launch %s with incus (offline or uninitialized storage/network).\n' "$LAB_LXC"
      fi
      ;;
    lxd)
      if ! lxc info >/dev/null 2>&1; then
        printf '[SKIP] lxc (LXD) daemon is unavailable or lacks permissions; skipping %s.\n' "$LAB_LXC"
        return 0
      fi
      if lxc info -- "$LAB_LXC" >/dev/null 2>&1; then
        lxc start -- "$LAB_LXC" >/dev/null 2>&1 || true
      elif ! lxc launch "$LAB_LXC_IMAGE" "$LAB_LXC" >/dev/null 2>&1; then
        printf '[SKIP] Failed to launch %s with lxc (offline or uninitialized storage/network).\n' "$LAB_LXC"
      fi
      ;;
    classic)
      local arch
      arch="$(lxc_arch)"
      if ! lxc-ls -1 2>/dev/null | grep -Fxq "$LAB_LXC"; then
        if ! lxc-create -n "$LAB_LXC" -t download -- -d alpine -r 3.20 -a "$arch" >/dev/null 2>&1; then
          printf '[SKIP] Failed to create %s via lxc-create (check permissions/network).\n' "$LAB_LXC"
          return 0
        fi
      fi
      if ! lxc-start -n "$LAB_LXC" -d >/dev/null 2>&1; then
        printf '[SKIP] Failed to start %s via lxc-start.\n' "$LAB_LXC"
      fi
      ;;
  esac
}

lxc_status() {
  local backend
  backend="$(detect_lxc_backend || true)"
  printf 'LXC (%s):\n' "$LAB_LXC"
  if [ -z "$backend" ]; then
    printf '  [SKIP] no incus/lxc/lxc-ls binary installed\n'
    return 0
  fi

  case "$backend" in
    incus)
      if incus info -- "$LAB_LXC" >/dev/null 2>&1; then
        incus list "^${LAB_LXC}$" -c ns4t 2>/dev/null || printf '  %s present\n' "$LAB_LXC"
      else
        printf '  (none)\n'
      fi
      ;;
    lxd)
      if lxc info -- "$LAB_LXC" >/dev/null 2>&1; then
        lxc list "^${LAB_LXC}$" -c ns4t 2>/dev/null || printf '  %s present\n' "$LAB_LXC"
      else
        printf '  (none)\n'
      fi
      ;;
    classic)
      if lxc-ls -1 2>/dev/null | grep -Fxq "$LAB_LXC"; then
        lxc-info -n "$LAB_LXC" 2>/dev/null || printf '  %s present\n' "$LAB_LXC"
      else
        printf '  (none)\n'
      fi
      ;;
  esac
}

lxc_down() {
  local backend
  backend="$(detect_lxc_backend || true)"
  if [ -z "$backend" ]; then
    return 0
  fi

  case "$backend" in
    incus)
      if incus info -- "$LAB_LXC" >/dev/null 2>&1; then
        incus delete --force -- "$LAB_LXC" >/dev/null 2>&1 || true
      fi
      ;;
    lxd)
      if lxc info -- "$LAB_LXC" >/dev/null 2>&1; then
        lxc delete --force -- "$LAB_LXC" >/dev/null 2>&1 || true
      fi
      ;;
    classic)
      if lxc-ls -1 2>/dev/null | grep -Fxq "$LAB_LXC"; then
        lxc-stop -n "$LAB_LXC" -k >/dev/null 2>&1 || true
        lxc-destroy -n "$LAB_LXC" -f >/dev/null 2>&1 || true
      fi
      ;;
  esac
}

cmd_up() {
  if [ ! -x "${REPO_ROOT}/container-ctl" ]; then
    printf 'Building %s/container-ctl...\n' "$REPO_ROOT"
    make -C "$REPO_ROOT" build
  fi

  mkdir -p "$LAB_EXPORT_DIR"
  chmod 0700 "$LAB_EXPORT_DIR"

  local runtime
  if ! runtime="$(detect_oci_runtime)"; then
    printf 'Error: neither docker nor podman was found in PATH.\n' >&2
    exit 1
  fi

  if ! "$runtime" info >/dev/null 2>&1; then
    printf 'Error: %s daemon/service is not reachable.\n' "$runtime" >&2
    exit 1
  fi

  printf 'Using OCI runtime: %s\n' "$runtime"

  # Ensure idempotent recreation of lab containers without touching host resources.
  cleanup_oci_containers "$runtime"

  if ! "$runtime" network inspect "$LAB_NET" >/dev/null 2>&1; then
    "$runtime" network create "$LAB_NET" >/dev/null
  fi
  if ! "$runtime" volume inspect "$LAB_VOL" >/dev/null 2>&1; then
    "$runtime" volume create "$LAB_VOL" >/dev/null
  fi

  if ! "$runtime" image inspect "$LAB_IMAGE" >/dev/null 2>&1; then
    printf 'Pulling %s...\n' "$LAB_IMAGE"
    "$runtime" pull "$LAB_IMAGE" >/dev/null
  fi

  # 1. OOM / exit 137 container
  "$runtime" run -d \
    --name "$LAB_OOM" \
    --network "$LAB_NET" \
    --memory 16m \
    --memory-swap 16m \
    --restart no \
    "$LAB_IMAGE" \
    sh -c 'echo "cctl-lab-oom: allocating >16MiB to trigger OOM (exit 137)"; dd if=/dev/zero of=/dev/null bs=64M count=1 2>/dev/null; echo "cctl-lab-oom: fallback exit 137" >&2; exit 137' >/dev/null

  # 2. Port bind conflict + synthetic secrets, IPs, and user paths for redaction/export checks
  "$runtime" run -d \
    --name "$LAB_CLASH" \
    --network "$LAB_NET" \
    -v "${LAB_VOL}:/mnt/cctl-lab" \
    --memory 64m \
    --cpus 0.5 \
    --restart no \
    -e "LAB_DB_DSN=postgres://labuser:lab_synthetic_db_pass@10.42.0.15:5432/labdb" \
    -e "LAB_API_TOKEN=ghp_labSyntheticToken1234567890abcdef" \
    -e "LAB_AUTH_HEADER=Bearer lab_synthetic_bearer_99887766" \
    -e "LAB_CONFIG_PATH=/home/labtester/workspace/cctl-lab/config.yaml" \
    -e "LAB_PEER_IP=192.168.55.10" \
    -e "LAB_PEER_HOST=db-primary.internal" \
    "$LAB_IMAGE" \
    sh -c 'echo "[INFO] config=/home/labtester/workspace/cctl-lab/config.yaml token=ghp_labSyntheticToken1234567890abcdef peer=192.168.55.10"; echo "[WARN] upstream=postgres://labuser:lab_synthetic_db_pass@10.42.0.15:5432/labdb host=db-primary.internal"; echo "[ERROR] auth=Bearer lab_synthetic_bearer_99887766 dial=10.42.0.15:18080"; nc -lk -p 18080 >/dev/null 2>&1 & sleep 0.2; nc -l -p 18080 2>&1 || true; echo "[FATAL] listen tcp 0.0.0.0:18080: bind: address already in use" >&2; exit 1' >/dev/null

  # 3. Running container with missing CPU and memory limits
  "$runtime" run -d \
    --name "$LAB_NOLIMITS" \
    --network "$LAB_NET" \
    -v "${LAB_VOL}:/data" \
    --restart no \
    "$LAB_IMAGE" \
    sh -c 'echo "cctl-lab-nolimits: running without CPU or memory limits"; trap "exit 0" TERM INT; while :; do sleep 5 & wait $!; done' >/dev/null

  wait_for_exit "$runtime" "$LAB_OOM" 5
  wait_for_exit "$runtime" "$LAB_CLASH" 5

  lxc_up
  cmd_status
}

cmd_status() {
  local runtime
  runtime="$(detect_oci_runtime || true)"

  printf '=== container-ctl Live Lab Status ===\n'
  if [ -n "$runtime" ] && "$runtime" info >/dev/null 2>&1; then
    printf 'OCI runtime: %s\n\n' "$runtime"

    printf 'Containers (%s*):\n' "$LAB_PREFIX"
    local container_rows
    container_rows="$("$runtime" ps -a --format '  {{.Names}}\t{{.State}}\t{{.Status}}' 2>/dev/null | grep -E "^  ${LAB_PREFIX}" || true)"
    if [ -n "$container_rows" ]; then
      printf '%s\n' "$container_rows"
    else
      printf '  (none)\n'
    fi

    printf '\nNetworks (%s*):\n' "$LAB_PREFIX"
    local networks
    networks="$(list_lab_networks "$runtime")"
    if [ -n "$networks" ]; then
      while IFS= read -r net; do
        [ -n "$net" ] || continue
        printf '  %s\n' "$net"
      done <<< "$networks"
    else
      printf '  (none)\n'
    fi

    printf '\nVolumes (%s*):\n' "$LAB_PREFIX"
    local volumes
    volumes="$(list_lab_volumes "$runtime")"
    if [ -n "$volumes" ]; then
      while IFS= read -r vol; do
        [ -n "$vol" ] || continue
        printf '  %s\n' "$vol"
      done <<< "$volumes"
    else
      printf '  (none)\n'
    fi
  else
    printf 'OCI runtime: unavailable\n'
  fi

  printf '\n'
  lxc_status

  printf '\nExport directory (%s):\n' "$LAB_EXPORT_DIR"
  if [ -d "$LAB_EXPORT_DIR" ]; then
    ls -ld "$LAB_EXPORT_DIR"
    find "$LAB_EXPORT_DIR" -maxdepth 4 -type f -exec ls -l {} + 2>/dev/null || true
  else
    printf '  (missing)\n'
  fi

  printf '\nLaunch container-ctl against this lab:\n'
  printf '  XDG_STATE_HOME=/tmp/cctl-lab-exports ./container-ctl\n'
}

cmd_down() {
  local runtime
  runtime="$(detect_oci_runtime || true)"

  if [ -n "$runtime" ] && "$runtime" info >/dev/null 2>&1; then
    cleanup_oci_containers "$runtime"

    local networks
    networks="$(list_lab_networks "$runtime")"
    if [ -n "$networks" ]; then
      while IFS= read -r net; do
        [ -n "$net" ] || continue
        "$runtime" network rm "$net" >/dev/null 2>&1 || true
      done <<< "$networks"
    fi

    local volumes
    volumes="$(list_lab_volumes "$runtime")"
    if [ -n "$volumes" ]; then
      while IFS= read -r vol; do
        [ -n "$vol" ] || continue
        "$runtime" volume rm "$vol" >/dev/null 2>&1 || true
      done <<< "$volumes"
    fi
  fi

  lxc_down

  if [ -d "$LAB_EXPORT_DIR" ]; then
    rm -rf "$LAB_EXPORT_DIR"
  fi

  printf 'Cleaned up all %s* resources and %s.\n' "$LAB_PREFIX" "$LAB_EXPORT_DIR"
}

main() {
  if [ "$#" -ne 1 ]; then
    usage >&2
    exit 1
  fi

  case "$1" in
    up)     cmd_up ;;
    status) cmd_status ;;
    down)   cmd_down ;;
    -h|--help|help)
      usage
      ;;
    *)
      printf 'Error: unknown command %q\n\n' "$1" >&2
      usage >&2
      exit 1
      ;;
  esac
}

main "$@"
