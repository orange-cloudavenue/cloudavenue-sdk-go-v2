# Curation log — cerberus/iaas (flex)

Pinned upstream document: `iaas-v1.json`
(sha256 3ee4962c079367f1065d18a5e496e0c55c47446b732771cc7ef5ae42e48a754b,
fetched 2026-12-09 from https://api1.cloudavenue.orange-business.com/documentation/v1/openapi.json,
title "CUSTOMER API" 1.0.1, OpenAPI 3.1.0, FastAPI-generated).

All edits live in `iaas.overlay.yaml`, replayed at generation time; the
pinned document is never edited in place.

## Metadata edits (class 1)

- `operationId` added to the 5 vDC and 2 task operations: the FastAPI
  document has none, and apigen treats operations without one as invisible.
  Side effect (oapi-codegen): generated Params/JSONRequestBody aliases get
  named from the curated id instead of method+path. Payload component types
  are byte-identical either way.

## Semantic defects in the document (class 2)

1. **List responses contradict themselves.** `GET /iaas/v1/vdc` and
   `GET /data/v2/tasks` 200 schema carries `$ref: *PaginatedResponse*` AND
   `type: array, items: [...]` siblings; 3.1 merges them into an impossible
   intersection ("can not merge incompatible types: [array], [object]").
   Overlay keeps the array, drops the `$ref`: result counts travel in the
   `X-Result-Count`/`X-Total-Count` response headers, so a wrapper
   `totalCount` would be redundant. PENDING LIVE VERIFICATION: confirm on
   the live org that a 200 list body starts with `[` before freezing H5.
2. **TMF characteristic bags are kept opaque at the wire level (resolved,
   not merely mitigated).** The generated anyOf union over the characteristic
   variants is shape-ambiguous: DISPONIBILITY_CLASS and SERVICE_CLASS share
   the shape `{name, value string}`, so oapi-codegen's shape-scored union
   `UnmarshalJSON` can silently misdecode. The overlay overrides the array
   item type to the hand-written `tmf.Characteristic{Name string; Value
   json.RawMessage}`, so the field is `[]tmf.Characteristic` — the wire's own
   array shape, no union. Resolving `value` from `name` is client-layer
   business. `RawMessage` preserves unknown names and unseen shapes with no
   data loss (encoding/json re-compacts whitespace on marshal, which is
   canonicalisation, not loss — see iaas/tmf_test.go).

3. **Occurrence rules are prose, not schema.** "Minimum occurrences must be
   at least 1" etc. lives in `description` strings. `rules.go` encodes the
   characteristic matrix (create: DISPONIBILITY_CLASS + SERVICE_CLASS
   required; update: only V_CPU, MEMORY, STORAGES accepted); the descriptions
   are its source, cited per rule.
4. Two error envelopes coexist: the Orange API gateway `ErrorResponse`
   `{code:int, message, description?}` on 4xx/5xx (codes enumerated at
   developer.orange.com/common-errors — gateway codes conflate categories:
   403/code 53 and 429/code 53 are rate-limit, 401/code 42 expired
   credentials; the iaas error table must key on (status, code), not status)
   and FastAPI `*HTTPValidationError` (loc/msg/type) on 422.

## Naming noise accepted (internal only)

`IaasV1ReadVdcFlexTmfServiceServiceCharacteristic2ValueUnit` etc.: FastAPI
anonymous inline schemas give path-derived names; titles
(`DISPONIBILITY_CLASS`…) are not used by oapi-codegen for type names. The
convert layer is the translation boundary; internal lint excludes
`*_gen.go`.

## Scoping note

The document also carries auth (`/auth/v1/...` — SDK's own auth plane, never
route through a resource backend), objectstorage and party operations.
Generation is not yet scoped per manifest for this family; do it when the
flex vDC onboarding lands.
