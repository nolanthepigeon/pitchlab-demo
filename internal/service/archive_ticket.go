package service

import (
	"encoding/json"
	"math"
	"slices"
	"time"

	"pitchlab/internal/quant"
)

func archiveLabel(l quant.Leg) string {
	if l.Opt < 0 || l.Play == "rq" && l.Hcap == nil {
		return ""
	}
	var opts []string
	switch l.Play {
	case "spf":
		opts = quant.SPFOpts
	case "rq":
		opts = quant.RQOpts
	case "crs":
		opts = quant.CRSOpts
	case "ttg":
		opts = quant.TTGOpts
	case "hafu":
		opts = quant.HAFUOpts
	}
	if l.Opt >= len(opts) {
		return ""
	}
	return dailyChoiceLabel(l)
}

func (r *archiveReader) legs(it *ArchiveItem, legs []quant.Leg, versions map[int]int64) bool {
	selected := false
	var corrections []string
	seen := map[int]bool{}
	for _, l := range legs {
		leg := ArchiveLeg{Leg: l, Label: archiveLabel(l)}
		if l.SP <= 1 || leg.Label == "" || l.Quoted != nil && !*l.Quoted || it.Kind == "saved" && l.Quoted == nil {
			leg.SP = 0
		}
		m := r.matches[l.M]
		if m == nil {
			leg.Reason = "赛事身份待核"
			it.Legs = append(it.Legs, leg)
			continue
		}
		if m.selected && !selected {
			it.ArchiveFixture = m.ArchiveFixture
			selected = true
		}
		if !seen[l.M] {
			seen[l.M] = true
			for _, c := range m.Corrections {
				corrections = append(corrections, m.No+" "+c)
			}
		}
		leg.ArchiveFixture = m.ArchiveFixture
		leg.selected = m.selected
		if v := versions[l.M]; v > 0 {
			leg.Version, leg.Reason = v, "缺少对应原稿"
			for i, d := range m.reports {
				if d.At == v && v <= it.At {
					leg.ArchiveCall = r.edition(m, i).ArchiveCall
					break
				}
			}
		} else if it.Kind == "saved" {
			leg.Reason = "未关联研判"
		}
		it.Legs = append(it.Legs, leg)
	}
	it.Corrections = corrections
	if len(seen) == 1 && len(it.Legs) > 0 && it.Kind == "saved" {
		it.ArchiveCall = it.Legs[0].ArchiveCall
		// Only the linked report can be locked. The user owns the ticket.
		it.Locked = false
		it.Reason = ""
	}
	return selected
}

func (r *archiveReader) saved() error {
	// Include removed tickets for reconciliation. Cancellation is an exclusion,
	// and removing a displayed ticket after kickoff does not cancel a settlement.
	rows, err := r.tx.Query(`SELECT b.id,b.created_at,b.legs_json,b.passes_json,b.multiple,b.stake,b.payout,b.status,b.settled_at,b.is_priority,b.plan_source,
 (SELECT json_group_object(match_id,version) FROM archive_saved WHERE bet_id=b.id)
 FROM bets b WHERE user_id=? AND (?='' OR id=?) AND kind='plan'`, r.user.ID, r.BetID, r.BetID)
	if err != nil {
		return err
	}
	defer rows.Close()
	// loadUserTx already restores legacy handicaps from the original plan.
	original := make(map[string][]quant.Leg, len(r.user.Bets))
	for _, b := range r.user.Bets {
		original[b.ID] = b.Legs
	}
	for rows.Next() {
		it := ArchiveItem{Kind: "saved", Counted: true, Headline: "用户保存"}
		var raw, passes, refs, source string
		var priority bool
		var payout float64
		if err := rows.Scan(&it.BetID, &it.At, &raw, &passes, &it.Multiple, &it.Stake, &payout, &it.Status, &it.SettledAt, &priority, &source, &refs); err != nil {
			return err
		}
		legs := original[it.BetID]
		var versions map[int]int64
		if legs == nil && json.Unmarshal([]byte(raw), &legs) != nil {
			continue
		}
		_ = json.Unmarshal([]byte(refs), &versions)
		_ = json.Unmarshal([]byte(passes), &it.Passes)
		if !r.legs(&it, legs, versions) {
			continue
		}
		if priority {
			it.Headline = "保存今日优选"
		} else if source == "match" {
			it.Headline = "保存本场优选"
		}
		switch it.Status {
		case "won", "lost", "even":
			it.setAmount(payout)
		case "cancelled", "void":
			it.Reason = "已取消"
		case "pending":
		default:
			it.Reason = "结算待核"
		}
		r.items = append(r.items, it)
	}
	return rows.Err()
}

