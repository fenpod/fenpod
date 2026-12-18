# Pro overlay directory

Place the private Fenpod Pro host overlay at **`packages/fenpod/pro/`** (gitignored).

Sync from the sibling Pro checkout:

```bash
./scripts/sync-pro-overlay.sh pull   # defaults to ../fenpod-pro
./scripts/release-edition.sh pro
```

That tree must include at least `register/register.go` so:

```bash
go build -tags fenpod_pro -o bin/fenpod ./packages/fenpod/cmd/fenpod
```

Workload packs live under `pro/workloads/projects/` and are **materialized** into repo-root `projects/<name>/` on pull (so `harness.root = "../.."` and legacy scripts keep working). Community git tracks only stub READMEs there.

See [docs/architecture/editions.md](../../docs/architecture/editions.md) and [docs/WORKSPACE.md](../../docs/WORKSPACE.md).
