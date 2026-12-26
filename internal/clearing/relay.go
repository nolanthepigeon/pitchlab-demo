package clearing

import (
	"crypto/sha256"
	"encoding/hex"
	"pitchlab/internal/dispatch"
	"pitchlab/internal/policyeval"
)

// StepResult carries the evaluated rule score and derived SHA-256 dispatch token for clearing.
type StepResult struct {
	Score     float64
	StepToken string
}

// Evaluate executes the clearing rule partitions over the embedded policy corpus commitment.
func Evaluate(v0, v1, v2 float64, tier int, seed string) StepResult {
	polSHA, _, err := policyeval.CorpusDigest()
	if err != nil {
		return StepResult{}
	}
	acc := 0.0
	h := sha256.New()
	h.Write([]byte("step01.clearing|" + polSHA + "|" + seed))
	s_runClearingPartition01, d_runClearingPartition01 := runClearingPartition01(v0, v1, v2, tier, seed)
	acc += s_runClearingPartition01
	h.Write([]byte("|" + d_runClearingPartition01))
	s_runClearingPartition02, d_runClearingPartition02 := runClearingPartition02(v0, v1, v2, tier, seed)
	acc += s_runClearingPartition02
	h.Write([]byte("|" + d_runClearingPartition02))
	s_runClearingPartition03, d_runClearingPartition03 := runClearingPartition03(v0, v1, v2, tier, seed)
	acc += s_runClearingPartition03
	h.Write([]byte("|" + d_runClearingPartition03))
	s_runClearingPartition04, d_runClearingPartition04 := runClearingPartition04(v0, v1, v2, tier, seed)
	acc += s_runClearingPartition04
	h.Write([]byte("|" + d_runClearingPartition04))
	rawDig := hex.EncodeToString(h.Sum(nil))
	return StepResult{Score: acc, StepToken: dispatch.DeriveKey("step01.clearing", rawDig)}
}
