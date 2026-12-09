# CloudAvenue SDK Go v2 — Target Architecture

This document specifies the architecture of the SDK. It is normative and does not describe current code. Where code and this document
disagree, this document is the contract. The differences between the two are the subject of a separate gap analysis.

VDC is the first resource designed under these rules and is the worked example (§12). Adoption is per resource: nothing here invalidates a
resource that has not migrated, and no new resource is implemented outside these rules.

## 1. Goals

The SDK is the single location for CloudAvenue integration logic. The Terraform provider holds Terraform concerns only. Backend payloads,
transport and authentication never cross the SDK boundary in either direction.

1. One contract per resource (one exposed model, typed operations), independent of how many upstream APIs serve the resource.
2. A provider that cannot observe which backend served a value or accepted a write.
3. Per-resource migration: identify, specify, implement, integrate. No big-bang rewrite.
4. Operable by default: failures a caller can act on, bounded and safe retries, and telemetry emitted without per-resource work (§11).

## 2. Principles

Two constraints bind simultaneously: established architecture practice (layering, the dependency rule, contract-first models, separation of
concerns) and idiomatic Go. When they conflict, Go wins and the layering is re-expressed, not dropped. Every decision must pass the test
"does this work in Go?".

Forbidden: an interface per implementation, DI containers, service registries, abstract base types, getter/setter APIs, reflection-based
mapping, speculative generics.

- **Dependency rule.** Dependencies point inward: provider → SDK resource clients → backend clients. No arrow points outward (§3).
- **Concrete returns, consumer-side interfaces.** Constructors return concrete types. The caller declares small, capability-scoped interfaces,
  in the `io.Reader` style (§5.1).
- **Functional options** for construction. No DI framework, no global registry (§8).
- **Errors are values.** One typed error struct carrying a closed `Kind`, and `Kind` is itself an `error`: callers decide with `errors.Is(err, errs.KindNotFound)` and read detail with `errors.As`. Causes are wrapped with `%w`. No string-prefix discrimination (§7).
- **Data is fields.** Exported struct fields, no getter/setter pairs. Pointers only where absent and zero differ (§6.3).
- **Context discipline.** `context.Context` is the first parameter of every I/O-bound function and is never stored in a struct.
- **Naming.** One-word package names, no stutter: `vdc.New` returns `*vdc.Client`, and the method is `Read`, never `vdc.VDCService.GetVDC`. The one accepted stutter is a resource's model, `vdc.VDC`, because its name must stay visible at every use site. Every exported symbol has a doc comment.
- **Generics only against real duplication.** A generic abstraction without a second concrete consumer is banned.
- **Concurrency.** Job polling stays behind the client boundary, governed by `ctx`. No callback registries.
- **Resilience.** Retries live in one place, `internal/transport`, and apply to safe requests only (§11.1).
- **Observability by design.** The OpenTelemetry API only, a no-op until the application installs the SDK. One span per operation and low-cardinality metrics (§11.3).
- **Explicit conversion.** Hand-written per-resource conversion functions (§6.3).

**Vocabulary.** A term enters this document and the code only if it carries architectural weight and matches Go idiom. Domain concepts stay:
field of record, ownership, immutability, invariant. Java-flavoured type vocabulary is banned: `Service`, `Manager`, `Factory`, `Handler`,
`Dispatcher`, `Processor`. Hierarchy is carried by packages, not by type names: `cloudavenue.Client` → `vdc.Client` →
`internal/backends/cerberus.Client`.

## 3. Layers

Three layers. Each row is normative; a violation is a defect, not a style preference.

| Layer | May contain | Must not contain |
|---|---|---|
| **Provider** | Terraform schemas, plan modifiers, mapping between state and the exposed model, provider configuration | Business rules; backend payloads or clients; error branching on backend shapes; routing decisions |
| **SDK** (this repository) | Exposed models; per-resource clients; read aggregation; write dispatch; validation; typed errors; backend clients; authentication, session and job handling; retry; telemetry | Terraform or framework types; knowledge of the provider schema; backend payload types in public signatures |
| **Backends** (VCD, Cerberus, …) | Their own resource semantics as defined upstream | Cross-backend orchestration, which belongs to the SDK. The SDK does not reinterpret per-backend semantics: it merges and routes |

The provider initializes once through the root package `cav` (§8) and builds one client per resource domain from it. The root is
visible as an entry point; its internals — backend clients, transport, session — never are. The provider never constructs a backend client
and never names a backend in code, schema or diagnostics. Backend failures are translated into the unified error model (§7) inside the SDK.

"Logic in the SDK" means exactly: cross-backend aggregation, routing, validation of user intent, and the exposed model.

**Colour convention (all diagrams).** Blue: provider and callers. Purple: SDK facade and orchestration. Green: backend clients and transport. Amber: exposed contract and model. Gray: error taxonomy. Orange: upstream systems. Red dashed: a refused write.

**System context.** The SDK is the only system the provider talks to. It holds one token per backend (per organisation for VCD).

```mermaid
%%{init: {"theme":"base","themeVariables":{"fontFamily":"Inter, Segoe UI, Arial, sans-serif","fontSize":"14px","lineColor":"#64748B","edgeLabelBackground":"#FFFFFF"},"flowchart":{"defaultRenderer":"elk","curve":"basis","nodeSpacing":40,"rankSpacing":70,"padding":14}}}%%
flowchart LR
    op(["<b>Platform engineer</b><br/>Writes Terraform configuration"])
    tf["<b>Terraform provider</b><br/>Terraform schemas and state mapping only"]
    sdk["<b>CloudAvenue SDK (Go)</b><br/>All integration logic: aggregation, routing, validation, typed errors"]

    subgraph UP["Upstream systems"]
        cerb["<b>Cerberus</b><br/>Security layer: authentication gateway and front of the CloudAvenue microservices, in front of VCD"]
        vcd["<b>VMware Cloud Director</b><br/>Tenant virtualisation API"]
    end

    op -- "terraform apply" --> tf
    tf -- "Calls resource clients<br/><i>Go, exposed models</i>" --> sdk
    sdk -- "Reads and writes VDC<br/><i>HTTPS, one token</i>" --> cerb
    cerb -- "Wraps" --> vcd
    sdk -. "Direct calls for what Cerberus does not expose: lists VDCs, reads counters and metadata<br/><i>HTTPS, one token per organisation</i>" .-> vcd

    classDef actor fill:#E0F2FE,stroke:#0369A1,color:#0C4A6E,stroke-width:1.5px;
    classDef control fill:#F5F3FF,stroke:#7C3AED,color:#4C1D95,stroke-width:2px;
    classDef upstream fill:#FFEDD5,stroke:#EA580C,color:#7C2D12,stroke-width:1.5px;
    classDef zoneUp fill:#FFF7ED,stroke:#FDBA74,color:#9A3412,stroke-dasharray:5 4;

    class op,tf actor;
    class sdk control;
    class cerb,vcd upstream;
    class UP zoneUp;
```

**Components.** The public surface is `Client`, the resource packages (each holds its client, its model and its parameters) and `errs`. Backend clients, `transport` and `telemetry` are internal.

```mermaid
%%{init: {"theme":"base","themeVariables":{"fontFamily":"Inter, Segoe UI, Arial, sans-serif","fontSize":"14px","lineColor":"#64748B","edgeLabelBackground":"#FFFFFF"},"flowchart":{"defaultRenderer":"elk","curve":"basis","nodeSpacing":40,"rankSpacing":70,"padding":14}}}%%
flowchart TB
    prov["<b>Terraform provider</b><br/><i>Go</i><br/>Declares its own consumer-side interfaces"]

    subgraph SDK["cloudavenue-sdk-go-v2"]
        root["<b>Client</b> <i>(root package)</i><br/>Owns every backend client and the session lifecycle.<br/>Builds resource clients on demand"]
        subgraph VDCPKG["package v1 (api/vdc/v1)"]
            vdc["<b>vdc.Client</b><br/>Facade: read aggregation, write routing,<br/>rules.go, convert.go, ownership.go"]
            model["<b>vdc.VDC</b>, <b>vdc.Ref</b>, parameters<br/>The exposed model: the public contract"]
        end

        errs["<b>errs</b> <i>(public)</i><br/>Error, seven Kinds, New, Wrap, Retryable"]

        subgraph INT["Internal"]
            cerberus["<b>cerberus.Client</b><br/><i>internal/backends/cerberus</i><br/>Endpoint groups: infrapicustomerproxy, iaas.<br/>Payloads and error table"]
            vcdc["<b>vcd.Client</b><br/><i>internal/backends/vcd</i><br/>Organisation VDC query.<br/>Payloads and error table"]
            tel["<b>telemetry</b><br/><i>internal/telemetry</i><br/>Spans and metrics through the OpenTelemetry API, no-op by default"]
            tr["<b>transport</b><br/><i>internal/transport</i><br/>HTTP, authentication providers,<br/>session cache, job polling, retry"]
        end
    end

    otel["<b>OpenTelemetry SDK</b><br/>Installed by the application"]

    subgraph UP["Upstream systems"]
        cerb["<b>Cerberus</b>"]
        vcdx["<b>VMware Cloud Director</b>"]
    end

    prov -- "NewClient, Close" --> root
    prov -- "Read, Create, Update, Delete<br/><i>on vdc.Client, built from the root</i>" --> vdc
    root -- "Builds" --> vdc
    root -. "Constructs" .-> cerberus
    root -. "Constructs" .-> vcdc
    root -. "Builds first" .-> tr
    vdc -- "Group calls" --> cerberus
    vdc -- "Record query" --> vcdc
    vdc -- "Returns" --> model
    vdc -- "Wraps" --> errs
    cerberus -- "Builds typed errors" --> errs
    vcdc -- "Builds typed errors" --> errs
    cerberus -- "Uses" --> tr
    vcdc -- "Uses" --> tr
    root -. "Builds" .-> tel
    tel -. "OpenTelemetry API" .-> otel
    tr -- "HTTPS" --> cerb
    tr -- "HTTPS" --> vcdx
    cerb -- "Wraps" --> vcdx

    classDef actor fill:#E0F2FE,stroke:#0369A1,color:#0C4A6E,stroke-width:1.5px;
    classDef control fill:#F5F3FF,stroke:#7C3AED,color:#4C1D95,stroke-width:1.5px;
    classDef runtime fill:#DCFCE7,stroke:#16A34A,color:#14532D,stroke-width:1.5px;
    classDef contract fill:#FEF3C7,stroke:#D97706,color:#78350F,stroke-width:1.5px;
    classDef policy fill:#E5E7EB,stroke:#4B5563,color:#111827,stroke-width:1.5px;
    classDef upstream fill:#FFEDD5,stroke:#EA580C,color:#7C2D12,stroke-width:1.5px;
    classDef zoneSdk fill:#FAFAFF,stroke:#A78BFA,color:#4C1D95,stroke-dasharray:6 4;
    classDef zoneNeutral fill:#F8FAFC,stroke:#CBD5E1,color:#475569,stroke-dasharray:3 3;
    classDef zoneUp fill:#FFF7ED,stroke:#FDBA74,color:#9A3412,stroke-dasharray:5 4;

    class prov actor;
    class root,vdc control;
    class cerberus,vcdc,tr runtime;
    class model contract;
    class tel runtime;
    class otel actor;
    class errs policy;
    class cerb,vcdx upstream;
    class SDK zoneSdk;
    class VDCPKG,INT zoneNeutral;
    class UP zoneUp;
```

