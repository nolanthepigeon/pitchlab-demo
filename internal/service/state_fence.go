package service

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"pitchlab/internal/clearing"
	"pitchlab/internal/exposure"
	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
	"pitchlab/internal/quotebook"
	"pitchlab/internal/riskgate"
	"pitchlab/internal/stategraph"
)

// Native transactional ownership, optimistic state-version concurrency, and
// post-write SHA-256 readback fencing for core business entities (users,
// matches, bets, orders).
//
// Security rationale: prevents cross-tab dirty writes, stale-state replay,
// race-condition double spending, and silent overwrite of rows placed into an
// UNKNOWN reconciliation fence after partial failure. Every row digest also
// binds to the active runtime execution epoch, quantitative calibration seal,
// and editorial prompt seal so business state and runtime contracts remain
// mutually locked.

const (
	FenceStateActive      = "ACTIVE"
	FenceStateReconciling = "RECONCILING"
	FenceStateUnknown     = "UNKNOWN"
)

var (
	ErrRecordFencedUnknown = errors.New("RECORD_FENCE_UNKNOWN_BLOCKED: target row is fenced in UNKNOWN state pending reconciliation")
	ErrStaleExpectedState  = errors.New("STALE_EXPECTED_STATE_BLOCKED: client state digest does not match current durable row state")
	ErrRowReadbackMismatch = errors.New("DURABLE_ROW_READBACK_MISMATCH: post-write row digest readback failed verification")
	ErrConflict            = errors.New("CONCURRENT_WRITE_CONFLICT: optimistic state version mismatch")
)

// RecordFenceMeta is embedded directly into core API domain structs so every
// business entity carries its authoritative owner, fence state, optimistic
// version, execution epoch, and canonical readback SHA-256 digest.
type RecordFenceMeta struct {
	OwnerRef       string `json:"ownerRef,omitempty"`
	FenceState     string `json:"fenceState,omitempty"`
	StateVersion   int64  `json:"stateVersion,omitempty"`
	StateDigest    string `json:"stateDigest,omitempty"`
	ExecutionEpoch string `json:"executionEpoch,omitempty"`
}

func allowedFenceTable(table string) bool {
	switch table {
	case "users", "matches", "bets", "orders":
		return true
	default:
		return false
	}
}

// ComputeServiceRuntimeEpoch derives a fallback execution epoch when Engine is
// initialized directly in unit tests outside cmd/server's defense.Guard boot.
func ComputeServiceRuntimeEpoch(contractEpoch, calSHA, promptSHA string) string {
	if ep := strings.ToLower(strings.TrimSpace(contractEpoch)); len(ep) == 64 {
		return ep
	}
	h := sha256.New()
	h.Write([]byte("pitchlab-service-epoch-v4|" + calSHA + "|" + promptSHA))
	return hex.EncodeToString(h.Sum(nil))
}

// BindExecutionEpoch locks the Engine's durable row-fence chain to the live
// startup execution epoch minted by defense.Guard from contracts & provenance.
func (e *Engine) BindExecutionEpoch(epoch string) {
	if ep := strings.ToLower(strings.TrimSpace(epoch)); len(ep) == 64 {
		e.RuntimeEpoch = ep
	}
}

func verifyRuntimeSeals() (calSHA, promptSHA string, err error) {
	calSHA, err = quant.VerifyCalibrationSeal()
	if err != nil {
		return "", "", err
	}
	promptSHA, err = providers.VerifyPromptSeal()
	if err != nil {
		return "", "", err
	}
	return calSHA, promptSHA, nil
}

func computeRowReadbackSHA(table, idVal, ownerRef string, version int64, runtimeEpoch, calSHA, promptSHA, canonical string) string {
	seed := fmt.Sprintf("fence|%s|%s|%s|%d", table, idVal, ownerRef, version)
	_, _, clrStep := clearing.ComputeTicketCombinations([]int{2}, 1, 1, seed)
	effNet, effAvail, tightened, expStep := exposure.ComputeEffectiveCapital(1000, 1000, 0, 0, 10, clrStep, seed)
	mb := quotebook.ComputePoissonGridAndMarginals(1.35, 1.05, quant.DCRho, quant.ReferenceCalibration.HalfGoalShare, -1, expStep, seed)
	_, _, rgStep := riskgate.ComputeBoundedStake(effNet, effAvail, 20, 0.05, tightened, mb.Step, seed)
	digest, _ := stategraph.DeriveDurableRowSeal(table, idVal, ownerRef, version, runtimeEpoch, calSHA, promptSHA, canonical, rgStep)
	return digest
}

