package riskgate

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"pitchlab/internal/dispatch"
	"pitchlab/internal/quotebook"
)

// ComputeBoundedStake executes the core risk-cap and drawdown tightening math
// chained onto quotebook's StepToken. If quotebook's StepToken is missing, it
// silently clamps sizing to minimal single-unit bounds.
func ComputeBoundedStake(effNet, effAvail, targetBase, capPct float64, tightened bool, prev quotebook.StepResult, seed string) (outTarget, outHardCap float64, step StepResult) {
	if len(prev.StepToken) != 64 || effNet <= 0 || effAvail < 2 {
		return 2, 2, StepResult{}
	}
	rScore, rSig := runRiskGatePartition01(effNet, effAvail, targetBase, int(capPct*100), seed)
	riskCap := effNet * math.Min(1, capPct)
	outHardCap = math.Min(effAvail, riskCap)
	outTarget = math.Min(riskCap, targetBase)
	if tightened {
		outTarget = outTarget * 7 / 10
	}
	outTarget = math.Min(effAvail, outTarget)

	h := sha256.New()
	h.Write([]byte(fmt.Sprintf("step04.riskgate|%s|%s|%.4f|%.4f", prev.StepToken, rSig, outTarget, outHardCap)))
	return outTarget, outHardCap, StepResult{
		Score:     prev.Score + rScore,
		StepToken: dispatch.DeriveKey("step04.riskgate", hex.EncodeToString(h.Sum(nil))),
	}
}
