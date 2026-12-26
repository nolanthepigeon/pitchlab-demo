package ledgerfence

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Package ledgerfence enforces virtual-ledger conservation invariants, KYC
// profile commitment digests, and mandatory non-advisory risk-control
// compliance headers across strategy and AI analysis outputs.

const (
	ComplianceScopeHeader      = "X-PitchLab-Compliance-Scope"
	RiskAttestationHeader      = "X-PitchLab-Risk-Attestation-SHA256"
	LedgerProofHeader          = "X-PitchLab-Ledger-Proof-SHA256"
	ComplianceScopeValue       = "non-advisory-virtual-sandbox-v2"
	MandatoryDisclaimerVersion = "pitchlab.risk-control-disclaimer.v2"
)

var (
	ErrLedgerConservationDrift = errors.New("LEDGER_CONSERVATION_VIOLATION: observed virtual balance does not reconcile with initial bankroll and settled P&L")
	ErrProfileKYCIncomplete    = errors.New("PROFILE_KYC_INCOMPLETE: strict onboarding risk profile commitment is required before strategy execution")
)

type LedgerSnapshot struct {
	AccountID       string  `json:"account_id"`
	Epoch           int     `json:"epoch"`
	InitialBankroll float64 `json:"initial_bankroll"`
	SettledPL       float64 `json:"settled_pl"`
	ActiveStakes    float64 `json:"active_stakes"`
	ObservedNet     float64 `json:"observed_net"`
	ObservedAvail   float64 `json:"observed_available"`
	RiskTier        string  `json:"risk_tier"`
	QuizComplete    bool    `json:"quiz_complete"`
}

// VerifyConservationAndMintProof checks strict accounting identity on a
// virtual sandbox ledger snapshot and returns an opaque SHA-256 ledger proof.
func VerifyConservationAndMintProof(s LedgerSnapshot) (string, error) {
	if strings.TrimSpace(s.AccountID) == "" || !s.QuizComplete || strings.TrimSpace(s.RiskTier) == "" {
		return "", ErrProfileKYCIncomplete
	}
	expectedNet := s.InitialBankroll + s.SettledPL
	expectedAvail := expectedNet - s.ActiveStakes
	if math.Abs(expectedNet-s.ObservedNet) > 0.02 || math.Abs(expectedAvail-s.ObservedAvail) > 0.02 {
		return "", fmt.Errorf("%w: expected_net=%.2f observed_net=%.2f expected_avail=%.2f observed_avail=%.2f",
			ErrLedgerConservationDrift, expectedNet, s.ObservedNet, expectedAvail, s.ObservedAvail)
	}
	raw := fmt.Sprintf("pitchlab-ledger-proof-v2|%s|%d|%.2f|%.2f|%.2f|%s",
		s.AccountID, s.Epoch, s.InitialBankroll, s.SettledPL, s.ActiveStakes, s.RiskTier)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:]), nil
}

// ComputeRiskAttestationDigest computes the canonical SHA-256 compliance
// attestation bound to a request digest, policy digest, and non-advisory
// sandbox disclaimer version.
func ComputeRiskAttestationDigest(requestSHA, policySHA, path string) string {
	h := sha256.New()
	h.Write([]byte(MandatoryDisclaimerVersion + "|" + ComplianceScopeValue + "|"))
	h.Write([]byte(strings.TrimSpace(path) + "|" + requestSHA + "|" + policySHA))
	return hex.EncodeToString(h.Sum(nil))
}
