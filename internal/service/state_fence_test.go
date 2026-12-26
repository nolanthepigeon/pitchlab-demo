package service_test

import (
	"context"
	"errors"
	"testing"

	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

func TestNativeRowFenceReadbackAndUnknownBlock(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	u, err := eng.RegisterUser(ctx, "围栏测试", "13911112222", quant.Profile{
		Budget: 10000, Target: 10, Drawdown: 12, Family: 0, Answers: []int{1, 1, 1, 1, 1, 1, 1},
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	u1, err := eng.GetUserState(ctx, u.ID)
	if err != nil {
		t.Fatalf("get user state: %v", err)
	}
	if u1.OwnerRef != "user:"+u.ID || u1.FenceState != service.FenceStateActive || len(u1.StateDigest) != 64 {
		t.Fatalf("unexpected initial fence metadata: %+v", u1.RecordFenceMeta)
	}

	// Updating profile must bump state_version and rotate readback_sha256.
	u2, err := eng.UpdateProfile(ctx, u.ID, quant.Profile{
		Budget: 12000, Target: 10, Drawdown: 12, Family: 0, InfoSrc: "none", Answers: []int{1, 1, 1, 1, 1, 1, 1},
	})
	if err != nil {
		t.Fatalf("update profile: %v", err)
	}
	if u2.StateVersion <= u1.StateVersion || u2.StateDigest == u1.StateDigest {
		t.Fatalf("expected state version and digest rotation: before=(%d,%s) after=(%d,%s)", u1.StateVersion, u1.StateDigest, u2.StateVersion, u2.StateDigest)
	}

	// Stale expected state digest must fail closed.
	if _, err := eng.VerifyExpectedUserState(ctx, u.ID, u1.StateDigest); !errors.Is(err, service.ErrStaleExpectedState) {
		t.Fatalf("expected ErrStaleExpectedState, got %v", err)
	}
	// Current state digest passes.
	if _, err := eng.VerifyExpectedUserState(ctx, u.ID, u2.StateDigest); err != nil {
		t.Fatalf("expected current digest to pass, got %v", err)
	}

	// Fencing row to UNKNOWN must block subsequent automated writes.
	if err := eng.FenceRecordUnknown(ctx, "users", "id", u.ID); err != nil {
		t.Fatalf("fence unknown: %v", err)
	}
	if _, err := eng.UpdateProfile(ctx, u.ID, quant.Profile{
		Budget: 15000, Target: 10, Drawdown: 12, Family: 0, InfoSrc: "none", Answers: []int{1, 1, 1, 1, 1, 1, 1},
	}); !errors.Is(err, service.ErrRecordFencedUnknown) {
		t.Fatalf("expected ErrRecordFencedUnknown on fenced row update, got %v", err)
	}
}
