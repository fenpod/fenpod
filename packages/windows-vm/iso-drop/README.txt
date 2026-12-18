Windows installation ISO drop folder
====================================

Should you rename ISO files?
---------------------------
You do **not** need to rename them for automation. If **exactly one** *.iso sits
in this folder, **fenpod create-vm** / **fenpod image download** will use it
regardless of the original Microsoft filename.

When **several** ISOs are present on **Intel/AMD (amd64)** hosts, the scripts prefer
**SERVER_EVAL*.iso** (Windows Server x64 eval). On **Apple Silicon (arm64)** hosts,
**x64 SERVER_EVAL ISOs are ignored** for auto-pick; use **ARM64** retail images (filenames
often contain **A64FRE** or **ARM64**). If **ISO_MANIFEST_ID=win11-client-arm64** and you have
both client and Server ARM64 ISOs, the **single client/consumer** ARM64 ISO is chosen when
unambiguous. Optional: rename to match the
manifest `filename` (e.g. SERVER_EVAL_x64FRE_en-us.iso) so it lines up with
`packages/windows-vm/cache/` after **`fenpod image download`** — purely for clarity.

Full guide (what to download, official links, host CPU rules):
  docs/windows-iso.md  (repo root)
  https://fenpod.com/windows-iso

CLI on this machine:
  fenpod image guide --format full
  # from a checkout without fenpod on PATH: ../../scripts/fenpod image guide --format full

Place exactly ONE file named *.iso here.

  macOS Apple Silicon (darwin:arm64) / Linux aarch64 (linux:arm64):
    Windows 11 ARM64 ISO only — multi-edition ISOs should install Pro
    (fenpod image resolve-index). x64 ISOs will not run on arm64 hosts.

  macOS Intel (darwin:amd64) / Linux x86_64 (linux:amd64):
    Sumex reference: Windows Server 2022 eval x64 (SERVER_EVAL_x64FRE_*.iso).
    Dev desktop: Windows 11 x64 ISO → Pro (manifest id win11-client-x64).
  Expected consumer retail naming often matches **image-manifest.json** id **win11-client-arm64**
  (e.g. *CLIENTCONSUMER* … **A64FRE** … **en-us.iso**).

Or copy from elsewhere:

  cp /path/to/your.iso iso-drop/

Then (fenpod on PATH, or ./scripts/fenpod from the repo root):

  fenpod create-vm

Multi-edition Windows 10/11 consumer ISOs: **fenpod create-vm** runs
  fenpod image resolve-index
so unattended install selects **Windows Pro** (not Home), using wimlib ISO inspection. Override only if you need another edition, e.g.
  WINDOWS_IMAGE_INDEX=1

You do not need to set WINDOWS_ISO if only one .iso is present in iso-drop/.

If iso-drop/ is empty, **create-vm** will use ../cache/SERVER_EVAL_x64FRE_en-us.iso
if it exists (output of **fenpod image download ws2022-eval-x64**), or the only *.iso
in ../cache/.

If you keep several ISOs in this folder, set the path explicitly:

  export WINDOWS_ISO=/absolute/path/to/your.iso
  fenpod create-vm

ISOs are gitignored under iso-drop/. Use the official Microsoft image you are licensed to run.

Full automation (ISO + VM + Sumex + REST) validates the host inside the main script:

  fenpod automate --from-scratch
