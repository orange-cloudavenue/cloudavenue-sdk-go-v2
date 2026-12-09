# Resource client composition — comparative study

Status: decision recorded; §3, §5.1, §8, §9, §10 of `target-architecture.md` amended accordingly (2026-12-09).
Question: how does a caller obtain a resource-domain client — accessors on a root facade (`client.VDC().Read`), or constructors taking the
root (`vdc.NewClient(root).Read`)?

## 1. Framing

Two candidate shapes were on the table:

- **A — root facade.** One root package holds `NewClient`, `Close` and one accessor per resource (`VDC() *vdc.Client`). Domain clients are
  built inside the root from an exported `Deps` struct whose fields are internal types.
- **B — domain root, per-domain constructors.** The root lives in its own package (`cav/`): configuration, authentication, session,
  backend clients, lifecycle. Each `api/<resource>/v<n>` package exposes `NewClient(*cav.Client)` and owns its whole contract.

One constraint decided early and applied to both: **no import cycle.** A package that must build or name `*vdc.Client` has to import
`api/vdc`; `api/vdc` therefore cannot import it back. In A the root is that package; in B the root is a leaf no domain package needs to be
imported by — `api/vdc` imports `client/`, one arrow, legal. The shapes are not syntax variants of each other: A puts resource knowledge in
the root, B keeps it in the domain.

## 2. Industry precedents

All verified 2026-12-09 against the repository default branch at that date. Line anchors are permalinks pinned to the verified commit, so they do not drift.

| Project | Shape | Evidence |
|---|---|---|
| [gophercloud](https://github.com/gophercloud/gophercloud) (OpenStack) | **B** | [`openstack/client.go:218`](https://github.com/gophercloud/gophercloud/blob/68c9b5af8872575d52a5de9017fbe6de47657fe2/openstack/client.go#L218) `NewComputeV2(ctx, client *gophercloud.ProviderClient, eo)`; package doc: "ProviderClient holds the authentication token and can be used to build a ServiceClient… One single Provider client can be used to build as many Service clients as needed" |
| [scaleway-sdk-go](https://github.com/scaleway/scaleway-sdk-go) | **B** | [`api/instance/v1/instance_sdk.go:4408`](https://github.com/scaleway/scaleway-sdk-go/blob/f2822eafdfc13884b46e5b4a70f9c6beb4f63716/api/instance/v1/instance_sdk.go#L4408) `NewAPI(client *scw.Client) *API` — one constructor per domain package over the shared root |
| [oci-go-sdk](https://github.com/oracle/oci-go-sdk) | B′ | [`core/core_compute_client.go:37`](https://github.com/oracle/oci-go-sdk/blob/c6ee1d1cc305dc588ae90deb682544257a458fe5/core/core_compute_client.go#L37) `NewComputeClientWithConfigurationProvider(common.ConfigurationProvider)` — per-service clients from a shared **leaf** config (no session, no `Close` to own) |
| [AWS SDK Go v2](https://github.com/aws/aws-sdk-go-v2) | B′ | `config.New` shared config, then independent `service.NewFromConfig(cfg)` per service — same leaf-config variant |
| [vault-client-go](https://github.com/hashicorp/vault-client-go) (official) | **A** | [`client.go:43,134`](https://github.com/hashicorp/vault-client-go/blob/a0f17ccb92501f7b7ad1bf5188b404383f08a45f/client.go#L43) — one root `Client` owning grouped sub-APIs (`c.Secrets`), constructed inside `New` |
| [digitalocean/godo](https://github.com/digitalocean/godo) | A | [`godo.go:70,336`](https://github.com/digitalocean/godo/blob/babe2c8d5bb4e3eda3044b46a1c3ae522dd66cfb/godo.go#L70) — one root with service fields wired in `New` (`c.Droplets = &DropletServiceOp{client: c}`) |
| [linodego](https://github.com/linode/linodego) | flat | all operations are methods of one `Client` — no domain clients at all |

Reading: both camps are real and mainstream. The cloud SDKs whose shared object is a **session with credentials** (gophercloud — the closest
analogue to CloudAvenue: multi-service cloud, token, service catalog) chose B; the flat-config clouds (OCI, AWS) prove only that a
stateless shared object can be passed to constructors, which is the weaker form; HashiCorp and godo chose A. The B′ cases also show why the
facade exists at all: when the shared object has no lifecycle, per-service constructors need no root at all. Our shared object owns tokens,
a session cache and a `Close` — the choice is between hiding it behind a facade (A) or passing it to constructors (B).

## 3. Comparison

| Axis | A — facade `client.VDC()` | B — `vdc.NewClient(root)` |
|---|---|---|
| Root's domain | config + lifecycle + **one symbol per resource, forever** | config + lifecycle + **one accessor per backend** — the set §4 closes |
| Adding a resource | edits the root package | touches `api/<resource>` only |
| God-object pressure | the root accumulates resource knowledge — contradicts §5.1's own rejection ("a single object grows into a god object") | on the root, bounded by the closed backend set; on domain clients, already guarded by §5.1 |
| Constructor contract | exported `Deps` + `New` that no external caller can populate or legitimately call; the doc carried it as "the one exception" and its stated justification was false (the root can call an unexported constructor) | `NewClient(*client.Client)` — honest public signature; `Deps` and its exception paragraph deleted |
| `internal/` boundary | exception (fields of internal type in a public struct) | relocated, not removed: the root's backend accessors return internal types — callable from module packages, unnameable outside. §3's compiler-enforced `internal/` guarantee is unchanged |
| What the provider holds | never names the root: `NewClient(...)` then `.VDC()` | one configured `*client.Client` passed to domain constructors; it never touches a backend or transport type |
| Lifecycle | domain client must not outlive `Close` | identical rule — not a differentiator, but B must document it (it did not) |
| Precedent fit | vault-client-go, godo | gophercloud, Scaleway — same problem class (session + multi-domain cloud) |

The decisive axes are rows 1-4: B aligns the root's knowledge with the set the architecture already declares closed, keeps `api/<resource>`
self-contained end to end, and replaces a prose exception with an import-graph rule. The only real cost is row 6: the provider now names the
root. §1 requirement 2 ("a provider that cannot observe which backend served a value") survives intact — the root exposes no backend, no
payload, no routing; what was relaxed is "sees no plumbing object at all" to "sees one configured entry point".

## 4. Decision

**B.** `cav/` holds the root (session, auth, backends, options, `Close`); each domain exposes `NewClient(*cav.Client)`; the root never
imports a domain package; a domain client must not outlive the root. Rejected, recorded here rather than only as a one-line Rejected in §8:
the facade variant (A), whose root grows per resource and needs the `Deps` exception, and the flat variant (linodego), already rejected by
§5.1.

Consequences applied to `target-architecture.md`: §3 (entry wording, dependency rule "without exception"), §5.1 (constructor, no `Deps`),
§8 (`cav.New`, accessors, lifecycle rule, rejected facade), §9 (layout: `cav/` root, `api/<resource>/v<n>`, `internal/`, `pkg/errs`), §10 (integration step).
