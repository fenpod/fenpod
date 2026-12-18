# E2E test project (`fenpod.toml`)

This directory is a **minimal workspace** used as the canonical **`FENPOD_PROJECT_DIR`** / **`--project …`** fixture for end-to-end and CI checks.

The **`fenpod.toml`** file is the **declarative desired state**: harness checkout, workspace root, QEMU share names, optional VM name, and **`[[deploy.steps]]`** for `fenpod project up`. The `fenpod` host CLI resolves paths and runs the closest matching automate profile (here: **`dev-minimal`** — no Sumex download, no validator server).

## Typical usage

From the repository root (after **`fenpod`** is installed — `./install.sh`, or use `./scripts/fenpod`):

```bash
export FENPOD_PROJECT_DIR="$PWD/projects/e2e-test"
fenpod project validate
# Full VM path (needs QEMU, ISO, time):
# fenpod project up
```

Or explicitly:

```bash
fenpod project validate projects/e2e-test
```

The VM name defaults to **`FenpodE2e`** (see `[vm]` in `fenpod.toml`) so it does not clash with the default **`TardocVm`**-style name used elsewhere. Override with **`VM_NAME`** if your harness expects another name.

## Local VM e2e (Tier 2 and 3)

Full documentation: **[docs/e2e-local.md](../../docs/e2e-local.md)**.

**Tier 3 — create VM and run gates (long-running):**

```bash
./scripts/e2e-qemu-local.sh
```

**Tier 2 — VM already running (repeatable):**

```bash
export FENPOD_PROJECT_DIR="$PWD/projects/e2e-test"
./scripts/e2e-qemu-local.sh --skip-vm     # Go CLI gates: guest agent ping, destroy-vm dispatch
```

Second and later full-pipeline runs can skip VM creation:

```bash
./scripts/e2e-qemu-local.sh --skip-vm
# or: fenpod project up   # starts FenpodE2e when it already exists
```

## Offline checks (config fixture only)

`fenpod project validate projects/e2e-test` is the offline check for this fixture. That is **not** live VM e2e; use **`./scripts/e2e-qemu-local.sh`** for QEMU tests.

**Single-share (mono) fixture:** for a workspace whose harness and app tree are the same directory (one share), use `packages/fenpod/internal/project/testdata/e2e-mono/` (Go test fixture) — see that folder’s `README.md`.
