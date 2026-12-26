package service

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
)

// Only reader-facing fields. Facts includes the internal generation prompt.
type archiveEdition struct {
	providers.LLMReport
	At          int64                            `json:"at"`
	MatchDate   string                           `json:"matchDate"`
	KOISO       string                           `json:"koIso"`
	Change      string                           `json:"change,omitempty"`
	PreviousAt  int64                            `json:"previousAt,omitempty"`
	Independent *providers.FootballView          `json:"independent,omitempty"`
	Summary     *readingSummary                  `json:"summary,omitempty"`
	Evidence    []providers.LiveIntelHighlight   `json:"evidence,omitempty"`
	Articles    map[string]providers.CardArticle `json:"articles,omitempty"`
	Scores      []string                         `json:"scores,omitempty"`
}

func (r *archiveReader) editions() error {
	// A ticket can span matches outside the filter. Read linked editions only
	// for this account, without building articles for a settlement or export.
	ids := `SELECT id FROM matches WHERE id>=?1 AND (?2=0 OR id=?2) AND match_date>=?3 AND (?4='' OR match_date<=?4) AND (?5='' OR league=?5)`
	args := []any{firstLiveMatchID, r.MatchID, r.From, r.To, r.League}
	if r.Category == "strategy" || r.Category == "review" && r.View == "saved" {
		ids = `SELECT a.match_id FROM archive_saved a JOIN bets b ON b.id=a.bet_id WHERE b.user_id=?1 AND (?2='' OR b.id=?2)`
		args = []any{r.user.ID, r.BetID}
	}
	doc := "gossip_json"
	if r.Category == "report" {
		doc = columnSnapshotSQL
	}
	rows, err := r.tx.Query(`WITH wanted AS (`+ids+`)
 SELECT match_id,published_at,report_json FROM match_report_history WHERE match_id IN wanted
 UNION ALL SELECT id,json_extract(gossip_json,'$.at'),`+doc+`
 FROM matches WHERE id IN wanted AND llm_generated=1 AND json_extract(gossip_json,'$.at')>0
 ORDER BY 1,2`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var at int64
		var raw string
		if err := rows.Scan(&id, &at, &raw); err != nil {
			return err
		}
		m := r.matches[id]
		if m == nil || !m.selected && r.Category != "strategy" && r.View != "saved" {
			continue
		}
		var d archiveEdition
		if at <= 0 || json.Unmarshal([]byte(raw), &d) != nil || d.At != at || d.MatchDate != m.Date || d.Verdict == "" || !beforeKickoff(MatchRecord{KOISO: d.KOISO}, time.UnixMilli(at)) {
			continue
		}
		// Keep a dated link after a kickoff change. A superseded schedule
		// never supplies a missing prediction for the rescheduled fixture.
		if d.KOISO != m.KOISO && r.Category == "review" && r.View != "saved" {
			continue
		}
		if n := len(m.reports); n > 0 && m.reports[n-1].At == at {
			continue
		}
		m.reports = append(m.reports, d)
	}
	return rows.Err()
}

func (m *archiveMatch) blocked() string {
	switch {
	case m.record.Voided || m.status == "已取消" || m.status == "取消":
		return "已取消"
	case m.status == "延期" && m.FT == "":
		return "延期"
	}
	return ""
}

func (m *archiveMatch) score(c *ArchiveCall) {
	if c.Reason = m.blocked(); c.Reason != "" {
		return
	}
	if !slices.Contains(columnSides[:], c.Verdict) {
		c.Reason = "无有效主判"
		if c.Verdict == "观察" {
			c.Reason = "观察"
		}
		return
	}
	if m.FT == "" {
		return
	}
	hit := columnSides[quant.Outcome("spf", m.record.FT, m.record.HT, 0)] == c.Verdict
	c.Hit = &hit
	if len(c.Scores) > 0 {
		ok := slices.Contains(c.Scores, m.FT)
		c.ScoreHit = &ok
	}
}

