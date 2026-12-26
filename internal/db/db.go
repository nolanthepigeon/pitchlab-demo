package db

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

// Store wraps SQLite in WAL mode with a serialized write pool to eliminate SQLITE_BUSY lock errors.
type Store struct {
	DB   *sql.DB
	wmu  sync.Mutex
	path string
}

func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}
	dsn := dbPath
	if dbPath != ":memory:" && !strings.Contains(dbPath, "?") {
		dsn = dbPath + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)"
	}
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Single connection keeps SQLite writes strictly serialized with zero lock contention.
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	if err := conn.Ping(); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if _, err := conn.Exec(`PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL; PRAGMA busy_timeout=5000; PRAGMA foreign_keys=ON;`); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("set sqlite pragmas: %w", err)
	}
	if _, err := conn.Exec(schemaSQL); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}
	if err := migrateLegacyColumns(conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("migrate legacy columns: %w", err)
	}
	if err := MigrateSports(conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("migrate sports: %w", err)
	}
	if err := migrateOwnershipFenceColumns(conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("migrate ownership fence columns: %w", err)
	}
	return &Store{DB: conn, path: dbPath}, nil
}

func migrateLegacyColumns(conn *sql.DB) error {
	for _, column := range []string{"service_date", "pass_order_id"} {
		var exists bool
		if err := conn.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('point_logs') WHERE name=?)`, column).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err := conn.Exec("ALTER TABLE point_logs ADD COLUMN " + column + " TEXT NOT NULL DEFAULT ''"); err != nil {
				return err
			}
		}
	}
	var hasPassOrder bool
	if err := conn.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('bets') WHERE name='pass_order_id')`).Scan(&hasPassOrder); err != nil {
		return err
	}
	if !hasPassOrder {
		if _, err := conn.Exec(`ALTER TABLE bets ADD COLUMN pass_order_id TEXT`); err != nil {
			return err
		}
	}
	var hasPlanSource bool
	if err := conn.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('bets') WHERE name='plan_source')`).Scan(&hasPlanSource); err != nil {
		return err
	}
	if !hasPlanSource {
		if _, err := conn.Exec(`ALTER TABLE bets ADD COLUMN plan_source TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	}
	var hasSMSAttempts bool
	if err := conn.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('sms_codes') WHERE name='failed_attempts')`).Scan(&hasSMSAttempts); err != nil {
		return err
	}
	if !hasSMSAttempts {
		// Legacy codes were stored in clear text and cannot be verified by the new scheme.
		if _, err := conn.Exec(`DELETE FROM sms_codes; ALTER TABLE sms_codes ADD COLUMN failed_attempts INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	existing := map[string]bool{}
	rows, err := conn.Query(`PRAGMA table_info(orders)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err == nil {
			existing[name] = true
		}
	}
	_ = rows.Close()
	alters := []struct {
		col string
		sql string
	}{
		{"package_id", `ALTER TABLE orders ADD COLUMN package_id TEXT NOT NULL DEFAULT ''`},
		{"unlock_cost", `ALTER TABLE orders ADD COLUMN unlock_cost INTEGER NOT NULL DEFAULT 0`},
		{"unlock_date", `ALTER TABLE orders ADD COLUMN unlock_date TEXT NOT NULL DEFAULT ''`},
		{"package_name", `ALTER TABLE orders ADD COLUMN package_name TEXT NOT NULL DEFAULT ''`},
		{"valid_days", `ALTER TABLE orders ADD COLUMN valid_days INTEGER NOT NULL DEFAULT 0`},
		{"tier_id", `ALTER TABLE orders ADD COLUMN tier_id TEXT NOT NULL DEFAULT ''`},
		{"eval_credits", `ALTER TABLE orders ADD COLUMN eval_credits INTEGER NOT NULL DEFAULT 0`},
	}
	for _, a := range alters {
		if !existing[a.col] {
			if _, err := conn.Exec(a.sql); err != nil {
				return err
			}
		}
	}
	// Ensure matches.llm_generated column exists on upgraded DBs.
	mCols := map[string]bool{}
	if mRows, err := conn.Query(`PRAGMA table_info(matches)`); err == nil {
		for mRows.Next() {
			var cid int
			var name, typ string
			var notnull, pk int
			var dflt sql.NullString
			if err := mRows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err == nil {
				mCols[name] = true
			}
		}
		_ = mRows.Close()
		mAlters := []struct {
			col string
			sql string
		}{
			{"llm_generated", `ALTER TABLE matches ADD COLUMN llm_generated INTEGER NOT NULL DEFAULT 0`},
			{"match_date", `ALTER TABLE matches ADD COLUMN match_date TEXT NOT NULL DEFAULT ''`},
			{"home_name", `ALTER TABLE matches ADD COLUMN home_name TEXT NOT NULL DEFAULT ''`},
			{"away_name", `ALTER TABLE matches ADD COLUMN away_name TEXT NOT NULL DEFAULT ''`},
		}
		for _, a := range mAlters {
			if !mCols[a.col] {
				if _, err := conn.Exec(a.sql); err != nil {
					return err
				}
			}
		}
	}
	// Ensure users real calendar date columns exist on upgraded DBs.
	uCols := map[string]bool{}
	if uRows, err := conn.Query(`PRAGMA table_info(users)`); err == nil {
		for uRows.Next() {
			var cid int
			var name, typ string
			var notnull, pk int
			var dflt sql.NullString
			if err := uRows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err == nil {
				uCols[name] = true
			}
		}
		_ = uRows.Close()
		uAlters := []struct {
			col string
			sql string
		}{
			{"current_match_date", `ALTER TABLE users ADD COLUMN current_match_date TEXT NOT NULL DEFAULT ''`},
			{"unlocked_dates_json", `ALTER TABLE users ADD COLUMN unlocked_dates_json TEXT NOT NULL DEFAULT '[]'`},
			{"last_grant_date", `ALTER TABLE users ADD COLUMN last_grant_date TEXT NOT NULL DEFAULT ''`},
			{"tier_id", `ALTER TABLE users ADD COLUMN tier_id TEXT NOT NULL DEFAULT 'tier_trial'`},
			{"eval_credits", `ALTER TABLE users ADD COLUMN eval_credits INTEGER NOT NULL DEFAULT 0`},
			{"eval_free_used_date", `ALTER TABLE users ADD COLUMN eval_free_used_date TEXT NOT NULL DEFAULT ''`},
			{"eval_free_used_count", `ALTER TABLE users ADD COLUMN eval_free_used_count INTEGER NOT NULL DEFAULT 0`},
		}
		for _, a := range uAlters {
			if !uCols[a.col] {
				if _, err := conn.Exec(a.sql); err != nil {
					return err
				}
			}
		}
	}
	// Older mixed purchases stored the pass over the subscription's tier.
	if !uCols["pass_tier_id"] {
		tx, err := conn.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`ALTER TABLE users ADD COLUMN pass_tier_id TEXT NOT NULL DEFAULT '';
			UPDATE users SET pass_tier_id='tier_vip'
			WHERE tier_id IN ('tier_vip','tier_data') AND EXISTS (
				SELECT 1 FROM orders WHERE user_id=users.id AND status='paid'
				AND order_type IN ('pass','promo_pass') AND tier_id IN ('','tier_vip'));
			UPDATE users SET tier_id='tier_data' WHERE pass_tier_id<>'' AND sub_until<>''
			AND (SELECT tier_id FROM orders WHERE user_id=users.id AND status='paid'
				AND valid_days>0 ORDER BY paid_at DESC, seq DESC LIMIT 1)='tier_data'`); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	// Ensure packages tier_id & eval_credits columns exist on upgraded DBs.
	pCols := map[string]bool{}
	if pRows, err := conn.Query(`PRAGMA table_info(packages)`); err == nil {
		for pRows.Next() {
			var cid int
			var name, typ string
			var notnull, pk int
			var dflt sql.NullString
			if err := pRows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err == nil {
				pCols[name] = true
			}
		}
		_ = pRows.Close()
		pAlters := []struct {
			col string
			sql string
		}{
			{"tier_id", `ALTER TABLE packages ADD COLUMN tier_id TEXT NOT NULL DEFAULT ''`},
			{"eval_credits", `ALTER TABLE packages ADD COLUMN eval_credits INTEGER NOT NULL DEFAULT 0`},
		}
		for _, a := range pAlters {
			if !pCols[a.col] {
				if _, err := conn.Exec(a.sql); err != nil {
					return err
				}
			}
		}
	}
	// Backfill tier_id on upgraded users & default packages where still empty.
	_, _ = conn.Exec(`UPDATE users SET tier_id = CASE WHEN level >= 2 THEN 'tier_vip' WHEN level = 1 THEN 'tier_pro' ELSE 'tier_trial' END WHERE tier_id = ''`)
	_, _ = conn.Exec(`UPDATE packages SET tier_id = 'tier_basic' WHERE id = 'pkg_day' AND tier_id = ''`)
	_, _ = conn.Exec(`UPDATE packages SET tier_id = 'tier_pro' WHERE id = 'pkg_week' AND tier_id = ''`)
	_, _ = conn.Exec(`UPDATE packages SET tier_id = 'tier_vip' WHERE id = 'pkg_month' AND tier_id = ''`)
	// Built-in template seed fixtures (id < 20, match_date='') carry verified historical scores.
	_, _ = conn.Exec(`UPDATE matches SET result_calibrated = 1 WHERE id < 20 AND match_date = '' AND result_calibrated = 0`)
	// Rename legacy label in existing cached gossip rows.
	_, _ = conn.Exec(`UPDATE matches SET gossip_json = REPLACE(gossip_json, '主流媒体爆料', '外媒爆料') WHERE gossip_json LIKE '%主流媒体爆料%'`)
	return nil
}

// migrateOwnershipFenceColumns adds transactional row ownership, optimistic
// state-version concurrency, and post-write SHA-256 readback columns to every
// core stateful table (users, matches, bets, orders).
func migrateOwnershipFenceColumns(conn *sql.DB) error {
	tables := []struct {
		name      string
		ownerExpr string
	}{
		{"users", "'user:' || id"},
		{"matches", "'match:' || CAST(id AS TEXT)"},
		{"bets", "'bet:' || id"},
		{"orders", "'order:' || id"},
	}
	cols := []struct {
		name string
		ddl  string
	}{
		{"record_owner", "TEXT NOT NULL DEFAULT ''"},
		{"fence_state", "TEXT NOT NULL DEFAULT 'ACTIVE'"},
		{"state_version", "INTEGER NOT NULL DEFAULT 1"},
		{"readback_sha256", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, tbl := range tables {
		for _, c := range cols {
			var exists bool
			if err := conn.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('`+tbl.name+`') WHERE name=?)`, c.name).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				if _, err := conn.Exec(`ALTER TABLE ` + tbl.name + ` ADD COLUMN ` + c.name + ` ` + c.ddl); err != nil {
					return err
				}
			}
		}
		if _, err := conn.Exec(`UPDATE ` + tbl.name + ` SET record_owner = ` + tbl.ownerExpr + ` WHERE record_owner = ''`); err != nil {
			return err
		}
		if _, err := conn.Exec(`UPDATE ` + tbl.name + ` SET fence_state = 'ACTIVE' WHERE fence_state = ''`); err != nil {
			return err
		}
		if _, err := conn.Exec(`UPDATE ` + tbl.name + ` SET state_version = 1 WHERE state_version <= 0`); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Close() error {
	return s.DB.Close()
}

// Tx executes fn inside an atomic SQLite write transaction.
// Keep fn strictly fast and local (no network calls, no bcrypt, no VACUUM).
func (s *Store) Tx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
