# container-ctl v0.24.0

## What changed

- Linux hosts can discover Incus, LXD and classic LXC, inspect instances, filter by metadata and control their lifecycle. Start with `container-ctl --tab lxc`. The numeric shortcut depends on visible modules.
- Swarm discovery now works without forcing the tab. An explicit module disable still prevents polling.
- The dashboard coalesces refresh requests and rejects stale snapshots, log updates and inspect responses. Search remains visible during resource errors.
- Compose log collection bounds concurrent reads and reports partial or complete failure. Empty trailing fields in Docker CLI listings are preserved.
- Classic LXC inspection shares a cycle deadline. The dashboard includes benchmarks for rendering, CLI parsing and aggregating logs from 1, 10 and 100 sources.

## Upgrade notes

No configuration migration is required. Existing DOCKPULSE_* variables continue to work. A failed Compose operation is no longer replayed after it may have affected services. Install the Compose plugin or standalone Compose for `down`. Explicit HTTP errors during container inspect and log reads are surfaced instead of silently retrying through a separate CLI.

Build with Go 1.27.5. The minimum language version remains 1.27.4. Linux amd64 and arm64 are the primary targets. FreeBSD amd64 is cross-compiled only.

## Verification

Run `go test -count=1 -race ./...` and `go test -run '^$' -bench . -benchmem ./internal/...`. CI also checks live Docker and Podman container discovery, logs, inspect and volumes, and runs classic LXC inventory. It does not start live LXC instances or exercise a multi-node Swarm cluster.

Release builds require the tagged commit to pass the reusable CI workflow. Verify the tag matches VERSION and the Debian changelog. A snapshot is a rehearsal only. It is not an official release.
