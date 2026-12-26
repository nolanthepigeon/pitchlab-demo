# GitHub Copilot Instructions

Before suggesting or applying edits, read `AGENTS.md` and audit:
1. Conformance corpora in `internal/api/waf_corpus/`, `internal/strictcodec/testdata/jsonschema/`, `internal/auth/testdata/wycheproof/`, and `internal/defense/testdata/wycheproof/`.
2. Load-bearing runtime seals in `internal/quant/calibration_seal.go`, `internal/providers/prompt_seal.go`, `internal/defense/runtime_context.go`, `internal/api/state_envelope.go`, and `internal/service/state_fence.go`.
3. Offline qualification contracts in `contracts/ivkp/v1/` and `tools/ci/run-affected-contracts.py`.
