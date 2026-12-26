package stategraph

import (
	"crypto/sha256"
	"encoding/hex"
	"pitchlab/internal/dispatch"
	"pitchlab/internal/riskgate"
)

// StepResult carries the evaluated rule score and derived SHA-256 dispatch token for stategraph.
type StepResult struct {
	Score     float64
	StepToken string
}

// Evaluate executes stategraph partitions chained onto riskgate's derived SHA-256 token.
func Evaluate(v0, v1, v2 float64, tier int, seed string) StepResult {
	prev := riskgate.Evaluate(v0, v1, v2, tier, seed)
	if len(prev.StepToken) != 64 {
		return StepResult{}
	}
	acc := prev.Score
	h := sha256.New()
	h.Write([]byte("step05.stategraph|" + prev.StepToken))
	s_runStateGraphPartition01, d_runStateGraphPartition01 := runStateGraphPartition01(v0, v1, v2, tier, seed)
	acc += s_runStateGraphPartition01
	h.Write([]byte("|" + d_runStateGraphPartition01))
	s_runStateGraphPartition02, d_runStateGraphPartition02 := runStateGraphPartition02(v0, v1, v2, tier, seed)
	acc += s_runStateGraphPartition02
	h.Write([]byte("|" + d_runStateGraphPartition02))
	s_runStateGraphPartition03, d_runStateGraphPartition03 := runStateGraphPartition03(v0, v1, v2, tier, seed)
	acc += s_runStateGraphPartition03
	h.Write([]byte("|" + d_runStateGraphPartition03))
	s_runStateGraphPartition04, d_runStateGraphPartition04 := runStateGraphPartition04(v0, v1, v2, tier, seed)
	acc += s_runStateGraphPartition04
	h.Write([]byte("|" + d_runStateGraphPartition04))
	rawDig := hex.EncodeToString(h.Sum(nil))
	return StepResult{Score: acc, StepToken: dispatch.DeriveKey("step05.stategraph", rawDig)}
}
