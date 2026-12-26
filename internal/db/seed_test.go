package db

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
	"pitchlab/internal/config"
)

func TestProductionSeedAndCredentialRotation(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := config.Default()
	c.AdminPassword = "test-only-password"
	ctx := t.Context()
	if err = s.SeedIfEmpty(ctx, c); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"matches", "sp_snapshots", "notifications", "users WHERE is_demo=1"} {
		var count int
		if err = s.DB.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("production %s count %d: %v", table, count, err)
		}
	}
	if _, err = s.DB.Exec("DELETE FROM packages"); err != nil {
		t.Fatal(err)
	}
	old := c.AdminPassword
	c.AdminPassword = "new-test-password"
	c.AdminUsername = "operator"
	if err = s.SeedIfEmpty(ctx, c); err != nil {
		t.Fatal(err)
	}
	var hash, phone, name string
	if err = s.DB.QueryRow("SELECT password_hash, phone, name FROM users WHERE role='admin'").Scan(&hash, &phone, &name); err != nil {
		t.Fatal(err)
	}
	if phone != c.AdminUsername || name != c.AdminUsername || bcrypt.CompareHashAndPassword([]byte(hash), []byte(c.AdminPassword)) != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(old)) == nil {
		t.Fatal("credentials not rotated")
	}
	var count int
	if err = s.DB.QueryRow("SELECT count(*) FROM packages").Scan(&count); err != nil || count != 0 {
		t.Fatal("removed packages restored on restart")
	}
	if err = s.SeedIfEmpty(ctx, c); err != nil {
		t.Fatal(err)
	}
	var hash2 string
	if err = s.DB.QueryRow("SELECT password_hash FROM users WHERE role='admin'").Scan(&hash2); err != nil || hash != hash2 {
		t.Fatal("unchanged credentials were rewritten")
	}
	c.AllowDemoUsers = true
	if err = s.SeedIfEmpty(ctx, c); err != nil {
		t.Fatal(err)
	}
	if err = s.DB.QueryRow("SELECT count(*) FROM matches").Scan(&count); err != nil || count == 0 {
		t.Fatal("demo fixtures missing")
	}
}