**Dependency rule.** Arrows point inward. `internal/` types never appear in a public signature, without exception. A domain package imports the root package `cav` and nothing else above the backends (§5.1, §8); the root never imports a domain package.

```mermaid
%%{init: {"theme":"base","themeVariables":{"fontFamily":"Inter, Segoe UI, Arial, sans-serif","fontSize":"14px","lineColor":"#64748B","edgeLabelBackground":"#FFFFFF"},"flowchart":{"defaultRenderer":"elk","curve":"basis","nodeSpacing":40,"rankSpacing":70,"padding":14}}}%%
flowchart TB
    subgraph P["Provider layer"]
        prov["Terraform resources"]
        iface["Consumer-side interfaces"]
    end
    subgraph S["SDK layer"]
        root["Client (root)"]
        res["Resource packages (api/*)"]
        be["Backend clients (internal/backends/*)"]
        tr["transport (internal)"]
        model["Exposed models (api/*, public)"]
        errs["errs (public)"]
    end
    subgraph B["Backends"]
        cer["Cerberus"]
        vcd["VCD"]
    end
    prov --> iface
    iface -. "satisfied by" .-> res
    prov --> root
    root --> res
    root --> be
    root --> tr
    res --> be
    res --> model
    res --> errs
    be --> errs
    be --> tr
    tr --> cer
    tr --> vcd
    cer -- "wraps" --> vcd
    be -. "never returns" .-x model

    classDef actor fill:#E0F2FE,stroke:#0369A1,color:#0C4A6E,stroke-width:1.5px;
    classDef control fill:#F5F3FF,stroke:#7C3AED,color:#4C1D95,stroke-width:1.5px;
    classDef runtime fill:#DCFCE7,stroke:#16A34A,color:#14532D,stroke-width:1.5px;
    classDef contract fill:#FEF3C7,stroke:#D97706,color:#78350F,stroke-width:1.5px;
    classDef policy fill:#E5E7EB,stroke:#4B5563,color:#111827,stroke-width:1.5px;
    classDef upstream fill:#FFEDD5,stroke:#EA580C,color:#7C2D12,stroke-width:1.5px;
    classDef zoneP fill:#F0F9FF,stroke:#7DD3FC,color:#075985,stroke-dasharray:5 4;
    classDef zoneS fill:#FAFAFF,stroke:#A78BFA,color:#4C1D95,stroke-dasharray:5 4;
    classDef zoneB fill:#FFF7ED,stroke:#FDBA74,color:#9A3412,stroke-dasharray:5 4;

    class prov,iface actor;
    class root,res control;
    class be,tr runtime;
    class model contract;
    class errs policy;
    class cer,vcd upstream;
    class P zoneP;
    class S zoneS;
    class B zoneB;
```

## 4. Backends

The set of backends is closed. Each backend is exactly one upstream, one client and one package under `internal/backends/` (§9).

| Backend | Upstream | Authentication (SDK-owned) |
|---|---|---|
| `VCD` | VMware Cloud Director | VCD token per organisation |
| `Cerberus` | Cerberus: the authentication gateway and the front of the CloudAvenue microservices | One Cerberus token |
| `OSE`, `NetBackup`, `IHM` | Auxiliary upstreams, outside the scope of VDC | Per upstream |

**Why two backends.** Cerberus is a security layer wrapped around VCD: what it serves ends up on VCD. It does not expose every VCD operation, so the SDK also calls VCD directly for what Cerberus lacks, and that need is permanent. The two are not independent peers. VCD holds the data, and Cerberus is the authenticated route to the part of it that CloudAvenue exposes. This is why aggregation and routing (§5) exist, and why the field-ownership table (§6.2) names, per field, the surface to read from and write through.

**Backend priority.** Routing is a per-operation, per-required-field decision, in this order:

| Tier | Contract source (the citation anchor of every endpoint and model) | Status |
|---|---|---|
| 1. Cerberus | `https://api1.cloudavenue.orange-business.com/documentation/v1/openapi.json` | Preferred: the native platform plane, applies the CloudAvenue rules. Customer-reachable operations are currently limited — vDC flex and a few others — so this tier misses often |
| 2. InfrAPI | `https://swagger.cloudavenue.orange-business.com/` | Historical CloudAvenue service, now served through the Cerberus proxy (`/infrapicustomerproxy`): a Cerberus microservice, so one token and one client, yet a distinct tier — its swagger, not the Cerberus one, is the contract of its operations. InfrAPI is the original customer-facing API and `iaas` is its successor; the migration was never completed and is not planned, so both stay live permanently, each serving the operations routed to it |
| 3. VMware | CloudAPI first: `https://developer.broadcom.com/xapis/vmware-cloud-director-openapi/39.1/`; legacy VCD API only when CloudAPI cannot serve the operation: `https://developer.broadcom.com/xapis/vmware-cloud-director-api/39.1/doc/landing-user_operations.html` | Last resort, for what the platform plane does not expose |

Every endpoint definition carries the URL of the document that defines it (the `Docs` field of `transport.Op`, §9). For VCD the spec records
which of the two references serves the operation and why: a CloudAPI route exists, or it does not. No endpoint is registered without its source.

**Naming.** Identifiers say `VCD`, never `VMware`. The backend is `Cerberus`, never `InfrAPI` — InfrAPI is served through the Cerberus gateway —
but `infrapi` names the endpoint group and its vocabulary package, because InfrAPI is a tier of the priority above and its contract source
differs from Cerberus-native operations.

**One client per backend, endpoint groups inside it.** Cerberus serves several microservices behind one gateway and one authentication domain.
Each microservice is an *endpoint group*, identified by its path prefix (`/infrapicustomerproxy/v2.0`, `/iaas/v1`, `/objectstorage/v1`, …).
There is one Cerberus client. An endpoint group is a property of an endpoint definition, never a client and never a second axis next to the
backend: a group axis would multiply backends and let an endpoint and its group disagree.

**Rationale.** Aggregation and dispatch (§5) are defined per backend. If backends are not enumerable and uniquely named, the field-ownership
table (§6.2) has no anchor, and merge and dispatch code cannot be audited. Sessions are per backend, so one name per backend must hold across
endpoint definitions, clients, errors and logs.

## 5. Resource client

### 5.1 Shape

One client per resource. It is a concrete exported type, built by a constructor, and is a facade over the backend clients. It is the only
component that knows which backends serve a resource and how.

- **Read: one contract, backends hidden.** `Read` has one signature and returns only the exposed model. The number of backends contributing is
  an implementation detail fixed by the field-ownership table (§6.2). At least one request is issued per backend that owns at least one field, and
  results merge only when the table assigns fields to more than one backend. Adding or removing a contributor changes neither the signature
  nor the model.
- **Write: dispatch.** `Create` routes to exactly one endpoint group, selected from an immutable creation-time attribute (§5.3). `Update` and
  `Delete` route to the group the resource was created through.

```go
// package v1 (api/vdc/v1): concrete type, constructor, one accepted stutter (the model).
import "github.com/orange-cloudavenue/cloudavenue-sdk-go-v2/cav"

type Client struct { // backend handles resolved once from the root (root accessors: §8)
    cerberus *cerberus.Client
    vcd      *vcdclient.Client // explicit import alias, §9
    tel      *telemetry.Handle // never nil: a no-op when the application configured nothing (§11.3)
}
func NewClient(root *cav.Client) *Client // cannot fail, takes no options

// Ref names one VDC, by ID or by name. Build it with ByID or ByName.
type Ref struct{ id, name string }
func ByID(id string) Ref
func ByName(name string) Ref

func (c *Client) List(ctx context.Context, p ListParams) ([]VDC, error)
func (c *Client) Read(ctx context.Context, ref Ref) (*VDC, error)
func (c *Client) Create(ctx context.Context, p CreateParams) (*VDC, error)
func (c *Client) Update(ctx context.Context, ref Ref, p UpdateParams) (*VDC, error)
func (c *Client) Delete(ctx context.Context, ref Ref) error

// Consumer side, in the provider, not in the SDK. A data source that only reads
// declares exactly what it reads, and its tests substitute a fake.
type vdcReader interface {
    Read(ctx context.Context, ref vdc.Ref) (*vdc.VDC, error)
}
```

