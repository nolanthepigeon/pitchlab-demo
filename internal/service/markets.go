package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
)

type marketFlags struct {
	Source            string             `json:"source"`
	SaleStatus        string             `json:"saleStatus"`
	SaleFact          providers.SaleFact `json:"saleFact"`
	MarketObservedAt  int64              `json:"marketObservedAt"`
	MarketUnavailable bool               `json:"marketUnavailable"`
	MarketKickoff     string             `json:"marketKickoff"`
	SaleEnd           string             `json:"saleEnd"`
	SaleOpen          *bool              `json:"saleOpen"`
	SalePlays         map[string]bool    `json:"salePlays"`
	SinglePlays       map[string]bool    `json:"singlePlays"`
	PassPlays         map[string]bool    `json:"passPlays"`
	QuotedPlays       map[string]bool    `json:"quotedPlays"`
	QuoteSources      map[string]string  `json:"quoteSources"`
	Voided            bool               `json:"voided"`
	LiveStatus        string             `json:"liveStatus"`
	SingleKnown       bool               `json:"singleKnown"`
	SingleSPF         bool               `json:"singleSpf"`
	SingleRQ          bool               `json:"singleRq"`
	OfficialRQ        bool               `json:"officialRQ"`
}

var beijingMarket = time.FixedZone("CST", 8*3600)

// Dated announcements override the regular window. Equal endpoints mean a
// closure. No special dates are assumed without a published adjustment.
var SpecialSaleHours = map[string][2]time.Duration{}

func saleWindow(at time.Time) (time.Time, time.Time) {
	d := at.In(beijingMarket)
	start := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, beijingMarket)
	if hours, ok := SpecialSaleHours[d.Format(time.DateOnly)]; ok {
		return start.Add(hours[0]), start.Add(hours[1])
	}
	end := 22 * time.Hour
	if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		end = 23 * time.Hour
	}
	return start.Add(11 * time.Hour), start.Add(end)
}

func (f marketFlags) effectiveSale(now time.Time) string {
	if f.Voided || f.LiveStatus != "" && f.LiveStatus != "未开赛" || f.SaleFact.Status == "closed" {
		return "closed"
	}
	start, end := saleWindow(now)
	next := start
	for day := now.In(beijingMarket); !now.Before(end) || !next.Before(end); {
		day = day.AddDate(0, 0, 1)
		next, end = saleWindow(day)
	}
	for _, raw := range []string{f.SaleEnd, f.MarketKickoff} {
		if raw == "" {
			continue
		}
		cut, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return "unknown"
		}
		if !now.Before(cut) || !cut.After(next) {
			return "closed"
		}
	}
	switch f.SaleFact.Status {
	case "paused", "pending":
		return f.SaleFact.Status
	}
	if now.Before(start) || !next.Equal(start) {
		return "off_hours"
	}
	if f.MarketUnavailable || f.SaleFact.Source == "" || f.SaleFact.Status != "open" ||
		f.SaleFact.ObservedAt < start.UnixMilli() || f.SaleFact.ObservedAt > now.UnixMilli() ||
		f.MarketObservedAt < start.UnixMilli() || f.MarketObservedAt > now.UnixMilli() {
		return "unknown"
	}
	for k, ok := range f.QuotedPlays {
		if ok && (f.SalePlays == nil || f.SalePlays[k]) && (f.SinglePlays[k] || f.PassPlays[k]) {
			return "open"
		}
	}
	return "unknown"
}

