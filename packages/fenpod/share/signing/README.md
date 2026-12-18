# Catalog signing (maintainers)

The public **`fenpod-catalog.json`** served from <https://fenpod.com> is signed with **Ed25519** (key id `winbox-official-2026`; the id predates the Fenpod name and is kept so existing signatures stay valid).

## Files

| File | Committed? |
|------|------------|
| `packages/windows-vm/fenpod-catalog.json` | Yes |
| `packages/windows-vm/fenpod-catalog.json.sig` | Yes |
| `packages/fenpod/internal/trust/keys/default.json` | Yes (public key only) |
| `~/.config/fenpod/signing/winbox-official-2026.private.b64` (or `$FENPOD_CONFIG_DIR/signing/`) | **No** — outside every checkout |

The private key used to live in this folder (gitignored). `refresh-publish` still reads it from
there, with a warning that prints the `mv` command to move it out.

## Refresh hashes + re-sign

`fenpod catalog refresh-publish` and `fenpod catalog sign` are maintainer commands of the **Fenpod Pro** build; a Community build only verifies signatures.

```bash
fenpod catalog refresh-publish                      # download exes, update sha256, sign
fenpod catalog refresh-publish --skip-hash-refresh  # sign only
```

First time on a machine:

```bash
fenpod catalog refresh-publish --generate-key
```

`--generate-key` writes the private key to `~/.config/fenpod/signing/` (mode 0600) and refuses to
run when a key already exists there or at the old in-repo path. Back the file up in your team
secret manager. CI can set `FENPOD_CATALOG_SIGNING_KEY_B64` instead of using a file, and
`--private-key-file FILE` points at any other location.

## Publish to the website

From the sibling **`fenpod-site`** checkout ([workspace layout](../../../../docs/WORKSPACE.md)):

```bash
cd ../fenpod-site
FENPOD_SRC_ROOT=../fenpod npm run sync-docs
```

That copies `fenpod-catalog.json` and `fenpod-catalog.json.sig` into `public/`, which the site serves at `https://fenpod.com/fenpod-catalog.json` (+ `.sig`). The deployed site does the same from `main` of this repository on every build.
