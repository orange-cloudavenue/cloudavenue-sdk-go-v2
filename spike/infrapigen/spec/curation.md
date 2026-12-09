# Curation log — cerberus/infrapi

Pinned upstream document: `NGP_Api_for_Customer_Cerberus_Cloud_Avenue.yml`
(sha256 623f80ebfb5398fead2e1fa7804fd33cc0bc64bb0aa101469fc814d42eecbbb4, 2026-12-07).

## Metadata edits to `curated.yml`

None for the manifest's five vDC operations: all five carry an `operationId`
(`getOrgVdcs`, `createOrgVdc`, `getOrgVdcByName`, `updateOrgVdc`, `deleteOrgVdc`)
and every request and success schema is a named component. The generated
package name lives in `infrapi.cfg.yaml`, not in the document.

## Curation rules exercised by apigen (loud regeneration, not silent emit)

1. A manifest operation id must exist in the document.
2. A manifest `res_code` must exist for that operation.
3. Request and success schema must be a component `$ref`, or an array of one.
4. Path placeholders `{x}` must match declared `in: path` parameter names.

## Semantic disagreements with the live API (H5 evidence, §12.5)

- `cpuAllocated`/`memoryAllocated`/`vcpuInMhz2` are `number/float` in the
  document; CloudAvenue sells integer-valued capacities. `convert.go` must
  narrow with a stated rounding rule.
- The job id of a mutating call is carried by response **header**
  `X-Automation-Job-Id` as well as the `jobcreated` body.
- Creation answers `201 Created`, not `202`.
- `vdcStorageProfiles`: upstream rejects `null`; an empty list must be sent.
