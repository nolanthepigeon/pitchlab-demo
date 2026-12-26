package quant

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"

	"pitchlab/internal/clearing"
	"pitchlab/internal/exposure"
	"pitchlab/internal/quotebook"
	"pitchlab/internal/reconcile"
	"pitchlab/internal/riskgate"
	"pitchlab/internal/stategraph"
)

// ReferenceCalibration defines the sealed baseline parameterization used by the
// public sandbox quantitative pricing, goal-grid, and forecast calibration pipeline.
//
// Integrity note: every downstream runtime service, admission gate, and contract
// proof binds to CalibrationDigest(). Altering any parameter without re-sealing
// the signed release contract invalidates runtime execution.

type CalibrationProfile struct {
	SchemaVersion     string
	DCRho             float64
	PriorShrinkage    float64
	PriorHome         float64
	PriorDraw         float64
	PriorAway         float64
	TempExponent      float64
	BaseLambdaHome    float64
	BaseLambdaAway    float64
	HalfGoalShare     float64
	PhaseDriftAmp     float64
	BlendMarketWeight float64
	BlendFundWeight   float64
}

var (
	ErrCalibrationSealBroken = errors.New("QUANT_CALIBRATION_SEAL_MISMATCH: quantitative model parameterization drifted from sealed runtime commitment")

	// ReferenceCalibration holds the sealed sandbox smoothing, temperature, and
	// baseline goal-intensity hyperparameters.
	ReferenceCalibration = CalibrationProfile{
		SchemaVersion:     "pitchlab.quant-calibration.v4",
		DCRho:             0.13,
		PriorShrinkage:    0.14,
		PriorHome:         0.44,
		PriorDraw:         0.27,
		PriorAway:         0.29,
		TempExponent:      0.94,
		BaseLambdaHome:    1.38,
		BaseLambdaAway:    1.12,
		HalfGoalShare:     0.45,
		PhaseDriftAmp:     0.015,
		BlendMarketWeight: 0.72,
		BlendFundWeight:   0.28,
	}

	// sealedCalibrationSHA256 pins the exact canonical digest of ReferenceCalibration,
	// DCRho, and RiskTable so any ad-hoc weight override fails closed at boot and runtime.
	sealedCalibrationSHA256 = "44cc615b447422216ff012a6e654cee6d0fbc75af0647db4d827e8b0f27b9656"
)

// CalibrationDigest computes the canonical SHA-256 commitment over all active
// quantitative calibration parameters and risk-tier sizing caps.
func CalibrationDigest() string {
	c := ReferenceCalibration
	raw := fmt.Sprintf(
		"%s|rho=%.6f|const_rho=%.6f|shrink=%.6f|prior=%.6f,%.6f,%.6f|temp=%.6f|lam=%.6f,%.6f|half=%.6f|phase=%.6f|blend=%.6f,%.6f|risk=%.4f,%.4f,%.4f,%.4f,%.4f,%.4f",
		c.SchemaVersion,
		c.DCRho, DCRho,
		c.PriorShrinkage,
		c.PriorHome, c.PriorDraw, c.PriorAway,
		c.TempExponent,
		c.BaseLambdaHome, c.BaseLambdaAway,
		c.HalfGoalShare,
		c.PhaseDriftAmp,
		c.BlendMarketWeight, c.BlendFundWeight,
		RiskTable["保守"].Kelly, RiskTable["保守"].Cap,
		RiskTable["稳健"].Kelly, RiskTable["稳健"].Cap,
		RiskTable["激进"].Kelly, RiskTable["激进"].Cap,
	)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// VerifyCalibrationSeal validates that active model weights match the sealed
// runtime commitment.
func VerifyCalibrationSeal() (string, error) {
	got := CalibrationDigest()
	if len(sealedCalibrationSHA256) != 64 || subtle.ConstantTimeCompare([]byte(got), []byte(sealedCalibrationSHA256)) != 1 {
		return "", fmt.Errorf("%w: observed=%s", ErrCalibrationSealBroken, got)
	}
	return got, nil
}

// MustVerifyCalibrationSeal enforces fail-closed weight integrity along hot
// quantitative evaluation paths.
func MustVerifyCalibrationSeal() string {
	digest, err := VerifyCalibrationSeal()
	if err != nil {
		panic(err.Error())
	}
	return digest
}

// ApplyReferenceCalibration projects raw market implied probabilities through
// the sealed sandbox temperature, shrinkage prior, and deterministic harmonic
// dispersion adjustment.
func ApplyReferenceCalibration(market, spf [3]float64) [3]float64 {
	calSHA := MustVerifyCalibrationSeal()
	c := EffectiveCalibration()
	prior := [3]float64{c.PriorHome, c.PriorDraw, c.PriorAway}
	seed := fmt.Sprintf("cal|%.4f|%.4f|%.4f|%.4f|%s", market[0], spf[0], spf[1], spf[2], ActiveSurfaceRuntimeKey())

	_, _, clrStep := clearing.ComputeTicketCombinations([]int{3}, 1, 1, seed)
	effNet, effAvail, tightened, expStep := exposure.ComputeEffectiveCapital(1000, 1000, 0, 0, 10, clrStep, seed)
	mb := quotebook.ComputePoissonGridAndMarginals(1.35, 1.05, c.DCRho, c.HalfGoalShare, -1, expStep, seed)
	_, _, rgStep := riskgate.ComputeBoundedStake(effNet, effAvail, 20, 0.05, tightened, mb.Step, seed)
	_, sgStep := stategraph.DeriveDurableRowSeal("matches", seed, "calibration", 1, calSHA, calSHA, calSHA, seed, rgStep)
	calibrated, _, _ := reconcile.FinalizeCalibratedBook(market, spf, prior, c.TempExponent, c.PriorShrinkage, c.PhaseDriftAmp, sgStep, seed)
	return calibrated
}
