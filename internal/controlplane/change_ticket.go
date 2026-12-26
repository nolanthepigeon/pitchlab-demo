package controlplane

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

// Package controlplane implements two-phase staged change tickets for
// administrative configuration, LLM execution, data synchronization, and match
// calibration mutations. Direct single-step mutations without a prior staged
// dry-run ticket digest fail closed.

const ticketSchema = `
CREATE TABLE IF NOT EXISTS controlplane_change_tickets (
	ticket_sha256 TEXT PRIMARY KEY,
	scope TEXT NOT NULL,
	target_path TEXT NOT NULL,
	payload_sha256 TEXT NOT NULL,
	actor_sha256 TEXT NOT NULL,
	state TEXT NOT NULL CHECK (state IN ('STAGED','COMMITTED','EXPIRED','FENCED_UNKNOWN')),
	dry_run_digest TEXT NOT NULL,
	created_at_utc TEXT NOT NULL,
	expires_at_utc TEXT NOT NULL,
	committed_at_utc TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_cp_tickets_state ON controlplane_change_tickets(state, expires_at_utc);
`

const (
	StateStaged        = "STAGED"
	StateCommitted     = "COMMITTED"
	StateExpired       = "EXPIRED"
	StateFencedUnknown = "FENCED_UNKNOWN"
	TicketHeader       = "X-PitchLab-Change-Ticket"
)

var (
	ErrTicketRequired     = errors.New("CONTROLPLANE_CHANGE_TICKET_REQUIRED: admin mutation requires a prior staged dry-run change ticket")
	ErrTicketNotFound     = errors.New("CONTROLPLANE_CHANGE_TICKET_NOT_FOUND: supplied change ticket digest does not exist")
	ErrTicketPayloadDrift = errors.New("CONTROLPLANE_CHANGE_TICKET_DRIFT: live payload SHA-256 or target path mismatches staged dry-run ticket")
	ErrTicketNotStaged    = errors.New("CONTROLPLANE_CHANGE_TICKET_CONSUMED: change ticket is already committed, expired, or fenced")
	ErrTicketExpired      = errors.New("CONTROLPLANE_CHANGE_TICKET_EXPIRED: staged change ticket window elapsed")
)

type ChangeTicket struct {
	TicketSHA256   string `json:"ticket_sha256"`
	Scope          string `json:"scope"`
	TargetPath     string `json:"target_path"`
	PayloadSHA256  string `json:"payload_sha256"`
	ActorSHA256    string `json:"actor_sha256"`
	State          string `json:"state"`
	DryRunDigest   string `json:"dry_run_digest"`
	CreatedAtUTC   string `json:"created_at_utc"`
	ExpiresAtUTC   string `json:"expires_at_utc"`
	CommittedAtUTC string `json:"committed_at_utc,omitempty"`
}

type TicketStore struct {
	db *sql.DB
}

func NewTicketStore(db *sql.DB) (*TicketStore, error) {
	if db == nil {
		return nil, errors.New("controlplane: nil database")
	}
	if _, err := db.Exec(ticketSchema); err != nil {
		return nil, fmt.Errorf("init controlplane tickets schema: %w", err)
	}
	return &TicketStore{db: db}, nil
}

