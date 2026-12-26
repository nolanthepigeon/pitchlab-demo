package service

import (
	"database/sql"
	"fmt"
	"slices"
	"time"
)

// An explicit reference is an attribution made by the user, independent of
// whether the ticket reproduces a daily plan. Never infer it from leg choices.
func archiveSaved(tx *sql.Tx, u *UserState, bid string, fixtures map[int]MatchRecord, now int64, versions ...map[int]int64) error {
	if len(versions) == 0 {
		return nil
	}
	for id, at := range versions[0] {
		m, ok := fixtures[id]
		if !ok || m.IsDemo || at <= 0 || at > now {
			return fmt.Errorf("%w: 采用的研判版本无效", ErrBadRequest)
		}
		if !archiveReportAccess(u, m.MatchDate) {
			return fmt.Errorf("%w: 该比赛日研判尚未解锁", ErrForbidden)
		}
		var valid bool
		err := tx.QueryRow(editionsSQL+`SELECT EXISTS(SELECT 1 FROM editions WHERE match_id=? AND at=? AND json_extract(doc,'$.at')=at
    AND json_extract(doc,'$.matchDate')=? AND json_extract(doc,'$.koIso')=? AND json_extract(doc,'$.verdict')<>'')`, id, at, m.MatchDate, m.KOISO).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid || !beforeKickoff(m, time.UnixMilli(now)) {
			return fmt.Errorf("%w: 找不到对应的赛前研判", ErrBadRequest)
		}
		if _, err := tx.Exec("INSERT INTO archive_saved(bet_id,match_id,version) VALUES(?,?,?)", bid, id, at); err != nil {
			return err
		}
	}
	return nil
}

func archiveReportAccess(u *UserState, date string) bool {
	if !u.DataSubscription && !slices.Contains(u.UnlockedDates, date) {
		return false
	}
	firstDay := len(u.UnlockedDates) == 1 && date == u.CurrentDate
	if u.TierID == "" {
		if u.SubUntil != "" {
			return u.Level > 0 && u.SubUntil > time.Now().In(archiveZone).Format(time.DateOnly)
		}
		return u.Level > 0 || firstDay
	}
	return u.Permissions.CanViewGossip || u.TierID == "tier_trial" && firstDay && u.SubUntil == ""
}

func archiveScore(pair [2]int) string { return fmt.Sprintf("%d:%d", pair[0], pair[1]) }

// Preserve even a pre-migration result when it is first corrected. The score,
// audit row and all affected payouts commit in the same ledger transaction.
func archiveMatchResult(tx *sql.Tx, id int, ft [2]int, ht *[2]int, automatic bool, now int64) (bool, error) {
	var oldFT, oldHT [2]int
	var confirmed, known bool
	err := tx.QueryRow(`SELECT result_calibrated OR settled,`+knownHalfSQL+`,ft_home,ft_away,ht_home,ht_away FROM matches WHERE id=?`, id).Scan(&confirmed, &known, &oldFT[0], &oldFT[1], &oldHT[0], &oldHT[1])
	if err == sql.ErrNoRows {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	written, err := writeMatchResult(tx, id, ft, ht, automatic, now)
	if err != nil || !written || !confirmed || (ft == oldFT && (ht == nil || known && *ht == oldHT)) {
		return written, err
	}
	var before, after string
	if known {
		before = archiveScore(oldHT)
		after = before
	}
	if ht != nil {
		after = archiveScore(*ht)
	}
	reason := "人工校准"
	if automatic {
		reason = "赛果源补录半场"
	}
	_, err = tx.Exec(`INSERT INTO archive_results(match_id,at,old_ft,old_ht,ft,ht,reason) VALUES(?,?,?,?,?,?,?)`, id, now, archiveScore(oldFT), before, archiveScore(ft), after, reason)
	return err == nil, err
}