**Identifying a resource: `Ref`.** A resource that can be addressed by ID or by name takes a `Ref`, built with `vdc.ByID` or `vdc.ByName`. Its fields are unexported, so a caller cannot set both, and the "both set" case disappears from every method, from the rules and from the tests. One invalid value remains: the zero `Ref`, which includes an empty ID or name. It fails with `KindValidation` before any call. The model, `Ref` and the parameter types live in the resource package (§6.1).

**Types and contracts.**

```mermaid
%%{init: {"theme":"base","themeVariables":{"fontFamily":"Inter, Segoe UI, Arial, sans-serif","fontSize":"14px","lineColor":"#64748B","edgeLabelBackground":"#FFFFFF"},"class":{"hideEmptyMembersBox":true}}}%%
classDiagram
    direction TB
    class Client["cav.Client"] {
        +Close() error
    }
    class ResourceClient["vdc.Client"] {
        +List(ctx, ListParams) []VDC, error
        +Read(ctx, Ref) *VDC, error
        +Create(ctx, CreateParams) *VDC, error
        +Update(ctx, Ref, UpdateParams) *VDC, error
        +Delete(ctx, Ref) error
        +ListStorageProfiles(ctx, Ref) []StorageProfile, error
        +AddStorageProfile(ctx, Ref, AddStorageProfileParams) *VDC, error
        +UpdateStorageProfile(ctx, Ref, UpdateStorageProfileParams) *VDC, error
        +DeleteStorageProfile(ctx, Ref, DeleteStorageProfileParams) *VDC, error
    }
    class Ref {
        +ByID(id) Ref
        +ByName(name) Ref
    }
    class CerberusClient["cerberus.Client"]
    class VCDClient["vcd.Client"]
    class Group["cerberus.Group"] {
        <<enumeration>>
        GroupClassic
        GroupFlex
    }
    class VDCType {
        <<enumeration>>
        VDCTypeClassic
        VDCTypeFlex
    }
    class VDC {
        +Properties Properties
    }
    class Properties {
        +Type VDCType
    }
    class Error {
        +Kind Kind
        +Op Op
        +Backend string
        +RetryAfter Duration
        +Err error
        +Is(target error) bool
    }
    class Kind {
        <<enumeration>>
        not_found
        validation
        conflict
        backend_unavailable
        job_failed
        unauthorized
        timeout
        +Error() string
    }
    class StdError["error"] {
        <<interface>>
        +Error() string
    }

    Client ..> ResourceClient : builds
    Client o-- CerberusClient : owns
    Client o-- VCDClient : owns
    ResourceClient --> Client : NewClient(root)
    ResourceClient --> CerberusClient
    ResourceClient --> VCDClient
    ResourceClient ..> Ref : takes
    ResourceClient ..> VDC : returns
    VDC *-- Properties
    Properties --> VDCType
    VDCType ..> Group : routeCreate and groupOf map
    CerberusClient ..> Group : takes
    CerberusClient ..> Error : builds with New
    ResourceClient ..> Error : layers with Wrap
    Error --> Kind
    Error ..|> StdError : implements
    Kind ..|> StdError : implements

    style Client fill:#F5F3FF,stroke:#7C3AED,color:#4C1D95,stroke-width:1.5px
    style ResourceClient fill:#F5F3FF,stroke:#7C3AED,color:#4C1D95,stroke-width:1.5px
    style Ref fill:#FEF3C7,stroke:#D97706,color:#78350F,stroke-width:1.5px
    style CerberusClient fill:#DCFCE7,stroke:#16A34A,color:#14532D,stroke-width:1.5px
    style VCDClient fill:#DCFCE7,stroke:#16A34A,color:#14532D,stroke-width:1.5px
    style Group fill:#DCFCE7,stroke:#16A34A,color:#14532D,stroke-width:1.5px
    style VDC fill:#FEF3C7,stroke:#D97706,color:#78350F,stroke-width:1.5px
    style Properties fill:#FEF3C7,stroke:#D97706,color:#78350F,stroke-width:1.5px
    style VDCType fill:#FEF3C7,stroke:#D97706,color:#78350F,stroke-width:1.5px
    style Error fill:#E5E7EB,stroke:#4B5563,color:#111827,stroke-width:1.5px
    style Kind fill:#E5E7EB,stroke:#4B5563,color:#111827,stroke-width:1.5px
    style StdError fill:#E5E7EB,stroke:#4B5563,color:#111827,stroke-width:1.5px
```

**Method set.** The CRUD methods above, plus the non-CRUD operations the field-ownership table lists as served by the resource (§6.2). A
method that returns or manipulates another resource's model is a design defect and blocks review. Convenience accessors to other resources'
operations are forbidden: that is how a single object grows into a god object.

**No SDK-side interface.** The SDK declares no `Client` interface per resource. Interfaces live where they are used. A published interface
churns on every added method, and no code inside the SDK consumes it. Consumer-side interfaces keep each consumer's method set minimal and
allow fakes without a large interface.

Package labels in this document follow the domain (`vdc.Client` for the client of `api/vdc/v1`, package `v1`), never the bare version.

**The root constructor is the only way to build a domain client.** Its parameter is the root client package type: a public signature with no
`internal/` type, and the import graph itself enforces the rule the earlier `Deps` design stated in prose — no domain client exists before the
root, and a domain's dependencies are exactly what the root holds. The root exposes the backend clients it owns through exported accessors;
their return types are `internal/`, so the accessors are callable only from module packages (§8).

**`NewClient` cannot fail and takes no options.** A nil or half-built root is a wiring mistake inside SDK construction code, and an error return would push
nil-handling onto callers who cannot repair it. A per-resource option is added when a consumer needs one. Adding the variadic parameter later
breaks no caller.

**Rejected:** free functions over a shared `*Client` (hides the operation set, fakes at the wrong granularity); one large interface covering
every resource (couples every consumer to every resource).

### 5.2 Read composes by field ownership, all-or-nothing

The field-ownership table (§6.2) fixes one backend of record per field. A read issues at least one request per backend that owns at least one field and
composes the results by assignment. A single-contributor read is conforming. With several contributors, a failure of any of them fails the read.
No partial or degraded model is returned.

**Rationale.** Terraform persists whatever a read returns. A model missing fields because a backend was briefly unavailable writes nulls or
zeros into state, and the next plan proposes destructive changes. A loud failure is a retryable error. Corrupt state is not.

**Rejected:** a partial model plus a warning (pushes correctness onto provider authors and still mutates state); a stale-cache fallback
(invents freshness semantics the upstreams do not define); per-field error reporting (no consumer acts on "9 of 11 fields read"); one public
read method per backend (exposes topology, and every contributor change breaks the API).

### 5.3 Write routing is fixed at creation

`Create` selects its endpoint group from one immutable attribute of the model, set at creation. Both branches land in the single Cerberus
client, so routing selects an endpoint group (endpoint set and payload contract), not a transport and not a client.

After creation the resource stays on the group it was created through. `Read` records, in the model, the attribute naming the group that
served it. `Update` and `Delete` read the resource, then route from that attribute. There is no routing state in the SDK and no re-dispatch
from mutable fields. A write to a field is legal only on the backend the field-ownership table names as its write owner.

**Rationale.** The routing target is a fact about how the resource was provisioned. Re-deriving it per call from mutable content would let a
field edit move a resource between API contracts.

**Rejected:** re-dispatch on current model contents (unstable under exactly the updates users perform); broadcast writes (upstreams are not
idempotent-equivalent, and partial failure cannot be resolved); an SDK-local routing registry (state the SDK cannot reconcile if lost).

### 5.4 Mutations return the refreshed model

`Create` and `Update` return the exposed model produced by the resource's `Read` after the mutation completes. `Delete` returns only the typed
error, and absence is observed by the caller's next `Read` as `KindNotFound`. Provider state therefore always comes from read semantics, never
from the echo of a request payload. An operation that returns request-echo data is non-conforming.

### 5.5 Sketch

