# Code generation: design record and test evidence

Status: DRAFT baseline for future discussion. This record captures what was
designed, built, and tested in the generation spike, and the open judgment
calls. It is not the normative spec — `target-architecture.md` remains
normative for v2. Where they interlock: generation scope (§1 here ↔ §9, §6.3
there), hypothesis H5 (§8 here ↔ §12.5 there), the custom-generator question
(§10 here ↔ deferred, needs its own framing).

The spike lives in `spike/infrapigen/` (self-contained Go module, outside the
repo workspace). It is throwaway proof-of-mechanism, not the v2 tree.

---

## 1. Scope of generation

Two artifacts are generated from a pinned, curated OpenAPI document; the rest
is hand-written:

| Artifact | Generated? | Producer |
|---|---|---|
| Payload types (`types_gen.go`) | proposed, per family, only where a well-designed pinned document exists | oapi-codegen v2.9.0, models only |
| Endpoint definitions (`endpoints_gen.go`) | proposed, same condition; not in the normative scope | `cmd/apigen` (custom emitter) |
| The client (one struct per backend) | no | hand-written |
| The error taxonomy / error table | no | hand-written |
| Context-dependent validation rules (`rules.go`) | no | hand-written |
| `convert.go` (wire ↔ domain model) | no | hand-written |

**The two-track axis is the API family, never the individual operation.** A
family either has a pinned, curated document that passes the quality bar and
is generated, or — whatever the reason — its payloads and endpoint definitions
stay hand-written. Within one family there is no mixing per operation.

Backend priority is per operation and per required field — Cerberus > InfrAPI
> VMware — with a fixed reference document per tier, cited by every endpoint
(`target-architecture.md` §4). Families carry that source:

| Family | Reference document | Track |
|---|---|---|
| cerberus native (`iaas/v1`, flex) | `https://api1.cloudavenue.orange-business.com/documentation/v1/openapi.json` — customer-reachable operations currently limited (vDC flex and a few others) | generation proposed (H5) |
| infrapi (`infrapicustomerproxy`) | `https://swagger.cloudavenue.orange-business.com/` — historical service served through the Cerberus proxy, i.e. a Cerberus microservice; its swagger is its contract | generation proposed (H5) |
| vcd cloudapi | `https://developer.broadcom.com/xapis/vmware-cloud-director-openapi/39.1/` — preferred VMware surface | hand-written; generation proposal only, no pinned copy yet |
| vcd legacy | `https://developer.broadcom.com/xapis/vmware-cloud-director-api/39.1/doc/landing-user_operations.html` — used only when CloudAPI cannot serve the operation; the spec states which of the two and why | hand-written (payload XML schemas documented by prose, not machine-readable) |
| misc (OSE, NetBackup, IHM) | no proper document | hand-written |

The value of generation is concentrated in the **types and the endpoint
definitions bound to them**, not in saving the ~10-line typed values the
definitions occupy. Where a well-designed pinned document exists it is the
single source of the operation's method, path, name, and request/response type
pair; that fact is the whole anti-drift argument (§7). `target-architecture.md`
§9 keeps the normative scope of generation to payload types and states both
rows as a proposal conditional on document quality (H5, §12.5 there); the
endpoint-definitions track exists only in this record until its own framing.

---

## 2. Repository layout

One generated sub-package **per document**, not per backend. Two OpenAPI
documents emitted into one Go package collide on any shared schema name — both
Cerberus documents define `Action`, `ApiError`, and job schemas.

    api/<resource>/              # the hand-written resource client (root package)
    internal/backends/cerberus/
      <backend>/                 # the hand-written Cerberus client
        infrapi/                 # classic vocabulary: types_gen.go + endpoints_gen.go
        iaas/                    # flex vocabulary: types_gen.go (+ tmf companion)
    internal/transport/          # transport.Op descriptor, Do
    internal/apitest/           # the §10 test seam

