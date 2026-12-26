package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
)

type matchAnalysis struct {
	Featured    bool     `json:"featured"`
	Play        string   `json:"play,omitempty"`
	Opt         *int     `json:"opt,omitempty"`
	Independent bool     `json:"independent"`
	Sources     []string `json:"sources"`
	Reason      string   `json:"reason"`
	Comparison  string   `json:"comparison,omitempty"`
	Method      string   `json:"method"`
	AsOf        int64    `json:"asOf"`
	HomeEvents  []string `json:"homeEvents,omitempty"`
	AwayEvents  []string `json:"awayEvents,omitempty"`
}

type teamHistory struct {
	results   []quant.TeamResult
	events    []string
	opponents []string
	venue     int
	wins      int
	draws     int
}

func recentResults(tx *sql.Tx, id, event string, home bool, at time.Time) (teamHistory, error) {
	var h teamHistory

	rows, err := tx.Query("SELECT espn_event_id,is_home,goals_for,goals_against,coalesce(opp_espn_id,'')\n\t\tFROM sports_team_matches WHERE espn_team_id=? AND completed=1\n\t\tAND espn_event_id<>'' AND espn_event_id<>? AND updated_at>0 AND updated_at<=?\n\t\tAND julianday(kickoff_iso)<julianday(?) AND julianday(kickoff_iso)>=julianday(?)\n\t\tAND goals_for>=0 AND goals_against>=0 AND result IN ('W','D','L')\n\t\tORDER BY julianday(kickoff_iso) DESC,espn_event_id DESC LIMIT 8",
		id, event, at.UnixMilli(), at.Format(time.RFC3339Nano), at.AddDate(-1, 0, 0).Format(time.RFC3339Nano))
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var r quant.TeamResult
		var eid, opp string
		if err := rows.Scan(&eid, &r.Home, &r.GF, &r.GA, &opp); err != nil {
			return h, err
		}
		h.results = append(h.results, r)
		h.events = append(h.events, eid)
		h.opponents = append(h.opponents, opp)
		if r.Home == home {
			h.venue++
		}
		if r.GF > r.GA {
			h.wins++
		} else if r.GF == r.GA {
			h.draws++
		}
	}
	return h, rows.Err()
}

func (h teamHistory) summary(side string) string {
	text := fmt.Sprintf("%s队近%d场%d胜%d平%d负", side, len(h.results), h.wins, h.draws, len(h.results)-h.wins-h.draws)
	if h.venue == 0 {
		return text
	}
	gf, ga := 0, 0
	for _, r := range h.results {
		if r.Home == (side == "主") {
			gf += r.GF
			ga += r.GA
		}
	}
	return text + fmt.Sprintf("，其中%d个%s场进%d球、失%d球", h.venue, side, gf, ga)
}

func personnel(tx *sql.Tx, mid int, ids fixtureIDs, at int64, a *matchAnalysis, in *trialInput) ([2]int, error) {
	var missing [2]int
	var xi [2]string
	var source [2]string
	var confirmed [2]bool
	err := tx.QueryRow("SELECT home_xi_json,away_xi_json,home_source,away_source,home_confirmed,away_confirmed\n\t\tFROM sports_lineups WHERE match_id=? AND updated_at>0 AND updated_at<=?", mid, at).
		Scan(&xi[0], &xi[1], &source[0], &source[1], &confirmed[0], &confirmed[1])
	if err != nil && err != sql.ErrNoRows {
		return missing, err
	}
	starters := [2]map[string]bool{}
	sides := [2]string{"主队", "客队"}
	for i, src := range source {
		var players []providers.ESPNPlayerBrief
		if !confirmed[i] || json.Unmarshal([]byte(xi[i]), &players) != nil || len(players) != 11 {
			continue
		}
		label := ""
		switch {
		case src == "espn" && ids.Event != "":
			label = "ESPN"
		case src == "apifootball" && ids.Fixture > 0:
			label = "API-Football"
		default:
			continue
		}
		starters[i] = map[string]bool{}
		for _, p := range players {
			if name := strings.TrimSpace(p.Name); name != "" {
				starters[i][strings.ToLower(name)] = true
			}
		}
		if len(starters[i]) == 11 {
			in.XI[i] = players
			a.Sources = append(a.Sources, label+" "+sides[i]+"首发")
			a.Reason += sides[i] + "首发11人已确认。"
		} else {
			starters[i] = nil
		}
	}
	if ids.Fixture <= 0 {
		return missing, nil
	}
	rows, err := tx.Query("SELECT team_side,player_name,status FROM sports_injuries\n\t\tWHERE match_id=? AND source='apifootball' AND updated_at>0 AND updated_at<=?\n\t\tAND team_side IN ('home','away') ORDER BY team_side,player_name", mid, at)
	if err != nil {
		return missing, err
	}
	defer rows.Close()
	var names [2][]string
	for rows.Next() {
		var side, name, status string
		if err := rows.Scan(&side, &name, &status); err != nil {
			return missing, err
		}
		i := 0
		if side == "away" {
			i = 1
		}
		name = strings.TrimSpace(name)
		if name != "" && strings.EqualFold(strings.TrimSpace(status), "Missing Fixture") && !starters[i][strings.ToLower(name)] {
			names[i] = append(names[i], name)
			missing[i]++
		}
	}
	in.Absent = names
	if missing[0]+missing[1] > 0 {
		a.Sources = append(a.Sources, "API-Football 伤停名单")
		for i, players := range names {
			if len(players) > 0 {
				a.Reason += fmt.Sprintf("%s%s缺阵。", sides[i], strings.Join(players, "、"))
			}
		}
	}
	return missing, rows.Err()
}

