package db

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestSMSCodeMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`CREATE TABLE sms_codes (
		id INTEGER PRIMARY KEY AUTOINCREMENT, phone TEXT NOT NULL, code TEXT NOT NULL,
		expires_at INTEGER NOT NULL, used INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
		INSERT INTO sms_codes(phone, code, expires_at, created_at) VALUES('test','123456',1000,0)`)
	_ = legacy.Close()
	if err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var count int
	if err := store.DB.QueryRow("SELECT count(failed_attempts) FROM sms_codes").Scan(&count); err != nil || count != 0 {
		t.Fatalf("legacy SMS migration failed: count=%d err=%v", count, err)
	}
	if _, err := store.DB.Exec(`INSERT INTO sms_codes(phone,code,expires_at,created_at) VALUES('test','digest',1000,0)`); err != nil {
		t.Fatal(err)
	}
	if err := migrateLegacyColumns(store.DB); err != nil {
		t.Fatal(err)
	}
	if err := store.DB.QueryRow("SELECT count(*) FROM sms_codes WHERE failed_attempts=0").Scan(&count); err != nil || count != 1 {
		t.Fatalf("repeated migration changed new codes: count=%d err=%v", count, err)
	}
}
