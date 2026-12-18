# Unattended install templates

## `win_nt6_unattended.xml`

Bundled unattended Windows Setup answer file template, written from Microsoft's documented
unattend schema (Unattended Windows Setup Reference).

**License:** Apache-2.0, Copyright 2026 Inoyu (see the file header and the repository `LICENSE`).

Fenpod injects QEMU provisioning hooks and fills the `@@FENPOD_*@@` tokens at create-vm time
(`packages/fenpod/internal/unattend`); the base file is not modified in-tree. Keep the
`<settings pass="...">` markers and the specialize-pass LabConfig `Order 5` entry intact:
the hook injector anchors on them.

**Override:** set `FENPOD_UNATTEND_TEMPLATE` to use a different template path.
