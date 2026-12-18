# fenpod-agent

CGO-free Go guest control plane for Fenpod Windows VMs.

## Requirements

- Go 1.25+
- `CGO_ENABLED=0` for cross-compilation

## Build

From this directory:

```bash
./scripts/build.sh
```

Manual cross-compile:

```bash
export CGO_ENABLED=0

GOOS=windows GOARCH=amd64 go build -o dist/fenpod-agent-windows-amd64.exe ./cmd/fenpod-agent
GOOS=windows GOARCH=arm64 go build -o dist/fenpod-agent-windows-arm64.exe ./cmd/fenpod-agent
```

## Run (development)

```bash
go run ./cmd/fenpod-agent version
go run ./cmd/fenpod-agent serve --config ./config.json
```

Default listen address: `0.0.0.0:8080` (required for QEMU NAT hostfwd; API still token-gated).

- `GET /v1/health` — unauthenticated
- Other `/v1/*` — `Authorization: Bearer <token>`
- `/ui/*` debug UI — open `/ui/login` in a browser and paste the token (sets a session cookie); API clients may still use Bearer auth

## CLI

| Command | Purpose |
|---------|---------|
| `version` | Print agent name and version |
| `serve` | Run HTTP API and debug UI |
| `bootstrap` | Copy binary/config/token to Program Files / ProgramData (Windows) |
| `stage` | Copy staging directory tree |
| `install-service` | Install Windows service |
| `uninstall-service` | Remove Windows service |
| `run-service` | Run under Service Control Manager |
| `tray` | System tray companion (started by the service in the logged-on user's session) |

## Test

```bash
go test ./...
```


## Logging and progress

**Local logs** (under `C:\ProgramData\FenpodAgent\logs\`):

| File | Purpose |
|------|---------|
| `agent.log` | Structured agent log (`logLevel` in config.json) |
| `bootstrap.log` | Written during `fenpod-agent bootstrap` |
| `progress.log` | Human-readable progress mirror |
| `progress-errors.log` | Artifact HTTP POST failures |

**Progress integration** matches the host `ProgressEvent` schema (`packages/fenpod-core/progress`):

- POST to `progressUrl` (default `http://10.0.2.2:18765/fenpod/progress/guest-to-host`)
- Local JSONL mirror at `progress/guest-to-host.jsonl` plus legacy `C:\ProgramData\fenpod\progress\guest-to-host.jsonl`
- Native jobs (non-PowerShell) honor `FENPOD_PROGRESS_*` on the job env
- **PowerShell jobs:** progress is owned by the script (`Write-FenpodProgress.ps1`); agent hooks are **off** by default to avoid duplicate POSTs
- Set `FENPOD_AGENT_HOOK_PROGRESS=1` on the job env to force agent hooks (rare)
- Raw jobs may emit `::progress percent=50 message="…"` on stdout
- **Guest scripts** (`fenpod.guest-script`) may print the same marker on a line of their own. The agent reads it while the script runs: the message becomes the activity's current step (tray panel, `/local/` page) and is forwarded to the host progress channel under the step the host is on. No PowerShell progress library is needed in the guest.

**Debug UI** (token-gated): open `http://127.0.0.1:18080/ui/login` in a browser, paste the host token, then browse `/ui/logs`, `/ui/progress`, `/ui/provision`

**API**: `GET /v1/logs`, `GET /v1/logs/{id}` (allowlisted tails)

## System tray companion

The service cannot draw on the desktop, so it starts a small tray program in the console
user's session (`fenpod-agent-tray.exe`, a copy of the agent binary run as `tray`):

- **Icon and tooltip** show the current state: ready, running a task, reboot pending / setup
  in progress, or agent not responding.
- **Popup panel** above the notification area: announces tasks that run for more than a few
  seconds and their end, and the agent going away or coming back (short tasks are not
  announced). Clicking the icon opens the same panel with live details. It is drawn by the
  tray itself, so it still shows while Windows has "Do not disturb" on (automatic after an
  install), never takes focus and makes no sound.
- **Menu:** show details, open the local status page (`http://127.0.0.1:8080/local/`), open
  the logs folder, hide until next sign-in.

It reads `GET /local/status`, which needs no token but answers **loopback clients only** (the
host, arriving through NAT, gets 403) and carries no command lines or secrets. The tray exits
by itself when the agent binary is upgraded and the service starts the new one. Set
`FENPOD_AGENT_TRAY=0` in the service environment to disable it.

## Provisioning / QEMU NAT

On a fresh VM, **SetupComplete** runs `fenpod-agent bootstrap --install-service`, which:

- Installs the service and writes `C:\ProgramData\FenpodAgent\ready.json`
- Listens on **`0.0.0.0:8080`** (required for QEMU slirp hostfwd from Mac `:18080`)
- Adds firewall rule **Fenpod Agent HTTP** (inbound TCP 8080)

Host token path: `~/.fenpod/qemu/<VM_NAME>/.fenpod/agent-token.txt` (written when the provisioning ISO is built).

### Windows CI (GitHub Actions)

Job `fenpod-agent-windows` on `windows-latest` runs the full Go suite, including:

- `internal/setup/setupcomplete_windows_test.go` — native SetupComplete orchestration
- `internal/catalog/provider_dispatch_windows_test.go` — provider validation table tests

Linux/macOS CI cross-compiles the agent; Windows-only tests are excluded via build tags.

## Integration tests (host)

From the **repository root**:

```bash
./scripts/run-tests.sh --go-agent          # Go unit + handoff integration tests
./scripts/run-tests.sh --go-host           # Go host tests (incl. agent harness) + host-contract.sh
./scripts/run-tests.sh --quick             # Go agent + Go host tests (CI default subset)
```

Test-only env overrides:

- `FENPOD_AGENT_SETUPCOMPLETE_LOG` — path to a synthetic `setupcomplete.log`
- `FENPOD_AGENT_SETUP_REPORTER_INTERVAL` — reporter tick interval in seconds (e.g. `0.25`)
## Task API

Structured tasks are invoked by the host via `POST /v1/tasks/{taskType}` with a JSON body. Sync tasks return `{ "mode": "sync", "ok": true, "data": … }`; async tasks return `{ "mode": "async", "jobId": "…" }` — poll `GET /v1/jobs/{id}` until complete.

Registered types (`internal/tasks/registry.go`):

| Task type | Mode | Purpose |
|-----------|------|---------|
| `artifact.fetch` | sync | Download file from artifact HTTP or absolute URL |
| `archive.extract` | sync | Extract `.zip` archive |
| `windows.registry-set` | sync | Set HKLM registry value |
| `windows.registry-import` | sync | Import `.reg` file |
| `windows.install-exe` | async | Silent EXE install |
| `windows.install-msi` | async | Silent MSI install |
| `windows.winget-install` | async | `winget install` for one package id |
| `fenpod.catalog-package` | async | Single catalog provider step |
| `fenpod.catalog-plan` | async | Full catalog plan batch |
| `fenpod.guest-provision-check` | sync | Provision markers (SetupComplete, ready, services) |
| `fenpod.probe-plan` | sync | Declarative YAML probe plans (host sends `plan` JSON) |
| `fenpod.optional-features-apply` | sync | Enable Windows optional features via DISM (generic) |
| `fenpod.enable-rdp` | sync | Enable RDP listener + firewall |
| `fenpod.install-virtio-drivers` | sync | QEMU virtio guest driver bundle |
| `windows.service-list` | sync | List Windows services |
| `windows.service-status` | sync | Status for one service |
| `windows.service-start` | sync | Start service |
| `windows.service-stop` | sync | Stop service |
| `fenpod.guest-url-catalog` | async | Fetch manifest from URL and apply packages |
| `fenpod.software-inventory` | sync | Full v1 inventory JSON (registry, fenpod logs, winget/choco) |

**Host defaults:** guest exec is agent-only; `FENPOD_AGENT_USE_TASKS` is on by default. The §18.2 QEMU gate is signed (2026-10-06) and the PowerShell orchestration scripts were removed after it (§18.3) — see [docs/architecture/agent-ps-migration.md](../../docs/architecture/agent-ps-migration.md).

### Payload examples

**`fenpod.catalog-plan`** — full resolved plan document:

```json
{
  "plan": {
    "version": 1,
    "role": "guest",
    "steps": [
      {
        "package_id": "git",
        "provider": "winget",
        "install": { "winget_id": "Git.Git" }
      }
    ]
  },
  "log_path": "C:\\ProgramData\\fenpod\\logs\\catalog-plan.log",
  "continue_on_error": false,
  "run_id": "run-20260614-abc",
  "progress_dir": "C:\\ProgramData\\fenpod\\progress",
  "progress": {
    "run_id": "run-20260614-abc",
    "progress_dir": "C:\\ProgramData\\fenpod\\progress",
    "step": 1,
    "total": 1,
    "package_id": "catalog-plan",
    "provider": "plan",
    "phase": "guest-catalog-plan"
  }
}
```

**`fenpod.catalog-package`** — one provider step:

```json
{
  "package_id": "git",
  "provider": "winget",
  "install": {
    "winget_id": "Git.Git",
    "winget_args": ["--accept-package-agreements", "--accept-source-agreements"]
  },
  "log_path": "C:\\ProgramData\\fenpod\\logs\\git.log",
  "progress": {
    "run_id": "run-20260614-abc",
    "progress_dir": "C:\\ProgramData\\fenpod\\progress",
    "step": 1,
    "total": 3,
    "package_id": "git",
    "provider": "winget"
  }
}
```

**`fenpod.guest-provision-check`** — empty body:

```json
{}
```

Returns sync JSON with provision marker status (SetupComplete log tail, ready file, agent service state). Equivalent to host `Check-GuestProvision.ps1` when invoked from `guest_provision_verify.py`.

