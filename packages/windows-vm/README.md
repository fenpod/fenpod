# Windows VM automation (QEMU)

**Fenpod** · guest assets · **`packages/windows-vm/`**

Automates **disposable Windows guests** on macOS/Linux using **QEMU + fenpod-agent**: unattended install, declarative catalog/state, and project workloads. See **[`docs/qemu.md`](../../docs/qemu.md)** for hypervisor details. The host CLI is the Go `fenpod` binary (`packages/fenpod`); this directory holds only guest-side assets (ISO drop, cache, manifests, catalog, guest scripts, probes).

## Quick start

```bash
cd /path/to/fenpod
./install.sh --skip-host-tools          # or: ./scripts/build-fenpod.sh (bin/fenpod) / ./scripts/fenpod
fenpod setup-host --install
fenpod image recommend
fenpod automate --from-scratch          # or: fenpod project up --from-scratch --apply-guest
```

**Prerequisites:** QEMU (`qemu-system-aarch64` on Apple Silicon, `qemu-system-x86_64` on Intel/Linux amd64) with `qemu-img`, an ISO tool (`xorriso`) and `7z` (p7zip) — `fenpod setup-host --install` installs what is missing — and a Windows ISO — see [`docs/windows-iso.md`](../../docs/windows-iso.md).

## CLI entrypoints

- **`fenpod setup-host`** — verify host tools and manifests
- **`fenpod automate`** — ISO → QEMU → guest-ready (agent)
- **`fenpod create-vm`** / **`destroy-vm`** / **`list-vms`** — VM lifecycle
- **`fenpod project up --apply-guest`** — catalog installs via fenpod-agent tasks
- **`fenpod check-guest`** — checks that the guest agent answers and the guest is healthy
- **`fenpod guest-recipe dotnet|rust`** — optional dev toolchains

Run **`fenpod --help`** for the full command list.

## Unattended install template

Bundled at **`templates/win_nt6_unattended.xml`** (Apache-2.0).
Override with **`FENPOD_UNATTEND_TEMPLATE`**. See **`templates/README.md`**.

## Guest automation

- **fenpod-agent** over NAT **`:18080→8080`** (only guest exec backend; `FENPOD_GUEST_EXEC` ignored)
- **Structured tasks** are on by default (`FENPOD_AGENT_USE_TASKS`). There is no PowerShell fallback (`FENPOD_AGENT_TASKS_FALLBACK` is ignored).
- **PowerShell orchestration scripts are gone** from the ISO and this directory (the §18.2 gate was signed on 2026-10-06). What remains: the specialize-stage scripts, the recipes and project `guest_script` files. See [docs/architecture/agent-ps-migration.md](../../docs/architecture/agent-ps-migration.md).
- Scripts and manifests are **copied into the guest** (`C:\ProgramData\fenpod\…`) — no host share required for catalog apply
- **Host artifact HTTP** (default on) serves harness, workspace, and catalog-staging files at `http://10.0.2.2:18765/` from the QEMU user-network gateway. Disable with **`FENPOD_ARTIFACT_HTTP=0`**.

## Sumex / TARDOC example (Fenpod Pro)

The Sumex/TARDOC workloads (declarative `guest_script` / `guest_url_catalog` projects) are **Fenpod Pro** packs. In this repository [`projects/sumex-tardoc-reference/`](../../projects/sumex-tardoc-reference/), [`projects/sumex-validators-full/`](../../projects/sumex-validators-full/) and [`packages/sumex-ref-env`](../sumex-ref-env/README.md) are stub READMEs. Sumex binaries are **never distributed** by Fenpod — see [licenses](../../docs/licenses.md).

## Logs and diagnostics

| Path | Purpose |
|------|---------|
| `.cache/fenpod/ui.log` | Host operational log |
| `.cache/fenpod/guest-control.log` | Guest exec audit (NDJSON) |
| `<project>/.fenpod/guest-diagnostics/latest.log` | Last guest failure bundle |

## Related docs

- [`docs/qemu.md`](../../docs/qemu.md) — clean reinstall, env vars, VM layout
- [`docs/onboarding.md`](../../docs/onboarding.md) — tracks and prerequisites