Endpoint groups are vocabulary-naming units, never client units. The generated
sub-packages feed one hand-written client.

---

## 3. Toolchain

**oapi-codegen v2.9.0 — payload types only.** Config keys that mattered:
- `include-operation-ids` (v2.9): scope generation to the operations the SDK
  uses. Unscoped, the classic document yields 86 types / 326 KB; scoped, 32
  types / 18 KB for the five vDC operations.
- `output:` resolves relative to the **current working directory**, not the
  config file — a `go:generate` placed beside the config silently writes to the
  wrong path.
- `output-options.overlay`: apply an OpenAPI Overlay to the document at
  generation time (§4).
- The full-client generator is **rejected**: it re-implements the transport
  (no otelhttp, no retry, no job waiting), names operations after the spec
  (`nGPApiForCustomerCerberusCloudAvenue`, `CREATEVDC`), and pulls in
  auth/federation. Models are the only generation mode used.

**`cmd/apigen` — endpoint definitions only (370 lines, `gopkg.in/yaml.v3`).**
It reads the document *as written* on purpose: endpoint definitions must name
the component schemas the document itself associates with each operation, so
unresolved `$ref`s are the input. A resolver such as kin-openapi erases exactly
the component names this emitter must preserve — which is why kin-openapi,
pleasant everywhere else, is wrong here. oapi-codegen is **not** used for
definitions because its `user-templates` injection point is documented
unstable ("input contexts always drifting"); oapi-codegen does models, apigen
does definitions, both emit into the same package.

`apigen` treats every rule violation as a curation-contract failure and **aborts
loudly rather than emit**:

    rule 1  a manifest operation id must exist in the document
    rule 2  a manifest res_code must exist for that operation
    rule 3  request and success schemas must be component $refs, or arrays of
            one, and the referenced schema must exist
    rule 4  path placeholders {x} must match declared in:path parameters

**`transport.Op[Req, Res any]` — the typed descriptor (generics internal-only).**
Both tracks produce values of this one type; origin is invisible above the
backend package. No registry, no `init()` — definitions are package-level values
passed directly to `Do`.

    type Op[Req, Res any] struct {
        Op     string // closed set: "cerberus/infrapi:CreateOrgVdc"
        Method string
        Path   string // template; placeholders filled per call by name
        Docs   string // full documentation URL
    }

Documentation links are hoisted to family level (`docsBase` const per package);
the generated track derives the link from spec + operation id, the manual track
carries a mandatory per-endpoint `Docs`.

---

## 4. Curation model

A pinned document is never edited in place. All edits live in a declarative
Overlay (`spec/*.overlay.yaml`), replayed on every upstream bump without merge
conflicts, journal-logged in `spec/curation.md`. The pinned copy is recorded
with its sha256 so a document change is visible as a diff in the journal.

Defect taxonomy:

| Class | Nature | Response |
|---|---|---|
| 1 — metadata | missing operationIds, package name, renames | metadata-only edits (overlay). The manifest is the operation selector |
| 2 — semantic | document contradicts the live API | overlay for what blocks compilation; a stated `convert.go`/`rules.go` rule when it is upstream intent; reported upstream |
| 3 — absence | no reliable document | hand-written track |

Corollary: generated code is a **quality mirror of the document**. Generation
degrades gracefully (defects surface as curation entries); hand-writing would
re-implement the document's lies silently. Therefore generation runs against the
*pinned curated copy*, shapes frozen, edits journal-logged.

Findings actually produced by the two documents exercised:

Classic (`NGP…Cerberus…yml`, sha256 `623f80eb…`):
- All five vDC operations carry an `operationId`; every req/success schema is a
  named component → zero metadata curation needed for them.
- `cpuAllocated`/`memoryAllocated`/`vcpuInMhz2` are `float` in the document;
  CloudAvenue sells integer capacities → `convert.go` narrows with a stated
  rounding rule.