func hashStr(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// Stage records a dry-run administrative mutation intent and mints a one-time
// deterministic TicketSHA256 bound to (scope, targetPath, canonicalPayload, actor).
func (s *TicketStore) Stage(ctx context.Context, scope, targetPath, actorID string, canonicalPayload []byte, ttl time.Duration) (ChangeTicket, error) {
	scope = strings.TrimSpace(scope)
	targetPath = strings.TrimSpace(targetPath)
	if scope == "" || targetPath == "" || strings.TrimSpace(actorID) == "" {
		return ChangeTicket{}, ErrTicketRequired
	}
	if ttl <= 0 || ttl > 30*time.Minute {
		ttl = 10 * time.Minute
	}
	now := time.Now().UTC()
	exp := now.Add(ttl)
	pSum := sha256.Sum256(append([]byte("pitchlab-cp-payload-v2|"), canonicalPayload...))
	payloadSHA := hex.EncodeToString(pSum[:])
	actorSHA := hashStr("pitchlab-cp-actor-v2|" + strings.TrimSpace(actorID))
	dryRunDigest := hashStr("pitchlab-cp-dryrun-v2|" + scope + "|" + targetPath + "|" + payloadSHA + "|" + actorSHA)
	ticketSHA := hashStr("pitchlab-cp-ticket-v2|" + dryRunDigest + "|" + now.Format(time.RFC3339Nano))

	t := ChangeTicket{
		TicketSHA256:  ticketSHA,
		Scope:         scope,
		TargetPath:    targetPath,
		PayloadSHA256: payloadSHA,
		ActorSHA256:   actorSHA,
		State:         StateStaged,
		DryRunDigest:  dryRunDigest,
		CreatedAtUTC:  now.Format(time.RFC3339Nano),
		ExpiresAtUTC:  exp.Format(time.RFC3339Nano),
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO controlplane_change_tickets(
			ticket_sha256, scope, target_path, payload_sha256, actor_sha256, state, dry_run_digest, created_at_utc, expires_at_utc, committed_at_utc
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, '')`,
		t.TicketSHA256, t.Scope, t.TargetPath, t.PayloadSHA256, t.ActorSHA256, t.State, t.DryRunDigest, t.CreatedAtUTC, t.ExpiresAtUTC,
	)
	if err != nil {
		return ChangeTicket{}, err
	}
	return t, nil
}

// Consume verifies and atomically consumes a staged one-time change ticket,
// ensuring the live scope, target path, and canonical payload SHA-256 match
// the staged dry-run commitment exactly.
func (s *TicketStore) Consume(ctx context.Context, ticketSHA, scope, targetPath string, canonicalPayload []byte) (ChangeTicket, error) {
	ticketSHA = strings.ToLower(strings.TrimSpace(ticketSHA))
	if len(ticketSHA) != 64 {
		return ChangeTicket{}, ErrTicketRequired
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ChangeTicket{}, err
	}
	defer tx.Rollback()

	var rec ChangeTicket
	err = tx.QueryRowContext(ctx, `
		SELECT ticket_sha256, scope, target_path, payload_sha256, actor_sha256, state, dry_run_digest, created_at_utc, expires_at_utc, committed_at_utc
		FROM controlplane_change_tickets WHERE ticket_sha256=?`, ticketSHA,
	).Scan(&rec.TicketSHA256, &rec.Scope, &rec.TargetPath, &rec.PayloadSHA256, &rec.ActorSHA256, &rec.State, &rec.DryRunDigest, &rec.CreatedAtUTC, &rec.ExpiresAtUTC, &rec.CommittedAtUTC)
	if errors.Is(err, sql.ErrNoRows) {
		return ChangeTicket{}, ErrTicketNotFound
	}
	if err != nil {
		return ChangeTicket{}, err
	}
	if rec.State != StateStaged {
		return ChangeTicket{}, ErrTicketNotStaged
	}
	if exp, err := time.Parse(time.RFC3339Nano, rec.ExpiresAtUTC); err == nil && time.Now().UTC().After(exp) {
		_, _ = tx.ExecContext(ctx, `UPDATE controlplane_change_tickets SET state=? WHERE ticket_sha256=?`, StateExpired, ticketSHA)
		_ = tx.Commit()
		return ChangeTicket{}, ErrTicketExpired
	}
	pSum := sha256.Sum256(append([]byte("pitchlab-cp-payload-v2|"), canonicalPayload...))
	gotPayloadSHA := hex.EncodeToString(pSum[:])
	if rec.Scope != strings.TrimSpace(scope) || rec.TargetPath != strings.TrimSpace(targetPath) ||
		subtle.ConstantTimeCompare([]byte(rec.PayloadSHA256), []byte(gotPayloadSHA)) != 1 {
		return ChangeTicket{}, ErrTicketPayloadDrift
	}
	nowUTC := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := tx.ExecContext(ctx, `
		UPDATE controlplane_change_tickets SET state=?, committed_at_utc=? WHERE ticket_sha256=? AND state=?`,
		StateCommitted, nowUTC, ticketSHA, StateStaged,
	)
	if err != nil {
		return ChangeTicket{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ChangeTicket{}, ErrTicketNotStaged
	}
	if err := tx.Commit(); err != nil {
		return ChangeTicket{}, err
	}
	rec.State = StateCommitted
	rec.CommittedAtUTC = nowUTC
	return rec, nil
}
