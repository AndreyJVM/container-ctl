<div align="center">

# container-ctl

[![CI](https://github.com/AndreyJVM/container-ctl/actions/workflows/ci.yml/badge.svg)](https://github.com/AndreyJVM/container-ctl/actions/workflows/ci.yml)
[![CodeQL](https://github.com/AndreyJVM/container-ctl/actions/workflows/codeql.yml/badge.svg)](https://github.com/AndreyJVM/container-ctl/actions/workflows/codeql.yml)
[![Release](https://img.shields.io/github/v/release/AndreyJVM/container-ctl?color=blue&logo=github)](https://github.com/AndreyJVM/container-ctl/releases)
[![Go Version](https://img.shields.io/badge/Go-1.27.4+-00ADD8?logo=go)](https://golang.org)
[![v0.24.0 statement coverage 94.9%](https://img.shields.io/badge/v0.24.0_coverage-94.9%25-298559)](https://github.com/AndreyJVM/container-ctl/actions/runs/52618346950)
[![License MIT](https://img.shields.io/badge/license-MIT-596675)](LICENSE)

**Monitor Docker, Podman and Linux containers from one terminal.**

Find a busy container, inspect its configuration and follow its logs over SSH. Manage Compose projects and Swarm services without leaving the dashboard.

[Install](#installation) · [Architecture & benchmarks](docs/architecture.md) · [Keyboard shortcuts](#hotkeys) · [Contribute](CONTRIBUTING.md)

<img src="docs/screenshots/docker.png" alt="Docker dashboard with CPU, memory, health and ports" width="900">

[Watch the 15-second dashboard tour](docs/screenshots/tour.gif) · [Browse still screenshots](docs/screenshots/)

</div>

### Key Features

- **Docker Containers**:
  - Live CPU% and memory stats with dynamic color coding.
  - Interactive sorting by CPU%, RAM, Name, or Status (`s`, `o`).
  - Live Network I/O (RX/TX) and Block I/O (Read/Write) metrics in details panel and inspect modal.
  - Healthcheck statuses (`[healthy]`, `[unhealthy]`, `[starting]`).
  - Search & filter by name, image, ID, or health status (`/`).
  - Logs viewer with scroll support (`L`).
  - Detailed container inspection modal (`Enter` / `I`).
  - Embedded interactive terminal (`E` — `/bin/bash` or `/bin/sh`) without leaving container-ctl, plus a full-screen fallback.
  - Power control: Start / Stop (`S`), Restart (`P`), Force Kill (`K` — `SIGKILL`).
  - Safe container removal with confirmation (`x`, `d`).
  - Multi-select & batch operations across Containers, Images, Networks, and Volumes (`Space`, `a`, `x`).
  - Docker System Prune modal (`C`) with disk reclaim estimates and confirmation.
  - Socket support: Docker daemon, Rootless Docker, and Rootless Podman (<2 ms latency) with automatic discovery across `XDG_RUNTIME_DIR`, `/run/user/$UID`, and candidate sockets.
- **Docker Images**:
  - Local image inventory with Image ID, Repository, Tag, Size, Created timestamp, and Digest.
  - Status indicators: `[In Use]`, `[Unused]`, and `[Dangling]` (`<none>:<none>`).
  - Search & filter by repository, tag, ID, or digest (`/`).
  - Selected image details panel (full ID, digest, all tags, container usage count).
  - Safe image removal with confirmation (`x`, `d`), including warning for in-use images and batch support.
- **Docker Compose**: Automatic project/service grouping, aggregated stack health, live stack logs (`L`), service control (`U` / `S` / `P`), and stack teardown (`D` / down) with confirmation.
- **Docker Networks**: Network driver, scope, connected container count, subnet, gateway, and Compose ownership. Batch removal supported.
- **Docker Volumes**: Volume driver, scope, reference count, disk usage, mountpoint, and Compose ownership. Batch removal supported.
- **Linux containers**: `container-ctl --tab lxc` detects Incus, LXD or classic LXC. Inspect with Enter, start or stop with S, restart with P and copy an attach command with Y.
- **Docker Swarm**: Cluster node roles (Leader, Manager, Worker), service listings, replica counts with degradation highlights, and live service logs (`L`). Dynamically shown when Swarm is active on the daemon (or forced with `--show-swarm`).
- **Modular Architecture ("Constructor")**: Pluggable subsystem registry. Administrators can tailor the dashboard by enabling only necessary tabs, reordering them, or assigning custom tab labels in `config.yaml`.
- **English Interface**: Consistent English UI, CLI help, diagnostics, and documentation.
- **Zero-Bloat Architecture**: Single static binary (`CGO_ENABLED=0`, <12 MB) without the heavy Docker Go SDK — communicates directly over the Unix socket via pooled HTTP with automatic CLI fallback (`docker` / `podman`), and masks sensitive values in details, inspect, and log views. Focuses on headless Linux servers (`amd64`, `arm64`), with best-effort `freebsd/amd64` binary builds (macOS/Darwin is not supported).

### Installation

#### Quick Install (Headless Server / No GUI)

Install directly on any remote Linux server or headless machine via `wget` (or `curl`) with a single command:

```bash
# Using wget (recommended for servers)
wget -qO- https://raw.githubusercontent.com/AndreyJVM/container-ctl/main/install.sh | sudo bash

# Or using curl
curl -fsSL https://raw.githubusercontent.com/AndreyJVM/container-ctl/main/install.sh | sudo bash
```

> [!TIP]
> To install without root/sudo privileges (into `~/.local/bin`):
> ```bash
> wget -qO- https://raw.githubusercontent.com/AndreyJVM/container-ctl/main/install.sh | bash
> ```

#### Direct Binary Download via `wget`

These examples target v0.24.0. For earlier builds, use the matching files on the [Releases page](https://github.com/AndreyJVM/container-ctl/releases).

```bash
# Linux amd64 (x86_64)
wget https://github.com/AndreyJVM/container-ctl/releases/download/v0.24.0/container-ctl_0.24.0_linux_amd64.tar.gz
tar -xzf container-ctl_0.24.0_linux_amd64.tar.gz
sudo mv container-ctl /usr/local/bin/

# Linux arm64 (aarch64 / Raspberry Pi)
wget https://github.com/AndreyJVM/container-ctl/releases/download/v0.24.0/container-ctl_0.24.0_linux_arm64.tar.gz
tar -xzf container-ctl_0.24.0_linux_arm64.tar.gz
sudo mv container-ctl /usr/local/bin/
```

#### Linux Packages (.deb / .rpm / .apk)

Pre-built packages for **amd64** and **arm64** are available on the [Releases](https://github.com/AndreyJVM/container-ctl/releases) page:

```bash
# Debian / Ubuntu / Linux Mint (.deb)
wget https://github.com/AndreyJVM/container-ctl/releases/download/v0.24.0/container-ctl_0.24.0_amd64.deb
sudo dpkg -i container-ctl_0.24.0_amd64.deb

# RHEL / Fedora / Rocky Linux / CentOS (.rpm)
wget https://github.com/AndreyJVM/container-ctl/releases/download/v0.24.0/container-ctl_0.24.0_amd64.rpm
sudo rpm -i container-ctl_0.24.0_amd64.rpm

# Alpine Linux (.apk)
wget https://github.com/AndreyJVM/container-ctl/releases/download/v0.24.0/container-ctl_0.24.0_amd64.apk
apk add --allow-untrusted container-ctl_0.24.0_amd64.apk
```

#### Verifying Release Artifacts (SLSA Provenance)

Use the [GitHub CLI](https://cli.github.com/) to verify the archive against this repository and the workflow that built it. Run these commands in a fresh directory before unpacking the binary.

```bash
repo=AndreyJVM/container-ctl
file=container-ctl_0.24.0_linux_amd64.tar.gz
gh release download v0.24.0 -R "$repo" -p "$file" -p checksums.txt
for artifact in checksums.txt "$file"; do
  gh attestation verify "$artifact" -R "$repo" \
    --signer-workflow "$repo/.github/workflows/release.yml" \
    --source-ref refs/tags/v0.24.0 || exit 1
done
sha256sum --check --ignore-missing checksums.txt
```

Maintainers can run [Verify published release](.github/workflows/verify-release.yml) with a stable tag to test native Linux installations on both architectures.

#### Go Install

Install the latest release directly via the Go toolchain (requires Go 1.27.4+):

```bash
go install github.com/AndreyJVM/container-ctl/cmd/container-ctl@latest
```

#### Build from Source

```bash
git clone https://github.com/AndreyJVM/container-ctl.git
cd container-ctl
make build
./container-ctl
```

To run formatting, static checks, and race-enabled tests before submitting changes:

```bash
make check        # go mod verify + lint + test-race + vuln (if installed)
```

### Command-line Options

```text
Usage:
  container-ctl [options]

Options:
  -c, --config <path>        Path to YAML config file (default: ~/.config/container-ctl/config.yaml)
  -i, --interval <duration>  Auto-refresh interval (default: 2s, env: DOCKPULSE_INTERVAL)
  -t, --tab <1-7|name>       Initial tab: 1|docker, 2|images, 3|compose, 4|networks, 5|volumes, 6|swarm, 7|lxc (default: 1, env: DOCKPULSE_TAB)
      --show-swarm           Always display Swarm tab even if inactive (env: DOCKPULSE_SHOW_SWARM)
      --init-config          Generate a sample config file in ~/.config/container-ctl/config.yaml
  -f, --force                Overwrite existing config file when using --init-config
      --print-config         Print active configuration and exit
  -v, --version              Show version
  -h, --help                 Show this help
```

> Legacy `DOCKPULSE_*` environment variables (`DOCKPULSE_INTERVAL`, `DOCKPULSE_TAB`, `DOCKPULSE_SHOW_SWARM`, `DOCKPULSE_CONFIG`, `DOCKPULSE_SOCKET`, `DOCKPULSE_UNUSED_IMAGES`, `DOCKPULSE_SORT`) remain supported for backward compatibility alongside YAML configuration.

### Configuration File (`config.yaml`)

container-ctl automatically detects and loads a configuration file from standard locations:
- `$DOCKPULSE_CONFIG` (if set)
- `$XDG_CONFIG_HOME/container-ctl/config.yaml` or `~/.config/container-ctl/config.yaml`
- `~/.container-ctl.yaml`
- `./container-ctl.yaml` (local workspace override; emits a security warning unless passed explicitly via `--config`)
- Or explicitly via `--config <path>`

Generate a starter configuration file:
```bash
container-ctl --init-config
```

Inspect the currently active configuration:
```bash
container-ctl --print-config
```

Example `config.yaml`:
```yaml
# Metrics auto-refresh interval (for example: 1s, 2s, 500ms)
interval: 2s

# Initial active tab: 1|docker, 2|images, 3|compose, 4|networks, 5|volumes, 6|swarm, 7|lxc
initial_tab: docker

# Always display the Swarm tab even if cluster is inactive
show_swarm: false

# Docker connection settings
docker:
  # Optional custom Unix socket path override (leave empty for auto-detection)
  # socket_path: /var/run/docker.sock
  socket_path: ""

# User interface preferences
ui:
  # Filter images tab to only unreferenced/dangling images by default
  only_unused_images: false

  # Default container sort mode: default, cpu, mem, name, status
  default_sort: default

# Optional module constructor configuration (customize enabled tabs, custom ordering, and titles)
# modules:
#   containers:
#     enabled: true
#   images:
#     enabled: true
#   compose:
#     enabled: true
#   networks:
#     enabled: true
#   volumes:
#     enabled: true
#   swarm:
#     enabled: auto # auto: shown when active or show_swarm is true; true: force show; false: disable
```

#### Modular Constructor Setup

container-ctl can be tailored specifically to your server requirements. You can selectively enable or disable modules, change tab display order, or assign custom titles:

| Module ID | Description | Default State |
|---|---|---|
| `containers` | Container metrics, health, power controls, and embedded terminal | Enabled (`order: 1`) |
| `images` | Image inventory, sizes, digests, and disk cleanup | Enabled (`order: 2`) |
| `compose` | Docker Compose stack management and grouped logs | Enabled (`order: 3`) |
| `networks` | Network inspect, subnets, and connected endpoints | Enabled (`order: 4`) |
| `volumes` | Storage volumes and disk usage metrics | Enabled (`order: 5`) |
| `swarm` | Docker Swarm cluster topology, nodes, and replicas | Auto-detected (`order: 6`) |
| `lxc` | Linux containers via Incus, LXD or classic LXC | Auto-detected (`order: 7`) |

**Example:** production server setup focusing only on containers and Swarm cluster (disabling unused monitors to minimize API calls):
```yaml
modules:
  containers:
    enabled: true
    title: "Services"
    order: 1
  swarm:
    enabled: true
    title: "Cluster"
    order: 2
  images:
    enabled: false
  networks:
    enabled: false
  volumes:
    enabled: false
  compose:
    enabled: false
  lxc:
    enabled: false
```


### Hotkeys

| Key | Action |
|---|---|
| `1`..`9` / `Tab` / `Shift+Tab` / `←`/`→` | Switch tabs dynamically based on configured visible modules |
| `r`, `R` | Request a refresh (coalesced while a poll is in progress) |
| `↑` / `↓` (or `k` / `j`) | Navigate rows / select items |
| `Space` / `a` / `Ctrl+A` | Toggle selection / select or deselect all visible items for batch actions |
| `/` | Search & filter in list or in log viewer modal (`Esc` to clear) |
| `o`, `O` | Cycle container sort mode (CPU, Memory, Name, Status) |
| `V` | Toggle lower details panel (Containers, Images, Networks, Volumes) |
| `w`, `W` | Open container localhost URL in browser / copy to clipboard |
| `y`, `Y` | Copy `docker exec -it <name> sh`, resource ID/name, or filtered logs (`ModalLogs`) to clipboard via OSC 52 |
| `L` | View logs (regex search with `/`, syntax highlighting, scroll with `↑`/`↓`/`PgUp`/`PgDn`, copy with `y`) |
| `Enter` / `I` | Inspect container, network, or volume (details, mounts, masked env vars, raw JSON) |
| `E` | Open or focus the embedded container terminal (`/bin/bash` or `/bin/sh`) |
| `Ctrl+]` | Return focus from the embedded terminal to container-ctl |
| `Ctrl+D` | Exit the current shell session while the terminal is focused |
| `Ctrl+X` | Close an unfocused embedded terminal |
| `s`, `S` | Start / Stop container or Compose stack; Scale service replicas (on Swarm tab) |
| `+`, `-` | Quick increase / decrease service replicas (+1 / -1 on Swarm tab) |
| `P` | Restart container or Compose stack |
| `K` | Force kill (`SIGKILL`) container |
| `x`, `d` | Remove container, image, network, or volume (with confirmation) |
| `u`, `U` | Toggle unused images filter (on Images tab), or Start Compose stack (on Compose tab) |
| `D` | Compose down with confirmation. Requires Compose to remove project networks |
| `C` | Docker system prune (cleanup unused resources) |
| `?` | Toggle help / hotkey shortcuts modal |
| `q` / `Esc` / `Ctrl+C` | Quit application |

### Community & Governance

- **Contributing**: Please review [CONTRIBUTING.md](CONTRIBUTING.md) for development workflow, architectural guidelines, and test instructions.
- **Code of Conduct**: We follow the [Contributor Covenant](CODE_OF_CONDUCT.md) to ensure an open and welcoming community.
- **Security Policy**: Read [SECURITY.md](SECURITY.md) for instructions on reporting vulnerabilities responsibly.
- **License**: container-ctl is released under the [MIT License](LICENSE).

---

### Dashboard Views

| Tab | View | Description |
|:---:|---|---|
| `1` | **Docker** | Live container stats, CPU & RAM bars, health badges, ports, and embedded shell (`E`) |
| `2` | **Images** | Local image inventory, digest, tags, sizes, usage status, and image pruning |
| `3` | **Compose** | Service orchestration grouping, live project logs (`L`), and stack control (`U`/`S`/`D`) |
| `4` | **Networks** | Network drivers, IPAM subnets, gateways, and attached container list |
| `5` | **Volumes** | Volume drivers, disk usage, mount points, and container references |
| `6` | **Swarm** *(adaptive)* | Cluster node inventory, roles, service replica distribution, interactive scaling (`s`, `+`/`-`), and task logs |
| Adaptive | **LXC** | Linux container inventory, filtering, inspection and lifecycle controls |

> Detailed screenshots and visual guides are available in [docs/screenshots/](docs/screenshots/).

---

### Reliability and runtime checks

Only one dashboard poll runs at a time. Manual and periodic requests during that poll schedule a single follow-up. Log and inspect replies from closed or replaced views are discarded.

Container logs and inspect preserve explicit HTTP failures. Compose reads use groups of up to four containers if aggregate logs are unavailable. A partial read reports the number of unavailable sources. A complete failure is an error. A failed lifecycle command is never retried against individual containers after it starts.

The [CI workflow](.github/workflows/ci.yml) checks Docker and Podman using temporary containers and volumes, and exercises classic LXC listing on an ephemeral Linux runner. See the [release notes](docs/release-0.24.0.md) for compatibility and test scope.

### Roadmap

- Extend live coverage to Incus and LXD lifecycle scenarios on disposable Linux machines.
- Track dashboard latency and peak memory under slow daemon responses.
