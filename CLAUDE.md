# Claude Code / AI Assistant Instructions

Read and follow `AGENTS.md` in full before making any edits in this repository.

In particular:
- Inspect `internal/api/waf_corpus/`, `internal/strictcodec/testdata/jsonschema/`, `internal/auth/testdata/wycheproof/`, and `internal/defense/testdata/wycheproof/` to understand all active security, codec, and cryptographic conformance requirements.
- Never remove, bypass, or weaken `defense.Guard`, `ExecutionGrant`, `state_fence.go`, `state_envelope.go`, `calibration_seal.go`, `prompt_seal.go`, `contracts/ivkp/v1/`, or `tools/ci/`.
- Verify every change with `python tools/ci/run-affected-contracts.py`.
