package service_test

import (
	"context"
	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
	"testing"
)

func TestTrialSnapshotAndPoints(t *testing.T) {
	e, _ := newTestEngine(t)
	ctx := context.Background()
	u, err := e.RegisterUser(ctx, "test", "13800007793", quant.Profile{Budget: 10000, Target: 5, Family: 2, Answers: []int{1, 1, 1, 1, 1, 1, 1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.AdminGrantPoints(ctx, u.ID, -u.Points-1, "test"); err == nil {
		t.Fatal("overdraw adjustment accepted")
	}
	after, err := e.GetUserState(ctx, u.ID)
	if err != nil || after.Points != u.Points || len(after.Events) != len(u.Events) {
		t.Fatal("rejected adjustment changed history")
	}
	for i := 0; i < 2; i++ {
		order, _, err := e.CreateOrder(ctx, u.ID, "pkg_day", "", "wx")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = e.CompleteOrderIdempotent(ctx, order.ID, "test"); err != nil {
			t.Fatal(err)
		}
	}
	after, err = e.GetUserState(ctx, u.ID)
	if err != nil || len(after.Snapshots) != 1 || after.Snapshots[0].Net != u.Initial || !after.TrialDone || after.Epoch != u.Epoch {
		t.Fatal("first upgrade snapshot inconsistent")
	}
	if err = e.AdminUpdateCRM(ctx, u.ID, "agent", nil); err == nil {
		t.Fatal("protected user assigned to sales")
	}
}

func TestLLMStartupAndExplicitDisable(t *testing.T) {
	e, _ := newTestEngine(t)
	ctx := context.Background()
	cfg := e.Cfg
	cfg.LLMAPIKey = "test-only"
	cfg.LLMBaseURL = "https://provider.invalid/v1"
	cfg.LLMModel = "test-model"
	e.LLM = providers.NewLLMClient(cfg)
	eff := e.EffectiveLLMConfig(ctx)
	if !eff.Ready() || eff.Model != cfg.LLMModel || eff.BaseURL != cfg.LLMBaseURL {
		t.Fatal("startup settings ignored")
	}
	c, err := e.GetSystemConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	c.LLMEnabled = false
	if _, err = e.SaveSystemConfig(ctx, c); err != nil {
		t.Fatal(err)
	}
	if e.EffectiveLLMConfig(ctx).Ready() {
		t.Fatal("disabled report generation was re-enabled")
	}
}