```go
var groups = []cerberus.Group{cerberus.GroupClassic, cerberus.GroupFlex} // lookup order, §12.4

func (c *Client) Read(ctx context.Context, ref Ref) (_ *VDC, err error) {
    const op = errs.Op("VDC.Read")
    ctx, end := c.tel.Start(ctx, op) // span and duration metric, §11.3
    defer end(&err)
    if ref.isZero() {
        return nil, errs.New(errs.KindValidation, op, errMissingKey)
    }
    for _, g := range groups {
        base, rerr := c.cerberus.ReadVDC(ctx, g, keyOf(ref)) // backend-local types only; the group resolves the key it lacks
        if errors.Is(rerr, errs.KindNotFound) {
            continue // expected: the other group holds this VDC
        }
        if rerr != nil {
            return nil, errs.Wrap(rerr, op) // §5.2: no degraded path
        }
        return c.assemble(ctx, g, base)
    }
    return nil, errs.New(errs.KindNotFound, op, nil)
}

// readIn reads a VDC in a known group. Mutations use it, because the group is already known.
func (c *Client) readIn(ctx context.Context, g cerberus.Group, key cerberus.Key) (*VDC, error) {
    base, err := c.cerberus.ReadVDC(ctx, g, key)
    if err != nil {
        return nil, errs.Wrap(err, errs.Op("VDC.Read"))
    }
    return c.assemble(ctx, g, base)
}

// assemble adds the VCD-owned fields. A VCD failure, not-found included, fails the read: it is an inconsistency, not an absence.
func (c *Client) assemble(ctx context.Context, g cerberus.Group, base *cerberus.VDC) (*VDC, error) {
    rec, err := c.vcd.ReadVDCRecord(ctx, base.ID) // counters and Metadata (§12.2)
    if err != nil {
        return nil, errs.Wrap(err, errs.Op("VDC.Read"))
    }
    return composeVDC(g, base, rec), nil // assignment by ownership table; sets Properties.Type
}

func (c *Client) Create(ctx context.Context, p CreateParams) (_ *VDC, err error) {
    const op = errs.Op("VDC.Create")
    ctx, end := c.tel.Start(ctx, op)
    defer end(&err)
    if verr := validateCreate(p); verr != nil { // plain package function, rules.go (§6.3)
        return nil, errs.New(errs.KindValidation, op, verr)
    }
    g, rerr := routeCreate(p) // §5.3: p.Type to group; an unknown value is a validation error
    if rerr != nil {
        return nil, errs.New(errs.KindValidation, op, rerr)
    }
    if cerr := c.cerberus.CreateVDC(ctx, g, toCreateInput(p)); cerr != nil { // waits for the job
        return nil, errs.Wrap(cerr, op)
    }
    return c.readIn(ctx, g, cerberus.Key{Name: p.Name}) // §5.4: in the group just written
}

func (c *Client) Update(ctx context.Context, ref Ref, p UpdateParams) (_ *VDC, err error) {
    const op = errs.Op("VDC.Update")
    ctx, end := c.tel.Start(ctx, op)
    defer end(&err)
    current, rerr := c.Read(ctx, ref) // a child span: the cost of the read-back is visible
    if rerr != nil {
        return nil, errs.Wrap(rerr, op)
    }
    g := groupOf(current)
    // Backend-local input: the group turns it into a full PUT (classic) or a PATCH (flex), §12.4.
    if uerr := c.cerberus.UpdateVDC(ctx, g, toUpdateInput(current, p)); uerr != nil { // waits for the job
        return nil, errs.Wrap(uerr, op)
    }
    return c.readIn(ctx, g, cerberus.Key{ID: current.ID}) // §5.4
}

func (c *Client) Delete(ctx context.Context, ref Ref) (err error) {
    const op = errs.Op("VDC.Delete")
    ctx, end := c.tel.Start(ctx, op)
    defer end(&err)
    current, rerr := c.Read(ctx, ref)
    if rerr != nil {
        return errs.Wrap(rerr, op)
    }
    // The group picks its own key (classic: name, flex: id) and waits for the job.
    return errs.Wrap(c.cerberus.DeleteVDC(ctx, groupOf(current), cerberus.Key{ID: current.ID, Name: current.Name}), op)
}
```

`routeCreate` and `groupOf` are package-level functions in the resource package. They map `VDCType` to `cerberus.Group` and back. `groupOf` reads the immutable `Properties.Type` that `Read` recorded. `cerberus.Group` is defined in the Cerberus backend package, because its methods take it, and `vdc` cannot be imported from there. For the same reason backend clients take and return backend-local types (`cerberus.Key`, inputs and payloads), and the resource package converts them in `convert.go`.

**Read.** Group lookup, then the VCD record. Any failure other than the expected not-found aborts the read.

```mermaid
sequenceDiagram
    autonumber
    box rgba(224, 242, 254, 0.45) Caller
        participant P as Provider
    end
    box rgba(245, 243, 255, 0.55) SDK
        participant C as vdc.Client
    end
    box rgba(220, 252, 231, 0.55) Backend clients
        participant K as cerberus.Client
        participant V as vcd.Client
    end


    P->>C: Read(ctx, Ref)
    alt neither ID nor Name
        C-->>P: errs.KindValidation
    end
    loop each group in order, until found
        C->>K: ReadVDC(group, params)
        alt found
            K-->>C: backend payload
        else not found
            K-->>C: errs.KindNotFound, try next group
        else any other error
            K-->>C: error
            C-->>P: errs.Wrap(err), the read fails
        end
    end
    opt every group answered not found
        C-->>P: errs.KindNotFound
    end
    C->>V: ReadVDCRecord(base.ID): counters, metadata
    alt VCD fails, not found included
        V-->>C: error
        C-->>P: errs.Wrap(err), no partial model
    else ok
        V-->>C: record
        C->>C: composeVDC by ownership table, set Properties.Type
        C-->>P: *VDC
    end
```

**Create.** Validation and routing precede any call. The result always comes from a re-read.

```mermaid
sequenceDiagram
    autonumber
    box rgba(224, 242, 254, 0.45) Caller
        participant P as Provider
    end
    box rgba(245, 243, 255, 0.55) SDK
        participant C as vdc.Client
    end
    box rgba(220, 252, 231, 0.55) Backend clients
        participant K as cerberus.Client
    end


    P->>C: Create(ctx, CreateParams)
    C->>C: validateCreate (rules.go)
    C->>C: routeCreate(Properties.Type) returns the group
    alt invalid or unknown type
        C-->>P: errs.KindValidation
    end
    rect rgba(254, 243, 199, 0.35)
        C->>K: CreateVDC(group, params)
        Note over K: POST, then waits for the job
    end
    alt job fails or times out
        K-->>C: errs.KindJobFailed or KindTimeout
        C-->>P: errs.Wrap(err)
    else job done
        K-->>C: ok
        C->>C: readIn(group, Name), no group lookup
        C-->>P: *VDC
    end
```

**Update and Delete.** The group is re-derived from the read-back model. No routing state is kept.

```mermaid
sequenceDiagram
    autonumber
    box rgba(224, 242, 254, 0.45) Caller
        participant P as Provider
    end
    box rgba(245, 243, 255, 0.55) SDK
        participant C as vdc.Client
    end
    box rgba(220, 252, 231, 0.55) Backend clients
        participant K as cerberus.Client
    end


    P->>C: Update(ctx, Ref, UpdateParams) or Delete(ctx, Ref)
    C->>C: Read(ctx, Ref): current, with Properties.Type
    C->>C: groupOf(current), no routing state kept
    rect rgba(254, 243, 199, 0.35)
        alt Update
            C->>K: UpdateVDC(group, current, params)
            Note over K: classic merges params over current and sends a full PUT<br/>flex sends a PATCH. Waits for the job
        else Delete
            C->>K: DeleteVDC(group, current)
            Note over K: the group picks its key (classic: name, flex: id). Waits for the job
        end
    end
    alt Update
        C->>C: readIn(group, ID)
        C-->>P: *VDC
    else Delete
        C-->>P: nil, or the typed error
    end
```

## 6. Models

### 6.1 One exposed model per resource

Exactly one public model per resource is the SDK contract (`vdc.VDC`). The provider maps it to and from Terraform state. No backend payload
type and no Terraform or framework type crosses the SDK boundary.

`List` returns `[]vdc.VDC`. The fields guaranteed on a list element are those whose served operations include `List` in the field-ownership
table (§6.2, for VDC §12.2). `Properties.Type` is not served by `List`, so `Update` and `Delete` go through `Read`. There is no separate list model.

**Rationale.** Several public shapes for one resource (get, create response, per-backend views) force consumers to learn the backend topology,
which §3 forbids. With one model, every public field has exactly one row in the ownership table.

**Rejected:** per-operation models (three shapes for one resource and no ownership anchor); embedded backend structs (ships the backend schema and pins renames to upstream releases); generic attribute bags (abandon typing for no gain).

**Where the model lives.** In the package of its resource client, next to `Ref` and the parameter types: `vdc.VDC`, `vdc.Ref`, `vdc.CreateParams`. A resource owns its whole contract, and adding a resource edits no shared package. A public type that two resources genuinely share is promoted only when the second one needs it, into a package named for what it is, never `types`, `common` or `shared`, and the promotion amends this section. Backend packages never import a resource package, because the arrow would point outward (§3): they take and return backend-local types, and the resource package converts (§6.3).

**Rejected:** one shared `types` package for every resource (it becomes the `models/` and `utils/` that §9 bans, and every new resource edits it).

### 6.2 Field-ownership table

Normative artifact of every resource. Columns:

- **Field**: path in the exposed model.
- **Backend of record**: the only backend read for the field, except the identity fields of §12.2.
- **Served operations**: operations touching the field.
- **Mutability**: immutable after create, updatable on the owner, derived, or read-only.
- **Other backends able to write it**: recorded and refused. The SDK writes a field through its owner only.

Cerberus wraps VCD (§4), so "backend of record" names the API surface the SDK reads and writes the field through, not the system that stores the data.

§12.2 is the VDC table.

**The table is code.** Each resource package holds its table as a Go value in `ownership.go`, one row per field path of the model, with the same columns:

```go
// ownership.go (package vdc)
var ownership = []fieldRow{
    {Path: "Description", Reader: cerberusBackend, Writer: cerberusBackend, Mutability: updatable},
    {Path: "Metadata", Reader: vcdBackend, Mutability: readOnly},
    // ...
}
```

