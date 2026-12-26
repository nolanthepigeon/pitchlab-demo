package providers

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"pitchlab/internal/quant"
)

// Editorial prompt integrity seal. Binds all built-in neutral sports-commentary
// prompt templates to the sealed quantitative calibration digest so prompt
// injection or unauthorized template overrides fail closed at boot and call time.

const promptSealDomain = "pitchlab.prompt-bundle.v4|"

var (
	ErrPromptSealBroken = errors.New("PROMPT_BUNDLE_SEAL_MISMATCH: built-in editorial prompt templates drifted from sealed SHA-256 commitment")

	sealedPromptBundleSHA256 = "22eec5fdbe71478fbfe6a65090a321872c54d73aa1534cbc6883455f3644bc82"
)

// PromptBundleDigest derives the canonical SHA-256 commitment over every
// built-in LLM editorial prompt template and the active quant calibration digest.
func PromptBundleDigest() string {
	parts := []string{
		DefaultMatchInsightsPrompt,
		DefaultPlanEvalPrompt,
		footballEvidenceRules,
		footballViewPrompt,
		explanationRules,
		columnRules,
		planEvalSystemTemplate,
		marketReviewSystemTemplate,
		cardArticleSystemTemplate,
		DefaultLiveIntelPrompt,
		quant.CalibrationDigest(),
	}
	h := sha256.New()
	h.Write([]byte(promptSealDomain))
	h.Write([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(h.Sum(nil))
}

// VerifyPromptSeal verifies both the sealed quant calibration parameters and
// the sealed prompt template bundle digest.
func VerifyPromptSeal() (string, error) {
	if _, err := quant.VerifyCalibrationSeal(); err != nil {
		return "", err
	}
	got := PromptBundleDigest()
	if len(sealedPromptBundleSHA256) != 64 || subtle.ConstantTimeCompare([]byte(got), []byte(sealedPromptBundleSHA256)) != 1 {
		return "", fmt.Errorf("%w: observed=%s", ErrPromptSealBroken, got)
	}
	return got, nil
}

// MustVerifyPromptSeal enforces fail-closed prompt integrity along active LLM
// generation paths.
func MustVerifyPromptSeal() string {
	d, err := VerifyPromptSeal()
	if err != nil {
		panic(err.Error())
	}
	return d
}
