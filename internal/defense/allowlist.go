package defense

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const registrySchema = `
CREATE TABLE IF NOT EXISTS defense_allowlist (
	subject_sha256 TEXT NOT NULL,
	scope TEXT NOT NULL,
	state TEXT NOT NULL CHECK (state IN ('PENDING','APPROVED','BLOCKED')),
	request_sha256 TEXT NOT NULL,
	approval_sha256 TEXT NOT NULL DEFAULT '',
	note TEXT NOT NULL DEFAULT '',
	created_at_utc TEXT NOT NULL,
	updated_at_utc TEXT NOT NULL,
	PRIMARY KEY (scope, subject_sha256)
);
CREATE INDEX IF NOT EXISTS idx_defense_allowlist_state ON defense_allowlist(state, updated_at_utc);
CREATE TABLE IF NOT EXISTS defense_allowlist_audit (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	subject_sha256 TEXT NOT NULL,
	scope TEXT NOT NULL,
	action TEXT NOT NULL,
	actor_sha256 TEXT NOT NULL,
	evidence_sha256 TEXT NOT NULL,
	note TEXT NOT NULL DEFAULT '',
	created_at_utc TEXT NOT NULL
);
`

// AllowlistRecord represents one durable (scope, subject_sha256) gate decision.
// A PENDING row captures original request evidence without granting approval;
// subsequent retries never overwrite the original request_sha256.
type AllowlistRecord struct {
	SubjectSHA256  string `json:"subject_sha256"`
	Scope          string `json:"scope"`
	State          string `json:"state"`
	RequestSHA256  string `json:"request_sha256"`
	ApprovalSHA256 string `json:"approval_sha256"`
	Note           string `json:"note"`
	CreatedAtUTC   string `json:"created_at_utc"`
	UpdatedAtUTC   string `json:"updated_at_utc"`
}

func (r AllowlistRecord) Approved() bool {
	return r.State == StatusApproved && HexDigest(r.ApprovalSHA256)
}

type Registry struct {
	db *sql.DB
}

func NewRegistry(db *sql.DB) (*Registry, error) {
	if db == nil {
		return nil, ErrRuntimeUnavailable
	}
	if _, err := db.Exec(registrySchema); err != nil {
		return nil, fmt.Errorf("init defense allowlist schema: %w", err)
	}
	return &Registry{db: db}, nil
}

func validScopeName(scope string) bool {
	if scope == "" || len(scope) > 96 || strings.TrimSpace(scope) != scope {
		return false
	}
	for _, r := range scope {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-'
		if !ok {
			return false
		}
	}
	return true
}

