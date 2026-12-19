# Embedded tray icons

Runtime copies of `docs/design/tray-icons/*.ico` for `go:embed`.

Canonical design source + `generate.go` live under `docs/design/tray-icons/`.
After regenerating design assets, refresh these files:

```bash
cp docs/design/tray-icons/{idle,busy,waiting,warn,offline}.ico \
  packages/fenpod-agent/internal/tray/icons/
```