type trialInput struct {
	SP        [3]float64
	QuoteAt   int64
	Ratings   [2]float64
	Results   [2][]quant.TeamResult
	Events    [2][]string
	Opponents [2][]string
	Absent    [2][]string
	XI        [2][]providers.ESPNPlayerBrief
	Formation [2]string
}

func prematchRatings(tx *sql.Tx, m MatchRecord, now time.Time, a *matchAnalysis, in *trialInput) (float64, float64, error) {
	return 0, 0, nil
}

func analyzeFixture(tx *sql.Tx, m *MatchRecord, hasSPF, hasRQ bool, src string, now time.Time, meta map[string]any) (matchAnalysis, error) {
	a := matchAnalysis{Method: "M0"}
	var prev struct{ Analysis matchAnalysis }
	_ = json.Unmarshal(m.Meta, &prev)
	source := "竞彩固定奖金"
	if src == "sporttery" {
		source = "中国体彩网"
	} else if src == "500.com" {
		source = "500.com"
	}
	market := "胜平负"
	if !hasSPF {
		market = "让球"
	}
	a.Sources = []string{source + " " + market}
	in := trialInput{SP: m.Odds.SPF}
	_, _, err := prematchRatings(tx, *m, now, &a, &in)
	if err != nil {
		return a, err
	}
	var model quant.MatchModel
	if hasSPF {
		_, model = quant.BuildMatchFromOdds(m.Odds.SPF, m.Odds.RQ, hasRQ, m.Hcap)
		p := model.Model.SPF
		top := 0
		for i := 1; i < 3; i++ {
			if p[i] > p[top] {
				top = i
			}
		}
		second := max(p[(top+1)%3], p[(top+2)%3])
		name := "胜平负去水后"
		a.Comparison = fmt.Sprintf("全场预期进球，主队 %.2f，客队 %.2f。", model.Lambda[0], model.Lambda[1])
		if p[top]-second > 1e-10 {
			a.Play, a.Opt = "spf", &top
			a.Featured = p[top] > .5 && p[top] > p[(top+1)%3]+p[(top+2)%3]
			tag := "三项最高，列入观察"
			if a.Featured {
				tag = "超过其余两项之和，列入精选"
			}
			a.Reason = fmt.Sprintf("%s%s %.1f%%，%s。", name, columnSides[top], p[top]*100, tag) + a.Reason
		} else {
			a.Reason = "胜平负首位并列，列入观察。" + a.Reason
		}
	} else {
		model = quant.BuildMatchFromHandicapAndExtras(m.Odds.RQ, m.Hcap, m.Odds.TTG, m.Odds.CRS)
		if model.Lambda[0] > 0 && model.Lambda[1] > 0 {
			a.Comparison = fmt.Sprintf("全场预期进球，主队 %.2f，客队 %.2f。", model.Lambda[0], model.Lambda[1])
		}
		a.Reason = "胜平负暂无报价，本场以让球市场为核心分析。" + a.Reason
	}
	a.AsOf = prev.Analysis.AsOf
	if !reflect.DeepEqual(a, prev.Analysis) || m.Model.Shin != model.Shin || m.Model.ShinRQ != model.ShinRQ || m.Model.Model.SPF != model.Model.SPF || m.Model.Lambda != model.Lambda {
		a.AsOf = now.UnixMilli()
	}
	m.Model = model
	return a, nil
}

func canAnalyze(m MatchRecord, meta map[string]any, now time.Time) bool {
	status, _ := meta["liveStatus"].(string)
	return !m.IsDemo && !m.Voided && !m.Settled && !m.ResultCalibrated &&
		(status == "" || status == "未开赛") && beforeKickoff(m, now)
}

