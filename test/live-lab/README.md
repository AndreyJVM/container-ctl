# `container-ctl` Live Lab

Self-contained manual Linux test harness for exercising `container-ctl` diagnostics, secret redaction, `0o600` sanitized exports, and optional LXC monitoring against real containers without touching unrelated host resources.

Every resource created by this harness uses the `cctl-lab-` prefix:

| Resource | Type | Scenario Covered |
| --- | --- | --- |
| `cctl-lab-net` | Network | Isolated bridge network for lab containers |
| `cctl-lab-vol` | Volume | Lab volume mounted by `cctl-lab-clash` and `cctl-lab-nolimits` |
| `cctl-lab-oom` | Container | 16 MiB memory cap triggering OOM / `exit 137` (`oom_killed` / `exit_137` finding) |
| `cctl-lab-clash` | Container | Internal port `18080` bind conflict (`port_conflict` finding) + synthetic secrets, URL credentials, Bearer token, private IPs, and `/home/labtester/...` paths in env and logs |
| `cctl-lab-nolimits` | Container | Running container without CPU or memory limits (`missing_resource_limits` finding) |
| `cctl-lab-lxc` | LXC (optional) | Created/started when `incus`, `lxc`, or `lxc-ls` is installed and reachable; skipped gracefully otherwise |
| `/tmp/cctl-lab-exports` | Directory (`0700`) | Isolated `XDG_STATE_HOME` base directory for sanitized exports (`0600` files) |

## Quick Start

1. Start the lab (builds `./container-ctl` via `make build` if missing):

```bash
./test/live-lab/lab.sh up
```

2. Check lab resource status and print the launch command:

```bash
./test/live-lab/lab.sh status
```

3. Launch `container-ctl` with isolated export state:

```bash
XDG_STATE_HOME=/tmp/cctl-lab-exports ./container-ctl
```

4. Tear down all `cctl-lab-*` resources and `/tmp/cctl-lab-exports`:

```bash
./test/live-lab/lab.sh down
```

## Manual Verification Checklist

1. **OOM / Exit 137 (`cctl-lab-oom`)**:
   - Select `cctl-lab-oom` in the **Containers** tab (`[1]`) with the details card visible (`[V]`).
   - Confirm state shows `Exited (137)` and diagnostics report `OOMKilled (exit 137)` or `Killed by SIGKILL (exit 137, possible OOM)`.

2. **Port Bind Conflict (`cctl-lab-clash`)**:
   - Select `cctl-lab-clash` and verify `Last Error` and diagnostics report `Port bind failure / address already in use` alongside `Exited with non-zero code (1)`.

3. **Secret, IP, and Path Redaction (`cctl-lab-clash`)**:
   - Press `[Enter]` or `[I]` on `cctl-lab-clash` to open **Inspect**: confirm `LAB_DB_DSN`, `LAB_API_TOKEN`, `LAB_AUTH_HEADER`, raw inspect JSON, and mounts mask synthetic credentials.
   - Press `[L]` on `cctl-lab-clash` to open **Logs**: confirm `Bearer` tokens, URL credentials, and sensitive values are masked in visible log lines.

4. **Sanitized `0o600` Export (`w`)**:
   - Inside **Logs** (`[L]`) or **Inspect** (`[I]`) for `cctl-lab-clash`, press `[w]` to export sanitized output.
   - Verify the exported file under `/tmp/cctl-lab-exports/container-ctl/exports/` has `0600` file permissions (`0700` directory) and contains placeholders (`<SECRET_*>`, `<IP_*>`, `<USER_*>`, `<HOST_*>`) instead of raw synthetic secrets:
     ```bash
     stat -c '%a %n' /tmp/cctl-lab-exports/container-ctl/exports/*.txt
     ```

5. **Missing Resource Limits (`cctl-lab-nolimits`)**:
   - Select `cctl-lab-nolimits` and confirm it is running with `No memory or CPU limits configured` in diagnostics.

6. **Optional LXC Tab (`cctl-lab-lxc`)**:
   - If `incus`, `lxc`, or `lxc-ls` is active on the host, switch to the **LXC** tab and verify `cctl-lab-lxc` appears and supports inspect/start/stop/restart actions.

7. **Clean Teardown**:
   - Exit `container-ctl` (`[q]` or `[Ctrl+C]`) and run `./test/live-lab/lab.sh down`.
   - Confirm `./test/live-lab/lab.sh status` reports `(none)` for all `cctl-lab-*` resources and `(missing)` for `/tmp/cctl-lab-exports`, while unrelated host containers, networks, and volumes remain untouched.
