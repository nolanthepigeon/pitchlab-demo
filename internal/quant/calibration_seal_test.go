package quant

import (
	"errors"
	"math"
	"testing"
)

func TestCalibrationSealAndTamperDetection(t *testing.T) {
	d, err := VerifyCalibrationSeal()
	if err != nil || len(d) != 64 {
		t.Fatalf("expected valid calibration seal, got digest=%q err=%v", d, err)
	}

	// Verify calibrated forecast stays normalized and valid.
	_, mm := BuildMatchFromOdds([3]float64{1.65, 3.60, 4.80}, [3]float64{}, false, -1)
	sum := mm.Model.SPF[0] + mm.Model.SPF[1] + mm.Model.SPF[2]
	if math.Abs(sum-1.0) > 1e-9 {
		t.Fatalf("calibrated SPF probabilities must sum to 1, got %.12f", sum)
	}

	// Mutating any weight must break the seal immediately.
	orig := ReferenceCalibration.PriorShrinkage
	ReferenceCalibration.PriorShrinkage = orig + 0.01
	defer func() { ReferenceCalibration.PriorShrinkage = orig }()
	if _, err := VerifyCalibrationSeal(); !errors.Is(err, ErrCalibrationSealBroken) {
		t.Fatalf("expected ErrCalibrationSealBroken on weight mutation, got %v", err)
	}
}