func (it *ArchiveItem) setAmount(payout float64) {
	net := math.Round((payout-it.Stake)*100) / 100
	it.Payout, it.Net = &payout, &net
}

type archiveBook struct {
	KO     string
	Market struct {
		M    int
		Legs []quant.Leg
	}
}

func (r *archiveReader) daily() error {
	rows, err := r.tx.Query(`SELECT fixture_date,as_of,decision_json,market_json FROM daily_decisions
 WHERE user_id=? AND as_of>0 AND as_of<cutoff AND fixture_date>=? AND (?='' OR fixture_date<=?) ORDER BY fixture_date,as_of,id`, r.user.ID, r.From, r.To, r.To)
	if err != nil {
		return err
	}
	defer rows.Close()
	// Choose the published version before applying leg filters. Never promote a
	// superseded offer just because a later version omitted the searched match.
	var group []ArchiveItem
	flush := func() {
		if len(group) == 0 {
			return
		}
		index := len(group) - 1
		if r.View == "first" {
			index = 0
		}
		for i, it := range group {
			it.Counted = i == index
			if !it.Counted && r.Category == "review" {
				continue
			}
			if it.MatchID == 0 && (r.MatchID != 0 || r.League != "" || r.Followed) {
				continue
			}
			it.FirstVersion, it.LatestVersion = group[0].At, group[len(group)-1].At
			if i > 0 {
				it.PreviousVersion = group[i-1].At
			}
			r.items = append(r.items, it)
		}
		group = nil
	}
	for rows.Next() {
		var date, raw, market string
		var at int64
		if err := rows.Scan(&date, &at, &raw, &market); err != nil {
			return err
		}
		var d DailyDecision
		if json.Unmarshal([]byte(raw), &d) != nil || d.Day != date {
			continue
		}
		if len(group) > 0 && group[0].Date != date {
			flush()
		}
		it := ArchiveItem{Kind: "daily", At: at, Status: d.Status}
		it.Date, it.Version = date, at
		if !r.user.Permissions.CanUseAutoRecommend || !r.user.FullSubscription && !slices.Contains(r.user.UnlockedDates, date) {
			it.Locked, it.Reason, it.Status = true, "该比赛日策略未解锁", "locked"
		} else {
			it.Headline = d.Headline
			for _, line := range []string{d.Reason, d.Contrast} {
				if line != "" && line != d.Headline {
					it.Changes = append(it.Changes, line)
				}
			}
			var books []archiveBook
			_ = json.Unmarshal([]byte(market), &books)
			if r.Category == "strategy" {
				for id, decision := range d.Matches {
					m := r.matches[id]
					if decision != nil && m != nil && m.selected && m.Date == date && beforeKickoff(m.record, time.UnixMilli(at)) {
						r.matchPlan(m, decision, books, at)
					}
				}
			}
			if d.Plan == nil || d.Status != "recommend" {
				it.Kind, it.Reason = "observe", "未发布方案"
				if d.Headline != "" {
					it.Reason = d.Headline
					it.Headline = ""
				}
				if d.Status == "empty" {
					it.Kind, it.Reason = "empty", "空仓"
				}
				for _, book := range books {
					if m := r.matches[book.Market.M]; m != nil && m.selected {
						it.MatchID = m.MatchID
						break
					}
				}
			} else {
				r.settleDaily(&it, d.Plan, books)
				it.Date = date
			}
		}
		group = append(group, it)
	}
	flush()
	return rows.Err()
}

