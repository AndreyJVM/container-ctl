# From a keypress to a container

[Dashboard](../README.md) · [Screenshots](screenshots/) · [Release notes](release-0.24.0.md)

```mermaid
flowchart TD
  Config[Flags, environment and YAML] --> UI[Bubble Tea dashboard]
  Registry[Module registry] --> UI
  UI -->|Refresh| Gate[One active poll and one pending refresh]
  Gate --> Monitor[Monitor]
  UI -->|Confirmed destructive action| Monitor
  Monitor --> Engine[Docker and Podman]
  Monitor --> Compose[Compose]
  Monitor --> LXC[Incus, LXD and classic LXC]
  Engine --> Socket[Unix socket]
  Engine --> CLI[Local CLI]
  Compose --> CLI
  Compose -->|Log fallback| Engine
  LXC --> CLI
  Monitor -->|Results| Guard[Request and target checks]
  Guard -->|Current data| UI
```

## What happens when a host slows down?

1. A timer fires while a refresh is running. The [dashboard](../internal/tui/requests.go) queues one follow-up even if the user also requests several refreshes.
2. The user opens logs for service A, then switches to B. A late reply for A cannot replace the contents of B.
3. If the aggregate [Compose](../internal/monitor/compose/compose.go) log command fails, the monitor reads up to four containers at a time. It reports missing sources and distinguishes a total failure from an empty log.
4. An explicit daemon error during inspect or log retrieval remains visible. A failed Compose lifecycle command is never replayed per container once started.

## Reproduce performance measurements

Run from the repository root on an idle machine. Keep the Go version, host and CPU allocation fixed across revisions.

```sh
go version
go test -run '^$' -bench . -benchmem -count 5 ./internal/...
```

The benchmarks measure dashboard rendering, CLI parsing and log aggregation with synthetic inputs. They do not measure network latency or production daemon throughput.

### v0.24.0 baseline

A single [Linux CI run at f5f9601](https://github.com/AndreyJVM/container-ctl/actions/runs/52618346950) produced these results. Use repeated runs before drawing conclusions about regressions.

| Operation | Time per operation | Allocated bytes per operation |
| --- | ---: | ---: |
| Render dashboard | 84.5 µs | 22,438 |
| Parse 100 CLI records | 47.0 µs | 134,369 |
| Aggregate logs from 1 source | 12.1 µs | 1,720 |
| Aggregate logs from 10 sources | 56.7 µs | 22,518 |
| Aggregate logs from 100 sources | 470.2 µs | 202,364 |
