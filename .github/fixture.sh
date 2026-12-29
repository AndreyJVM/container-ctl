#!/usr/bin/env bash
# Only use the ephemeral VM allocated to this GitHub Actions job.
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true && "${RUNNER_ENVIRONMENT:-}" == github-hosted ]]
export CTL_TEST_RUNTIME="$1" CTL_TEST_NAME="ctl-$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT"
name=$CTL_TEST_NAME
case "$1" in
  lxc)
    sudo apt-get update -q
    sudo apt-get install -y --no-install-recommends lxc-utils
    # Isolate classic LXC from any preinstalled LXD/Incus clients.
    mkdir -p "$RUNNER_TEMP/classic"
    ln -s "$(command -v lxc-ls)" "$RUNNER_TEMP/classic/lxc-ls"
    go test -c -o "$RUNNER_TEMP/fixture.test" ./test/integration
    PATH="$RUNNER_TEMP/classic" "$RUNNER_TEMP/fixture.test" -test.v -test.run '^TestRuntimeFixture$'
    exit ;;
  podman)
    systemctl --user start podman.socket
    export DOCKER_HOST="unix://$XDG_RUNTIME_DIR/podman/podman.sock"
    test -S "$XDG_RUNTIME_DIR/podman/podman.sock" ;;
  docker) ;;
  *) exit 2 ;;
esac
"$1" volume create "$name"
trap '"$CTL_TEST_RUNTIME" rm -f "$name" || true; "$CTL_TEST_RUNTIME" volume rm "$name"' EXIT
"$1" run -d --name "$name" -v "$name:/data" docker.io/library/alpine:3.22 sh -c 'echo fixture-ready; sleep 600'
go test -count=1 -v -run '^TestRuntimeFixture$' ./test/integration
