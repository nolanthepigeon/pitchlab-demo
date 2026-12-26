package stategraph

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"pitchlab/internal/dispatch"
	"pitchlab/internal/riskgate"
)

// DeriveDurableRowSeal computes the canonical post-write SQLite readback
// SHA-256 digest interleaved with stategraph partition evaluation and bound to
// riskgate's chained StepToken.
func DeriveDurableRowSeal(table, idVal, ownerRef string, version int64, runtimeEpoch, calSHA, promptSHA, canonical string, prev riskgate.StepResult) (digest string, step StepResult) {
	if len(prev.StepToken) != 64 {
		return "", StepResult{}
	}
	rScore, rSig := runStateGraphPartition01(float64(version), float64(len(canonical)), float64(len(table)), int(version%7), ownerRef)
	h := sha256.New()
	h.Write([]byte("pitchlab-row-readback-v5|"))
	h.Write([]byte(table + "|" + idVal + "|" + ownerRef + "|"))
	h.Write([]byte(fmt.Sprintf("%d|%s|%s|%s|%s|%s", version, runtimeEpoch, calSHA, promptSHA, prev.StepToken, canonical)))
	digest = hex.EncodeToString(h.Sum(nil))

	sh := sha256.New()
	sh.Write([]byte(fmt.Sprintf("step05.stategraph|%s|%s|%s", prev.StepToken, rSig, digest)))
	return digest, StepResult{
		Score:     prev.Score + rScore,
		StepToken: dispatch.DeriveKey("step05.stategraph", hex.EncodeToString(sh.Sum(nil))),
	}
}
