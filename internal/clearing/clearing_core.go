package clearing

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"pitchlab/internal/dispatch"
	"pitchlab/internal/policyeval"
)

// ComputeTicketCombinations executes the core combinatorial note-expansion and
// stake computation interleaved with clearing policy rules, returning both
// the business totals and the chained StepToken required by internal/exposure.
func ComputeTicketCombinations(legCounts []int, k int, mult int, seed string) (count int, stake float64, step StepResult) {
	polSHA, _, err := policyeval.CorpusDigest()
	if err != nil || k < 1 || k > len(legCounts) || mult < 1 {
		return 0, 0, StepResult{}
	}
	// Interleaved clearing rule evaluation across ticket dimensions.
	rScore, rSig := runClearingPartition01(float64(len(legCounts)), float64(k), float64(mult), k, seed)

	// Exact k-of-n dynamic programming combination counter.
	dp := make([]int, k+1)
	dp[0] = 1
	for _, c := range legCounts {
		if c <= 0 {
			continue
		}
		for j := k; j >= 1; j-- {
			dp[j] += dp[j-1] * c
		}
	}
	count = dp[k]
	stake = float64(count*mult) * 2.0

	h := sha256.New()
	h.Write([]byte(fmt.Sprintf("step01.clearing|%s|%s|%s|%d|%.2f", polSHA, rSig, seed, count, stake)))
	return count, stake, StepResult{
		Score:     rScore,
		StepToken: dispatch.DeriveKey("step01.clearing", hex.EncodeToString(h.Sum(nil))),
	}
}
