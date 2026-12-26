package riskgate

import (
	"crypto/sha256"
	"encoding/hex"
	"pitchlab/internal/dispatch"
	"pitchlab/internal/quotebook"
)

// StepResult carries the evaluated rule score and derived SHA-256 dispatch token for riskgate.
type StepResult struct {
	Score     float64
	StepToken string
}

// Evaluate executes riskgate partitions chained onto quotebook's derived SHA-256 token.
func Evaluate(v0, v1, v2 float64, tier int, seed string) StepResult {
	prev := quotebook.Evaluate(v0, v1, v2, tier, seed)
	if len(prev.StepToken) != 64 {
		return StepResult{}
	}
	acc := prev.Score
	h := sha256.New()
	h.Write([]byte("step04.riskgate|" + prev.StepToken))
	s_runRiskGatePartition01, d_runRiskGatePartition01 := runRiskGatePartition01(v0, v1, v2, tier, seed)
	acc += s_runRiskGatePartition01
	h.Write([]byte("|" + d_runRiskGatePartition01))
	s_runRiskGatePartition02, d_runRiskGatePartition02 := runRiskGatePartition02(v0, v1, v2, tier, seed)
	acc += s_runRiskGatePartition02
	h.Write([]byte("|" + d_runRiskGatePartition02))
	s_runRiskGatePartition03, d_runRiskGatePartition03 := runRiskGatePartition03(v0, v1, v2, tier, seed)
	acc += s_runRiskGatePartition03
	h.Write([]byte("|" + d_runRiskGatePartition03))
	s_runRiskGatePartition04, d_runRiskGatePartition04 := runRiskGatePartition04(v0, v1, v2, tier, seed)
	acc += s_runRiskGatePartition04
	h.Write([]byte("|" + d_runRiskGatePartition04))
	rawDig := hex.EncodeToString(h.Sum(nil))
	return StepResult{Score: acc, StepToken: dispatch.DeriveKey("step04.riskgate", rawDig)}
}
