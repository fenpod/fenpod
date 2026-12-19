# Install phase reference templates

Reference PNGs for template-matching install phase detection during QEMU
Windows setup.

The classifier and these templates ship in Community (the unattended install
uses them). The `fenpod install-phase …` commands below, which capture, classify
and record references by hand, are **Fenpod Pro**; `fenpod vm-screenshot` is in
both editions.

## Dimensions

Templates are scoped by:

1. **Locale** — UI language (`en`, `de`, …). Set `FENPOD_INSTALL_PHASE_LOCALE`.
2. **Image manifest id** — Windows version/edition/arch from `image-manifest.json`
   (e.g. `win11-client-arm64`). Stored in VM `launch-spec.json` as `iso_manifest_id`.

When Microsoft changes welcome/setup/desktop screens for a release, capture new
references for that manifest id (or add a new manifest entry for the next ISO id).

## Partial match (wallpaper-safe)

Two complementary mechanisms ignore don't-care pixels:

1. **`region` in `manifest.yaml`** — crop to a box before compare (e.g. taskbar).
2. **RGBA alpha mask** — transparent pixels in the reference PNG are ignored.
   Use this for irregular chrome, or to blank wallpaper while keeping full frame.

Capture a desktop reference with only the taskbar opaque:

```bash
fenpod vm-screenshot --vm-name fenpod-vm-arm64 --label desktop-ref
fenpod install-phase capture-reference \
  --phase desktop \
  --from-screenshot ~/.fenpod/qemu/fenpod-vm-arm64/screenshots/latest.png \
  --image-manifest-id win11-client-arm64 \
  --locale en \
  --mask-region 0,0.88,1,1
```

You can also edit a PNG in Preview/GIMP and erase wallpaper to transparency;
opaque pixels are what the matcher uses (`alpha >= 128`).

## Capture a reference (full frame)

```bash
fenpod vm-screenshot --vm-name fenpod-vm-arm64 --label desktop-ref
fenpod install-phase capture-reference \
  --phase desktop \
  --from-screenshot ~/.fenpod/qemu/fenpod-vm-arm64/screenshots/latest.png \
  --image-manifest-id win11-client-arm64 \
  --locale en
```

References default to `~/.fenpod/install-phase-templates/` (survives package upgrades).
Copy validated captures into this tree when shipping defaults for a new Windows release.

## Classify

```bash
fenpod install-phase classify fenpod-vm-arm64
```

Disable classifier: `FENPOD_INSTALL_PHASE_CLASSIFIER=0`.


## Suggest and record phases

The Go host classifies install screens with **template matching and alpha masks** only (macOS and Linux, no extra dependencies). The optional OCR enhancement (Apple Vision via `ocrmac` / Tesseract) belonged to the removed Python host (`fenpod[ocr]`) and is not available; `FENPOD_INSTALL_PHASE_OCR` has no effect.

While the VM shows a known install screen:

```bash
# Suggest phase from live framebuffer
fenpod install-phase suggest fenpod-vm-arm64

# Capture + store under the suggested phase (desktop gets taskbar mask)
fenpod install-phase record fenpod-vm-arm64 --image-manifest-id win11-client-arm64

# Or force the phase / use an existing PNG
fenpod install-phase record --png ./shot.png --phase uefi_boot_manager \
  --image-manifest-id win11-client-arm64
```

Each recorded reference gets a `reference.meta.json` sidecar with timestamps (OCR hits only in references captured by the old Python host).
Phrase tables live in `phrases.yaml` (locale-scoped; used by the former OCR path, kept for reference).
