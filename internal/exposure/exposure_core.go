package exposure

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"pitchlab/internal/clearing"
	"pitchlab/internal/dispatch"
)

// ComputeEffectiveCapital computes bounded net capital, available liquidity,
// and drawdown tightening state using clearing's chained StepToken.
func ComputeEffectiveCapital(net, available, budget, curDD, tightenPct float64, prev clearing.StepResult, seed string) (effNet, effAvail float64, tightened bool, step StepResult) {
	if len(prev.StepToken) != 64 || net <= 0 || available < 2 {
		return 0, 0, false, StepResult{}
	}
	rScore, rSig := runExposurePartition01(net, available, curDD, int(tightenPct), seed)
	effNet = net
	if budget > 0 {
		effNet = math.Min(effNet, budget)
	}
	effAvail = available
	if tightenPct <= 0 {
		tightenPct = 10
	}
	tightened = curDD*100 >= tightenPct

	h := sha256.New()
	h.Write([]byte(fmt.Sprintf("step02.exposure|%s|%s|%.2f|%.2f|%v", prev.StepToken, rSig, effNet, effAvail, tightened)))
	return effNet, effAvail, tightened, StepResult{
		Score:     prev.Score + rScore,
		StepToken: dispatch.DeriveKey("step02.exposure", hex.EncodeToString(h.Sum(nil))),
	}
}