// Hide synthetic prices persisted by older importers, including settled rows.
func (m *MatchRecord) ProjectSaleStatus(now time.Time) {
	if m.IsDemo {
		return
	}
	var f marketFlags
	if json.Unmarshal(m.Meta, &f) != nil {
		return
	}
	// An omitted fixture still has historical snapshots. Its previous book
	// must not be advertised as a current quote in reports or the calculator.
	missing := f.MarketUnavailable && !m.Settled && !m.ResultCalibrated && f.SaleFact.Status != "paused"
	if missing {
		f.QuotedPlays = map[string]bool{"spf": false, "rq": false, "crs": false, "ttg": false, "hafu": false}
	}
	if f.QuotedPlays != nil || f.Source != "" {
		if !f.QuotedPlays["spf"] {
			m.Odds.SPF = [3]float64{}
		}
		if !f.QuotedPlays["rq"] {
			m.Odds.RQ = [3]float64{}
		}
		if !f.QuotedPlays["crs"] {
			m.Odds.CRS = [31]float64{}
		}
		if !f.QuotedPlays["ttg"] {
			m.Odds.TTG = [8]float64{}
		}
		if !f.QuotedPlays["hafu"] {
			m.Odds.HAFU = [9]float64{}
		}
	}
	status := f.effectiveSale(now)
	if m.Settled || m.Voided || m.ResultCalibrated || !beforeKickoff(*m, now) {
		status = "closed"
	}
	if !missing && f.SaleStatus == status && f.SaleOpen != nil && *f.SaleOpen == (status == "open") {
		return
	}
	var meta map[string]json.RawMessage
	if json.Unmarshal(m.Meta, &meta) == nil && meta != nil {
		meta["saleStatus"], _ = json.Marshal(status)
		meta["saleOpen"], _ = json.Marshal(status == "open")
		if missing {
			meta["quotedPlays"], _ = json.Marshal(f.QuotedPlays)
			meta["salePlays"] = meta["quotedPlays"]
			meta["singlePlays"], meta["passPlays"] = json.RawMessage("{}"), json.RawMessage("{}")
			for _, key := range []string{"singleKnown", "singleSpf", "singleRq", "officialRQ"} {
				meta[key] = json.RawMessage("false")
			}
		}
		m.Meta, _ = json.Marshal(meta)
	}
}

func checkMarket(meta json.RawMessage, play string, now time.Time, passes ...string) error {
	var f marketFlags
	if len(meta) > 0 {
		if err := json.Unmarshal(meta, &f); err != nil {
			return err
		}
	}
	status := f.effectiveSale(now)
	if status != "open" || f.SaleOpen != nil && !*f.SaleOpen {
		label := map[string]string{"paused": "暂停销售", "pending": "待开售", "off_hours": "非销售时段", "closed": "已停售"}[status]
		if label == "" {
			label = "销售状态待确认"
		}
		return fmt.Errorf("%w: 本场%s", ErrBadRequest, label)
	}
	if !f.QuotedPlays[play] || f.SalePlays != nil && !f.SalePlays[play] || !f.SinglePlays[play] && !f.PassPlays[play] && !(f.SinglePlays == nil && f.SingleKnown && (play == "spf" && f.SingleSPF || play == "rq" && f.SingleRQ)) {
		return fmt.Errorf("%w: 请选择已开售且有实时报价的玩法", ErrBadRequest)
	}
	for _, mode := range passes {
		if mode == "single" {
			allowed := f.SinglePlays[play]
			if f.SinglePlays == nil && f.SingleKnown {
				allowed = play == "spf" && f.SingleSPF || play == "rq" && f.SingleRQ
			}
			if !allowed {
				if _, known := f.SinglePlays[play]; !known && !(f.SinglePlays == nil && f.SingleKnown && (play == "spf" || play == "rq")) {
					return fmt.Errorf("%w: 本场该玩法单关资格待确认", ErrBadRequest)
				}
				return fmt.Errorf("%w: 本场该玩法未开放单关", ErrBadRequest)
			}
		} else if allowed, known := f.PassPlays[play]; !known {
			return fmt.Errorf("%w: 本场该玩法过关资格待确认", ErrBadRequest)
		} else if !allowed {
			return fmt.Errorf("%w: 本场该玩法未开放过关，请重新选择", ErrBadRequest)
		}
	}
	return nil
}

