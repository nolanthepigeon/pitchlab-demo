package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"pitchlab/internal/quant"
)

// Confirmed legacy rows predate the explicit half-time flag. In particular,
// a recorded 0:0 alone cannot distinguish a manual score from missing data.
const knownHalfSQL = "COALESCE(json_extract(NULLIF(meta_json,''), '$.htKnown'), result_calibrated OR settled)"

// ApplyAutoResult accepts a confirmed regulation score. A missing half-time
// score leaves only bets that depend on that half awaiting settlement.
func (e *Engine) ApplyAutoResult(ctx context.Context, id int, ft [2]int, ht *[2]int) error {
	_, err := e.applyMatchResult(ctx, id, ft, ht, true, nil)
	return err
}

func writeMatchResult(tx *sql.Tx, id int, ft [2]int, ht *[2]int, automatic bool, now int64) (bool, error) {
	var confirmed, known, voided bool
	var full, half [2]int
	err := tx.QueryRow(`SELECT result_calibrated OR settled, `+knownHalfSQL+`,`+voidedSQL+`,
		ft_home, ft_away, ht_home, ht_away FROM matches WHERE id=?`, id).
		Scan(&confirmed, &known, &voided, &full[0], &full[1], &half[0], &half[1])
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	// Once confirmed, automatic sources may only complete a missing half
	// for the same full-time score. An operator always confirms both.
	if voided {
		if automatic {
			return false, nil
		}
		return false, fmt.Errorf("%w: 赛事已确认取消，不能按比分结算", ErrBadRequest)
	}
	if automatic && confirmed && (known || ht == nil || ft != full) {
		return false, nil
	}
	if ht != nil {
		half, known = *ht, true
	} else if !known {
		half = [2]int{}
	}
	_, err = tx.Exec(`UPDATE matches SET ft_home=?,ft_away=?,ht_home=?,ht_away=?,
		meta_json=json_set(json_remove(COALESCE(NULLIF(meta_json,''),'{}'), '$.liveScore', '$.liveStatus'),
			'$.htKnown', json(?), '$.saleOpen', json('false')),
		result_calibrated=1,settled=1,updated_at=? WHERE id=?`,
		ft[0], ft[1], half[0], half[1], strconv.FormatBool(known), now, id)
	return err == nil, err
}

func legReady(l quant.Leg, m MatchRecord) bool {
	return m.Voided || matchHasConfirmedResult(m) && (l.Play != "hafu" || m.HTKnown) && (l.Play != "rq" || l.Hcap != nil)
}

func beforeKickoff(m MatchRecord, now time.Time) bool {
	ko, err := time.Parse(time.RFC3339, m.KOISO)
	return err == nil && ko.After(now)
}

// Read only the requested bet's fixtures, including reschedules, while the
// deletion transaction owns the ledger. A sale cutoff alone is not kickoff.
func canCancelBet(tx *sql.Tx, b BetRecord, settled []int, now time.Time) (bool, error) {
	rows, err := tx.Query(`SELECT m.id,m.match_date,m.ko,m.settled,m.result_calibrated,`+voidedSQL+`,
		coalesce(json_extract(nullif(m.meta_json,''),'$.liveStatus'),'')
		FROM bets b JOIN json_each(b.legs_json) leg JOIN matches m ON m.id=json_extract(leg.value,'$.m')
		WHERE b.id=?`, b.ID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var m MatchRecord
		var status string
		if err := rows.Scan(&m.ID, &m.MatchDate, &m.KO, &m.Settled, &m.ResultCalibrated, &m.Voided, &status); err != nil {
			return false, err
		}
		n++
		if m.Voided {
			continue
		}
		if m.Settled || containsInt(settled, m.ID) {
			return false, nil
		}
		if m.ID >= firstLiveMatchID && m.MatchDate != "" {
			projectMatchSchedule(&m, nil)
			if m.ResultCalibrated || !beforeKickoff(m, now) {
				return false, nil
			}
			switch status {
			case "比赛中", "上半场", "中场休息", "下半场", "已完赛":
				return false, nil
			}
		}
	}
	return n > 0 && n == len(b.Legs), rows.Err()
}

// Nil passes check market availability for calendar unlocks. Each requested mode applies to every leg.
func preparePlanLeg(m MatchRecord, l quant.Leg, passes []string, now time.Time) (quant.Leg, error) {
	if m.Voided {
		return l, fmt.Errorf("%w: 赛事已确认取消", ErrBadRequest)
	}
	if !m.IsDemo {
		if matchHasConfirmedResult(m) || !beforeKickoff(m, now) {
			return l, fmt.Errorf("%w: %s 已截止模拟", ErrBadRequest, m.No)
		}
		if err := checkMarket(m.Meta, l.Play, now, passes...); err != nil {
			return l, err
		}
	}
	sp, ok := lookupSP(m.Odds, l.Play, l.Opt)
	if !ok || sp <= 1 || math.IsNaN(sp) || math.IsInf(sp, 0) {
		return l, fmt.Errorf("%w: 无效的玩法或选项", ErrBadRequest)
	}
	if l.Mult < 0 || l.Mult > quant.MaxMultiplier || l.Mult > 0 && !containsStr(passes, "single") {
		return l, fmt.Errorf("%w: 单关分仓倍数需为 1–%d 的整数", ErrBadRequest, quant.MaxMultiplier)
	}
	// Availability probes use nil passes. Live orders must carry the quoted line.
	if !m.IsDemo && len(passes) > 0 && (l.SP != sp ||
		(l.Play == "rq" && (l.Hcap == nil || *l.Hcap != m.Hcap))) {
		return l, fmt.Errorf("%w: 赛事数据已更新，请刷新后核对方案", ErrBadRequest)
	}
	var prices marketFlags
	_ = json.Unmarshal(m.Meta, &prices)
	l.SP, l.Hcap, l.Quoted = sp, nil, nil
	if quoted, ok := prices.QuotedPlays[l.Play]; ok {
		l.Quoted = &quoted
	}
	if l.Play == "rq" {
		l.Hcap = &m.Hcap
	}
	return l, nil
}

// The original plan survives display deletion. Never substitute today's line
// for an untraceable historical one or change a previously booked payout.
func restoreOriginalHandicap(tx *sql.Tx, uid string, b *BetRecord) error {
	if b.Status == "cancelled" {
		return nil
	}
	var original []quant.Leg
	for i := range b.Legs {
		l := &b.Legs[i]
		if l.Play != "rq" || l.Hcap != nil {
			continue
		}
		if original == nil {
			var raw string
			err := tx.QueryRow(`SELECT legs_json FROM plans WHERE user_id=? AND bet_id=?`, uid, b.ID).Scan(&raw)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if err != nil || json.Unmarshal([]byte(raw), &original) != nil {
				original = []quant.Leg{}
			}
		}
		if i < len(original) {
			o := original[i]
			if o.M == l.M && o.Play == l.Play && o.Opt == l.Opt {
				l.Hcap = o.Hcap
			}
		}
		if l.Hcap == nil && b.ReviewReason == "" {
			b.ReviewReason = "原让球数待核实"
		}
	}
	return nil
}
