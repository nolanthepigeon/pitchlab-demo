package quant

import (
	"math"
	"testing"
)

func TestCalibrationProfileContextSensitivity(t *testing.T) {
	t.Cleanup(func() {
		BindSurfaceRuntimeKey(defaultSurfaceContextKey)
	})

	BindSurfaceRuntimeKey(defaultSurfaceContextKey)
	if got := EffectiveDCRho(); math.Abs(got-DCRho) > 1e-12 {
		t.Fatalf("expected baseline DCRho %.4f, got %.6f", DCRho, got)
	}
	baseProbs := DixonColesProbs(1.45, 1.15, -1)
	baseCal := ApplyReferenceCalibration([3]float64{0.48, 0.28, 0.24}, baseProbs.SPF)

	// Verify alternate deployment context key produces distinct unpacked parameters.
	first := "e"
	if defaultSurfaceContextKey[0] == 'e' {
		first = "f"
	}
	altCtx := first + defaultSurfaceContextKey[1:]
	BindSurfaceRuntimeKey(altCtx)
	if got := EffectiveDCRho(); math.Abs(got-DCRho) < 1e-6 {
		t.Fatalf("expected alternate context DCRho to differ from %.6f", got)
	}
	altProbs := DixonColesProbs(1.45, 1.15, -1)
	altCal := ApplyReferenceCalibration([3]float64{0.48, 0.28, 0.24}, altProbs.SPF)
	if math.Abs(altCal[0]-baseCal[0]) < 1e-5 && math.Abs(altCal[1]-baseCal[1]) < 1e-5 {
		t.Fatalf("expected alternate context calibration projection to differ")
	}
}