// EnsurePending records the initial original request evidence for a protected
// scope if no row exists yet, and returns the durable current row.
func (r *Registry) EnsurePending(ctx context.Context, subjectSHA, scope, requestSHA string) (AllowlistRecord, bool, error) {
	if !HexDigest(subjectSHA) {
		return AllowlistRecord{}, false, ErrInvalidSubject
	}
	if !validScopeName(scope) {
		return AllowlistRecord{}, false, ErrInvalidScope
	}
	if !HexDigest(requestSHA) {
		return AllowlistRecord{}, false, ErrAttestationIncomplete
	}
	nowUTC := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := r.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO defense_allowlist(
			subject_sha256, scope, state, request_sha256, approval_sha256, note, created_at_utc, updated_at_utc
		) VALUES(?, ?, ?, ?, '', 'initial_manual_gate_capture', ?, ?)`,
		subjectSHA, scope, StatusPending, requestSHA, nowUTC, nowUTC,
	)
	if err != nil {
		return AllowlistRecord{}, false, err
	}
	created := false
	if n, _ := res.RowsAffected(); n > 0 {
		created = true
		_, _ = r.db.ExecContext(ctx, `
			INSERT INTO defense_allowlist_audit(subject_sha256, scope, action, actor_sha256, evidence_sha256, note, created_at_utc)
			VALUES(?, ?, 'capture_pending', ?, ?, 'auto_captured_first_request', ?)`,
			subjectSHA, scope, Hash([]byte("system-gate")), requestSHA, nowUTC,
		)
	}
	rec, err := r.Get(ctx, subjectSHA, scope)
	return rec, created, err
}

func (r *Registry) Get(ctx context.Context, subjectSHA, scope string) (AllowlistRecord, error) {
	var rec AllowlistRecord
	err := r.db.QueryRowContext(ctx, `
		SELECT subject_sha256, scope, state, request_sha256, approval_sha256, note, created_at_utc, updated_at_utc
		FROM defense_allowlist WHERE scope=? AND subject_sha256=?`,
		scope, subjectSHA,
	).Scan(&rec.SubjectSHA256, &rec.Scope, &rec.State, &rec.RequestSHA256, &rec.ApprovalSHA256, &rec.Note, &rec.CreatedAtUTC, &rec.UpdatedAtUTC)
	return rec, err
}

// Decide applies an explicit administrator decision (approve | block | revoke)
// on an existing or newly declared (scope, subject_sha256) pair and appends
// durable audit evidence.
func (r *Registry) Decide(ctx context.Context, subjectSHA, scope, action, actorID, note string) (AllowlistRecord, error) {
	subjectSHA = strings.ToLower(strings.TrimSpace(subjectSHA))
	scope = strings.TrimSpace(scope)
	action = strings.ToLower(strings.TrimSpace(action))
	note = strings.TrimSpace(note)
	if !HexDigest(subjectSHA) {
		return AllowlistRecord{}, ErrInvalidSubject
	}
	if !validScopeName(scope) {
		return AllowlistRecord{}, ErrInvalidScope
	}
	if action != "approve" && action != "block" && action != "revoke" {
		return AllowlistRecord{}, ErrInvalidAction
	}
	nowUTC := time.Now().UTC().Format(time.RFC3339Nano)
	actorSHA := Hash([]byte("pitchlab-operator-v2|" + strings.TrimSpace(actorID)))

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return AllowlistRecord{}, err
	}
	defer tx.Rollback()

	var origReq, createdAt string
	err = tx.QueryRowContext(ctx, `
		SELECT request_sha256, created_at_utc FROM defense_allowlist WHERE scope=? AND subject_sha256=?`,
		scope, subjectSHA,
	).Scan(&origReq, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		origReq = Hash([]byte("operator-seeded|" + scope + "|" + subjectSHA))
		createdAt = nowUTC
	} else if err != nil {
		return AllowlistRecord{}, err
	}

	nextState := StatusPending
	approvalSHA := ""
	switch action {
	case "approve":
		nextState = StatusApproved
		approvalSHA = DigestChain(
			ApprovalScope+"|"+scope+"|"+subjectSHA,
			[]byte(origReq+"|"+actorSHA+"|"+note+"|"+nowUTC),
			DefaultApprovalRounds,
		)
	case "block":
		nextState = StatusBlocked
	case "revoke":
		nextState = StatusPending
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO defense_allowlist(
			subject_sha256, scope, state, request_sha256, approval_sha256, note, created_at_utc, updated_at_utc
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(scope, subject_sha256) DO UPDATE SET
			state=excluded.state,
			approval_sha256=excluded.approval_sha256,
			note=excluded.note,
			updated_at_utc=excluded.updated_at_utc`,
		subjectSHA, scope, nextState, origReq, approvalSHA, note, createdAt, nowUTC,
	)
	if err != nil {
		return AllowlistRecord{}, err
	}
	evidence := approvalSHA
	if evidence == "" {
		evidence = Hash([]byte(action + "|" + origReq + "|" + actorSHA + "|" + nowUTC))
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO defense_allowlist_audit(subject_sha256, scope, action, actor_sha256, evidence_sha256, note, created_at_utc)
		VALUES(?, ?, ?, ?, ?, ?, ?)`,
		subjectSHA, scope, action, actorSHA, evidence, note, nowUTC,
	); err != nil {
		return AllowlistRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return AllowlistRecord{}, err
	}
	return r.Get(ctx, subjectSHA, scope)
}

func (r *Registry) List(ctx context.Context, state string, limit int) ([]AllowlistRecord, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	state = strings.ToUpper(strings.TrimSpace(state))
	var rows *sql.Rows
	var err error
	if state == StatusPending || state == StatusApproved || state == StatusBlocked {
		rows, err = r.db.QueryContext(ctx, `
			SELECT subject_sha256, scope, state, request_sha256, approval_sha256, note, created_at_utc, updated_at_utc
			FROM defense_allowlist WHERE state=? ORDER BY updated_at_utc DESC LIMIT ?`, state, limit)
	} else {
		rows, err = r.db.QueryContext(ctx, `
			SELECT subject_sha256, scope, state, request_sha256, approval_sha256, note, created_at_utc, updated_at_utc
			FROM defense_allowlist ORDER BY updated_at_utc DESC LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AllowlistRecord, 0)
	for rows.Next() {
		var rec AllowlistRecord
		if err := rows.Scan(&rec.SubjectSHA256, &rec.Scope, &rec.State, &rec.RequestSHA256, &rec.ApprovalSHA256, &rec.Note, &rec.CreatedAtUTC, &rec.UpdatedAtUTC); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}