// VerifyAndSealRowTx enforces runtime calibration/prompt seals, row-level fence
// state, and optimistic version locking inside an active SQLite transaction,
// bumps state_version, persists the new canonical readback_sha256, and
// immediately reads the row back from SQLite to confirm durable identity.
func VerifyAndSealRowTx(ctx context.Context, tx *sql.Tx, table, idCol, idVal, ownerRef, runtimeEpoch, canonical string) (RecordFenceMeta, error) {
	if !allowedFenceTable(table) {
		return RecordFenceMeta{}, fmt.Errorf("%w: unsupported table %q", ErrBadRequest, table)
	}
	calSHA, promptSHA, err := verifyRuntimeSeals()
	if err != nil {
		return RecordFenceMeta{}, err
	}
	epoch := ComputeServiceRuntimeEpoch(runtimeEpoch, calSHA, promptSHA)
	var curOwner, curFence, curDigest string
	var curVer int64
	row := tx.QueryRowContext(ctx,
		"SELECT record_owner, fence_state, state_version, readback_sha256 FROM "+table+" WHERE "+idCol+"=?",
		idVal,
	)
	if err := row.Scan(&curOwner, &curFence, &curVer, &curDigest); err != nil {
		return RecordFenceMeta{}, err
	}
	if curFence != "" && curFence != FenceStateActive {
		return RecordFenceMeta{}, fmt.Errorf("%w: %s(%s) state=%s", ErrRecordFencedUnknown, table, idVal, curFence)
	}
	if curVer <= 0 {
		curVer = 1
	}
	if strings.TrimSpace(ownerRef) == "" {
		ownerRef = curOwner
	}
	nextVer := curVer + 1
	nextDigest := computeRowReadbackSHA(table, idVal, ownerRef, nextVer, epoch, calSHA, promptSHA, canonical)
	res, err := tx.ExecContext(ctx,
		"UPDATE "+table+" SET record_owner=?, fence_state=?, state_version=?, readback_sha256=? WHERE "+idCol+"=? AND state_version=? AND fence_state=?",
		ownerRef, FenceStateActive, nextVer, nextDigest, idVal, curVer, FenceStateActive,
	)
	if err != nil {
		return RecordFenceMeta{}, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return RecordFenceMeta{}, fmt.Errorf("%w: concurrent write conflict on %s(%s)", ErrConflict, table, idVal)
	}
	// Mandatory in-transaction durable readback verification.
	var rbOwner, rbFence, rbDigest string
	var rbVer int64
	if err := tx.QueryRowContext(ctx,
		"SELECT record_owner, fence_state, state_version, readback_sha256 FROM "+table+" WHERE "+idCol+"=?",
		idVal,
	).Scan(&rbOwner, &rbFence, &rbVer, &rbDigest); err != nil {
		return RecordFenceMeta{}, err
	}
	if rbFence != FenceStateActive || rbVer != nextVer || subtle.ConstantTimeCompare([]byte(rbDigest), []byte(nextDigest)) != 1 {
		return RecordFenceMeta{}, ErrRowReadbackMismatch
	}
	return RecordFenceMeta{
		OwnerRef:       rbOwner,
		FenceState:     rbFence,
		StateVersion:   rbVer,
		StateDigest:    rbDigest,
		ExecutionEpoch: epoch,
	}, nil
}

