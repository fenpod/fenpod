# Dual host: Gitea (canonical) + GitHub (public mirror + PRs)

This page describes an optional maintainer setup: a self-hosted **Gitea** forge as the canonical remote (its [Gitea Actions](https://docs.gitea.com/usage/actions/overview) + [`act_runner`](https://docs.gitea.com/usage/actions/act-runner) run the same workflow YAML), with **GitHub** (`fenpod/fenpod`) as the public repository for discovery, the curl installer, Homebrew `head`, docs links and **external pull requests**.

Fill in once:

| Placeholder | Meaning | Current |
|-------------|---------|---------|
| `GITEA_URL` | Gitea base URL | `https://gitea.example.internal` |
| `GITEA_OWNER/REPO` | Gitea path for this repo | *(create on first push — e.g. `fenpod/fenpod`)* |
| `GITHUB` | Public mirror | `https://github.com/fenpod/fenpod` |

## Roles

| Host | Role |
|------|------|
| **Gitea** | Canonical remote (`origin`). Push branches/tags here. Run **the same** `.github/workflows/*.yml` via Gitea Actions + `act_runner`. |
| **GitHub** | Public **mirror** of `main` + release tags. Accept **PRs**. Prefer **no paid Actions** (disable workflows or keep them opt-in). |

Do **not** treat GitHub `main` as writable by humans in normal flow. Land changes on Gitea, then mirror to GitHub.

## Why Gitea (vs paid GitHub Actions)

- Workflow YAML under `.github/workflows/` is largely reusable.
- Register one or more **`act_runner`** instances on the LAN (labels must match `runs-on:` in the workflows, e.g. `ubuntu-latest`).
- Enable Actions in Gitea (`app.ini` / admin), then enable Actions per repository.
- Expect small gaps vs GitHub (some actions marketplace features, `GITHUB_*` env nuances, Windows runners if you need them). Prefer official `actions/checkout` / `actions/setup-go` versions that `act_runner` can pull, or pin to known-good tags.

Smoke after runners are up: push a branch to Gitea and confirm `ci.yml` / `fenpod-host` jobs start on the runner, not on github.com.

## One-time setup

### 1. Remotes (developer machines)

```bash
# Create an empty repo in the Gitea UI first (no README), then:
git remote rename origin github
git remote add origin https://gitea.example.internal/GITEA_OWNER/fenpod.git
# or SSH once configured: git@gitea.example.internal:GITEA_OWNER/fenpod.git
git push -u origin main
git push origin --tags
```

Day-to-day: `git push origin HEAD`. Mirror job (or a manual push) updates `github`.

### 2. Gitea → GitHub mirror

Keep GitHub `main` and tags equal to Gitea (fast-forward only):

```bash
# From a checkout whose origin is Gitea, after landing on main:
git fetch origin
git push github refs/heads/main:refs/heads/main
git push github --tags
```

Automate with a Gitea Action / cron on the LAN, or a local launchd/systemd timer. Prefer a deploy key on GitHub with **contents: write**, no Actions secrets needed beyond that.

If history diverges (someone merged on GitHub by mistake), **prefer Gitea** and reset the GitHub branch only after confirming no unique commits should be kept (`git push --force-with-lease github main` — ask before force-pushing).

### 3. Disable GitHub Actions spend

Repository → **Settings → Actions → General** → disable Actions, **or** leave workflows in-tree but unused so Gitea can still read the same YAML. Public mirror + Docs/Pages can stay; you do not need jobs to run on github.com.

Fallback if runners are down:

- `./scripts/host-contract.sh`
- `./scripts/go-host-smoke.sh`
- `go test ./...` under `packages/fenpod`
- Live: `project up --from-scratch` / `scripts/e2e-qemu-local.sh`

### 4. Public URLs that may stay on GitHub

These can keep pointing at the mirror as long as `main` is synced:

| Surface | Today |
|---------|--------|
| Curl installer | `raw.githubusercontent.com/fenpod/fenpod/main/install.sh` |
| Override | `FENPOD_INSTALL_SCRIPT_URL` → Gitea raw if preferred |
| Homebrew | `packaging/homebrew/fenpod-go.rb` `head` URL |
| Docs site | `fenpod.com` |

Internal clones should use Gitea. Public one-liners may keep using GitHub raw for reachability.

## Accepting GitHub pull requests

Goal: contributors open PRs on GitHub; **merge lands on Gitea first**, then the mirror updates GitHub (PR branch / `main` catch up).

### Recommended flow (do not click “Merge” on GitHub)

```bash
# Fetch the PR without adding a remote forever
git fetch github pull/N/head:pr-N
git checkout main
git pull origin main
git merge --no-ff pr-N   # or rebase + merge, per taste
# let Gitea Actions (or local scripts) go green
git push origin main
git push github main     # mirror; closes or marks PR mergeable/outdated
```

Then close the GitHub PR with a note: *Merged via Gitea as \<sha\>; mirrored to GitHub.*

### If someone already merged on GitHub

```bash
git fetch github main
git checkout main
git pull origin main
git merge github/main    # bring unique commits onto Gitea
git push origin main
git push github main     # re-align
```

Avoid two people merging the same change on both hosts.

### Branch protection (optional)

| Host | Suggestion |
|------|------------|
| Gitea | Protect `main`; require review / Gitea Actions status if runners are reliable. |
| GitHub | Allow PRs; **do not** require GitHub Actions status checks. Optional: require a human review. Restrict who can push to `main` (mirror bot + maintainers only). |

## CONTRIBUTING blurb (add when ready)

> Canonical development is on our Gitea forge (CI via Gitea Actions). GitHub is a public mirror: issues and pull requests are welcome. Maintainers land accepted GitHub PRs on Gitea and sync `main` back — please do not expect GitHub-hosted Actions to run.

## Cutover checklist

- [ ] Install Gitea; enable Actions; register `act_runner` with labels matching `runs-on`
- [ ] Create empty (or imported) repo on Gitea; push `main` + tags
- [ ] Point developer `origin` at Gitea; keep `github` remote
- [ ] Confirm `.github/workflows/ci.yml` (and friends) run on Gitea runners
- [ ] Automate or document Gitea → GitHub `main` + tags sync
- [ ] Disable GitHub Actions (or accept unpaid failure)
- [ ] Restrict GitHub `main` pushes to mirror + maintainers
- [ ] README / onboarding: “develop on Gitea; PRs OK on GitHub”
- [ ] Decide whether curl/`install.sh` stays on GitHub raw (recommended until Gitea is public/reachable)
- [ ] Update [RELEASING.md](../RELEASING.md): tags cut on Gitea, then mirrored; GitHub Releases optional for public binaries
- [ ] Later: Homebrew / Pages / catalog URLs if the public face moves off GitHub

## Out of scope (for now)

- Rewriting every `github.com/sergehuber/...` doc link
- Moving GitHub Pages or the signed public catalog
- Dual CI green on both hosts (Gitea is enough)

Related: [GITHUB_REPOSITORY.md](GITHUB_REPOSITORY.md) (legacy GitHub branding ops), [RELEASING.md](../RELEASING.md), [BRANDING.md](BRANDING.md).