func priced(xs []float64) bool {
	for _, v := range xs {
		if !(v > 1) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func applyExtras(o *quant.OddsSet, up providers.ExternalSPUpdate) {
	if priced(up.Scores[:]) {
		o.CRS = up.Scores
	}
	if priced(up.Totals[:]) {
		o.TTG = up.Totals
	}
	if priced(up.HalfFull[:]) {
		o.HAFU = up.HalfFull
	}
}

// Price each complete board directly. Keep the goal grid for the chart,
// but do not use it as a joint law for separately priced marginals.
func priceQuotedExtras(m *MatchRecord, quoted map[string]bool) {
	p := &m.Model.Model
	for _, a := range []struct {
		name      string
		odds, dst []float64
	}{
		{"crs", m.Odds.CRS[:], p.CRS[:]}, {"ttg", m.Odds.TTG[:], p.TTG[:]}, {"hafu", m.Odds.HAFU[:], p.HAFU[:]},
	} {
		if !quoted[a.name] {
			continue
		}
		if prob := quant.MarketProbabilities(a.odds); prob != nil {
			copy(a.dst, prob)
			if a.name != "hafu" {
				p.MarketGoals = true
			}
		}
	}
}

func marketMeta(meta map[string]any, up providers.ExternalSPUpdate) {
	offered := map[string]bool{"spf": priced(up.SPF[:]), "rq": up.HasRQ && up.Hcap != 0 && priced(up.RQ[:]), "crs": priced(up.Scores[:]), "ttg": priced(up.Totals[:]), "hafu": priced(up.HalfFull[:])}
	plays := map[string]bool{}
	singles := map[string]bool{}
	passes := map[string]bool{}

	for k, yes := range offered {
		single, singleKnown := up.SinglePlays[k]
		pass, passKnown := up.PassPlays[k]
		if up.SingleKnown && up.SinglePlays == nil && (k == "spf" || k == "rq") {
			singleKnown = true
			single = k == "spf" && up.SingleSPF || k == "rq" && up.SingleRQ
		}
		plays[k] = yes && (single || pass)
		if singleKnown {
			singles[k] = yes && single
		}
		if passKnown {
			passes[k] = yes && pass
		}
	}
	src := up.Source
	meta["source"], meta["officialRQ"] = src, up.HasRQ
	meta["singleKnown"], meta["singleSpf"], meta["singleRq"] = up.SingleKnown, singles["spf"], singles["rq"]
	meta["salePlays"], meta["singlePlays"], meta["quotedPlays"] = plays, singles, offered
	meta["passPlays"] = passes
	delete(meta, "marketUnavailable")
	meta["marketObservedAt"] = up.ObservedAt
	meta["dateBasis"] = up.DateBasis
	meta["quoteSources"] = up.QuoteSources
	var old providers.SaleFact
	if v := meta["saleFact"]; v != nil {
		b, _ := json.Marshal(v)
		_ = json.Unmarshal(b, &old)
	}
	fact := providers.ResolveSale(old, up.SaleFact)
	if up.SaleFact.Source == "" && old.Status == "open" {
		fact = up.SaleFact
	}
	if up.Closed {
		fact.Status = "closed"
	}
	meta["saleFact"] = fact
	m := MatchRecord{MatchDate: up.MatchDate, KO: up.Kickoff}
	projectMatchSchedule(&m, nil)
	meta["marketKickoff"] = m.KOISO
	updateFixtureFacts(meta, up)
	projectMarketMeta(meta, time.UnixMilli(up.ObservedAt))
}

func updateFixtureFacts(meta map[string]any, up providers.ExternalSPUpdate) {
	if !up.SaleEnd.IsZero() {
		meta["saleEnd"] = up.SaleEnd.Format(time.RFC3339)
	}
	if up.MatchRaw != "" {
		meta["matchStatusRaw"] = up.MatchRaw
	}
	if up.MatchStatus != "" {
		meta["liveStatus"] = up.MatchStatus
	}
	for k, v := range map[string]string{"fid500": up.ExternalFixtureID, "home500": up.HomeSourceID, "away500": up.AwaySourceID, "sportteryID": up.OfficialID} {
		if v != "" && v != "null" {
			meta[k] = v
		}
	}
}

func projectMarketMeta(meta map[string]any, now time.Time) {
	var f marketFlags
	b, _ := json.Marshal(meta)
	_ = json.Unmarshal(b, &f)
	status := f.effectiveSale(now)
	meta["saleStatus"], meta["saleOpen"] = status, status == "open"
}

func sameFixture(m MatchRecord, u providers.ExternalSPUpdate) bool {
	if m.IsDemo || !providers.SameLeague(m.League, u.League) {
		return false
	}
	var ids struct{ Fid500, Home500, Away500, SportteryID, LiveStatus string }
	_ = json.Unmarshal(m.Meta, &ids)
	if m.MatchDate != u.MatchDate && m.No == u.MatchNo && ids.LiveStatus != "延期" {
		// A repeated weekly ticket slot needs evidence of postponement.
		oldDay, _ := time.Parse(time.DateOnly, m.MatchDate)
		newDay, _ := time.Parse(time.DateOnly, u.MatchDate)
		if oldDay.Weekday() == newDay.Weekday() {
			return false
		}
	}
	sameTeams := teamsMatch(m.HomeName, u.HomeName) && teamsMatch(m.AwayName, u.AwayName)
	if !sameTeams || ids.SportteryID != "" && u.OfficialID != "" && ids.SportteryID != u.OfficialID ||
		ids.Home500 != "" && u.HomeSourceID != "" && ids.Home500 != u.HomeSourceID ||
		ids.Away500 != "" && u.AwaySourceID != "" && ids.Away500 != u.AwaySourceID {
		return false
	}
	if ids.Fid500 != "" && u.ExternalFixtureID != "" {
		if ids.Fid500 != u.ExternalFixtureID {
			return false
		}
		if ids.Home500 != "" && ids.Away500 != "" && u.HomeSourceID != "" && u.AwaySourceID != "" {
			return ids.Home500 == u.HomeSourceID && ids.Away500 == u.AwaySourceID
		}
		return sameTeams
	}
	if ids.SportteryID != "" && u.OfficialID != "" {
		return ids.SportteryID == u.OfficialID && sameTeams
	}
	return m.MatchDate == u.MatchDate && m.No == u.MatchNo && m.KO == u.Kickoff && sameTeams
}

// Older schedules stored only the fixture ID. In that case require an exact
// fixture, league, kickoff and both clubs in order before using the feed.
func scoreboardMatch(m MatchRecord, x providers.FixtureScore, homeID, awayID string) bool {
	if x.HomeID == "" || x.AwayID == "" || x.HomeID == x.AwayID ||
		homeID != "" && homeID != x.HomeID || awayID != "" && awayID != x.AwayID {
		return false
	}
	if x.Kickoff != "" && x.Kickoff != m.KO || !providers.SameLeague(m.League, x.League) || x.Home != "" && !teamsMatch(m.HomeName, x.Home) || x.Away != "" && !teamsMatch(m.AwayName, x.Away) {
		return false
	}
	if homeID != "" && awayID != "" {
		return true
	}
	return x.Kickoff != "" && x.Kickoff == m.KO && x.League != "" && x.League == m.League &&
		teamsMatch(m.HomeName, x.Home) && teamsMatch(m.AwayName, x.Away)
}

// A live score is display-only until the same fixture explicitly reaches FT.
func (s *Scheduler) applyScores(ctx context.Context, scores []providers.FixtureScore, now time.Time) error {
	if len(scores) == 0 {
		return nil
	}
	ms, err := s.Eng.ListMatches(ctx)
	if err != nil {
		return err
	}
	byID := map[string]providers.FixtureScore{}
	for _, x := range scores {
		if x.ID != "" {
			if v, ok := byID[x.ID]; ok && (v.HomeID != x.HomeID || v.AwayID != x.AwayID || v.Status != x.Status || v.FT != x.FT || v.HT != nil && x.HT != nil && *v.HT != *x.HT) {
				byID[x.ID] = providers.FixtureScore{}
				continue
			}
			byID[x.ID] = x
		}
	}
	for _, m := range ms {
		if m.IsDemo || m.Voided || m.Settled && m.HTKnown {
			continue
		}
		var ids struct{ Fid500, Home500, Away500 string }
		if json.Unmarshal(m.Meta, &ids) != nil {
			continue
		}
		x, ok := byID[ids.Fid500]
		if !ok || x.ID == "" || !scoreboardMatch(m, x, ids.Home500, ids.Away500) {
			continue
		}
		ko, err := time.Parse(time.RFC3339, m.KOISO)
		if err != nil || now.Before(ko) {
			continue
		}
		if x.Finished {
			if now.Sub(ko) < 90*time.Minute {
				continue
			}
			if _, err := s.Eng.applyMatchResult(ctx, m.ID, x.FT, x.HT, true, &m); err != nil {
				return err
			}
			continue
		}
		if m.Settled || m.ResultCalibrated {
			continue
		}
		err = s.Eng.applySportsStatus(ctx, sportsPair{match: m, kickoff: ko, ids: readFixtureIDs(m)}, x.Status, &x.FT)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Scheduler) syncScores(ctx context.Context) (err error) {
	if !s.scoreMu.TryLock() {
		return nil
	}
	defer s.scoreMu.Unlock()
	defer func() { s.scoreFailed.Store(err != nil) }()
	rows, err := s.Eng.Store.DB.QueryContext(ctx, `SELECT match_date,ko,settled FROM matches WHERE json_extract(meta_json,'$.fid500') IS NOT NULL AND (settled=0 OR result_calibrated=1 AND json_extract(meta_json,'$.htKnown')=0) AND match_date BETWEEN date('now','+8 hours','-1 day') AND date('now','+8 hours') AND `+voidedSQL+`=0`)
	if err != nil {
		return err
	}
	active := false
	for rows.Next() {
		var m MatchRecord
		if err = rows.Scan(&m.MatchDate, &m.KO, &m.Settled); err != nil {
			rows.Close()
			return err
		}
		projectMatchSchedule(&m, nil)
		ko, parseErr := time.Parse(time.RFC3339, m.KOISO)
		if parseErr != nil || time.Now().Before(ko) {
			continue
		}
		// Only live fixtures need minute-by-minute requests. A missing half-time
		// result can be backfilled on the slower schedule.
		if !m.Settled && time.Since(ko) < 3*time.Hour || time.Since(time.UnixMilli(s.scoredAt.Load())) >= 15*time.Minute {
			active = true
			break
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil || !active {
		return err
	}
	scores, err := s.Eng.Sports.FetchScores(ctx)
	if err != nil {
		return err
	}
	now := time.Now()
	if err = s.applyScores(ctx, scores, now); err == nil {
		s.scoredAt.Store(now.UnixMilli())
	}
	return err
}

// Keep the first offered direction and its own quote across later price changes.
func recordDirection(meta map[string]any, up providers.ExternalSPUpdate, odds quant.OddsSet, model quant.MatchModel, now time.Time) {
	first, _ := meta["recommendation"].(map[string]any)
	delete(first, "hedgeDraw")
	a, ok := meta["analysis"].(matchAnalysis)
	m := MatchRecord{MatchDate: up.MatchDate, KO: up.Kickoff}
	projectMatchSchedule(&m, nil)
	raw, _ := json.Marshal(meta)
	if !ok || !canAnalyze(m, meta, now) || checkMarket(raw, "spf", now) != nil {
		return
	}
	if text, _ := meta["saleEnd"].(string); text != "" {
		cutoff, err := time.Parse(time.RFC3339, text)
		if err != nil || !now.Before(cutoff) {
			return
		}
	}
	last, _ := first["latest"].(map[string]any)
	if last == nil {
		last = first
	}
	if !a.Featured {
		if first != nil && last["featured"] != false {
			first["latest"] = map[string]any{"featured": false, "at": now.UnixMilli()}
		}
		return
	}
	if a.Play != "spf" || a.Opt == nil || !priced(odds.SPF[:]) {
		return
	}
	opt := *a.Opt
	sp := odds.SPF[opt]
	// JSON round trips decode the option index as float64.
	if last["play"] == a.Play && (last["opt"] == opt || last["opt"] == float64(opt)) && last["sp"] == sp && last["method"] == a.Method && last["probability"] == model.Model.SPF[opt] {
		return
	}
	pick := map[string]any{"featured": true, "play": a.Play, "opt": opt, "at": now.UnixMilli(), "sp": sp, "method": a.Method, "probability": model.Model.SPF[opt]}
	if first == nil {
		meta["recommendation"] = pick
	} else {
		first["latest"] = pick
	}
}
