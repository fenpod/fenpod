# Mono (single-share) `fenpod.toml` fixture

This directory is a **tiny synthetic workspace**: `[harness].root` and `[workspace].root` are both `.`, so the `fenpod` host CLI treats it as **one** HTTP artifact tree (share names collapse to `[shares].harness`).

Use it when tests or docs need a single-share project path instead of `projects/e2e-test/` (dual-share, real repo harness).

**Validate:**

```bash
fenpod project validate "$(git rev-parse --show-toplevel)/packages/fenpod/internal/project/testdata/e2e-mono"
```

Go test: `packages/fenpod/internal/project/load_test.go` (loads `testdata/e2e-mono`).
