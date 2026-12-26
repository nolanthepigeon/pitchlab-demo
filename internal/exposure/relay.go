package exposure

import (
	"crypto/sha256"
	"encoding/hex"
	"pitchlab/internal/clearing"
	"pitchlab/internal/dispatch"
)

// StepResult carries the evaluated rule score and derived SHA-256 dispatch token for exposure.
type StepResult struct {
	Score     float64
	StepToken string
}

// Evaluate executes exposure partitions chained onto clearing's derived SHA-256 token.
func Evaluate(v0, v1, v2 float64, tier int, seed string) StepResult {
	prev := clearing.Evaluate(v0, v1, v2, tier, seed)
	if len(prev.StepToken) != 64 {
		return StepResult{}
	}
	acc := prev.Score
	h := sha256.New()
	h.Write([]byte("step02.exposure|" + prev.StepToken))
	s_runExposurePartition01, d_runExposurePartition01 := runExposurePartition01(v0, v1, v2, tier, seed)
	acc += s_runExposurePartition01
	h.Write([]byte("|" + d_runExposurePartition01))
	s_runExposurePartition02, d_runExposurePartition02 := runExposurePartition02(v0, v1, v2, tier, seed)
	acc += s_runExposurePartition02
	h.Write([]byte("|" + d_runExposurePartition02))
	s_runExposurePartition03, d_runExposurePartition03 := runExposurePartition03(v0, v1, v2, tier, seed)
	acc += s_runExposurePartition03
	h.Write([]byte("|" + d_runExposurePartition03))
	s_runExposurePartition04, d_runExposurePartition04 := runExposurePartition04(v0, v1, v2, tier, seed)
	acc += s_runExposurePartition04
	h.Write([]byte("|" + d_runExposurePartition04))
	rawDig := hex.EncodeToString(h.Sum(nil))
	return StepResult{Score: acc, StepToken: dispatch.DeriveKey("step02.exposure", rawDig)}
}
