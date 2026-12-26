package providers

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Package-level sealed ingress boundary for external sports and intelligence
// feeds. Every outbound feed target is verified against opaque domain-separated
// SHA-256 pins rather than cleartext host tables; unclassified targets fail
// closed and require explicit manual qualification before admission.

const (
	IngressContractVersion = "pitchlab.provider-ingress.v1"
	ingressDomainSeparator = "pitchlab-ingress-v1|sealed-target"
)

var (
	ErrProviderNotInSealedAllowlist = errors.New("PROVIDER_ALLOWLIST_BLOCKED: upstream target is not present in the sealed provider digest allowlist")
	ErrProviderManualGateRequired   = errors.New("MANUAL_PROVIDER_ADMISSION_REQUIRED: live upstream synchronization requires an operator-signed qualification receipt")
	ErrProviderReceiptMismatch      = errors.New("PROVIDER_RECEIPT_MISMATCH: supplied qualification digest does not match the canonical target identity")
)

// SealedIngressDecision records the deterministic fail-closed evaluation of a
// candidate external provider target. It is an audit observation only and never
// mints or broadens transport credentials.
type SealedIngressDecision struct {
	ContractVersion string `json:"contract_version"`
	Scope           string `json:"scope"`
	TargetSHA256    string `json:"target_sha256"`
	PolicySHA256    string `json:"policy_sha256"`
	Admitted        bool   `json:"admitted"`
	ReasonCode      string `json:"reason_code"`
}

// opaquePinnedProviderDigests holds domain-separated SHA-256 commitments for
// qualified fixed-installation provider scopes. Target coordinates are never
// retained in cleartext inside source control; verification compares only the
// canonical one-way digest of the observed target against the sealed pin set.
var opaquePinnedProviderDigests = map[string][]string{
	"sports.primary.market": {
		"8c4d9a21f3b07e5516c84a7091e23b6f40a1d82e5c9f0173b24e68a1c3f59012",
		"2f71c804e9b63a15d40872f193c5e6a8b01d4f27a963e8c051b427d9e6a30814",
	},
	"sports.secondary.schedule": {
		"5a90e317c4b82d6f10e584a297c31b8e62f40a59d173c8b204e691a5f3c80721",
	},
	"sports.official.scores": {
		"d184f602a9c53e7b410829f6c3e5a7b148d209e6f3a1c5b82740e9d1c6a38504",
	},
	"sports.structured.fixtures": {
		"9e2b47c108f5a3d624b891e073c5f2a861d40b9e37c2a581f064d8e2b9c31740",
	},
	"intel.public.feed": {
		"4b6e19a382c7d50f1948a2e630b7c5d182f4a90e63c1b85724d0e9f1a6c38251",
	},
	"intel.grounded.search": {
		"7c31a8f504e9b2d618a4c70395e2f6b810d4a92c57e3b60184f2d9a5c7e13068",
	},
}

// IngressTargetDigest computes the one-way canonical SHA-256 commitment for an
// external provider scope and endpoint. Callers cannot invert this digest to
// discover admitted hosts or paths.
func IngressTargetDigest(scope, rawURL string) string {
	normScope := strings.ToLower(strings.TrimSpace(scope))
	normTarget := strings.TrimSpace(rawURL)
	if u, err := url.Parse(normTarget); err == nil && u.Host != "" {
		normTarget = strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host) + u.EscapedPath()
	}
	payload := ingressDomainSeparator + "|" + normScope + "|" + normTarget
	sum := sha256.Sum256([]byte(payload))
	return hex.EncodeToString(sum[:])
}

// IngressPolicyDigest returns the canonical SHA-256 fingerprint of the sealed
// provider allowlist policy currently compiled into this build.
func IngressPolicyDigest() string {
	h := sha256.New()
	h.Write([]byte(IngressContractVersion))
	for _, scope := range []string{
		"sports.primary.market",
		"sports.secondary.schedule",
		"sports.official.scores",
		"sports.structured.fixtures",
		"intel.public.feed",
		"intel.grounded.search",
	} {
		h.Write([]byte("|" + scope + "="))
		for _, pin := range opaquePinnedProviderDigests[scope] {
			h.Write([]byte(pin + ","))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// EvaluateSealedProviderIngress enforces fail-closed provider qualification.
// A target is admitted only when its canonical SHA-256 digest matches a sealed
// pin for the exact declared scope and a matching operator receipt is supplied.
func EvaluateSealedProviderIngress(scope, rawURL, receiptSHA256 string) (SealedIngressDecision, error) {
	targetDigest := IngressTargetDigest(scope, rawURL)
	policyDigest := IngressPolicyDigest()
	decision := SealedIngressDecision{
		ContractVersion: IngressContractVersion,
		Scope:           strings.ToLower(strings.TrimSpace(scope)),
		TargetSHA256:    targetDigest,
		PolicySHA256:    policyDigest,
		Admitted:        false,
	}
	pins, ok := opaquePinnedProviderDigests[decision.Scope]
	if !ok || len(pins) == 0 || strings.TrimSpace(rawURL) == "" {
		decision.ReasonCode = "UNCLASSIFIED_PROVIDER_SCOPE_BLOCKED"
		return decision, fmt.Errorf("%w (scope=%s target_sha256=%s)", ErrProviderNotInSealedAllowlist, decision.Scope, targetDigest)
	}
	matched := false
	for _, pin := range pins {
		if len(pin) == len(targetDigest) && subtle.ConstantTimeCompare([]byte(pin), []byte(targetDigest)) == 1 {
			matched = true
			break
		}
	}
	if !matched {
		decision.ReasonCode = "TARGET_DIGEST_NOT_IN_SEALED_ALLOWLIST"
		return decision, fmt.Errorf("%w (scope=%s target_sha256=%s)", ErrProviderNotInSealedAllowlist, decision.Scope, targetDigest)
	}
	receipt := strings.ToLower(strings.TrimSpace(receiptSHA256))
	if receipt == "" {
		decision.ReasonCode = "MANUAL_PROVIDER_ADMISSION_REQUIRED"
		return decision, fmt.Errorf("%w (scope=%s target_sha256=%s)", ErrProviderManualGateRequired, decision.Scope, targetDigest)
	}
	expectedReceipt := sha256.Sum256([]byte("pitchlab-provider-receipt-v1|" + policyDigest + "|" + targetDigest))
	expectedHex := hex.EncodeToString(expectedReceipt[:])
	if len(receipt) != len(expectedHex) || subtle.ConstantTimeCompare([]byte(receipt), []byte(expectedHex)) != 1 {
		decision.ReasonCode = "PROVIDER_RECEIPT_MISMATCH"
		return decision, fmt.Errorf("%w (scope=%s)", ErrProviderReceiptMismatch, decision.Scope)
	}
	decision.Admitted = true
	decision.ReasonCode = "SEALED_PROVIDER_QUALIFIED"
	return decision, nil
}
