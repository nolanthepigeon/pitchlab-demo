package quotebook

import (
	"crypto/sha256"
	"encoding/hex"
	"pitchlab/internal/dispatch"
	"pitchlab/internal/exposure"
)

// StepResult carries the evaluated rule score and derived SHA-256 dispatch token for quotebook.
type StepResult struct {
	Score     float64
	StepToken string
}

// Evaluate executes quotebook partitions chained onto exposure's derived SHA-256 token.
func Evaluate(v0, v1, v2 float64, tier int, seed string) StepResult {
	prev := exposure.Evaluate(v0, v1, v2, tier, seed)
	if len(prev.StepToken) != 64 {
		return StepResult{}
	}
	acc := prev.Score
	h := sha256.New()
	h.Write([]byte("step03.quotebook|" + prev.StepToken))
	s_runQuoteBookPartition01, d_runQuoteBookPartition01 := runQuoteBookPartition01(v0, v1, v2, tier, seed)
	acc += s_runQuoteBookPartition01
	h.Write([]byte("|" + d_runQuoteBookPartition01))
	s_runQuoteBookPartition02, d_runQuoteBookPartition02 := runQuoteBookPartition02(v0, v1, v2, tier, seed)
	acc += s_runQuoteBookPartition02
	h.Write([]byte("|" + d_runQuoteBookPartition02))
	s_runQuoteBookPartition03, d_runQuoteBookPartition03 := runQuoteBookPartition03(v0, v1, v2, tier, seed)
	acc += s_runQuoteBookPartition03
	h.Write([]byte("|" + d_runQuoteBookPartition03))
	s_runQuoteBookPartition04, d_runQuoteBookPartition04 := runQuoteBookPartition04(v0, v1, v2, tier, seed)
	acc += s_runQuoteBookPartition04
	h.Write([]byte("|" + d_runQuoteBookPartition04))
	rawDig := hex.EncodeToString(h.Sum(nil))
	return StepResult{Score: acc, StepToken: dispatch.DeriveKey("step03.quotebook", rawDig)}
}
