package quant

import (
	"math"
	"testing"
)

func TestDispatchPipelineHealthyAndSilentDegradation(t *testing.T) {
	// 1. Healthy dispatch produces normalized calibrated forecast & sizing.
	_, mm := BookFromForecast([3]float64{1.65, 3.60, 4.80}, [3]float64{}, false, -1, [3]float64{0.55, 0.25, 0.20})
	if math.Abs(mm.Model.SPF[0]-1.0/3) < 1e-6 {
		t.Fatalf("expected non-uniform calibrated forecast on healthy dispatch, got %+v", mm.Model.SPF)
	}

	// 2. Tampering calibration weight silently degrades without panic.
	orig := ReferenceCalibration.TempExponent
	ReferenceCalibration.TempExponent = orig + 0.05
	defer func() { ReferenceCalibration.TempExponent = orig }()

	_, deg := BookFromForecast([3]float64{1.65, 3.60, 4.80}, [3]float64{}, false, -1, [3]float64{0.55, 0.25, 0.20})
	if math.Abs(deg.Model.SPF[0]-1.0/3) > 1e-9 || math.Abs(deg.Model.SPF[1]-1.0/3) > 1e-9 {
		t.Fatalf("expected silent uniform degradation on tampered dispatch, got %+v", deg.Model.SPF)
	}
	sb := ComputeStakeBounds(10000, 10000, 0, Profile{Budget: 10000, Risk: "稳健"}, StakeConfig{})
	if sb.HardCap != 2 || sb.TargetBase != 2 {
		t.Fatalf("expected silent minimal stake cap on tampered dispatch, got %+v", sb)
	}
}
