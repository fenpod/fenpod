# Local workspace layout

Development checkouts sit as siblings under `windows-vm-harness/`:

```text
windows-vm-harness/
  fenpod/     # this repository
  fenpod-pro/     # private Pro overlay (github.com/fenpod/fenpod-pro)
  fenpod-site/    # docs site (github.com/sergehuber/fenpod-site)
```

`./scripts/sync-pro-overlay.sh` defaults to `../fenpod-pro`. Override with `FENPOD_PRO_ROOT` if needed.

User-facing docs are published from **fenpod-site**, which runs `sync-docs` against this tree.