The table is an assertion, not executable logic. Mutability is enforced by the shape of the parameter structs: a field that is not updatable has no field in `UpdateParams`, so the illegal write does not compile (§2, types over runtime checks). The "refused" column is a policy record, not a dispatch target; `rules.go` holds the context-dependent rules that types cannot express, not a generic validator walking the table.

The table has two consumers. A bounded CI test enumerates the exported fields of the model and fails when a field has no row or a row names no field, and asserts that the `Mutability` column matches the parameter structs: this is the one place reflection is allowed, to list fields and never to map data (§2). The Markdown table of the resource brief is generated from the rows, so documentation and code cannot drift.

### 6.3 Data as fields, explicit conversion

Models are plain structs with exported fields and no getters or setters. The SDK returns a freshly built value, and consumers never mutate an
SDK-owned object and call a save.

**Pointer rule.** Pointers only where absent and zero are distinct: optional or partial-update scalar fields, for example
`vdc.UpdateParams.Description`. Required fields and list fields use values, with nil or empty-slice semantics.

**Conversions** are hand-written functions in the resource package (`convert.go`), between backend-local types and the exposed model, and from the resource's parameters to backend-local inputs. The
resource package holds them because only it knows the ownership table. An explicit function lets the compiler catch field drift when a payload
or a model changes, which a tag-driven mapper hides. Reflection-based mapping and generic transformer frameworks are rejected.

**Business validation** lives in the resource package's `rules.go` as plain package functions called directly (`validateCreate(p)`). There is
no rules type, no field on `Client`, no framework. Failures are `KindValidation` errors (§7).

The model carries CloudAvenue semantics, not API shapes. Units, naming and flattening are the SDK's decisions.
A model name follows SDK conventions even when the wire spells it otherwise: the wire's `DISPONIBILITY_CLASS` is `AvailabilityClass` in the model, and the
mapping lives in `convert.go` only. Neither the upstream API nor the Terraform provider attribute is renamed by this.

## 7. Errors

The SDK exports a closed taxonomy as one typed struct carrying a `Kind`. `Kind` is itself an `error`, so callers decide with the standard library: `errors.Is(err, errs.KindNotFound)`, and read detail with `errors.As` to `*errs.Error`. `errs.Retryable(err)` says whether the same call may succeed later. Causes are wrapped with `%w` and always preserved. Every error leaving the SDK carries its kind, its operation scope and the wrapped backend cause. There are no per-condition sentinel errors and no string-prefix discrimination.

```go
type Kind string

const (
    KindNotFound           Kind = "not_found"
    KindValidation         Kind = "validation"
    KindConflict           Kind = "conflict"
    KindBackendUnavailable Kind = "backend_unavailable"
    KindJobFailed          Kind = "job_failed"
    KindUnauthorized       Kind = "unauthorized"
    KindTimeout            Kind = "timeout"
)

func (k Kind) Error() string { return string(k) } // a Kind is an error: errors.Is(err, errs.KindNotFound)

type Op string // structured operation scope, built at the call site: errs.Op("VDC.Create")

type Error struct {
    Kind       Kind
    Op         Op            // set by New and Wrap, one scope per layer
    Backend    string        // set only for backend-caused kinds
    RetryAfter time.Duration // how long the upstream asked to wait (Retry-After), else zero
    Err        error         // wrapped backend cause (%w)
}

func (e *Error) Error() string
func (e *Error) Unwrap() error
func (e *Error) Is(target error) bool // true when target is a Kind equal to e.Kind

// Retryable reports whether the same call may succeed later: KindBackendUnavailable only.
func Retryable(err error) bool

// The whole public constructor surface. Both return error, never *Error.
func New(kind Kind, op Op, cause error) error // caller-known kind, e.g. validation failures
func Wrap(cause error, op Op) error           // nil if cause is nil. Otherwise a new *Error layered on cause: Op is op,
                                              // Kind, Backend and RetryAfter are copied from the nearest *Error in cause. A cause
                                              // with none yields KindBackendUnavailable, or KindTimeout for a context error
```

Adding a constructor or a kind requires amending this section. Every SDK function returns `error`, never `*errs.Error`: a nil `*Error` stored in
an `error` is non-nil.

**Backend mapping.** Each backend client maps upstream failures to kinds through a table: HTTP 404 → `KindNotFound`; 409 → `KindConflict`;
401 and 403 → `KindUnauthorized`; 408, 429, 5xx and connection failure → `KindBackendUnavailable`, with `RetryAfter` set when the upstream sends `Retry-After` (429 and 503 usually do); other caller-attributable 4xx → `KindValidation`; terminal job failure → `KindJobFailed`; context
deadline or cancellation → `KindTimeout`, the context error staying reachable so `errors.Is(err, context.Canceled)` tells them apart. Every error a backend client returns is built with `New`, with `Kind` and `Backend` set. Resource clients
call `Wrap`, which layers their own `Op` on top. The inner scopes stay reachable through `Unwrap`, and `Error()` prints the chain, for example `VDC.Update: VDC.Read: cerberus.ReadVDC: …`. Reaching the no-`*Error` path of `Wrap` for anything but a context error means a mapping is missing, which is a backend-client defect.

**Retryable.** Only `KindBackendUnavailable`. `KindTimeout` is the caller's deadline or the job wait bound (`WithJobTimeout`): repeating the call under the same bound would fail the same way, so that decision stays with the caller. The SDK never retries a mutation itself (§11.1), so on a failed mutation `Retryable` is advice: read first (§5.4), then decide.

**Rationale.** The provider's legitimate error decisions (remove from state on not-found, fix the credentials or rights, user-fixable, retryable) are all kind-level, and the provider needs no list of kinds of its own for retryability. String
matching on backend shapes re-couples the provider to backends. Making `Kind` an `error` gives the standard `errors.Is` ergonomics without a second `Is` function in the package.

**Rejected:** sentinel errors per condition (a combinatorial surface with no uniform metadata; the seven kinds are the only values `errors.Is` matches, and they stay closed); gRPC-style codes (wrong vocabulary for a REST and job stack); a documented prefix convention (unenforceable); a package-level `errs.Is` beside `errors.Is` (two functions with different meanings in one call site).

## 8. Root client

A single concrete `Client` in the `cav` package constructs and owns every backend client: authentication per backend, session and token
lifecycle, caches, job polling and closing. It exposes the backend clients it owns through exported accessors whose return types are
`internal/`: callable from module packages, unreachable from outside. The provider instantiates one root per organisation and builds domain
clients from it; the root knows the backends, never the resources.

```go
root, err := cav.New(org, // functional options
    cav.WithCredential(u, p),
    cav.WithJobTimeout(t),
    cav.WithRetry(cav.RetryPolicy{MaxAttempts: 3}), // zero value means the defaults of §11.1
    cav.WithTracerProvider(tp),                     // optional, defaults to the OpenTelemetry global
    cav.WithMeterProvider(mp))                      // optional, same
if err != nil {
    return err
}
defer root.Close()

vdcClient := v1.NewClient(root) // v1 "…/api/vdc/v1", narrowed by the provider (§5.1)
model, err := vdcClient.Read(ctx, v1.ByName("corp"))
```

`cav.New` returns `*Client`, a concrete type. It builds the telemetry handle (`internal/telemetry`, §11.3) and `internal/transport` (HTTP, authentication, session, retry) first, then each backend client from them, and starts no I/O beyond authentication. `v1.NewClient(root)` resolves the backend handles from the root accessors; the call is cheap and performs no I/O. Domain clients receive backend clients and never construct them. A domain client holds the root, not a copy of the session: it is invalid after `root.Close()` and must not outlive the root.

**Options.** `WithCredential`, `WithJobTimeout`, `WithRetry` (§11.1), `WithTracerProvider`, `WithMeterProvider` and `WithLogger` (§11.3). The SDK does not own the providers it is given: `Close` releases the SDK's own resources (sessions, idle connections) and never shuts a provider down.

**No global or init-time registry.** Endpoint definitions are typed package-level values or functions inside each backend package (§9), with no
`init()` side effect and no global map. *Rationale:* init-order coupling between packages, hidden global state, and endpoints that cannot be
tested in isolation. Where generation is adopted (§9), it emits those typed values. The OpenTelemetry globals are the one exception, read once by `NewClient` as defaults: an explicit option always wins, so two clients in one process can report to different providers.

**Rationale.** Sessions are per backend and interdependent: console resolution, token refresh, a shared session cache and unitary teardown.
Independent backend clients would duplicate authentication and turn teardown ordering into a consumer problem.

**Rejected:** one client per backend held by the provider (routing knowledge would live in the provider, violating §3); a package-level global
client (defeats multi-organisation use and test isolation); a root facade carrying one accessor per resource (the root would grow a symbol per
resource forever and would need a `Deps`-style exception to keep domain constructors exported — the comparison is studied in
`resource-client-composition.md`).

## 9. Package layout

```
cloudavenue-sdk-go-v2/
├── cav/                         # package cav: root Client — New, Close, backend accessors, options
├── api/vdc/v1/                  # package v1: Client, NewClient(root), model, Ref and params, rules.go, convert.go, ownership.go
├── api/<resource>/v<n>/         # every resource domain carries its contract version, from day one
├── internal/
│   ├── backends/vcd/            # package vcd: the client, error table
│   │   ├── cloudapi/            # vocabulary: the preferred VMware surface, endpoints and payloads, CloudAPI reference cited per endpoint (§4)
│   │   └── legacy/              # vocabulary: what CloudAPI cannot serve, endpoints and payloads, legacy VCD reference cited per endpoint (§4)
│   ├── backends/cerberus/       # package cerberus: the client, error table, group dispatch
│   │   ├── infrapi/             # vocabulary: classic endpoints and payloads, hand-written; a generation proposal exists (§9, H5)
│   │   └── iaas/                # vocabulary: flex endpoints and payloads, hand-written; a generation proposal exists (§9, H5)
│   ├── transport/               # HTTP, authentication providers, session cache, jobs, retry
│   ├── telemetry/               # OpenTelemetry handle: spans and metrics, no-op by default
│   └── apitest/                 # the one fake upstream and its live-recorded contract fixtures (§10); fixtures replay from the package's testdata/
├── spec/<backend>/              # pinned curated copies of the reference documents (§4), the generator config, curation.md
└── pkg/errs/                    # package errs: the error taxonomy (§7)
```

