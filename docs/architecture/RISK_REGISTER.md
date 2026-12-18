---
title: Risk register
editLink: https://github.com/fenpod/fenpod/edit/main/docs/architecture/RISK_REGISTER.md
---

# Risk register

| Risk | Impact | Mitigation (in repo today) |
|------|--------|----------------------------|
| **Apple Silicon host + x86 PE validators** | Wrong Windows ISO / guest type → broken automation | **`image-manifest.json`** + docs: Win11 **ARM64** only under QEMU ARM; validators still **x86** under WOW64 — see **`packages/windows-vm/README.md`**. |
| **CI without QEMU** | No full VM e2e on PR runners | PR CI: **offline** Go tests (`./scripts/run-tests.sh`), CLI smoke, **`validate-state`**, **`setup-host --skip-qemu-check`**. QEMU VM jobs optional/self-hosted later. |
| **Sumex licence / redistribution** | Legal exposure if EXEs committed, mirrored, or bundled into release binaries | **Sumex is an example workload only** — binaries **never distributed** by Fenpod; licensing notes ship with the Pro workload; **`bin/sumex-staging`** gitignored; downloads at developer discretion under Sumex terms. |
| **Schema churn (state v1)** | Sumex state files break against the `fenpod` host | Pin **`schema_version`** (schema: `packages/fenpod/share/schema/state-v1.schema.json`); validate in CI with **`fenpod validate-state`**. |
| **Microsoft download bot protection** | Automated ISO download blocked | Signed ISO manifest, headless browser fallback (needs local Chrome/Chromium, `fenpod image install-browser`), `fenpod image … --interactive` / `--manual`, and an `iso-drop/` folder for ISOs you fetched yourself. |
| **Windows evaluation expiry** | Server/Windows eval guests stop activating after the eval period | Guests are disposable: rebuild from project + state; keep snapshots short-lived. |
| **Agent / host version skew** | Old guest agent misreads new host requests | Versioned agent protocol: the host fails closed and asks for an agent upgrade. |
| **Pro licence expiry** | Pro-only steps stop mid-project | The binary falls back to Community with a clear message; Community features keep working. |
| **Remote managed hosts** | Exposure of an enrolled physical PC | Enroll pack with a controller CA (mTLS), explicit `fenpod remote revoke`. |
| **Catalog signing key leak** | Forged catalog | Private key kept outside the repo (`~/.config/fenpod/signing/` or env); clients can require signatures (`FENPOD_REQUIRE_SIGNED_CATALOG=1`). |
| **Monorepo → multiple remotes** | Lost history or broken imports if split carelessly | Prefer mechanical moves with **`git mv`**; use **`git filter-repo`** (or subtree) only after layout is stable and tested. |

**Process gaps (outside code):** release binary signing/notarization, parity float policy, release numbering — track in your issue tracker when preparing **1.0**-style releases.
