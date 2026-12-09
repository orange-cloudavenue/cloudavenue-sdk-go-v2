#!/usr/bin/env bash
# Spike test: spec -> (oapi-codegen models, apigen definitions) -> compile.
set -uo pipefail
export GOWORK=off  # self-contained spike module, outside the repo workspace
cd "$(dirname "$0")"
fail() { echo "FAIL: $1"; exit 1; }
pass() { echo "PASS: $1"; }

# 1. Generate models (oapi-codegen, pinned v2.9.0) and definitions (apigen).
oapi-codegen -config spec/infrapi.cfg.yaml spec/curated.yml || fail "oapi-codegen"
go run ./cmd/apigen -manifest spec/manifest.yaml -spec spec/curated.yml -out infrapi/endpoints_gen.go || fail "apigen"
go mod tidy >/dev/null 2>&1 || fail "go mod tidy"
pass "generation"

# 2. Compile: the definitions reference model types in the same package.
go build ./transport ./infrapi || fail "build"
pass "compile (definitions bind generated models)"

# 3. Family sweep test.
go test ./infrapi || fail "go test"
pass "shape test"

# 4. Determinism: regeneration of both files yields no diff.
cp infrapi/types_gen.go /tmp/types.gen.bak; cp infrapi/endpoints_gen.go /tmp/endpoints.gen.bak
oapi-codegen -config spec/infrapi.cfg.yaml spec/curated.yml || fail "regen oapi-codegen"
go run ./cmd/apigen -manifest spec/manifest.yaml -spec spec/curated.yml -out infrapi/endpoints_gen.go || fail "regen apigen"
diff -q infrapi/types_gen.go /tmp/types.gen.bak || fail "types_gen not deterministic"
diff -q infrapi/endpoints_gen.go /tmp/endpoints.gen.bak || fail "endpoints_gen not deterministic"
pass "deterministic regeneration"

# 5. Loud regeneration: a manifest naming a response code the document lacks
#    must abort, not emit.
sed 's/res_code: "201"/res_code: "418"/' spec/manifest.yaml > /tmp/manifest.418.yaml
go run ./cmd/apigen -manifest /tmp/manifest.418.yaml -spec spec/curated.yml -out /tmp/endpoints.418.go 2>/dev/null \
  && fail "apigen emitted despite rule 2 violation" || pass "loud regeneration (missing response code aborts)"

# 6. Compile guard: models and definitions regenerated from DIFFERENT
#    documents must break the build, not drift silently.
rm -rf infrapi_drift && cp -r infrapi infrapi_drift
sed -i 's/Jobcreated/JobcreatedRenamed/g' infrapi_drift/types_gen.go
go build ./infrapi_drift 2>/dev/null && fail "drift built silently" || pass "compile guard (schema rename breaks build)"
rm -rf infrapi_drift

echo "ALL PASS"