- The job id of a mutating call is carried by response **header**
  `X-Automation-Job-Id` as well as the `jobcreated` body.
- Creation answers `201 Created`, not `202`.
- `vdcStorageProfiles`: upstream rejects `null`; an empty list must be sent.

Flex (`iaas-v1.json`, sha256 `3ee4962c…`, OpenAPI 3.1, FastAPI-generated):
- No `operationId` at all → added by overlay (metadata). Side effect: generated
  `Params`/`JSONRequestBody` aliases get named from the curated id; payload
  component types are byte-identical either way.
- **List responses contradict themselves.** `GET /iaas/v1/vdc` and
  `GET /data/v2/tasks` 200 schema carries `$ref: *PaginatedResponse*` **and**
  `type: array` siblings; 3.1 merges them into an impossible intersection
  (`can not merge incompatible types: [array], [object]`). Overlay keeps the
  array, drops the `$ref` (counts travel in `X-Result-Count`/`X-Total-Count`
  headers). **Pending live verification** before H5 is frozen.
- Two error envelopes coexist: the Orange API gateway `ErrorResponse`
  `{code:int, message, description?}` on 4xx/5xx and FastAPI `HTTPValidationError`
  on 422. Gateway codes conflate categories (403/code 53 and 429/code 53 are
  rate-limit; 401/code 42 is expired credentials), so the error table must key
  on **(status, gateway code)**, not status alone — otherwise a rate-limit 403
  becomes a non-retryable "not authorized".

---

## 5. The TMF problem

The flex family models a VDC as a **TMF638 Service Inventory profile**: a
`Service` is `{name, id, @type, @baseType, serviceCharacteristic[], place[]}`.
Capacity, availability class, service class, and storage are not typed fields —
they are entries in an EAV bag `serviceCharacteristic: [{name, value}]`.

This is a wire fact, not an outillage artifact. It holds even for a perfectly
curated document, so it cannot be generated away. Consequences:

- The domain model the SDK exposes (flat, typed: `vdc.VDC{CPU, Memory, …}`) does
  not exist in any document and can never be generated. Translating EAV ↔ flat
  is the SDK's value, hand-written, permanent.
- Semantic rules (occurrence counts, allowed characteristic per operation) live
  in prose `description` strings, not JSON Schema. `rules.go` encodes the matrix
  (create: DISPONIBILITY_CLASS + SERVICE_CLASS required; update: only V_CPU,
  MEMORY, STORAGES accepted), citing the prose per rule.

### The union trap, and its resolution

`serviceCharacteristic` items are an `anyOf` over five variants, two of which —
DISPONIBILITY_CLASS and SERVICE_CLASS — share the shape `{name, value: string}`.
oapi-codegen's generated union stores a `json.RawMessage` and decodes by
**shape scoring** (`func (t *Item) UnmarshalJSON` scores each variant). Two
structurally identical variants are indistinguishable by shape, so
`{"name":"SERVICE_CLASS","value":"HPC"}` can be silently misdecoded into the
DISPONIBILITY_CLASS variant. This is the same class as v1's silently-lost fields.

Resolution — the characteristic bag is kept **opaque at the wire level**:

    // tmf/tmf.go — hand-written envelope
    type Characteristic struct {
        Name  string          `json:"name"`
        Value json.RawMessage `json:"value"`
    }

An overlay action sets `x-go-type: tmf.Characteristic` + `x-go-type-import` on
each bag's array `items`, so the generated field is `[]tmf.Characteristic` — the
wire's own array shape, no union. This **resolves** rather than mitigates two
traps at once:
- No shape-scored union to misdecode; the envelope has no variants, dispatch by
  `name` is trivially correct at the client layer.
- `json.RawMessage` preserves unknown characteristic names and unseen shapes with
  no data loss — read-modify-write cannot drop a characteristic the SDK does not
  know. (`encoding/json` re-compacts whitespace on marshal: canonicalisation,
  not loss.)