Packages are named by domain (`vdc`, `vcd`, `cerberus`), never by layer suffix (`services/`, `models/`, `utils/`). `pkg/` holds public leaves only — today `errs`, named so the import never eclipses the standard `errors` — and never a home for internals; everything non-public lives under `internal/`. A resource facade package
that imports the VCD backend does so under an explicit alias, `vcdclient "…/internal/backends/vcd"`, because `vdc` and `vcd` are easily
confused. Dot-imports are not an alternative. A backend's subpackages are vocabulary units, one per endpoint group or document family: an endpoint group is a naming unit for payloads and endpoints, never a client unit (§4) — no group spawns a client, and no layer above the backend package sees a group. Splitting the vocabulary also keeps generated payloads of two documents out of one package, where same-named schemas would collide. Every resource domain is versioned from day one, `api/<resource>/v<n>` — the Scaleway shape (`api/instance/v1`), where a contract break ships a sibling `v2` and the old package freezes. The module major version remains a separate axis: it moves when `cav` or a shared surface breaks, not when one resource contract does. `v1` is a package name like any other: two domain packages are both `v1`, so callers alias (`vdcv1 "…/api/vdc/v1"`), the same rule as `vcdclient`. The cost is structural: a versioned package owns its model, parameters and ownership table in full; a second version is a real second package, never an alias shim.

**Generated code (proposal, not decision).** Generation of payload types from a pinned, curated copy of the upstream document (`spec/<backend>/`, output into the vocabulary package as `*_gen.go`) is a proposal, adopted per family only where the document is well designed: every operation carries an `operationId`, request and success payloads are named components, no schema contradicts itself, and semantic constraints live in the schema rather than in prose. A document meeting this bar makes the generated types a faithful mirror of the wire; a document not meeting it makes generation a liability — the generator reproduces the document's defects as surely as its qualities, and curation of a badly designed document produces a shadow spec that must be hand-maintained beside the upstream. Whether each Cerberus document meets the bar is hypothesis H5 (§12.5). Until a family's document is verified against it, every family is hand-written. If generation is adopted, it stays scoped to payload types: endpoint definitions, backend clients and error tables are hand-written for every family, spec-backed or not, so both tracks share one shape. A pinned copy takes metadata curation only — `operationId`s, schema renames, the generated package name — never a shape change, and every curation edit and every semantic disagreement found against the live API is recorded in `spec/<backend>/curation.md`. The generator and its config are committed next to the document, the config restricts output to the operations the SDK actually calls, and CI fails when regeneration produces a diff. Hand-written code (clients, the error table, the resource facade) never lives in a generated file, and generated types never reach the public surface.

**Responsibilities.**

- The `cav/` package constructs the backend clients and owns lifecycle; domain packages construct their clients from it.
- `api/<resource>/v<n>` holds one contract version: the facade, its model and parameters, dispatch, rules, conversions and ownership table.
- Each `internal/backends/<backend>` package holds the one client for that upstream and its status-to-kind error table; its subpackages hold the
  vocabulary — endpoint definitions and payload types per group, hand-written by default, generated only where the document passes H5 (§12.5). Nothing crosses
  `internal/backends/*` laterally.
- Backend clients take and return backend-local types. They never import a resource package, so they never see an exposed model.
- `internal/transport` owns HTTP, authentication, session, jobs and retry (§11.1). `internal/telemetry` owns the OpenTelemetry handle (§11.3).
- `internal/apitest` holds the fake upstream behind which the §10 seams run, so the seam is one implementation and not one per resource.

**Rationale.** `internal/` makes the boundary compiler-enforced: provider and third-party code cannot reach backend clients, which voids §3
otherwise. Colocating payloads, endpoints and the error table per backend means one upstream change lands in one place.

