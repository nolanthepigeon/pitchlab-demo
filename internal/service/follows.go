package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"pitchlab/internal/quant"
)

type FollowChange struct {
	Mid        int   `json:"mid"`
	Follow     *bool `json:"follow"`
	PlanAlerts *bool `json:"planAlerts"`
}

func (e *Engine) Follows(ctx context.Context, uid string, c FollowChange) ([]int, bool, error) {
	mids := []int{}
	var enabled bool
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		switch {
		case c.PlanAlerts != nil:
			stmt := "DELETE FROM muted_plan_alerts WHERE user_id=?"
			if !*c.PlanAlerts {
				stmt = "INSERT OR IGNORE INTO muted_plan_alerts(user_id) VALUES(?)"
			}
			if _, err := tx.Exec(stmt, uid); err != nil {
				return err
			}
		case c.Follow != nil && *c.Follow:
			var id int
			err := tx.QueryRow("SELECT id FROM matches WHERE id=? AND (? OR (match_date<>'' AND id>=?))", c.Mid, e.demoFixturesEnabled(), firstLiveMatchID).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if _, err := tx.Exec("INSERT OR IGNORE INTO match_follows VALUES(?,?,?)", uid, id, time.Now().UnixMilli()); err != nil {
				return err
			}
		case c.Follow != nil:
			if _, err := tx.Exec("DELETE FROM match_follows WHERE match_id=? AND user_id=?", c.Mid, uid); err != nil {
				return err
			}
		}
		if err := tx.QueryRow("SELECT NOT EXISTS(SELECT 1 FROM muted_plan_alerts WHERE user_id=?)", uid).Scan(&enabled); err != nil {
			return err
		}
		rows, err := tx.Query("SELECT match_id FROM match_follows WHERE user_id=? ORDER BY created_at,match_id", uid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				return err
			}
			mids = append(mids, id)
		}
		return rows.Err()
	})
	return mids, enabled, err
}

const visibleNotices = "(n.user_id='' OR n.user_id=?1) AND (?2 OR n.user_id<>'' OR n.match_id>=?3)"

func (e *Engine) ReadNotifications(ctx context.Context, uid string, id int64) error {
	_, err := e.Store.DB.ExecContext(ctx, `INSERT OR IGNORE INTO notification_reads(user_id,notification_id)
 SELECT ?1,n.id FROM notifications n WHERE `+visibleNotices+` AND (?4=0 OR n.id=?4)`, uid, e.demoFixturesEnabled(), firstLiveMatchID, id)
	return err
}

type matchNotice struct {
	play string
	opt  *int
	text string
	mode string
}
type recipient struct {
	follows bool
	plans   []string
	lines   []string
}

