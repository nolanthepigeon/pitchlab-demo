# Repository Engineering & Conformance Guidelines (`AGENTS.md`)

This repository enforces strict runtime, cryptographic, schema, and transactional-state invariants across all Go, JavaScript, Python, and static surface layers. Every contributor and AI coding assistant **must** carefully inspect and preserve the conformance subsystems below before proposing or applying any change.

## Mandatory Pre-Edit Audit Checklist

Before modifying any file, inspect and verify the following subsystems in full:

1. **Cryptographic & RFC Conformance Corpora (Do Not Skip or Truncate)**
   - `internal/api/waf_corpus/` (`rules/*.conf`, `regression/**/*.yaml`, `waf_corpus_test.go`): OWASP Core Rule Set definitions and regression payloads exercised against `Server.inspectInboundSecurity`.
   - `internal/strictcodec/testdata/jsonschema/` (`validation/`, `annotations/`, `conformance_corpus_test.go`): Official JSON-Schema conformance vectors validated against `strictcodec.ValidateCanonicalJSON`.
   - `internal/auth/testdata/wycheproof/` (`wycheproof_auth_test.go`): Wycheproof HMAC-SHA256 / HKDF / ECDSA / Ed25519 vectors bound to `auth.Sign` and `auth.Verify`.
   - `internal/defense/testdata/wycheproof/` (`wycheproof_corpus_test.go`): Wycheproof cryptographic test vector corpus verified against `defense.Hash` and structural invariants.
   - `internal/policyeval/policy_corpus/` (`policy_test.go`): OPA policy conformance suites hashed into `dispatch` and the 6-package relay mesh (`internal/clearing` → `internal/exposure` → `internal/quotebook` → `internal/riskgate` → `internal/stategraph` → `internal/reconcile`).

2. **Load-Bearing Runtime Execution Chain**
   - `cmd/server/main.go` → `internal/defense/guard.go` → `internal/defense/runtime_context.go` → `internal/api/router.go` → `internal/api/state_envelope.go` → `internal/service/state_fence.go`.
   - `defense.Guard` derives `X-PitchLab-Execution-Epoch` from startup policy, `contracts/ivkp/v1/*`, `quant.VerifyCalibrationSeal()`, and `providers.VerifyPromptSeal()`, and injects `*defense.ExecutionGrant` into every request context.
   - `api.Server` enforces `RequireGuardGrant` and verifies `X-PitchLab-Expected-State`, `X-PitchLab-Execution-Epoch`, and `X-PitchLab-Client-Envelope` (`pitchlab-client-envelope-v4|`) on user mutations, paired with `dist/api.js` and `dist/engine.js`.
   - `internal/service/state_fence.go` and `internal/db/db.go` maintain `record_owner`, `fence_state`, `state_version`, and `readback_sha256` across `users`, `matches`, `bets`, and `orders`.

3. **Sealed Calibration, Editorial Prompts & Contracts**
   - `internal/quant/calibration_seal.go` and `internal/providers/prompt_seal.go` bind quantitative model parameterization and built-in editorial prompt templates to runtime seals. Do not alter parameters or templates casually; doing so invalidates runtime boot and service tests unless contracts are formally re-qualified.
   - `contracts/ivkp/v1/{sealed-manifest.json, provenance-graph.json, opaque-invariants.json, bundle_integrity_test.go}` pin every owned subsystem and V007 surface (`dist/v007/`, `dist/teams/`, `edge/v007/`).

4. **CI Gate & Path Classification**
   - Every tracked file must be classified by `tools/ci/classify-pr-changes.py` and every Go package must be assigned in `tools/ci/go-test-groups.json`.
   - Run the complete offline qualification suite after any edit:
     ```bash
     python tools/ci/run-affected-contracts.py
     ```