// Only account publications carry the actual per-match decision. Replaying
// today's model or taking the global 1X2 pick would change the saved choice.
func (r *archiveReader) matchPlan(m *archiveMatch, d *DailyDecision, books []archiveBook, at int64) {
	it := ArchiveItem{Kind: "match", ArchiveFixture: m.ArchiveFixture, At: at, Headline: d.Headline, Counted: true}
	it.Version, it.FirstVersion, it.LatestVersion = at, at, at
	if m.plan != nil {
		if r.View == "first" {
			m.plan.LatestVersion = at
			return
		}
		it.FirstVersion, it.PreviousVersion = m.plan.FirstVersion, m.plan.At
	}
	if d.Plan == nil || d.Status != "recommend" {
		it.Status, it.Reason = "excluded", "本场观察"
		if d.Status == "empty" {
			it.Reason = "本场空仓"
		}
	} else if slices.ContainsFunc(d.Plan.Legs, func(l quant.Leg) bool { return l.M != m.MatchID }) {
		it.Status, it.Reason, it.Headline = "excluded", "赛程待核", ""
	} else {
		r.settleDaily(&it, d.Plan, books)
	}
	m.plan = &it
}

func (r *archiveReader) settleDaily(it *ArchiveItem, p *quant.DailyPlan, books []archiveBook) {
	fixtures := map[int]MatchRecord{}
	it.Stake, it.Multiple, it.Passes = p.Stake, p.Mult, p.Passes
	pending := false
	for i, l := range p.Legs {
		m := r.matches[l.M]
		p.Legs[i].PerUnitPrize = true
		verified := slices.ContainsFunc(books, func(book archiveBook) bool {
			return book.Market.M == l.M && slices.ContainsFunc(book.Market.Legs, func(q quant.Leg) bool {
				return q.M == l.M && q.Play == l.Play && q.Opt == l.Opt && q.SP == l.SP && q.SP > 1 && (q.Quoted == nil || *q.Quoted) && (l.Quoted == nil || *l.Quoted) && (l.Play != "rq" || l.Hcap != nil && q.Hcap != nil && *l.Hcap == *q.Hcap)
			})
		})
		if !verified || archiveLabel(l) == "" {
			p.Legs[i].SP = 0
			it.Headline = ""
			it.Reason = "原报价待核"
			continue
		}
		if m == nil || m.Date != it.Date || !beforeKickoff(m.record, time.UnixMilli(it.At)) || !slices.ContainsFunc(books, func(b archiveBook) bool { return b.Market.M == l.M && b.KO == m.KOISO }) {
			it.Reason = "赛程待核"
			continue
		}
		if reason := m.blocked(); reason != "" {
			it.Reason = reason
		}
		fixtures[l.M] = m.record
		pending = pending || !legReady(l, m.record)
	}
	r.legs(it, p.Legs, nil)
	if it.Reason != "" {
		it.Status = "excluded"
		return
	}
	if pending {
		it.Status = "pending"
		return
	}
	info := quant.ExpandPlan(p.Legs, p.Passes, p.Mult)
	if info.Overflow || info.Count == 0 || info.Stake != p.Stake || !slices.Equal(info.Passes, p.Passes) {
		it.Status, it.Reason = "excluded", "原方案待核"
		return
	}
	payout, status := computeBetPayout(BetRecord{Legs: p.Legs, Notes: info.Notes, Stake: p.Stake, Multiple: p.Mult}, fixtures)
	it.Status = status
	it.setAmount(payout)
}