Before the opaque-envelope change the flex package generated 105 types / 2318
lines of union machinery; after, 73 types / 1391 lines.

The generated union is still used **where it is safe**: nullable `anyOf:[X,null]`
becomes `*T`; `DataV2WorkflowStatus` (`Completed{status,data}` |
`Failure{status,error}` | `Only{status}`) keeps its generated union because its
variants are shape-distinguishable. The rule is per-field, evidence-based: **keep
the generated union when its shape is decodable unambiguously; use an opaque
envelope when two variants are indistinguishable** — never a global policy
against polymorphism. Watch-item: `WorkflowStatus` is less ambiguous but not
zero (an `Only`-shaped body matches all three; the true discriminator is the
`status` enum value) — a smaller instance of the same class, added to the H5 live
check.

---

## 6. Naming noise is accepted, contained

FastAPI generates anonymous inline schemas, giving path-derived names like
`IaasV1ReadVdcFlexTmfServiceServiceCharacteristic2ValueUnit`; the titles
(`DISPONIBILITY_CLASS`) are not used by oapi-codegen for type names. This is
class-1 noise, contained: `convert.go` is the translation boundary, internal
lint excludes `*_gen.go`, and nobody is meant to *enjoy* reading the envelope.
"Nice" is the wrong target for generated code; the target is faithful,
reviewed-by-nobody, referenced-by-nothing-outside-convert. "Nice" lives in the
hand-written domain model, which was always going to be hand-written.

---

## 7. Anti-drift: compilation is the proof

The document is the single source of truth; it must produce the single existence
of the definition. Method, path, operation name, and the request/response type
pair are never re-duplicated by hand from the spec into Go — re-duplicating them
is exactly the v1 disease (registry and YAML never talking).

The anti-drift guarantee is compilation: `endpoints_gen.go` references the model
types oapi-codegen generates in the same package. A schema rename in the curated
document → regeneration → the two files no longer agree → `go build` is red. No
human vigilance is required; the build is the check. This mechanism fired for
real during the spike (a first filter iteration broke the build because operation
scoping changed the type set), which is the signal we wanted.

---

## 8. Test suite and evidence

Two layers.

**`spike/infrapigen/run_test.sh`** — the classic lane, replayable end to end from
the pinned YAML to `go test`:

    PASS: generation
    PASS: compile (definitions bind generated models)
    ok  	spike/infrapigen/infrapi	0.007s
    PASS: shape test
    PASS: deterministic regeneration
    PASS: loud regeneration (missing response code aborts)
    PASS: compile guard (schema rename breaks build)
    ALL PASS

The three load-bearing guarantees are demonstrated, not asserted:
- **Determinism** — double regeneration of both files, empty diff.
- **Loud regeneration** — a manifest naming `res_code: "418"` (absent from the
  document) aborts and emits nothing.
- **Compile guard** — models and definitions regenerated from *different*
  documents break `go build` rather than drift silently.

Plus `infrapi/endpoints_shape_test.go`: compile-time assignment of each `Op` to
its expected `transport.Op[Req,Res]`, and a table-driven family sweep (op name
carries the family prefix, `docsBase` set, method/path match the document).

**`iaas/tmf_test.go`** — the flex TMF scenario: a Read body with two known
characteristics plus one the SDK has never seen; unmarshal, re-marshal,
re-unmarshal; assert the unknown value survives semantically (`reflect.DeepEqual`)
and every characteristic stays dispatchable by `name`. `PASS`.

Live calls were **not** run. The two pending H5 checks require a live org:
confirm a 200 list body starts with `[`, and confirm `WorkflowStatus` decode
behaviour. Until then those overlay actions and the error-table keying are
provisional.

---

## 9. Open items

1. **H5 live verification** for flex: list-body shape, `WorkflowStatus` decode.
2. **PATCH merge semantics** on `serviceCharacteristic` (merge-by-`name` vs
   whole-array replacement) — undocumented; decides whether Update must
   read-merge-write itself. Live check required.
