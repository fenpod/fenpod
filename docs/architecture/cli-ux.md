# Fenpod CLI terminal UX (Rich)

The `fenpod` CLI uses [Rich](https://github.com/Textualize/rich) for human-readable output. Scripting and piping stay on **stdout**; status chrome uses **stderr** (or Rich stdout helpers where noted).

## Streams

| Stream | Used for |
|--------|----------|
| **stdout** | Paths, numeric ids, `--format json`, `--json`, `jq`-friendly payloads |
| **stderr** | Banners, progress, errors, `ok` / `warn` / `err` lines, most live updates |

Commands that print both (e.g. `fenpod image download-recommended --dry-run`) emit **JSON on stdout** and a **summary panel on stderr**.

## Disabling fancy output

| Variable | Effect |
|----------|--------|
| `NO_COLOR` | Plain text (standard) |
| `FENPOD_PLAIN=1` | Plain text |
| `FENPOD_PLAIN_OUTPUT=1` | Plain text |
| `TERM=dumb` | Plain text |

## Session header

On a colour TTY, the first `fenpod` invocation prints a compact panel: isometric box ASCII art on the
left (`website/public/fenpod-ascii-logo.txt`), product name / tagline / subtitle on the right. Skipped
when fancy output is off or stderr is not a terminal. `ascii_logo.py` provides plain, coloured
(Rich), and compact variants.

## Major UI patterns

| Pattern | Where |
|---------|--------|
| Rich `--help` | All commands (`FenpodGroup` / `help_render.py`); root help uses multi-column command groups |
| `check_table` | `doctor`, `resume`, apply summaries, trust keys |
| Catalog **tree** | `plan-state`, `catalog resolve`, quickstart plan |
| Convergence **tree** | `plan-state` / `project state plan` (`convergence_preview`) |
| **Live dashboard** | `fenpod automate` (step list; pauses during subprocess logs) |
| **Transfer bar** | Resumable downloads (`curl` + `.partial` file) |
| **Guest live line** | `apply-state --guest`, `project state apply --guest` |
| **Markdown / syntax panels** | Legal text, state YAML, ISO guides |
| `choice_menu` | `quickstart`, `resume`, VM-targeting commands (`destroy-vm`, `tune-vm`, …) |
| **Prerequisite check table** | `setup-host` / `automate` prereq pass (summary table; warnings/errors still print immediately) |

## Command cheat sheet

```bash
fenpod doctor                    # readiness summary + next steps
fenpod quickstart                # guided wizard
fenpod plan-state state.yaml     # text plan (default); --format json for scripts
fenpod apply-state state.yaml    # host/guest step tables; --format json
fenpod automate                  # live step dashboard
fenpod image download-recommended --dry-run   # JSON stdout + stderr summary
fenpod create-vm --interactive   # 5-step wizard with tables
fenpod list-vms                  # names + power state
fenpod destroy-vm                # interactive VM picker + confirm
fenpod destroy-vm my-vm -y       # destroy by name (skip confirm)
```

## Implementation

- Go host (current): command dispatch and help in `packages/fenpod/cmd/fenpod/`; live dashboard / step tables in `packages/fenpod/internal/tui/`.
- The former Python helpers (`fenpod_orchestrator/tui.py`, `cli_output.py`, `cli/help_render.py`) were removed with the Python host on 2026-11-17.

When adding a new command: default human output to **text**, add **`--format json`** (or document stdout-only JSON), and keep machine-readable paths/ids on stdout (human chatter on stderr).
