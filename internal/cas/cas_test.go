package cas

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	_ "modernc.org/sqlite"
)

func TestCASSealVerifyAndUnknownFencePreservation(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	st, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	rc1, err := st.SealAndVerifyReadback(ctx, "defense.allowlist", "ai.agent.chat:abc123", "admin-1", []byte(`{"action":"approve"}`))
	if err != nil {
		t.Fatalf("seal 1 failed: %v", err)
	}
	if rc1.State != "ACTIVE" || len(rc1.ObjectSHA256) != 64 || len(rc1.ReadbackSHA256) != 64 {
		t.Fatalf("unexpected receipt: %+v", rc1)
	}

	rc2, err := st.SealAndVerifyReadback(ctx, "defense.allowlist", "ai.agent.chat:abc123", "admin-1", []byte(`{"action":"revoke"}`))
	if err != nil {
		t.Fatalf("seal 2 failed: %v", err)
	}
	if rc2.PriorSHA256 != rc1.ObjectSHA256 {
		t.Fatalf("expected prior sha chain %s, got %s", rc1.ObjectSHA256, rc2.PriorSHA256)
	}

	if err := st.FenceUnknown(ctx, "defense.allowlist", "ai.agent.chat:abc123", "admin-1"); err != nil {
		t.Fatalf("fence unknown failed: %v", err)
	}
	if _, err := st.SealAndVerifyReadback(ctx, "defense.allowlist", "ai.agent.chat:abc123", "admin-1", []byte(`{"action":"approve"}`)); !errors.Is(err, ErrUnknownFenceBlocked) {
		t.Fatalf("UNKNOWN fence must block automatic writes, got %v", err)
	}

	if _, err := st.SealAndVerifyReadback(ctx, "bad scope/path", "key", "admin-1", []byte("{}")); !errors.Is(err, ErrInvalidCASKey) {
		t.Fatalf("non-canonical key must be rejected, got %v", err)
	}
}
