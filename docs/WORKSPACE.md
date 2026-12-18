# Local workspace layout

Development checkouts sit as siblings in one parent folder (any name):

```text
<parent>/
  fenpod/         # this repository (github.com/fenpod/fenpod)
  fenpod-pro/     # private Pro overlay (github.com/fenpod/fenpod-pro)
  fenpod-site/    # docs site (github.com/fenpod/fenpod-site)
```

`./scripts/sync-pro-overlay.sh` defaults to `../fenpod-pro`. Override with `FENPOD_PRO_ROOT` if needed.

User-facing docs are published from **fenpod-site**, which runs `sync-docs` against this tree (`FENPOD_SRC_ROOT=../fenpod npm run sync-docs`).
