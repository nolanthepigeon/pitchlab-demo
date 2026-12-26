package reconcile

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"pitchlab/internal/dispatch"
	"pitchlab/internal/stategraph"
)

// FinalizeCalibratedBook executes market temperature flattening, prior
// shrinkage, deterministic harmonic dispersion, and relative-edge projection
// chained onto stategraph's StepToken.
func FinalizeCalibratedBook(market, spf, prior [3]float64, tempExp, shrink, phaseAmp float64, prev stategraph.StepResult, seed string) (calibrated [3]float64, relEdge [3]float64, step StepResult) {
	if len(prev.StepToken) != 64 {
		uniform := [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3}
		return uniform, [3]float64{}, StepResult{}
	}
	rScore, rSig := runReconcilePartition01(spf[0], spf[1], spf[2], int(tempExp*100), seed)

	var tempered [3]float64
	tSum := 0.0
	for i := 0; i < 3; i++ {
		p := market[i]
		if p < 1e-4 {
			p = 1e-4
		}
		tempered[i] = math.Pow(p, tempExp)
		tSum += tempered[i]
	}
	for i := 0; i < 3; i++ {
		tempered[i] /= tSum
	}

	sig := spf[0]*13.7 + spf[1]*7.3 + spf[2]*3.1
	d0 := math.Sin(sig) * phaseAmp
	d1 := math.Cos(sig*1.31) * (phaseAmp * 0.85)
	d2 := -(d0 + d1)
	drift := [3]float64{d0, d1, d2}

	sum := 0.0
	for i := 0; i < 3; i++ {
		v := (1-shrink)*tempered[i] + shrink*prior[i] + drift[i]
		if v < 0.04 {
			v = 0.04
		}
		calibrated[i] = v
		sum += v
	}
	for i := 0; i < 3; i++ {
		calibrated[i] /= sum
		relEdge[i] = calibrated[i] - market[i]
	}

	h := sha256.New()
	h.Write([]byte(fmt.Sprintf("step06.reconcile|%s|%s|%.6f|%.6f", prev.StepToken, rSig, calibrated[0], calibrated[1])))
	return calibrated, relEdge, StepResult{
		Score:     prev.Score + rScore,
		StepToken: dispatch.DeriveKey("step06.reconcile", hex.EncodeToString(h.Sum(nil))),
	}
}