func (r *archiveReader) edition(m *archiveMatch, i int) ArchiveItem {
	d := m.reports[i]
	it := ArchiveItem{Kind: "report", ArchiveFixture: m.ArchiveFixture, At: d.At, Counted: r.View == "first" && i == 0 || r.View != "first" && i == len(m.reports)-1}
	it.Version, it.FirstVersion, it.LatestVersion = d.At, m.reports[0].At, m.reports[len(m.reports)-1].At
	if i > 0 {
		it.PreviousVersion = m.reports[i-1].At
	}
	if !archiveReportAccess(r.user, m.Date) {
		it.Locked, it.Reason, it.Status = true, "该比赛日研判未解锁", "locked"
		return it
	}
	it.Verdict = d.Verdict
	for _, s := range d.Scores {
		s = strings.NewReplacer("：", ":", "∶", ":").Replace(s)
		var pair [2]int
		if n, _ := fmt.Sscanf(s, "%d:%d", &pair[0], &pair[1]); n == 2 && pair[0] >= 0 && pair[1] >= 0 && archiveScore(pair) == s {
			it.Scores = append(it.Scores, s)
		}
	}
	if d.KOISO != m.KOISO {
		it.KOISO, it.Reason = d.KOISO, "开球时间已调整"
		it.FT, it.HT = "", ""
	} else {
		m.score(&it.ArchiveCall)
	}
	it.Status = "pending"
	if it.Reason != "" {
		it.Status = "excluded"
	} else if it.Hit != nil {
		it.Status = "settled"
	}
	if r.Category == "report" {
		raw, _ := json.Marshal(d)
		it.Report, _ = FormatPublishedChange(raw, nil)
		if i > 0 && m.reports[i-1].Verdict != d.Verdict {
			it.Changes = append(it.Changes, "主判 "+m.reports[i-1].Verdict+" → "+d.Verdict)
		}
		if d.Change != "" {
			it.Changes = append(it.Changes, displayChange(d.Change, d.PreviousAt))
		}
	}
	return it
}

func (r *archiveReader) calls() {
	for _, m := range r.matches {
		if !m.selected {
			continue
		}
		if r.Category == "strategy" {
			r.strategy(m)
			continue
		}
		if len(m.reports) == 0 && r.Category == "review" {
			it := ArchiveItem{ArchiveFixture: m.ArchiveFixture, Kind: "match", Status: "excluded", Counted: true}
			it.Reason = m.blocked()
			if it.Reason == "" {
				it.Reason = "缺少有效赛前原稿"
			}
			r.items = append(r.items, it)
			continue
		}
		for i, d := range m.reports {
			if r.Version != 0 && d.At != r.Version {
				continue
			}
			if r.Category == "review" && (r.View == "first" && i != 0 || r.View == "final" && i != len(m.reports)-1) {
				continue
			}
			it := r.edition(m, i)
			if r.Version != 0 {
				it.Counted = true
			}
			r.items = append(r.items, it)
		}
	}
}

type archivePick struct {
	At       int64
	Play     string
	Opt      *int
	SP       float64
	Featured bool
	Latest   *archivePick
}

// The published match strategy is a different record from the columnist's
// verdict. Neither substitutes for a missing edition of the other.
func (r *archiveReader) strategy(m *archiveMatch) {
	if m.plan != nil {
		r.items = append(r.items, *m.plan)
		return
	}
	p := m.pick
	if p.At <= 0 {
		return
	}
	first := p.At
	if r.View == "final" && p.Latest != nil {
		p = *p.Latest
	}
	if !beforeKickoff(m.record, time.UnixMilli(p.At)) || p.At < first {
		return
	}
	it := ArchiveItem{ArchiveFixture: m.ArchiveFixture, Kind: "match", At: p.At, Status: "pending", Counted: true}
	it.Headline = "本场公开方向"
	it.Version, it.FirstVersion, it.LatestVersion = p.At, first, first
	if m.pick.Latest != nil {
		it.LatestVersion = m.pick.Latest.At
	}
	if !m.record.Settled && !m.record.Voided && (r.user.TierID != "" && !r.user.Permissions.CanViewAiAnalysis || !r.user.FullSubscription && !slices.Contains(r.user.UnlockedDates, m.Date)) {
		it.Locked, it.Reason, it.Status = true, "该比赛日策略未解锁", "locked"
	} else if !p.Featured {
		it.Kind, it.Reason, it.Status = "observe", "观察", "excluded"
	} else if p.Play == "spf" && p.Opt != nil && *p.Opt >= 0 && *p.Opt < len(columnSides) && p.SP > 1 {
		it.Play, it.Prices, it.Verdict = p.Play, []float64{p.SP}, columnSides[*p.Opt]
		m.score(&it.ArchiveCall)
		if it.Hit != nil {
			it.Status = "settled"
		} else if it.Reason != "" {
			it.Status = "excluded"
		}
	} else {
		return
	}
	r.items = append(r.items, it)
}
