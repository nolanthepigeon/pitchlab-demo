package cas

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Package cas provides content-addressed write/readback receipts and UNKNOWN
// state-fence preservation for protected control-plane artifacts. Every write
// seals its canonical SHA-256 identity and immediately reads back the durable
// row to prove canonical identity without bypassing the original table owner.

const casSchema = `
CREATE TABLE IF NOT EXISTS cas_readback_receipts (
	scope TEXT NOT NULL,
	object_key TEXT NOT NULL,
	state TEXT NOT NULL CHECK (state IN ('ACTIVE','UNKNOWN','RETIRED')),
	object_sha256 TEXT NOT NULL,
	prior_sha256 TEXT NOT NULL DEFAULT '',
	readback_sha256 TEXT NOT NULL,
	writer_sha256 TEXT NOT NULL,
	created_at_utc TEXT NOT NULL,
	updated_at_utc TEXT NOT NULL,
	PRIMARY KEY (scope, object_key)
);
CREATE INDEX IF NOT EXISTS idx_cas_readback_state ON cas_readback_receipts(state, updated_at_utc);
`

var (
	ErrUnknownFenceBlocked = errors.New("CAS_UNKNOWN_FENCE_BLOCKED: object is fenced in UNKNOWN state and cannot be bypassed automatically")
	ErrReadbackDrift       = errors.New("CAS_READBACK_MISMATCH: durable post-write readback digest did not match committed canonical object")
	ErrInvalidCASKey       = errors.New("CAS_INVALID_KEY: non-canonical scope or object key rejected")
)

type Receipt struct {
	Scope          string `json:"scope"`
	ObjectKey      string `json:"object_key"`
	State          string `json:"state"`
	ObjectSHA256   string `json:"object_sha256"`
	PriorSHA256    string `json:"prior_sha256"`
	ReadbackSHA256 string `json:"readback_sha256"`
	WriterSHA256   string `json:"writer_sha256"`
	CreatedAtUTC   string `json:"created_at_utc"`
	UpdatedAtUTC   string `json:"updated_at_utc"`
}

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) (*Store, error) {
	if db == nil {
		return nil, errors.New("cas: nil database")
	}
	if _, err := db.Exec(casSchema); err != nil {
		return nil, fmt.Errorf("init cas schema: %w", err)
	}
	return &Store{db: db}, nil
}

func CanonicalObjectSHA256(scope, objectKey string, payload []byte) string {
	h := sha256.New()
	h.Write([]byte("pitchlab-cas-object-v1|"))
	h.Write([]byte(strings.TrimSpace(scope)))
	h.Write([]byte("|"))
	h.Write([]byte(strings.TrimSpace(objectKey)))
	h.Write([]byte("|"))
	h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}

func isCanonicalKey(s string) bool {
	if s == "" || len(s) > 128 || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' || r == ':'
		if !ok {
			return false
		}
	}
	return true
}