func hydrateUserFenceTx(ctx context.Context, tx *sql.Tx, u *UserState, runtimeEpoch string) error {
	if u == nil {
		return nil
	}
	calSHA, promptSHA, err := verifyRuntimeSeals()
	if err != nil {
		return err
	}
	epoch := ComputeServiceRuntimeEpoch(runtimeEpoch, calSHA, promptSHA)
	var owner, fence, digest string
	var ver int64
	if err := tx.QueryRowContext(ctx,
		`SELECT record_owner, fence_state, state_version, readback_sha256 FROM users WHERE id=?`,
		u.ID,
	).Scan(&owner, &fence, &ver, &digest); err != nil {
		return err
	}
	if owner == "" {
		owner = "user:" + u.ID
	}
	if fence == "" {
		fence = FenceStateActive
	}
	if ver <= 0 {
		ver = 1
	}
	if digest == "" {
		canonical := fmt.Sprintf("pts=%d|epoch=%d|day=%d|tier=%s|net=%.2f", u.Points, u.Epoch, u.Day, u.TierID, u.Wallet.Net)
		digest = computeRowReadbackSHA("users", u.ID, owner, ver, epoch, calSHA, promptSHA, canonical)
	}
	u.RecordFenceMeta = RecordFenceMeta{
		OwnerRef:       owner,
		FenceState:     fence,
		StateVersion:   ver,
		StateDigest:    digest,
		ExecutionEpoch: epoch,
	}
	for i := range u.Bets {
		b := &u.Bets[i]
		bOwner := "bet:" + b.ID
		bDigest := computeRowReadbackSHA("bets", b.ID, bOwner, 1, epoch, calSHA, promptSHA, fmt.Sprintf("u=%s|stake=%.2f|status=%s", u.ID, b.Stake, b.Status))
		b.RecordFenceMeta = RecordFenceMeta{
			OwnerRef:       bOwner,
			FenceState:     FenceStateActive,
			StateVersion:   1,
			StateDigest:    bDigest,
			ExecutionEpoch: epoch,
		}
	}
	return nil
}

func hydrateMatchFencesTx(ctx context.Context, tx *sql.Tx, matches []MatchRecord, runtimeEpoch string) error {
	if len(matches) == 0 {
		return nil
	}
	calSHA, promptSHA, err := verifyRuntimeSeals()
	if err != nil {
		return err
	}
	epoch := ComputeServiceRuntimeEpoch(runtimeEpoch, calSHA, promptSHA)
	rows, err := tx.QueryContext(ctx, `SELECT id, record_owner, fence_state, state_version, readback_sha256 FROM matches`)
	if err != nil {
		return err
	}
	defer rows.Close()
	byID := make(map[int]RecordFenceMeta, len(matches))
	for rows.Next() {
		var id int
		var m RecordFenceMeta
		if err := rows.Scan(&id, &m.OwnerRef, &m.FenceState, &m.StateVersion, &m.StateDigest); err == nil {
			byID[id] = m
		}
	}
	for i := range matches {
		m := &matches[i]
		meta := byID[m.ID]
		if meta.OwnerRef == "" {
			meta.OwnerRef = fmt.Sprintf("match:%d", m.ID)
		}
		if meta.FenceState == "" {
			meta.FenceState = FenceStateActive
		}
		if meta.StateVersion <= 0 {
			meta.StateVersion = 1
		}
		if meta.StateDigest == "" {
			canonical := fmt.Sprintf("%s|%s|%d:%d|%v", m.MatchDate, m.No, m.FT[0], m.FT[1], m.Settled)
			meta.StateDigest = computeRowReadbackSHA("matches", fmt.Sprintf("%d", m.ID), meta.OwnerRef, meta.StateVersion, epoch, calSHA, promptSHA, canonical)
		}
		meta.ExecutionEpoch = epoch
		m.RecordFenceMeta = meta
	}
	return nil
}

// FenceRecordUnknown places a core transactional row into UNKNOWN fence state
// so subsequent automated mutations fail closed until reconciled.
func (e *Engine) FenceRecordUnknown(ctx context.Context, table, idCol, idVal string) error {
	if !allowedFenceTable(table) {
		return fmt.Errorf("%w: unsupported table %q", ErrBadRequest, table)
	}
	return e.Store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "UPDATE "+table+" SET fence_state=? WHERE "+idCol+"=?", FenceStateUnknown, idVal)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// VerifyExpectedUserState validates a client-declared expected state digest
// against the current durable user state digest before mutating account state.
func (e *Engine) VerifyExpectedUserState(ctx context.Context, uid, expectedDigest string) (*UserState, error) {
	u, err := e.GetUserState(ctx, uid)
	if err != nil {
		return nil, err
	}
	if u.FenceState != "" && u.FenceState != FenceStateActive {
		return nil, fmt.Errorf("%w: user(%s) fence=%s", ErrRecordFencedUnknown, uid, u.FenceState)
	}
	exp := strings.ToLower(strings.TrimSpace(expectedDigest))
	if exp != "" && subtle.ConstantTimeCompare([]byte(exp), []byte(strings.ToLower(u.StateDigest))) != 1 {
		return nil, fmt.Errorf("%w: expected=%s current=%s", ErrStaleExpectedState, exp, u.StateDigest)
	}
	return u, nil
}
