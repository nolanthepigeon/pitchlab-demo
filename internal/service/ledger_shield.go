package service

import (
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strings"
)

const passOrdersSQL = `FROM orders WHERE user_id=? AND status='paid' AND
	(order_type IN ('promo_pass','pass') OR package_id IN ('pkg_promo_1','pkg_day','pkg_week','pkg_month'))`

type passRound struct {
	id, pkg, tier string
	remaining     int
	paidAt        int64
	netCents      int64
	pending, done bool
}

func (u *UserState) loadPasses(tx *sql.Tx) error {
	rows, err := tx.Query("SELECT id, package_id, tier_id, points, paid_at "+passOrdersSQL+" ORDER BY paid_at, seq, rowid", u.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	u.passDays = make(map[string]*passRound)
	for rows.Next() {
		r := new(passRound)
		if err := rows.Scan(&r.id, &r.pkg, &r.tier, &r.remaining, &r.paidAt); err != nil {
			return err
		}
		if r.tier == "" {
			r.tier = "tier_vip"
		}
		u.passRounds = append(u.passRounds, r)
	}
	return rows.Err()
}

// Spend purchased days in payment order. A gifted day has no paid owner.
func (u *UserState) nextPass(cost int, at int64) *passRound {
	for _, r := range u.passRounds {
		if r.remaining >= cost && r.paidAt <= at {
			return r
		}
	}
	return nil
}

func (u *UserState) applyDayDebit(date, order, label string, delta int, at int64) {
	if delta >= 0 {
		return
	}
	if date == "" {
		// Old unlock logs named the day without a year. Only match a unique
		// unlocked date and a pass that had already been paid at the time.
		if !strings.HasPrefix(label, "开启 ") {
			return
		}
		for _, d := range u.UnlockedDates {
			if label == "开启 "+dayInfoFromISO(d).Label+" 全部分析" {
				if date != "" {
					return
				}
				date = d
			}
		}
		if date == "" {
			return
		}
		if r := u.nextPass(-delta, at); r != nil {
			order = r.id
		}
	}
	for _, r := range u.passRounds {
		if order == r.id {
			r.remaining += delta
			u.passDays[date] = r
			return
		}
	}
}

// Only a credited entry consumes the order's entitlement.
func settlePassRounds(tx *sql.Tx, u *UserState, dayCost int, now int64) error {
	rounds := u.passRounds
	if dayCost <= 0 || len(rounds) == 0 {
		return nil
	}
	byID := make(map[string]*passRound, len(rounds))
	for _, r := range rounds {
		byID[r.id] = r
	}

	// Bets are in chronological order. Only legacy rows need the time range.
	legacy := -1
	for _, b := range u.Bets {
		if !b.IsPriority || b.Status == "cancelled" {
			continue
		}
		var r *passRound
		if b.passOrderID != nil {
			r = byID[*b.passOrderID]
		} else {
			for legacy+1 < len(rounds) && rounds[legacy+1].paidAt <= b.At {
				legacy++
			}
			if legacy >= 0 {
				r = rounds[legacy]
			}
		}
		if r == nil {
			continue
		}
		if b.Status == "pending" || b.ReviewReason != "" {
			r.pending = true
			continue
		}
		r.done = true
		r.netCents += int64(math.Round((b.Payout - b.Stake) * 100))
	}

	for _, r := range rounds {
		marker := "[shield:" + r.id + "]"
		var notified, credited bool
		for _, entry := range u.Events {
			label, _ := entry[1].(string)
			if strings.HasSuffix(label, marker) {
				notified = true
				if delta, _ := entry[2].(int); delta > 0 {
					credited = true
				}
			}
		}

		winKey, grantKey := "priorityRenew_"+r.id, "priorityShield_"+r.id
		if !r.done || r.pending {
			u.Inbox = slices.DeleteFunc(u.Inbox, func(msg InboxMsg) bool {
				return msg.Key == winKey || msg.Key == grantKey
			})
			continue
		}
		qualifies := r.netCents < 0 || r.pkg == "pkg_day" && r.netCents == 0
		body := fmt.Sprintf("本卡优先策略累计模拟净收益 ¥%.2f。", float64(r.netCents)/100)
		u.Inbox = slices.DeleteFunc(u.Inbox, func(msg InboxMsg) bool {
			return (msg.Key == winKey && qualifies) || (msg.Key == grantKey && !qualifies)
		})
		for i := range u.Inbox {
			if u.Inbox[i].Key == winKey {
				u.Inbox[i].Title = "本轮优先策略已结算"
				u.Inbox[i].Body = body
			}
		}
		if r.remaining >= dayCost || credited || (notified && !qualifies) {
			continue
		}

		bonus := 0
		msg := InboxMsg{Key: winKey, Title: "本轮优先策略已结算", Body: body, At: now}
		label := fmt.Sprintf("本轮优先策略净收益 ¥%.2f %s", float64(r.netCents)/100, marker)
		if qualifies {
			bonus = dayCost
			switch r.pkg {
			case "pkg_day":
				bonus = 10
			case "pkg_promo_1", "pkg_month":
				bonus = 50
			case "pkg_week":
				bonus = 30
			}
			if r.netCents == 0 {
				body = "本卡优先策略模拟收支持平。"
			}
			label = fmt.Sprintf("次卡自动补赠 +%d 积分 %s", bonus, marker)
			msg = InboxMsg{Key: grantKey, Title: "次卡补赠已到账", Body: body + fmt.Sprintf("已补赠 %d 积分。", bonus), At: now}
		}
		if _, err := tx.Exec("INSERT INTO point_logs(user_id,label,delta,created_at) VALUES(?,?,?,?)", u.ID, label, bonus, now); err != nil {
			return err
		}
		u.Points += bonus
		u.Inbox = append(u.Inbox, msg)
	}
	return nil
}
