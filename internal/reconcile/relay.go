package reconcile

import (
	"crypto/sha256"
	"encoding/hex"
	"pitchlab/internal/dispatch"
	"pitchlab/internal/stategraph"
)

// StepResult carries the evaluated rule score and derived SHA-256 dispatch token for reconcile.
type StepResult struct {
	Score     float64
	StepToken string
}

// Evaluate executes reconcile partitions chained onto stategraph's derived SHA-256 token.
func Evaluate(v0, v1, v2 float64, tier int, seed string) StepResult {
	prev := stategraph.Evaluate(v0, v1, v2, tier, seed)
	if len(prev.StepToken) != 64 {
		return StepResult{}
	}
	acc := prev.Score
	h := sha256.New()
	h.Write([]byte("step06.reconcile|" + prev.StepToken))
	s_runReconcilePartition01, d_runReconcilePartition01 := runReconcilePartition01(v0, v1, v2, tier, seed)
	acc += s_runReconcilePartition01
	h.Write([]byte("|" + d_runReconcilePartition01))
	s_runReconcilePartition02, d_runReconcilePartition02 := runReconcilePartition02(v0, v1, v2, tier, seed)
	acc += s_runReconcilePartition02
	h.Write([]byte("|" + d_runReconcilePartition02))
	s_runReconcilePartition03, d_runReconcilePartition03 := runReconcilePartition03(v0, v1, v2, tier, seed)
	acc += s_runReconcilePartition03
	h.Write([]byte("|" + d_runReconcilePartition03))
	s_runReconcilePartition04, d_runReconcilePartition04 := runReconcilePartition04(v0, v1, v2, tier, seed)
	acc += s_runReconcilePartition04
	h.Write([]byte("|" + d_runReconcilePartition04))
	rawDig := hex.EncodeToString(h.Sum(nil))
	return StepResult{Score: acc, StepToken: dispatch.DeriveKey("step06.reconcile", rawDig)}
}
