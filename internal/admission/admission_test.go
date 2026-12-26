package admission

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	_ "modernc.org/sqlite"
)

func TestSchemaAdmissionFailsClosedOnMissingTables(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	q, err := VerifyDurableSchema(context.Background(), db)
	if !errors.Is(err, ErrSchemaMissingTable) || q.Qualified {
		t.Fatalf("empty schema must fail closed: q=%+v err=%v", q, err)
	}

	for _, tbl := range requiredDurableTableList {
		if _, err := db.Exec(`CREATE TABLE ` + tbl + ` (id TEXT PRIMARY KEY)`); err != nil {
			t.Fatal(err)
		}
	}
	q2, err := VerifyDurableSchema(context.Background(), db)
	if err != nil || !q2.Qualified || len(q2.SchemaSHA256) != 64 {
		t.Fatalf("complete schema should qualify: q=%+v err=%v", q2, err)
	}
}

func TestFormatVersionGateRejectsLegacy(t *testing.T) {
	if err := VerifyFormatVersion(CurrentFormatVersion); err != nil {
		t.Fatalf("current format rejected: %v", err)
	}
	for _, legacy := range []string{"", "pitchlab.payload-format.v1", "legacy", "v007"} {
		if err := VerifyFormatVersion(legacy); !errors.Is(err, ErrSchemaFormatDrift) {
			t.Fatalf("legacy format %q must fail closed, got %v", legacy, err)
		}
	}
}
