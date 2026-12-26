package controlplane

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestControlPlaneTwoPhaseTicketLifecycleAndReplayRejection(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	st, err := NewTicketStore(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	payload := []byte(`{"siteName":"WenYin"}`)

	tk, err := st.Stage(ctx, "admin.system.configuration", "/api/admin/config", "admin-root", payload, 5*time.Minute)
	if err != nil || len(tk.TicketSHA256) != 64 || tk.State != StateStaged {
		t.Fatalf("stage ticket failed: %+v err=%v", tk, err)
	}

	// Mutated payload against same ticket must fail closed.
	if _, err := st.Consume(ctx, tk.TicketSHA256, "admin.system.configuration", "/api/admin/config", []byte(`{"siteName":"Tampered"}`)); !errors.Is(err, ErrTicketPayloadDrift) {
		t.Fatalf("expected payload drift error, got %v", err)
	}

	// Exact payload consumes once.
	committed, err := st.Consume(ctx, tk.TicketSHA256, "admin.system.configuration", "/api/admin/config", payload)
	if err != nil || committed.State != StateCommitted {
		t.Fatalf("consume failed: %+v err=%v", committed, err)
	}

	// Second consume (replay) must fail closed.
	if _, err := st.Consume(ctx, tk.TicketSHA256, "admin.system.configuration", "/api/admin/config", payload); !errors.Is(err, ErrTicketNotStaged) {
		t.Fatalf("expected replay rejection, got %v", err)
	}
}
