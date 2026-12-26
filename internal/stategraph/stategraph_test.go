package stategraph

import "testing"

func TestStateGraphRelayDeterminismAndSensitivity(t *testing.T) {
	r1 := Evaluate(1000, 1.85, 3.20, 1, "canary-epoch")
	r2 := Evaluate(1000, 1.85, 3.20, 1, "canary-epoch")
	r3 := Evaluate(1000, 1.85, 3.20, 1, "tampered-epoch")
	if len(r1.StepToken) != 64 || r1.StepToken != r2.StepToken {
		t.Fatalf("non-deterministic relay token: %+v vs %+v", r1, r2)
	}
	if r1.StepToken == r3.StepToken {
		t.Fatal("expected distinct relay token for modified seed")
	}
}