**Rejected:** public `backends/<name>/` packages; a flat `services/` tree beside `api/` (two trees for one resource); `pkg/` as a home for internals or as an umbrella over all packages (it would name directories that carry no shared meaning); one shared payload
package for all backends (acceptable as storage, but spreads one upstream's change across packages).

## 10. Resource onboarding

Per resource, in this order. Each step's artifact is committed before the next starts.

1. **Identify.** Inventory the resource across provider schemas, current endpoints and upstream API documentation. *Artifact:* a resource
   brief listing the operations to support, the upstreams touched, and the conflations to split.
2. **Specify.** Before any implementation, produce: the **operation × API matrix** (per operation, the backends and endpoint groups serving it
   and the inputs each requires; §12.1 is the template); the **field-ownership table** (§6.2); the exposed model, its `Ref` and its parameter types.
   *Gate:* no row reads "TBD". Every operation and field is resolved before implementation. A fact that documentation cannot establish is
   written as a hypothesis with its fallback (§12.5) and verified before the operations it affects are implemented.
3. **Implement the SDK client.** The `api/<resource>/v1` package gains the concrete `Client`, its constructor, the model, `Ref` and parameters, `rules.go`, `convert.go` and `ownership.go`.
   Backend clients gain the missing operations. Errors go through `errs`. Every public operation opens a span (§11.3). Every mutation re-reads (§5.4). *Artifact:* the client, the
   conversions and table-driven tests.
4. **Integrate into the provider.** Map the Terraform schema to and from the exposed model through `v1.NewClient(root)` of the resource's package, narrowed to the
   provider's own consumer interfaces. Reduce error handling to `errors.Is` on kinds and `errs.Retryable`. Other resources are untouched.

**Test seam.** Failure-path tests run against a fake HTTP upstream built on `net/http/httptest`, placed behind the real backend clients, so the
real status-to-kind mapping is exercised. No SDK-side interface is introduced for testing. Required cases: a read with one contributing
backend failing fails as a whole (§5.2); status-to-kind mapping (§7); routing selects the endpoint group the immutable attribute names (§5.3),
once a resource has more than one group. Also required: the ownership test of §6.2; a telemetry test on in-memory exporters (one span per public operation, named by its `Op`, with Error status and `error.type` on failure, and no credential in any attribute); retry tests on the fake upstream (a `GET` is retried on `503` and honors `Retry-After`, a `POST` is not); and a CI check that the module imports the OpenTelemetry SDK nowhere outside tests (§11.3). Provider tests declare their own one-method interface and substitute a fake.

## 11. Resilience and observability

Cross-cutting rules, implemented once in `internal/transport` and `internal/telemetry`. They apply to every resource without per-resource work.

### 11.1 Retry and backoff

- **One place.** Retries live in `internal/transport` and nowhere else. Resource clients and backend clients never loop on an error. The group lookup of §12.4 is routing, not retry.
- **Safe requests only.** The transport retries `GET`, `HEAD` and job status polls. It never retries a mutation (`POST`, `PUT`, `PATCH`, `DELETE`): upstreams are not idempotent-equivalent (§5.3), so a repeated create can duplicate or conflict. A failed mutation returns its error, `errs.Retryable` says whether trying again may help, and the re-read of §5.4 shows what state the upstream reached.
- **What is retried.** Connection failures, `408`, `429`, `502`, `503` and `504`: the failures that map to `KindBackendUnavailable` (§7).
- **Backoff.** Exponential with full jitter, honoring `Retry-After`. The wait is always bounded by `ctx`: when it would outlive the deadline, the error is returned at once, with `RetryAfter` set. Defaults, tunable with `WithRetry`: 3 attempts, 500 ms base delay, 10 s ceiling.
- **Aggregated reads stay all-or-nothing** (§5.2). Each upstream call retries on its own, and a read whose retries are exhausted fails as a whole.
- **Job polling** uses the same backoff, bounded by `WithJobTimeout`. A job that outlives it fails with `KindTimeout`.
- Every retry is counted (§11.3).

**Rationale.** A Terraform operation should see a final outcome. Absorbing transient failures in one place keeps every caller from growing its own policy, and limiting it to safe requests keeps a retry from changing state.

**Rejected:** retry in the provider (re-couples it to backend failure shapes); automatic retry of mutations (duplicates and conflicts); a per-resource policy (inconsistent behaviour behind one gateway).

### 11.2 Rate limiting

The SDK honors server-side limits: `429` and `Retry-After` go through §11.1, and the resulting error carries `RetryAfter`. It imposes no client-side limiter in this version. Concurrency is bounded by the caller, and the SDK reports in-flight requests and retries per backend (§11.3).

**Trigger.** If the retry counter of §11.3 shows sustained `429` on a backend, a per-backend limiter is added to the transport as an option, off by default. The decision rests on that measurement.

**Rejected:** a built-in default limit (it would invent capacity figures that the upstreams do not publish).

### 11.3 Observability

Observability is part of the design, not an add-on. The SDK emits traces and metrics through the OpenTelemetry API.

- **API only.** The SDK imports the OpenTelemetry API packages (`otel`, `trace`, `metric`, `attribute`, `codes`) and `otelhttp`, never the OpenTelemetry SDK. Unless the application installs an SDK and exporters, every call is a no-op. CI checks with `go list -deps` that the module imports the SDK nowhere outside tests.
- **Providers.** `NewClient` reads the OpenTelemetry globals once, as defaults. `WithTracerProvider` and `WithMeterProvider` override them per client, so two clients in one process can report to different places and tests need no global state. The SDK never shuts down a provider it did not create. The instrumentation scope is the module path.
- **One helper.** `internal/telemetry` exposes `Start(ctx, op) (context.Context, func(*error))`. Resource clients call `ctx, end := c.tel.Start(ctx, op)` then `defer end(&err)`, with a named `err` result (§5.5). It opens the span. On end it records the duration, records the error, sets the span status to Error and sets `error.type` from the `Kind`. Apart from the backend clients and the transport, no code touches a tracer.
- **Logs.** The SDK does not log by default. `WithLogger(*slog.Logger)` enables diagnostic logs, always called with the `ctx` so that the application can correlate them with the trace.

Spans:

| Span | Opened by | Attributes |
|---|---|---|
| `VDC.Read` (the `errs.Op`) | resource client | `cloudavenue.resource`, `cloudavenue.resource.id` when known, `cloudavenue.groups_tried` on reads |
| `cerberus.ReadVDC`, `vcd.ReadVDCRecord`, … | backend client | `cloudavenue.backend`, `cloudavenue.endpoint_group` |
| HTTP client span | `otelhttp` transport | The standard HTTP attributes. The W3C trace context goes to the upstreams |
| `<backend>.job.wait` | transport | `cloudavenue.job.id`. One event per state change, not one span per poll |

On failure the span records the error and its status is set to Error: recording an error does not set the status by itself. A span is never marked Ok explicitly.

Metrics:

| Instrument | Type | Attributes |
|---|---|---|
| `cloudavenue.sdk.operation.duration` | histogram, seconds | `cloudavenue.operation`, `error.type` |
| `cloudavenue.sdk.job.duration` | histogram, seconds | `cloudavenue.backend`, `error.type` |
| `cloudavenue.sdk.retry.count` | counter | `cloudavenue.backend`, `error.type` |
| `cloudavenue.sdk.requests.inflight` | up-down counter | `cloudavenue.backend` |

HTTP-level metrics come from `otelhttp`.

**Cardinality and secrets.** Metric attributes come from closed sets (operation, backend, kind). Identifiers appear on spans only. Tokens, credentials, request and response bodies, and caller-supplied names or free text never appear in an attribute, an event or a log. Credentials travel in headers only. The tests of §10 enforce it.

**Rationale.** `Op`, `Kind` and `Backend` already exist for errors, so they double as the span and metric vocabulary, with no second naming scheme. Depending on the API alone costs nothing to applications that do not collect telemetry, and leaves the choice of exporter to the application.

**Rejected:** instrumenting only the provider (it cannot see which backend, or which retry, took the time); depending on the OpenTelemetry SDK (imposes an exporter choice on every consumer); a metric per resource (cardinality grows with every onboarding).

## 12. VDC

### 12.1 Operation × API matrix

| Operation | Backend and endpoint group | Required inputs | Notes |
|---|---|---|---|
| List | VCD, organisation VDC query (`GET /api/query?type=adminOrgVdc&format=records`) | Organisation scope | One call for both groups (H1, §12.5). Paginated by the query |
| Read | Cerberus (group lookup, §12.4) and VCD (the same query filtered by ID: counters and Metadata) | ID or Name | Cerberus: one call per group tried when the key matches the group's key, otherwise a list call plus one (§12.4). VCD: one call if H2 holds (§12.5), two otherwise. VCD's `GET /vdc/{id}` carries no metadata: it is the sub-resource `GET /vdc/{id}/metadata` (VCD 39.1 API reference) |
| Create | Cerberus, group selected by the creation attribute (§12.4) | Rules (§6.3) | Asynchronous: the SDK awaits the job, then re-reads |
| Update | Cerberus, the group the VDC was created through | ID or Name, plus changed fields | |
| Delete | Cerberus, the group the VDC was created through | ID or Name | |
| Storage profile list, add, update, delete | Cerberus, through the VDC update endpoint | VDC ID or Name plus profile parameters | `ListStorageProfiles`, `AddStorageProfile`, `UpdateStorageProfile`, `DeleteStorageProfile` on `vdc.Client` |

**Storage profiles.** They have no lifecycle outside their VDC and are written through the VDC's own update endpoint, so they are VDC-scoped
methods on `vdc.Client`, not a separate resource. Each takes `ctx`, the VDC's `Ref` and, for the three mutating methods, its own `…StorageProfileParams` value. The mutating methods read the current VDC, merge the change into the profile list and write the list back, as `Update` does, and return the refreshed `*vdc.VDC` (§5.4). They are the only write path for profiles: `UpdateParams` carries no storage profile.

### 12.2 Field ownership

In the implementation this table is generated from `ownership.go` (§6.2). Cerberus wraps VCD (§4): "backend of record" names the API surface used for the field.

| Field | Backend of record | Served operations | Mutability | Other backends able to write it |
|---|---|---|---|---|
| ID, Name | Cerberus, and VCD on `List` (identity, see below) | List, Read, Create | Immutable after create | none |
| Description | Cerberus | Read, Create, Update | Updatable on the owner | VCD (`PUT /admin/vdc/{id}`). Refused |
| ComputeCapacity.CPU.{Limit, FrequencyLimit} | Cerberus | Read, Create, Update | Updatable on the owner. Written as a vCPU count, from which both fields derive. `FrequencyLimit` is classic only: zero on flex | VCD (`ComputeCapacity`). Refused |
| ComputeCapacity.CPU.{Used, FrequencyUsed, VCPUFrequency} | Cerberus | Read | Derived, read-only. The frequency fields are classic only: zero on flex | none |
| ComputeCapacity.Memory.Limit | Cerberus | Read, Create, Update | Updatable on the owner. The unit is GiB, which both groups use | VCD (`ComputeCapacity`). Refused |
| ComputeCapacity.Memory.Used | Cerberus | Read | Derived, read-only | none |
| Properties.{ServiceClass, AvailabilityClass} | Cerberus | Read, Create | Immutable after create | none |
| Properties.{BillingModel, StorageBillingModel} | Cerberus | Read, Create | Immutable after create. Classic only: empty on flex | none |
| Properties.Type | Cerberus (the group that served the read) | Read, Create | Immutable after create. The routing attribute (§5.3, §12.4) | none |
| StorageProfiles | Cerberus | Read, Create, and the four storage profile methods of §12.1 | Updatable on the owner, through those methods only | none |
| Networks | Cerberus | Read | Read-only | none |
| NumberOfVMs, NumberOfRunningVMs, NumberOfVApps, NumberOfStorageProfiles, NumberOfDisks | VCD | List, Read | Derived, read-only | none |
| Metadata (map) | VCD | Read | Read-only on the SDK side | none |

**Ownership by backend.**

```mermaid
%%{init: {"theme":"base","themeVariables":{"fontFamily":"Inter, Segoe UI, Arial, sans-serif","fontSize":"14px","lineColor":"#64748B","edgeLabelBackground":"#FFFFFF"},"flowchart":{"curve":"basis","nodeSpacing":30,"rankSpacing":90,"padding":14}}}%%
flowchart TB
    CER["<b>Cerberus</b>"]
    VCD["<b>VCD</b>"]

    subgraph M["vdc.VDC"]
        net["Networks"]
        sp["StorageProfiles"]
        props["Properties: ServiceClass, AvailabilityClass,<br/>BillingModel, StorageBillingModel, Type"]
        cap["ComputeCapacity:<br/>Limit, Used, Frequency"]
        desc["Description"]
        id["ID, Name"]
        cnt["Counters: VMs, running VMs,<br/>vApps, storage profiles, disks"]
        meta["Metadata"]
    end

    CER -- "read" --> net
    CER <-- "write, read" --> sp
    CER <-- "write at create, read" --> props
    CER <-- "write, read" --> cap
    CER <-- "write, read" --> desc
    CER <-- "write at create, read" --> id
    VCD -. "join key (List, Read filter)" .-> id
    VCD -- "read" --> cnt
    VCD -- "read" --> meta
    VCD -. "can also write description<br/>and capacity: refused" .-x desc

    classDef field fill:#FEF3C7,stroke:#D97706,color:#78350F,stroke-width:1.5px;
    classDef upstream fill:#FFEDD5,stroke:#EA580C,color:#7C2D12,stroke-width:1.5px;
    classDef zoneM fill:#FFFBEB,stroke:#FCD34D,color:#78350F,stroke-dasharray:5 4;

    class id,desc,cap,props,sp,net,cnt,meta field;
    class CER,VCD upstream;
    class M zoneM;
    linkStyle 9 stroke:#DC2626,stroke-width:2px,stroke-dasharray:4 3;
```

**VCD-only fields, out of scope.** VCD's admin VDC payload also carries the allocation model, thin provisioning, the enabled flag, the VM, NIC
and network quotas and the guaranteed CPU and memory ratios. `vdc.VDC` does not expose them: there is no product need, and exposing a field
raises a write-ownership question the table would have to answer.

**Merge rule.** Except for the identity fields below, each field has exactly one reader, so the merge is an assignment, not a conflict resolution.
Last-writer merge is never used.

**Identity fields.** ID and Name are the join key between backends: VCD reports them on `List`, Cerberus on `Read`, and they are equal by
construction. VCD reports the `id` of a record as a URN (`AdminVdcRecord`, VCD 39.1), and that attribute is filterable. The VCD client
filters on the identifier in URN form and the model carries the UUID form, so the conversion lives in the VCD client. They are the only fields
with two readers.

**`Description` and `List`.** VCD also reports the description, but `List` does not serve it. Cerberus owns it, and a second reader would let a
list and a read disagree after an `Update`. A caller that needs the description calls `Read`.

**Consistency guard.** Capacity and description are written to Cerberus and read from Cerberus, so a read after `Update` cannot diverge on
them. A test on the fake upstream asserts that the re-read description and capacity equal the written values.

### 12.3 Create

`Create` follows §5.5. The create endpoints return a job, not an identifier, so the re-read is by name. It uses `readIn` on the group just written, which
keeps the result independent of whether the same name could exist in the other group.

### 12.4 One contract for classic and flex

A single `vdc.Client` and a single `vdc.VDC` cover both kinds of VDC. The provider-facing contract does not depend on the group. Sources:
classic is the `infrapicustomerproxy` OpenAPI document (`swagger.cloudavenue.orange-business.com`, `doc/NGP_Api_for_Customer_Cerberus_Cloud_Avenue.yml`);
flex is the public Customer API OpenAPI document (`/iaas/v1`). Both were read on 2026-12-07.

| Aspect | Classic (`infrapicustomerproxy`) | Flex (`iaas/v1`) | Consequence for the contract |
|---|---|---|---|
| Entry | `/vdcs` (`GET` list, `POST`), `/vdcs/{vdc-name}` (`GET`, `PUT`, `DELETE`) | `/vdc` (`GET`, `POST`), `/vdc/{vdcId}` (`GET`, `PATCH`, `DELETE`) | Groups differ, the model is the same |
| Resource key | Name | ID | The model carries both. A group resolves the key it lacks before the call |
| Mutation result | `201` with a job | `202` | Both asynchronous. The SDK awaits completion, then re-reads (§5.4) |
| Update verb | `PUT` with the full VDC schema | `PATCH`, no required field | Hidden by the group. `UpdateParams` carries optional fields only |
| List | `{vdc_name, vdc_uuid}` pairs, unpaginated | Full objects, paginated (`limit`, `offset`) | Not used by `List`, which reads the VCD query (H1). They serve the group lookup on `Read` |
| Service class | `ECO`, `STD`, `HP`, `VOIP` | `ECO_STD`, `HPC` | The vocabularies are not one-to-one. The model carries the value in the vocabulary of its group, and validation checks it against that group's set. No cross-group mapping is invented |
| Disponibility class | `ONE-ROOM`, `DUAL-ROOM`, `HA-DUAL-ROOM` | `ONE_ROOM`, `DUAL_SITE` | Same rule |
| Billing model, vCPU frequency | Required | Absent | Rejected on flex by `validateCreate` |
| Location | Absent | `place` with role `VDC_LOCATION`, required when disponibility is `ONE_ROOM` | Rejected on classic, conditionally required on flex |
| vCPU and memory | `cpuAllocated`, `memoryAllocated` | `V_CPU`, `MEMORY` (GiB), where `0` means unlimited | One `ComputeCapacity` in the model. Each group converts the vCPU count to its payload. `0` is valid on flex only |
| Storage | `class`, `limit`, `default` | `type`, `limit`, unit GiB | One `StorageProfiles` list, converted per group |
| Updatable after create | Description, CPU, memory, storage profiles | Description, `V_CPU`, `MEMORY`, `STORAGES` | The same set. `UpdateParams` carries description, CPU and memory, and profiles use the dedicated methods (§12.1) |

**Disjoint groups (H4).** Each group is expected to hold a disjoint set of VDCs, so that `not_found` from one group is the normal answer for a VDC
held by the other. The schemas alone do not establish it: the classic schema having no flex concept (no flex service class, no `place`, no `V_CPU`) says
what classic returns by design, not what it can hold. The expectation rests on H4 (§12.5): both groups provision into the same VCD organisation, which
enforces unique VDC names. It is verified before `Read` by Name relies on it.

**Routing attribute.** `Properties.Type` is an explicit field of the model (type `VDCType`, constants `VDCTypeClassic` and `VDCTypeFlex`), set
at creation and immutable. It is an enum rather than a boolean, so a third group changes a value and not the contract. It is named `Type`
because `Kind` collides with `errs.Kind` (§7). It is never inferred
from other fields, because the two service-class vocabularies overlap in meaning without mapping to each other, and inference would turn a
validation error into a different resource. An unknown value fails with `KindValidation`. `routeCreate` maps it to a `cerberus.Group`. `VDCType` and `Group` are the same closed set at two layers: the public name and the internal selector. Group-specific validation lives in `rules.go`, so a flex-only field on a classic request
fails with `KindValidation` before any call.

**Group lookup on Read.** `Read` must find the group before it can fill `Properties.Type`. `vdc.Client` tries the groups in a fixed order (`groups`,
§5.5) and the first hit wins. While H4 holds, the order affects cost only. If it fails, `Read` by Name queries every group and a name answered by more than one is `KindConflict`. `KindNotFound` is returned only when every group answers
not-found. Any other error from any group fails the read (§5.2). A VCD failure after a Cerberus hit, not-found included, also fails the read: it
signals an inconsistency, not an absence. A zero `Ref` fails with `KindValidation`. A group addressed by a key other than the
one given resolves it first through its list: classic by ID reads its list for the name, and flex by Name scans its paginated list for an exact
match. Each group tried costs one call when the key matches its own, and otherwise one list call (several pages for flex) plus one.

### 12.5 Hypotheses

Five facts are not established by the documentation. The design rests on them, and each has a stated fallback. Each is verified on a live
organisation holding a classic VDC and a flex VDC before the thing it affects is implemented.

| # | Hypothesis | If it holds | If it fails |
|---|---|---|---|
| H1 | The VCD organisation query (`type=adminOrgVdc`) returns flex VDCs as well as classic ones | `List` is one VCD call | `List` is the union of the lists of the two Cerberus groups, which carry ID and Name only. The counters are then guaranteed on `Read` only |
| H2 | A `fields` selection on that query returns the metadata entries in the record. The `AdminVdcRecord` schema contains a `Metadata` element, and the query documentation does not state the selection syntax | `Read` is two calls | The VCD client adds `GET /vdc/{id}/metadata`, so `Read` is three calls. Callers see no change |
| H3 | The `id` of the VCD record, once its URN prefix is removed, equals the UUID both Cerberus groups report (classic `vdc_uuid`, flex `vdcId`) | The VCD record is joined by ID | The VCD client joins by name, which is unique within an organisation, and the model keeps the ID the group reported |
| H4 | A VDC name is unique across the classic and flex groups, because both provision into the same VCD organisation, which enforces unique VDC names. Checked on a test organisation by creating, in one group, a VDC whose name already exists in the other: it must be refused | `Read` by Name tries the groups in order and the first hit wins. The order of `groups` affects cost only | `Read` by Name queries every group and returns `KindConflict` if more than one answers. `Read` by ID is unaffected. Each Read by Name costs one call per group |
| H5 | The two Cerberus OpenAPI documents faithfully describe the payloads their endpoints accept and return — types, optionality, enums — once metadata curation (operation IDs, schema renames, package name) is applied. Checked by round-tripping contract fixtures recorded from the live organisation (§10) through the generated types: the fixture bytes must decode with no field lost, and the re-parsed value must re-marshal to a body the endpoint accepts | Payload types of the Cerberus families are generated from the pinned curated copies; hand-written payloads remain where the bar is not met | A disagreement found by a fixture is recorded in `spec/<backend>/curation.md`, pinned as an explicit `convert.go` rule when it is upstream intent (the spec's `float32` capacities against the integer model; storage profiles that must marshal to an empty list, never `null`), and reported upstream; a document found systematically unreliable returns its family to hand-written payloads |

## 13. VDC Group and migration order

VDC and VDC Group are two resources with two clients, `vdc.Client` and `vdcgroup.Client` (`api/vdcgroup/v1`), each with its own onboarding
(§10) and ownership table. A union "VDC or group" model or method is rejected: it puts two resources behind one contract and pushes the kind
test into every caller. The provider resolves the kind from its own input and calls `vdc.Client.Read` or `vdcgroup.Client.Read`.

Order:

1. VDC (CRUD, read-only metadata, storage profiles) migrates to `vdc.Client` under this document.
2. VDC Group migrates to `vdcgroup.Client` after its own specify step.
3. VCD-native operations (security groups, IP sets, firewall, application port profiles, VDC networks, vApps, placement policy) move to their
   own resource clients as each completes onboarding. They are not part of `vdc.Client`. Their endpoints belong to the VCD backend client.
4. The v1 SDK stays in use for operations whose v2 client does not exist yet. Consumer-side interfaces (§5.1) let each provider resource
   migrate independently.
5. Removing `govcd` imports from the provider is a separate workstream. Its end state is that no provider file imports a backend model.

## 14. Non-goals

This document does not decide:

- The Terraform schema shape: attribute naming, requiredness, plan modifiers. §3 fixes only what may not enter the provider.
- Dates, PR sequencing, or the order of resources beyond the dependency constraints of §13.
- The v1 SDK deprecation policy or removal plan, beyond the order in §13.
- The choice of code generator and its configuration, beyond the output rules of §9.
- Error kinds beyond the seven in §7.
- Telemetry backends, dashboards and alert thresholds: the SDK emits signals, and the application decides where they go.
- A client-side rate limiter, until the trigger of §11.2 fires.