// Compare only confirmed transitions inside the write transaction. A retry
// sees the already applied values. No order, report or entitlement is changed.
func deliverMatchTx(tx *sql.Tx, mid int, at, version int64, tag string, changes []matchNotice) error {
	if len(changes) == 0 || at <= 0 {
		return nil
	}
	var no, home, away string
	if err := tx.QueryRow(`SELECT no,coalesce(nullif(home_name,''),home),coalesce(nullif(away_name,''),away) FROM matches WHERE id=?`, mid).Scan(&no, &home, &away); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT user_id,'','',-1,'' FROM match_follows WHERE match_id=?1 AND created_at<=?2
 UNION ALL SELECT p.user_id,p.bet_id,json_extract(l.value,'$.play'),
 json_extract(l.value,'$.opt'),p.passes_json
 FROM plans p JOIN bets b ON b.id=p.bet_id AND b.user_id=p.user_id JOIN json_each(p.legs_json) l
 WHERE b.status='pending' AND p.deleted=0 AND b.deleted=0 AND p.created_at<=?2
 AND json_extract(l.value,'$.m')=?1 AND NOT EXISTS(SELECT 1 FROM muted_plan_alerts x WHERE x.user_id=p.user_id)
 ORDER BY 1,2`, mid, at)
	if err != nil {
		return err
	}
	defer rows.Close()
	people := map[string]*recipient{}
	for rows.Next() {
		var uid, pid, play, passes string
		var opt int
		if err := rows.Scan(&uid, &pid, &play, &opt, &passes); err != nil {
			return err
		}
		dest := people[uid]
		if dest == nil {
			dest = &recipient{}
			people[uid] = dest
		}
		dest.follows = dest.follows || pid == ""
		for _, ch := range changes {
			if pid != "" {
				if ch.play != "" && ch.play != play || ch.opt != nil && *ch.opt != opt {
					continue
				}
				if ch.mode == "single" && !strings.Contains(passes, "single") || ch.mode == "pass" && passes == `["single"]` {
					continue
				}
				if !slices.Contains(dest.plans, pid) {
					dest.plans = append(dest.plans, pid)
				}
			} else if ch.mode == "ticket" {
				continue
			}
			if !slices.Contains(dest.lines, ch.text) {
				dest.lines = append(dest.lines, ch.text)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for uid, d := range people {
		if len(d.lines) == 0 {
			continue
		}
		src := "follow"
		detail := ""
		if len(d.plans) > 0 {
			src = "plan"
			if d.follows {
				src = "both"
			}
			detail = fmt.Sprintf("。关联 %d 张已存方案，原单按保存时记录结算", len(d.plans))
		}
		suffix := "。再次模拟前请核对最新条件。"
		if tag == "研判更新" {
			suffix = "。可对照前后两版判断。"
		}
		title := no + "｜" + home + " vs " + away
		body := "北京时间 " + quoteTime(at) + "，" + strings.Join(d.lines, "，") + detail + suffix
		res, err := tx.Exec("INSERT INTO notifications(user_id,tag,title,body,match_id,created_at) VALUES(?,?,?,?,?,?)", uid, tag, title, body, mid, at)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		plans, _ := json.Marshal(d.plans)
		if _, err = tx.Exec("INSERT INTO notification_links VALUES(?,?,?,?)", id, version, src, string(plans)); err != nil {
			return err
		}
	}
	return nil
}

func notifyColumnTx(tx *sql.Tx, mid int, prev columnEdition, now columnContext) error {
	if prev.At <= 0 || now.At <= prev.At || (prev.Direction == "" || now.Direction == "" || prev.Direction == now.Direction) && (now.Summary == nil || !now.Summary.JudgmentChanged) {
		return nil
	}
	return deliverMatchTx(tx, mid, now.At, now.At, "研判更新", []matchNotice{{text: "赛前主判断已调整"}})
}

type noticeMeta struct {
	marketFlags
	QuoteSources map[string]string  `json:"quoteSources"`
	Sports       MatchSportsPayload `json:"sports"`
}

// Only alert on comparable, observed quotes or explicit state changes.
// A vanished quote, a new source and an ordinary clock boundary are silent.
func noticeChanges(old, cur noticeMeta, a, b quant.OddsSet, oldLine, line int, at int64) []matchNotice {
	var out []matchNotice
	add := func(s string) { out = append(out, matchNotice{text: s}) }
	if old.LiveStatus != cur.LiveStatus && (cur.LiveStatus == "延期" || cur.LiveStatus == "已取消" || cur.LiveStatus == "取消") {
		add("赛事" + cur.LiveStatus)
	}
	for i, side := range []string{"主队", "客队"} {
		prev, now := old.Sports.HomeLineup, cur.Sports.HomeLineup
		before, after := old.Sports.HomeInjuries, cur.Sports.HomeInjuries
		if i == 1 {
			prev, now = old.Sports.AwayLineup, cur.Sports.AwayLineup
			before, after = old.Sports.AwayInjuries, cur.Sports.AwayInjuries
		}
		if now != nil && now.Source != "" && now.Confirmed && !now.Reference && now.ObservedAt > 0 && now.ObservedAt <= at && len(now.XI) == 11 &&
			(prev == nil || (!prev.Confirmed || prev.Reference) && prev.ObservedAt <= now.ObservedAt) {
			add(side + "首发已确认")
		}
		if cur.Sports.UpdatedAt > old.Sports.UpdatedAt && cur.Sports.UpdatedAt <= at {
			for _, x := range after {
				if x.Player == "" || x.SourceLabel == "" && x.SourceURL == "" || translateInjuryStatusCN(x.Status) != "本场缺阵" {
					continue
				}
				if slices.ContainsFunc(before, func(y MatchInjuryItem) bool {
					return y.Player == x.Player && translateInjuryStatusCN(y.Status) == "出战待定"
				}) {
					add(side + x.Player + "由待定转为确认缺阵")
				}
			}
		}
	}
	aFact, bFact := old.SaleFact, cur.SaleFact
	if bFact.Source != "" && aFact.Source != "" && !cur.MarketUnavailable && bFact.ObservedAt > 0 && bFact.ObservedAt <= at && bFact.ObservedAt >= aFact.ObservedAt && (bFact.UpdatedAt == 0 || bFact.UpdatedAt > aFact.UpdatedAt) {
		if aFact.Status == "open" && bFact.Status == "paused" {
			add("本场暂停销售")
		}
		if aFact.Status == "paused" && bFact.Status == "open" && cur.SaleStatus == "open" {
			add("本场恢复销售")
		}
	}
	if old.SaleStatus != "open" || cur.SaleStatus != "open" || cur.MarketUnavailable || cur.MarketObservedAt <= 0 || cur.MarketObservedAt < old.MarketObservedAt || cur.MarketObservedAt > at {
		return out
	}
	for i, play := range []string{"spf", "rq", "crs", "ttg", "hafu"} {
		label := []string{"胜平负", "让球胜平负", "比分", "总进球数", "半全场"}[i]
		left, right := old.QuoteSources[play], cur.QuoteSources[play]
		if left == "" {
			left = old.Source
		}
		if right == "" {
			right = cur.Source
		}
		if left == "" || left != right || !old.QuotedPlays[play] || !cur.QuotedPlays[play] {
			continue
		}
		for _, p := range []struct {
			old, new    map[string]bool
			mode, label string
		}{
			{old.SinglePlays, cur.SinglePlays, "single", "单关"}, {old.PassPlays, cur.PassPlays, "pass", "过关"},
		} {
			v, ok := p.old[play]
			w, yes := p.new[play]
			if ok && yes && v != w {
				action := "暂停"
				if w {
					action = "开放"
				}
				out = append(out, matchNotice{play: play, mode: p.mode, text: label + action + p.label})
			}
		}
		if play == "rq" && oldLine != line && oldLine != 0 && line != 0 {
			out = append(out, matchNotice{play: play, text: fmt.Sprintf("主队让球由%+d调整为%+d", oldLine, line)})
			continue
		}
		for j := 0; ; j++ {
			x, ok := lookupSP(a, play, j)
			if !ok {
				break
			}
			y, _ := lookupSP(b, play, j)
			if x <= 1 || y <= 1 || x == y {
				continue
			}
			mode := "ticket"
			if (play == "spf" || play == "rq") && quoteJump(x, y) {
				mode = ""
			}
			name := dailyChoiceLabel(quant.Leg{Play: play, Opt: j, Hcap: &line})
			out = append(out, matchNotice{play: play, opt: &j, mode: mode, text: fmt.Sprintf("%s SP %.2f → %.2f", name, x, y)})
		}
	}
	return out
}
func notifyMatchTx(tx *sql.Tx, mid int, at int64, oldMeta, oldOdds string, oldHcap int) error {
	var meta, odds string
	var hcap int
	if err := tx.QueryRow("SELECT meta_json, odds_json,hcap FROM matches WHERE id=?", mid).Scan(&meta, &odds, &hcap); err != nil {
		return err
	}
	var prev, now noticeMeta
	var a, b quant.OddsSet
	if json.Unmarshal([]byte(oldMeta), &prev) != nil || json.Unmarshal([]byte(meta), &now) != nil {
		return nil
	}
	if oldOdds != "" {
		if json.Unmarshal([]byte(oldOdds), &a) != nil || json.Unmarshal([]byte(odds), &b) != nil {
			return nil
		}
	} else {
		oldHcap = hcap
	}
	changes := noticeChanges(prev, now, a, b, oldHcap, hcap, at)
	return deliverMatchTx(tx, mid, at, 0, "赛事变化", changes)
}
