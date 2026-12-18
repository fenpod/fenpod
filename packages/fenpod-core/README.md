# fenpod-core

Shared protocol types for Fenpod host (`packages/fenpod`) and guest (`packages/fenpod-agent`).

## Wire versioning (`protocol`)

Single registry for host↔guest compatibility:

| Constant | Meaning |
|----------|---------|
| `protocol.HTTPAPI` | Agent REST major (`/v1/…`) |
| `protocol.Progress` / `Handoff` / `CatalogPlan` / `Transfer` / `TaskPolicy` | Document/event schema majors |
| `protocol.MinAgentVersion` | Lowest agent semver the host will automate |

The agent advertises `protocols` on `/v1/info` and `/v1/health`. The host calls `protocol.Check` (via `agent.Client.CheckGuestProtocols`) at guest-ready and before guest apply. Pre-registry agents (no `protocols` object) are accepted as the current set when their semver meets `MinAgentVersion`.

**Bump rules:** integer +1 on breaking wire changes; additive JSON fields keep the same int. Raise `MinAgentVersion` when the host requires an agent that speaks a newer set.

## Other exports

- catalog plan v1 (`catalog.Plan`, `catalog.ValidatePlan`)
- guest→host progress events (`progress.Event`, `progress.ParseEvent`)
- agent task allow-lists (`taskpolicy`)
- install handoff POSTs (`handoff.Event`)
- transfer integrity (`transfer` — SHA header, typed errors, retry policy)
- product edition (`edition` — `community` default; Pro register sets `pro`)

See [docs/architecture/editions.md](../../docs/architecture/editions.md).

