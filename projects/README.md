# Fenpod projects (`fenpod.toml` workspaces)

Each subdirectory is a **Fenpod project**: a **`fenpod.toml`**, optional **`state/target.yaml`**, optional **`catalog.merge.json`**, and optional **`scripts/`** — consumed by **`fenpod project … --project …`** / **`FENPOD_PROJECT_DIR`**.

**New project from scratch:** from the harness repo, run `fenpod quickstart --new-project --name my-app` (creates `projects/my-app/` with `fenpod.toml` + `state/target.yaml`). Put a project **anywhere on disk** (`fenpod quickstart ~/my-vm` or the interactive "Directory anywhere on disk" choice). `fenpod.toml` links `[harness].root` to the checkout with catalogs/ISO/scripts (absolute path when the project is outside the repo). Global default: `~/.fenpod/harness-root` (set by `fenpod setup-host` / install). Interactive quickstart also offers “New folder under projects/”.

The `fenpod` host CLI resolves **`install:`** lines from state against the **public catalog** plus project overlays, then applies **host** steps (ISO, staged exe/msi) and **guest** steps (winget, staged installers, **`guest_script`** PowerShell). See [Generic Fenpod projects vs example workloads](../docs/architecture/generic-projects.md).

| Project | Edition | Purpose |
|---------|---------|---------|
| [`dev-minimal/`](dev-minimal/) | Community | Generic Windows 11 dev VM (`bundle:windows-app-testing`) |
| [`test/`](test/) | Community | QEMU smoke default for `./scripts/qemu-from-scratch.sh` |
| [`e2e-test/`](e2e-test/) | Community | CI/local e2e fixture (`FenpodE2e`) |
| [`sumex-tardoc-reference/`](sumex-tardoc-reference/) | **Pro** (stub README only) | Full pack under `packages/fenpod/pro/workloads/projects/` |
| [`sumex-validators-full/`](sumex-validators-full/) | **Pro** (stub) | Full pack under Pro overlay |
| [`tardoc-engine/`](tardoc-engine/) | **Pro** (stub) | Full pack under Pro overlay |

**Community** ships generic / e2e projects only. **Sumex / TARDOC** (Swiss tariff validators) project packs are Fenpod Pro example workloads — see [editions](../docs/architecture/editions.md) and [licenses](../docs/licenses.md).
