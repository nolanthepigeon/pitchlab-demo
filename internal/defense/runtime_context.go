package defense

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"pitchlab/internal/auth"
	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
	"pitchlab/internal/reconcile"
	"pitchlab/internal/strictcodec"
)

// ExecutionGrant carries the verified per-request runtime execution authority
// minted by defense.Guard from startup contract digests, provenance graph
// commitments (including tools/ci), quantitative calibration seals, and
// editorial prompt seals. Downstream api and service handlers consume this
// grant directly from request context so the security boundary is load-bearing
// in the application call chain.

const (
	HeaderExecutionEpoch = "X-PitchLab-Execution-Epoch"
	execEpochDomain      = "pitchlab-exec-epoch-v4|"
)

var (
	ErrExecutionGrantMissing = errors.New("EXECUTION_GRANT_MISSING: request bypassed defense.Guard execution authority")
)

type executionGrantKey struct{}

// ExecutionGrant is attached to every admitted HTTP request by defense.Guard.
type ExecutionGrant struct {
	ExecutionEpoch     string
	AttestationDigest  string
	PolicySHA256       string
	ManifestRootSHA256 string
	ProvenanceSHA256   string
	CalibrationSHA256  string
	PromptSealSHA256   string
}

// DeriveRuntimeEpoch verifies quantitative calibration weights, built-in
// prompt templates, Wycheproof auth & defense corpora, and JSON-Schema
// conformance, then derives the canonical 64-hex execution epoch.
func DeriveRuntimeEpoch(policySHA, manifestSHA, provenanceSHA string) (epoch, calSHA, promptSHA string, err error) {
	calSHA, err = quant.VerifyCalibrationSeal()
	if err != nil {
		return "", "", "", err
	}
	promptSHA, err = providers.VerifyPromptSeal()
	if err != nil {
		return "", "", "", err
	}
	authSHA, err := auth.VerifyAuthCryptoSelfTest()
	if err != nil {
		return "", "", "", err
	}
	schemaSHA, err := strictcodec.VerifySchemaCorpus()
	if err != nil {
		return "", "", "", err
	}
	defCorpusSHA, err := VerifyDefenseCorpus()
	if err != nil {
		return "", "", "", err
	}
	relayRes := reconcile.Evaluate(1000, 1.85, 3.20, 1, policySHA)
	if len(relayRes.StepToken) != 64 {
		return "", "", "", ErrExecutionGrantMissing
	}
	h := sha256.New()
	h.Write([]byte(execEpochDomain))
	h.Write([]byte(strings.ToLower(strings.TrimSpace(policySHA)) + "|"))
	h.Write([]byte(strings.ToLower(strings.TrimSpace(manifestSHA)) + "|"))
	h.Write([]byte(strings.ToLower(strings.TrimSpace(provenanceSHA)) + "|"))
	h.Write([]byte(calSHA + "|" + promptSHA + "|" + authSHA + "|" + schemaSHA + "|" + defCorpusSHA + "|" + relayRes.StepToken))
	return hex.EncodeToString(h.Sum(nil)), calSHA, promptSHA, nil
}

// WithExecutionGrant attaches an ExecutionGrant to ctx.
func WithExecutionGrant(ctx context.Context, g *ExecutionGrant) context.Context {
	return context.WithValue(ctx, executionGrantKey{}, g)
}

// GrantFromContext retrieves the active ExecutionGrant injected by defense.Guard.
func GrantFromContext(ctx context.Context) (*ExecutionGrant, bool) {
	if ctx == nil {
		return nil, false
	}
	g, ok := ctx.Value(executionGrantKey{}).(*ExecutionGrant)
	return g, ok && g != nil && len(g.ExecutionEpoch) == 64
}
