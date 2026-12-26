package service

import (
	"context"
	"database/sql"
	"fmt"
)

const voidedSQL = "COALESCE(json_extract(NULLIF(meta_json,''),'$.voided'),0)"
const voidReviewReason = "已剔除取消场次，等待其余场次赛果。"

// ConfirmMatchVoid is an explicit operator decision, never inferred from
// missing scores, suspended sales, a postponed kickoff or a vanished fixture.
func (e *Engine) ConfirmMatchVoid(ctx context.Context, id int) error {
	_, err := e.recordMatchDecision(ctx, id, func(tx *sql.Tx, now int64) (bool, error) {
		var voided bool
		err := tx.QueryRow("SELECT "+voidedSQL+" FROM matches WHERE id=?", id).Scan(&voided)
		if err == sql.ErrNoRows {
			return false, ErrNotFound
		}
		if err != nil || voided {
			return false, err
		}
		// Closed to new sales and feed writes, without a calibrated score.
		_, err = tx.Exec(`UPDATE matches SET settled=1,result_calibrated=0,
			meta_json=json_set(json_remove(COALESCE(NULLIF(meta_json,''),'{}'),'$.liveScore','$.liveStatus'),
				'$.voided',json('true'),'$.saleOpen',json('false'),'$.htKnown',json('false')),
			updated_at=? WHERE id=?`, now, id)
		if err == nil {
			err = deliverMatchTx(tx, id, now, 0, "赛事变化", []matchNotice{{text: "本场已确认取消"}})
		}
		return err == nil, err
	})
	return err
}

func applyVoidToBet(tx *sql.Tx, uid string, b *BetRecord, matches map[int]MatchRecord, id int, allConfirmed bool, now int64) error {
	allVoided := true
	for _, leg := range b.Legs {
		if !matches[leg.M].Voided {
			allVoided = false
			break
		}
	}
	label := fmt.Sprintf("%s 确认取消，等待其余场次赛果", matches[id].No)
	oldPay := b.Payout
	b.Payout = 0
	b.Status, b.SettledAt, b.ReviewReason = "pending", 0, voidReviewReason
	if allVoided {
		b.Status, b.SettledAt, b.ReviewReason = "cancelled", now, ""
		label = fmt.Sprintf("%s 确认取消，释放模拟投入 ¥%.2f", matches[id].No, b.Stake)
	} else if allConfirmed {
		b.Payout, b.Status = computeBetPayout(*b, matches)
		b.SettledAt, b.ReviewReason = now, ""
		label = fmt.Sprintf("%s 已取消，按其余场次原报价重算，回款 ¥%.2f", matches[id].No, b.Payout)
	}
	if oldPay > 0 {
		label += fmt.Sprintf("，原回款 ¥%.2f 已冲回", oldPay)
	}
	if _, err := tx.Exec("UPDATE bets SET status=?,payout=?,settled_at=? WHERE id=?", b.Status, b.Payout, b.SettledAt, b.ID); err != nil {
		return err
	}
	_, err := tx.Exec("INSERT INTO point_logs(user_id,label,delta,created_at) VALUES(?,?,0,?)", uid, label, now)
	return err
}
