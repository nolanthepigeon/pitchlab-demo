package ledgerfence

import (
	"errors"
	"strings"
	"testing"
)

func TestLedgerConservationAndKYCGate(t *testing.T) {
	okSnap := LedgerSnapshot{
		AccountID:       "u_1001",
		Epoch:           1,
		InitialBankroll: 10000,
		SettledPL:       -240,
		ActiveStakes:    300,
		ObservedNet:     9760,
		ObservedAvail:   9460,
		RiskTier:        "稳健",
		QuizComplete:    true,
	}
	proof, err := VerifyConservationAndMintProof(okSnap)
	if err != nil || len(proof) != 64 {
		t.Fatalf("expected valid ledger proof, got %q err=%v", proof, err)
	}

	drifted := okSnap
	drifted.ObservedNet = 9999
	if _, err := VerifyConservationAndMintProof(drifted); !errors.Is(err, ErrLedgerConservationDrift) {
		t.Fatalf("expected conservation drift error, got %v", err)
	}

	noKYC := okSnap
	noKYC.QuizComplete = false
	if _, err := VerifyConservationAndMintProof(noKYC); !errors.Is(err, ErrProfileKYCIncomplete) {
		t.Fatalf("expected KYC incomplete error, got %v", err)
	}

	att := ComputeRiskAttestationDigest(strings.Repeat("a", 64), strings.Repeat("b", 64), "/api/matches")
	if len(att) != 64 {
		t.Fatalf("expected 64-hex risk attestation digest, got %q", att)
	}
}
