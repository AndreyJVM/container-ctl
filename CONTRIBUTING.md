# Contributing to container-ctl

Thank you for your interest in contributing to **container-ctl**! We welcome all contributions: bug reports, documentation enhancements, feature proposals, and pull requests.

### Prerequisites

- **Go**: 1.27.4 or higher
- **Git**
- **Docker / Podman** (optional, recommended for testing live engine/Compose/Swarm integrations)
- **Optional lint/security tools**: `revive`, `golangci-lint`, `govulncheck`

### Getting Started

1. **Fork** the repository on GitHub:
   [https://github.com/AndreyJVM/container-ctl](https://github.com/AndreyJVM/container-ctl)

2. **Clone** your fork locally and configure the `upstream` remote:
   ```bash
   git clone git@github.com:<your-username>/container-ctl.git
   cd container-ctl
   git remote add upstream https://github.com/AndreyJVM/container-ctl.git
   git fetch upstream
   ```

3. **Create a branch** for your changes starting from `upstream/main`:
   ```bash
   git checkout -b feat/my-new-feature
   # or for bug fixes:
   git checkout -b fix/issue-description
   ```

### Project Architecture & Codebase Structure

container-ctl is structured into clear, unidirectional, modular packages (`cmd` -> `internal/tui` -> `internal/monitor` -> `internal/monitor/docker`):

```text
container-ctl/
├── cmd/
│   └── container-ctl/          # Application entrypoint (main.go), CLI flags, config wiring
├── internal/                   # Core internal packages (not importable by external projects)
│   ├── config/                 # Config discovery, validation, DOCKPULSE_* compatibility
│   ├── module/                 # Pluggable tab/module registry
│   ├── clipboard/              # Bounded OSC 52 clipboard writer
│   ├── monitor/                # Monitoring engine facade and sub-domain packages
│   │   ├── docker/             # Socket-first HTTP client + CLI fallback, operations, resources
│   │   ├── compose/            # Docker Compose service discovery, logs, and lifecycle
│   │   ├── lxc/                # Incus, LXD and classic LXC inventory and controls
│   │   ├── swarm/              # Docker Swarm cluster nodes, services, and task logs
│   │   └── prune/              # Docker system prune and disk reclamation
│   ├── tui/                    # Terminal User Interface (Bubble Tea & Lip Gloss)
│   │   ├── actions/            # Async tea.Cmd wrappers and batch operations
│   │   ├── components/         # Reusable UI widgets and secret redaction helpers
│   │   ├── filter/             # List filtering and sorting
│   │   ├── modals/             # Interactive dialogs (logs, inspect, exec, prune, confirm, help)
│   │   ├── shell/              # Embedded PTY terminal session
│   │   ├── theme/              # Color schemes, styles, and borders
│   │   ├── views/              # Primary views (containers, images, Compose, networks, volumes, Swarm)
│   │   └── update*.go          # Event handling, keybindings, and command dispatchers
│   └── testutil/               # Test fixtures, builders, and assertions
├── test/                       # E2E PTY/resilience tests and live integration tests
├── docs/                       # Documentation and screenshots
└── debian/                     # Debian/Ubuntu packaging metadata
```

**Where to make your changes:**
- **Target environment:** primary development, CI, and packaging focus on **Linux servers** (`amd64` / `arm64`, with best-effort `freebsd/amd64` cross-compilation; macOS/Darwin is not supported).
- Adding or modifying metrics/engine logic? Work in `internal/monitor/` and its subpackages (never import `internal/tui` from `internal/monitor`). Linux container backends live in `internal/monitor/lxc`. See the [architecture and benchmark guide](docs/architecture.md).
- Adding a new dashboard view? Work in `internal/tui/views/`.
- Adding a popup modal or action? Work in `internal/tui/modals/` and `internal/tui/actions/`.
- Adding UI components or widgets? Work in `internal/tui/components/`.

### Development & Testing

Use the provided `Makefile` targets to format, build, test, and verify your changes:

```bash
# Format source files
make fmt

# Build standalone static binary (CGO_ENABLED=0)
make build

# Run unit, E2E, and integration tests (with auto-skip when no daemon socket exists)
make test

# Run tests with the race detector (matches CI)
make test-race

# Run code style and quality checks (gofmt, go vet, plus revive/golangci-lint if installed)
make lint

# Run full verification gate (go mod verify, lint, test-race, and govulncheck if installed)
make check

# Test cross-platform release packaging locally with GoReleaser
make snapshot

# Run locally in development mode
make run
```

### Commit Message Guidelines

We follow the [Conventional Commits](https://www.conventionalcommits.org/) specification (see also `commit-template.txt`):

- `feat(...)`: New feature or capability
- `fix(...)`: Bug fix
- `docs(...)`: Documentation changes
- `refactor(...)`: Code refactoring without behavioral changes
- `test(...)`: Adding or updating tests
- `chore(...)`: Maintenance, dependency updates, version bumps

Example:
```text
feat(tui): add container memory limit indicator
docs: add contributing guide
fix(monitor): handle missing docker socket gracefully
```

### Submitting a Pull Request

1. Make sure all formatting, linter checks, and race tests pass (`make check`).
2. Push your branch to your fork:
   ```bash
   git push origin feat/my-new-feature
   ```
3. Open a Pull Request against the `main` branch of `AndreyJVM/container-ctl`.
4. Fill out the PR template with a clear description of the problem solved, what changes were made, and how they were tested.

### Automated Dependency Updates (Dependabot)

The repository uses **Dependabot** to keep dependencies and GitHub Actions workflows secure and up to date:
- Go module updates are grouped weekly.
- GitHub Actions updates are scheduled monthly.
- Automated CI workflows verify every dependency bump.