// SealAndVerifyReadback commits a content-addressed receipt and performs an
// immediate durable readback from SQLite to confirm object identity. If the
// existing row is fenced in UNKNOWN state, automatic writes are blocked.
func (s *Store) SealAndVerifyReadback(ctx context.Context, scope, objectKey, writerID string, payload []byte) (Receipt, error) {
	if !isCanonicalKey(scope) || !isCanonicalKey(objectKey) {
		return Receipt{}, ErrInvalidCASKey
	}
	objSHA := CanonicalObjectSHA256(scope, objectKey, payload)
	wSum := sha256.Sum256([]byte("pitchlab-cas-writer-v1|" + strings.TrimSpace(writerID)))
	writerSHA := hex.EncodeToString(wSum[:])
	nowUTC := time.Now().UTC().Format(time.RFC3339Nano)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Receipt{}, err
	}
	defer tx.Rollback()

	var priorState, priorSHA, createdAt string
	err = tx.QueryRowContext(ctx, `
		SELECT state, object_sha256, created_at_utc
		FROM cas_readback_receipts WHERE scope=? AND object_key=?`,
		scope, objectKey,
	).Scan(&priorState, &priorSHA, &createdAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Receipt{}, err
	}
	if priorState == "UNKNOWN" {
		return Receipt{}, fmt.Errorf("%w: scope=%s key=%s", ErrUnknownFenceBlocked, scope, objectKey)
	}
	if createdAt == "" {
		createdAt = nowUTC
	}
	rbSum := sha256.Sum256([]byte("pitchlab-cas-readback-v1|" + scope + "|" + objectKey + "|" + priorSHA + "|" + objSHA))
	readbackSHA := hex.EncodeToString(rbSum[:])

	_, err = tx.ExecContext(ctx, `
		INSERT INTO cas_readback_receipts(
			scope, object_key, state, object_sha256, prior_sha256, readback_sha256, writer_sha256, created_at_utc, updated_at_utc
		) VALUES(?, ?, 'ACTIVE', ?, ?, ?, ?, ?, ?)
		ON CONFLICT(scope, object_key) DO UPDATE SET
			state='ACTIVE',
			object_sha256=excluded.object_sha256,
			prior_sha256=excluded.prior_sha256,
			readback_sha256=excluded.readback_sha256,
			writer_sha256=excluded.writer_sha256,
			updated_at_utc=excluded.updated_at_utc`,
		scope, objectKey, objSHA, priorSHA, readbackSHA, writerSHA, createdAt, nowUTC,
	)
	if err != nil {
		return Receipt{}, err
	}
	if err := tx.Commit(); err != nil {
		return Receipt{}, err
	}

	// Mandatory post-commit durable readback verification.
	var got Receipt
	err = s.db.QueryRowContext(ctx, `
		SELECT scope, object_key, state, object_sha256, prior_sha256, readback_sha256, writer_sha256, created_at_utc, updated_at_utc
		FROM cas_readback_receipts WHERE scope=? AND object_key=?`,
		scope, objectKey,
	).Scan(&got.Scope, &got.ObjectKey, &got.State, &got.ObjectSHA256, &got.PriorSHA256, &got.ReadbackSHA256, &got.WriterSHA256, &got.CreatedAtUTC, &got.UpdatedAtUTC)
	if err != nil {
		return Receipt{}, err
	}
	if subtle.ConstantTimeCompare([]byte(got.ObjectSHA256), []byte(objSHA)) != 1 ||
		subtle.ConstantTimeCompare([]byte(got.ReadbackSHA256), []byte(readbackSHA)) != 1 {
		return Receipt{}, ErrReadbackDrift
	}
	return got, nil
}

// FenceUnknown marks a scope/key as UNKNOWN so subsequent automated mutations
// fail closed until an operator explicitly clears the fence.
func (s *Store) FenceUnknown(ctx context.Context, scope, objectKey, writerID string) error {
	if !isCanonicalKey(scope) || !isCanonicalKey(objectKey) {
		return ErrInvalidCASKey
	}
	wSum := sha256.Sum256([]byte("pitchlab-cas-writer-v1|" + strings.TrimSpace(writerID)))
	writerSHA := hex.EncodeToString(wSum[:])
	nowUTC := time.Now().UTC().Format(time.RFC3339Nano)
	zero := strings.Repeat("0", 64)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO cas_readback_receipts(
			scope, object_key, state, object_sha256, prior_sha256, readback_sha256, writer_sha256, created_at_utc, updated_at_utc
		) VALUES(?, ?, 'UNKNOWN', ?, '', ?, ?, ?, ?)
		ON CONFLICT(scope, object_key) DO UPDATE SET
			state='UNKNOWN',
			writer_sha256=excluded.writer_sha256,
			updated_at_utc=excluded.updated_at_utc`,
		scope, objectKey, zero, zero, writerSHA, nowUTC, nowUTC,
	)
	return err
}