3. **Scoping flex generation** by manifest (the flex document also carries
   auth/objectstorage/party; auth is the SDK's own plane, never routed through a
   resource backend).
4. **`rules.go` conditional validation** for the flex characteristic matrix, and
   the (status, gateway code) error table.

---

## 10. HELD — custom TMF-aware generator

**Status: on hold.** Deferred not because infeasible but because it is a lot of
tooling to maintain and deserves its own framing. This section records the full
reasoning so the future discussion starts from evidence, not from scratch.

The word "parser" is a misnomer. Parsing is already solved twice (apigen parses
shallow and deliberately keeps `$ref`s unresolved; oapi-codegen parses deeply).
The pain is a **codegen decision about TMF polymorphism** — oapi-codegen decodes
`anyOf` by shape scoring and cannot know the discriminator. The thing one would
write is an **emitter**, not a parser; naming it correctly changes the cost.

Two things a custom generator could be:

- **(A) A general OpenAPI→Go type generator** replacing oapi-codegen. *Rejected.*
  It re-implements the boring-but-correct 80% (JSON tags, `*T`/`omitempty`,
  enums, integer formats — the `float32`/integer case above, `$ref` resolution,
  3.1 edge cases). A hand-rolled emitter that is wrong about marshalling is
  precisely the "silently wrong decode" class this design is trying to kill. It
  buys nothing over the status quo except control of internal names already
  neutralised.

- **(B) A discriminator-tagged TMF emitter.** Extend apigen to emit, for bags the
  manifest addresses, a tagged Go sum type (sealed interface, `name`-keyed
  variants) instead of leaving oapi to guess. Bounded, manifest-addressed,
  behind the same compile-as-proof. Nicer Go at the call site
  (`switch c := ch.Value.(type)`), no client-layer manual `RawMessage` decode.

The hard constraint that decides it: **the discriminator and occurrence matrix
are not in the document.** So whichever tool produces correct TMF types, that
knowledge is human-curated and must live somewhere auditable. The forbidden path
is baking "if a schema looks like a TMF characteristic bag, then…" heuristics
into generator code — that is the shadow-spec disease re-imported. **If (B) is
built, the generator contains zero TMF domain knowledge; all of it comes from a
declarative `discriminator:` block in the manifest.**

Independent corroboration found in the ecosystem: `tmf-spec-parser` (TMF DevKit,
Python, alpha) extracts metadata from the *canonical* TMForum specs (our flex doc
is a TMF638 profile; TMF638 is among its 16 supported APIs). It generates no Go
and does not touch unions — different layer. Its design, however, states that
lifecycle **transitions stay curated** because "the specs list valid state values
but do not encode which transitions are permitted; that information lives in the
CTK documents." That is this document's class-2 finding and this project's
overlay+`rules.go` architecture, discovered independently — evidence *for* the
declarative-curation stance and *against* a magic TMF generator. Its one possible
use here is curation cross-check (diff CloudAvenue's FastAPI profile against the
authoritative TMF638), not generation.

**Trigger to revisit (B):** when `convert.go` actually exists and manual
`RawMessage` dispatch is demonstrated error-prone or duplicated across families.
At that point extend apigen with a manifest-driven `discriminator:` block — not a
parser rewrite, not a general type generator. Keep oapi-codegen for the boring
schemas. Until the trigger fires, the opaque envelope in §5 is sufficient and is
already proven.

---

## 11. Reproducing

    cd spike/infrapigen
    ./run_test.sh                 # classic lane (7 checks)
    GOWORK=off go test ./iaas     # flex TMF round-trip

The spike module is self-contained (`module spike/infrapigen`, `GOWORK=off`) and
touches nothing in the v1 tree or the v2 target. It is disposable evidence, not
a starting point for the v2 tree.