func priceFixture(tx *sql.Tx, m *MatchRecord, meta map[string]any, up providers.ExternalSPUpdate, now time.Time) ([]byte, []byte, error) {
	m.Odds = quant.OddsSet{SPF: up.SPF, RQ: up.RQ}
	applyExtras(&m.Odds, up)
	projectMarketMeta(meta, now)
	if canAnalyze(*m, meta, now) && (priced(up.SPF[:]) || up.HasRQ) {
		src := up.Source
		play := "spf"
		if !priced(up.SPF[:]) {
			play = "rq"
		}
		if up.QuoteSources[play] != "" {
			src = up.QuoteSources[play]
		}
		a, err := analyzeFixture(tx, m, priced(up.SPF[:]), up.HasRQ, src, now, meta)
		if err != nil {
			return nil, nil, err
		}
		meta["analysis"] = a
		if note, ok := meta["note"].(map[string]any); ok && !m.LLMGenerated {
			note["key"] = a.Reason
			note["tac"] = a.Sources
		}
	}
	if canAnalyze(*m, meta, now) {
		if !priced(up.SPF[:]) && !up.HasRQ {
			m.Model = quant.MatchModel{}
		}
		priceQuotedExtras(m, map[string]bool{"crs": priced(up.Scores[:]), "ttg": priced(up.Totals[:]), "hafu": priced(up.HalfFull[:])})
	}
	odds, err := json.Marshal(m.Odds)
	if err != nil {
		return nil, nil, err
	}
	if !canAnalyze(*m, meta, now) && reflect.DeepEqual(m.Model, quant.MatchModel{}) {
		return odds, []byte("{}"), nil
	}
	model, err := json.Marshal(m.Model)
	return odds, model, err
}

func (e *Engine) refreshUpcomingAnalysis(ctx context.Context) error {
	matches, err := e.ListMatches(ctx)
	if err != nil {
		return err
	}
	for i := range matches {
		if err := e.refreshStoredAnalysis(ctx, &matches[i]); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) refreshStoredAnalysis(ctx context.Context, m *MatchRecord) error {
	if m.IsDemo || m.Voided || m.Settled || m.ResultCalibrated || !beforeKickoff(*m, time.Now()) {
		return nil
	}
	return e.Store.Tx(ctx, func(tx *sql.Tx) error { return refreshAnalysisTx(tx, m, time.Now()) })
}
func refreshAnalysisTx(tx *sql.Tx, m *MatchRecord, now time.Time) error {

	var oj, mj, raw string
	err := tx.QueryRow("SELECT odds_json,model_json,meta_json,hcap,llm_generated FROM matches\n\t\t\tWHERE id=? AND ko=? AND match_date=? AND league=? AND settled=0 AND result_calibrated=0",
		m.ID, m.KO, m.MatchDate, m.League).Scan(&oj, &mj, &raw, &m.Hcap, &m.LLMGenerated)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	m.Meta = json.RawMessage(raw)
	var meta map[string]any
	if err = json.Unmarshal(m.Meta, &meta); err != nil || !canAnalyze(*m, meta, now) {
		return err
	}
	var f marketFlags
	if err = json.Unmarshal(m.Meta, &f); err != nil {
		return err
	}
	if err = json.Unmarshal([]byte(oj), &m.Odds); err != nil {
		return err
	}
	if err = json.Unmarshal([]byte(mj), &m.Model); err != nil {
		return err
	}
	up := providers.ExternalSPUpdate{MatchDate: m.MatchDate, Kickoff: m.KO, Hcap: m.Hcap,
		MatchNo: m.No, HomeName: m.HomeName, AwayName: m.AwayName, League: m.League}
	up.Source, _ = meta["source"].(string)
	up.QuoteSources = f.QuoteSources
	if f.QuotedPlays["spf"] && priced(m.Odds.SPF[:]) {
		up.SPF = m.Odds.SPF
	}
	if f.QuotedPlays["rq"] && f.OfficialRQ && priced(m.Odds.RQ[:]) {
		up.HasRQ, up.RQ = true, m.Odds.RQ
	}
	if !priced(up.SPF[:]) && !up.HasRQ {
		return nil
	}
	if f.QuotedPlays["crs"] {
		up.Scores = m.Odds.CRS
	}
	if f.QuotedPlays["ttg"] {
		up.Totals = m.Odds.TTG
	}
	if f.QuotedPlays["hafu"] {
		up.HalfFull = m.Odds.HAFU
	}
	odds, model, err := priceFixture(tx, m, meta, up, now)
	if err != nil {
		return err
	}
	recordDirection(meta, up, m.Odds, m.Model, now)
	if m.Meta, err = json.Marshal(meta); err != nil {
		return err
	}
	if string(m.Meta) == raw && string(odds) == oj && string(model) == mj {
		return nil
	}
	_, err = tx.Exec("UPDATE matches SET odds_json=?,model_json=?,meta_json=?,updated_at=? WHERE id=?",
		string(odds), string(model), string(m.Meta), now.UnixMilli(), m.ID)
	return err
}
