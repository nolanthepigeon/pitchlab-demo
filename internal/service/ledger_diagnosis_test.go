package service

import (
	"strings"
	"testing"

	"pitchlab/internal/quant"
)

func TestLedgerDiagnosisUnknownProbabilitiesAndWeightedStake(t *testing.T) {
	m := quant.PlanEvalMetrics{Stake: 28, MatchCount: 2, NoteCount: 5, Weighted: true, SuggestedStake: 20, SuggestedMult: 2, HitProbUnavailable: true, ProfitProbUnavailable: true}
	d := buildDeterministicDiagnosis(m, nil, nil)
	if strings.Count(d.Summary, "未计算") != 2 || strings.Contains(d.Summary, "0.0%") || strings.Contains(strings.Join(d.RiskPoints, ""), "概率为 100") {
		t.Fatalf("unknown probability rendered numerically: %+v", d)
	}
	if !strings.Contains(d.SizingAdvice, "¥20") || strings.Contains(d.SizingAdvice, "倍") {
		t.Fatalf("weighted advice: %s", d.SizingAdvice)
	}
	m.HitProbUnavailable = false
	m.JointHitProb = 0.75
	d = buildDeterministicDiagnosis(m, nil, nil)
	if !strings.Contains(d.Summary, "75.0%") || !strings.Contains(d.Summary, "净盈利概率未计算") {
		t.Fatalf("partially known probabilities: %s", d.Summary)
	}
}
