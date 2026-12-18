# Pro agent overlay directory

Place the private Fenpod Pro agent overlay at **`packages/fenpod-agent/pro/`** (gitignored).

```bash
./scripts/sync-pro-overlay.sh pull
go build -tags fenpod_pro -o bin/fenpod-agent ./packages/fenpod-agent/cmd/fenpod-agent
```

`pro/agentregister` must call `Register()` from `init()` (blank-import alone is not enough — the linker will drop an unused package). That registers toolchain recipes into `internal/recipes`, the rich tray (`tray.RegisterRunner`) and sets `edition.Pro`.

See [docs/architecture/editions.md](../../docs/architecture/editions.md).
