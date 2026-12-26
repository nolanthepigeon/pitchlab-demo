package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"pitchlab/internal/db"
	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
)

// IDs 0–19 are reserved for the built-in, rotating demonstration fixtures.
const firstLiveMatchID = 20

// The previous importer duplicated the first quote with a timestamp exactly one
// minute earlier. Its initial RQ quote could also have been model-generated.
// Keep the underlying rows for audit but exclude unverifiable samples from reads.
func observedSnapshots(samples []quant.SPSnapshot) []quant.SPSnapshot {
	if len(samples) < 2 || samples[0].MatchID < firstLiveMatchID {
		return samples
	}
	a, b := samples[0], samples[1]
	if a.StageLabel != "开售初奖" || b.StageLabel != "赛前最新" || b.CapturedAt-a.CapturedAt != 60_000 ||
		a.SPHome != b.SPHome || a.SPDraw != b.SPDraw || a.SPAway != b.SPAway {
		return samples
	}
	if a.Play == "rq" {
		return samples[2:]
	}
	samples[1].StageLabel = "首次采集"
	return samples[1:]
}

// Market polling and live scores run independently of editorial calls.
type Scheduler struct {
	Eng         *Engine
	syncMu      sync.Mutex
	scoreMu     sync.Mutex
	applyMu     sync.Mutex
	feedFailed  atomic.Bool
	scoreFailed atomic.Bool
	scoredAt    atomic.Int64
	checkedAt   atomic.Int64
	minutes     atomic.Int64
	collecting  atomic.Bool
}

func (s *Scheduler) Start(ctx context.Context) {

	go func() {
		live := time.NewTicker(time.Minute)
		defer live.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-live.C:
				if err := s.Eng.trainTrials(ctx); err != nil && ctx.Err() == nil {
					log.Printf("[Experiments] fit: %v", err)
				}
				if err := s.syncScores(ctx); err != nil && ctx.Err() == nil {
					log.Printf("[Scheduler] score update: %v", err)
				}
			}
		}
	}()
	go func() {
		if err := s.markUnobserved(ctx, time.Now().UnixMilli()); err != nil {
			log.Printf("[Scheduler] market availability: %v", err)
		}
		if err := s.Eng.refreshUpcomingAnalysis(ctx); err != nil {
			log.Printf("[Scheduler] 赛前研判更新失败: %v", err)
		}
		s.initialMarkets(ctx)
		ticker := time.NewTimer(s.nextInterval(ctx))
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.scheduledSync(ctx)
				ticker.Reset(s.nextInterval(ctx))
			}
		}
	}()
}

// Demo sign-in and seeded demo fixtures are separate settings. A test site
// serving real fixtures needs the same opening quote refresh as production.
func (s *Scheduler) initialMarkets(ctx context.Context) {
	if s.Eng.Cfg.SeedDemo {
		return
	}
	if s.Eng.Cfg.AllowDemoUsers {
		s.syncMarkets(ctx)
		return
	}
	s.scheduledSync(ctx)
}

func marketMinutes(base int, until time.Duration) int {
	if base < 1 {
		base = 15
	}
	if until > -15*time.Minute && until <= 90*time.Minute {
		return min(base, 5)
	}
	if until > 0 && until <= 3*time.Hour {
		return min(base, 10)
	}
	return base
}

func (s *Scheduler) nextInterval(ctx context.Context) time.Duration {
	minutes := marketMinutes(s.Eng.Cfg.SyncIntervalMinutes, 24*time.Hour)
	rows, err := s.Eng.Store.DB.QueryContext(ctx, `SELECT match_date,ko FROM matches WHERE id>=? AND match_date<>'' AND settled=0 AND result_calibrated=0 AND `+voidedSQL+`=0`, firstLiveMatchID)
	if err == nil {
		defer rows.Close()
		now := time.Now()
		for rows.Next() {
			var m MatchRecord
			if rows.Scan(&m.MatchDate, &m.KO) != nil {
				continue
			}
			projectMatchSchedule(&m, nil)
			if ko, err := time.Parse(time.RFC3339, m.KOISO); err == nil {
				minutes = marketMinutes(minutes, ko.Sub(now))
			}
		}
	}
	s.minutes.Store(int64(minutes))
	return time.Duration(minutes) * time.Minute
}

var teamAliasMap = map[string]string{
	"皇马":     "皇家马德里",
	"巴萨":     "巴塞罗那",
	"国米":     "国际米兰",
	"拜仁":     "拜仁慕尼黑",
	"巴黎":     "巴黎圣日耳曼",
	"大巴黎":    "巴黎圣日耳曼",
	"多特":     "多特蒙德",
	"马竞":     "马德里竞技",
	"尤文":     "尤文图斯",
	"维拉":     "阿斯顿维拉",
	"黄潜":     "比利亚雷亚尔",
	"莱比锡":    "rb莱比锡",
	"埃因霍温":   "psv埃因霍温",
	"曼彻斯特城":  "曼城",
	"曼彻斯特联":  "曼联",
	"托特纳姆热刺": "热刺",
	"米兰":     "ac米兰",
	"贝蒂斯":    "皇家贝蒂斯",
}

func normalizeTeamName(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.NewReplacer(" ", "", "\t", "", "·", "", ".", "", "-", "", "俱乐部", "", "足球队", "").Replace(s)
	if canon, ok := teamAliasMap[s]; ok {
		s = canon
	}
	return s
}

// teamsMatch validates that two team names represent the same club (never allowing unrelated teams to collide).
func teamsMatch(a, b string) bool {
	na, nb := normalizeTeamName(a), normalizeTeamName(b)
	if na == "" || nb == "" {
		return false
	}
	// A substring may identify a youth, women's or reserve team, not the club.
	return na == nb || providers.SameClub(a, b)
}

func resolveKnownTeam(name string) (string, bool) {
	for code, cn := range db.KnownTeamNames {
		if teamsMatch(cn, name) {
			return code, true
		}
	}
	return "", false
}

func parseMatchSeq(no string, fallback int) int {
	var digits []rune
	for _, r := range no {
		if unicode.IsDigit(r) {
			digits = append(digits, r)
		}
	}
	if len(digits) > 0 {
		if v, err := strconv.Atoi(string(digits)); err == nil && v > 0 {
			return v
		}
	}
	return fallback
}

func resolveDaySlot(matchDate string, days []db.DayInfo) int {
	for i, d := range days {
		if d.Date == matchDate {
			return i
		}
	}
	if len(days) > 0 {
		if matchDate < days[0].Date {
			return 0
		}
		if matchDate > days[len(days)-1].Date {
			return len(days) - 1
		}
	}
	return 1
}

// ApplySportteryUpdates safely matches incoming Sporttery fixtures by (MatchDate + MatchNo) AND home/away team names:
// - Existing match (same date, same number, same home & away teams): reconciles data and records changed quotes.
// - New match: store a separate row and the first observed prices.
func (s *Scheduler) ApplySportteryUpdates(ctx context.Context, updates []providers.ExternalSPUpdate) (int, int, error) {
	return s.applyMarketBatch(ctx, updates, time.Now())
}

func (s *Scheduler) applyMarketBatch(ctx context.Context, updates []providers.ExternalSPUpdate, at time.Time) (int, int, error) {
	return s.writeMarkets(ctx, updates, at, nil)
}

func (s *Scheduler) writeMarkets(ctx context.Context, updates []providers.ExternalSPUpdate, at time.Time, observed *[]int) (int, int, error) {
	if len(updates) == 0 {
		return 0, 0, nil
	}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	matches, err := s.Eng.ListMatches(ctx)
	if err != nil {
		return 0, 0, err
	}
	days := s.Eng.DynamicDays()
	maxID := firstLiveMatchID - 1
	for _, m := range matches {
		if m.ID > maxID {
			maxID = m.ID
		}
	}

	now := at.UnixMilli()
	updated, inserted := 0, 0

	// One observation per fixture per poll. A repeated upstream group is not
	// a second time point. Preserve the last valid row in input order.
	unique := make([]providers.ExternalSPUpdate, 0, len(updates))
	positions := make(map[[6]string]int)
	for _, up := range updates {
		if !up.Normalize() {
			continue
		}
		if up.ObservedAt == 0 {
			up.ObservedAt = now
		}
		if up.SaleFact.ObservedAt == 0 {
			up.SaleFact.ObservedAt = up.ObservedAt
		}
		if up.SaleFact.Source == "" {
			up.SaleFact.Source = up.Source
		}
		key := [6]string{up.MatchDate, up.MatchNo, normalizeTeamName(up.HomeName), normalizeTeamName(up.AwayName), up.League, up.Kickoff}
		if key[2] == "" || key[3] == "" || key[2] == key[3] {
			continue
		}
		if pos, ok := positions[key]; ok {
			old := unique[pos]
			if old.ObservedAt > up.ObservedAt {
				continue
			}
			if old.ExternalFixtureID != "" && up.ExternalFixtureID != "" && old.ExternalFixtureID != up.ExternalFixtureID ||
				old.HomeSourceID != "" && up.HomeSourceID != "" && old.HomeSourceID != up.HomeSourceID ||
				old.AwaySourceID != "" && up.AwaySourceID != "" && old.AwaySourceID != up.AwaySourceID ||
				old.OfficialID != "" && up.OfficialID != "" && old.OfficialID != up.OfficialID {
				unique[pos].SaleFact.Status = "unknown"
				continue
			}
			up.SaleFact = providers.ResolveSale(old.SaleFact, up.SaleFact)
			unique[pos] = up
		} else {
			positions[key] = len(unique)
			unique = append(unique, up)
		}
	}
	for _, up := range unique {
		mDate, homeName, awayName := up.MatchDate, up.HomeName, up.AwayName

		// Match strictly by (match_date + no) AND home/away team name agreement.
		matchedIdx := -1
		conflictingIDs := false
		for i := range matches {
			m := &matches[i]
			if sameFixture(*m, up) {
				if matchedIdx >= 0 {
					matchedIdx = -2
					break
				}
				matchedIdx = i
			} else if !m.IsDemo && m.MatchDate == up.MatchDate && m.No == up.MatchNo && m.KO == up.Kickoff &&
				providers.SameLeague(m.League, up.League) && teamsMatch(m.HomeName, up.HomeName) && teamsMatch(m.AwayName, up.AwayName) {
				// Same fixture description but contradictory source bindings.
				// Leave it out of this poll so the previous book is withdrawn.
				conflictingIDs = true
			}
		}

		if matchedIdx == -2 || matchedIdx == -1 && conflictingIDs {
			continue
		}
		if matchedIdx >= 0 {
			m := &matches[matchedIdx]
			if m.Settled || m.ResultCalibrated || m.Voided {
				continue
			}
			if up.League != "" && up.League != "竞彩足球" {
				m.League = up.League
			}
			m.Hcap = up.Hcap
			if ko := strings.TrimSpace(up.Kickoff); ko != "" {
				m.KO = ko
			}
			m.MatchDate = mDate
			m.No = up.MatchNo
			m.KOISO = ""
			projectMatchSchedule(m, nil)
			spfChanged := priced(up.SPF[:]) && quoteChanged(m.SPSnapshots["spf"], up.SPF)
			rqChanged := up.HasRQ && quoteChanged(m.SPSnapshots["rq"], up.RQ)
			err = s.Eng.Store.Tx(ctx, func(tx *sql.Tx) error {
				// Recheck inside the write transaction in case an operator has
				// just settled this fixture while the feed was in flight.
				var curMeta string
				var curKO, curDate, curLeague, curNo string
				var curHcap int
				var curOdds, curModel string
				err := tx.QueryRow(`SELECT ko, hcap, odds_json, model_json, meta_json,match_date,league,no FROM matches WHERE id=? AND settled=0 AND result_calibrated=0`, m.ID).
					Scan(&curKO, &curHcap, &curOdds, &curModel, &curMeta, &curDate, &curLeague, &curNo)
				if err != nil {
					if errors.Is(err, sql.ErrNoRows) {
						return nil
					}
					return err
				}
				metaObj := map[string]any{}
				_ = json.Unmarshal([]byte(curMeta), &metaObj)
				rqChanged = rqChanged || up.HasRQ && curHcap != up.Hcap
				var previous marketFlags
				_ = json.Unmarshal([]byte(curMeta), &previous)
				if previous.MarketObservedAt > up.ObservedAt || previous.SaleFact.ObservedAt > up.ObservedAt {
					return nil
				}
				if status, _ := metaObj["liveStatus"].(string); status != "" && status != "未开赛" && status != "延期" {
					return nil
				}
				if !beforeKickoff(*m, at) && up.MatchStatus != "" && up.MatchStatus != "未开赛" && up.MatchStatus != previous.LiveStatus {
					_, err := tx.Exec(`UPDATE matches SET meta_json=json_set(meta_json,'$.liveStatus',?,'$.matchStatusRaw',?,'$.saleOpen',json('false'),'$.saleStatus','closed','$.scoreObservedAt',?), updated_at=? WHERE id=?`, up.MatchStatus, up.MatchRaw, up.ObservedAt, now, m.ID)
					if err != nil {
						return err
					}
					return notifyMatchTx(tx, m.ID, now, curMeta, curOdds, curHcap)
				}
				if !beforeKickoff(*m, at) && (curModel != "{}" && curModel != "" || metaObj["analysis"] != nil) {
					return nil
				}
				if curKO != m.KO || curDate != m.MatchDate {
					if _, err := tx.Exec("DELETE FROM forecast_trials WHERE match_id=? AND scored_at IS NULL", m.ID); err != nil {
						return err
					}
					m.SPSnapshots = nil
					delete(metaObj, "liveStatus")
					delete(metaObj, "liveScore")
					delete(metaObj, "saleEnd")
					delete(metaObj, "saleFact")
				}
				if up.SaleFact.Status == "paused" && !priced(up.SPF[:]) && !up.HasRQ && !priced(up.Scores[:]) && !priced(up.Totals[:]) && !priced(up.HalfFull[:]) && curKO == m.KO && curDate == m.MatchDate {
					// Status-only pauses retain the last real, dated book for display.
					fact := providers.ResolveSale(previous.SaleFact, up.SaleFact)
					if fact.Status == "open" {
						return nil
					}
					metaObj["saleFact"] = fact
					updateFixtureFacts(metaObj, up)
					projectMarketMeta(metaObj, at)
					data, _ := json.Marshal(metaObj)
					_, err := tx.Exec(`UPDATE matches SET meta_json=?,updated_at=? WHERE id=?`, string(data), now, m.ID)
					if err != nil {
						return err
					}
					return notifyMatchTx(tx, m.ID, now, curMeta, curOdds, curHcap)
				}
				marketMeta(metaObj, up)
				if !priced(up.SPF[:]) {
					delete(metaObj, "path")
				}
				m.Meta = json.RawMessage(curMeta)
				oj, mj, err := priceFixture(tx, m, metaObj, up, time.UnixMilli(now))
				if err != nil {
					return err
				}
				recordDirection(metaObj, up, m.Odds, m.Model, time.UnixMilli(now))
				newMetaB, _ := json.Marshal(metaObj)
				if !spfChanged && !rqChanged && curMeta == string(newMetaB) && curKO == m.KO && curNo == m.No && curDate == m.MatchDate && curLeague == m.League && curHcap == m.Hcap && curOdds == string(oj) && curModel == string(mj) {
					return nil
				}
				res, err := tx.Exec(`UPDATE matches SET match_date=?, no=?, ko=?, league=?,seq=?, hcap=?, odds_json=?, model_json=?, meta_json=?, updated_at=?
					WHERE id=? AND settled=0 AND result_calibrated=0`,
					m.MatchDate, m.No, m.KO, m.League, parseMatchSeq(m.No, m.Seq), m.Hcap, string(oj), string(mj), string(newMetaB), now, m.ID)
				if err != nil {
					return err
				}
				n, err := res.RowsAffected()
				if err != nil || n == 0 {
					return err
				}
				if spfChanged {
					if _, err := tx.Exec(`INSERT INTO sp_snapshots(match_id, play, stage_label, sp_home, sp_draw, sp_away, captured_at) VALUES(?,?,?,?,?,?,?)`,
						m.ID, "spf", "赛前最新", up.SPF[0], up.SPF[1], up.SPF[2], now); err != nil {
						return err
					}
				}
				if rqChanged {
					if _, err := tx.Exec(`INSERT INTO sp_snapshots(match_id, play, stage_label, sp_home, sp_draw, sp_away, captured_at) VALUES(?,?,?,?,?,?,?)`,
						m.ID, "rq", "赛前最新", up.RQ[0], up.RQ[1], up.RQ[2], now); err != nil {
						return err
					}
				}
				return notifyMatchTx(tx, m.ID, now, curMeta, curOdds, curHcap)
			})
			if err != nil {
				return updated, inserted, fmt.Errorf("update match %d: %w", m.ID, err)
			}
			updated++ // accepted existing fixtures, including an unchanged quote
			if observed != nil {
				*observed = append(*observed, m.ID)
			}
			continue
		}

		// Team codes identify clubs. Demo ratings never enter live analysis.
		maxID++
		newID := maxID
		daySlot := resolveDaySlot(mDate, days)
		seq := parseMatchSeq(up.MatchNo, newID)
		homeCode, okH := resolveKnownTeam(homeName)
		if !okH {
			homeCode = fmt.Sprintf("EXT_%d_H", newID)
		}
		awayCode, okA := resolveKnownTeam(awayName)
		if !okA {
			awayCode = fmt.Sprintf("EXT_%d_A", newID)
		}
		hcap := up.Hcap
		ko := up.Kickoff
		league := strings.TrimSpace(up.League)
		if league == "" {
			league = "竞彩足球"
		}
		stage := "竞彩赛前"
		note := map[string]any{"out": "", "h": []any{}, "a": []any{}}
		metaMap := map[string]any{
			"path": []float64{up.SPF[0]},
			"note": note,
			"h2h":  []any{},
		}
		marketMeta(metaMap, up)
		if !priced(up.SPF[:]) {
			delete(metaMap, "path")
		}
		m := MatchRecord{ID: newID, Day: daySlot, Seq: seq, MatchDate: mDate, No: up.MatchNo, KO: ko,
			Home: homeCode, Away: awayCode, HomeName: homeName, AwayName: awayName,
			League: league, Stage: stage, Hcap: hcap}
		projectMatchSchedule(&m, nil)
		gossipJSON := `{}`
		err = s.Eng.Store.Tx(ctx, func(tx *sql.Tx) error {
			oddsJSON, modelJSON, err := priceFixture(tx, &m, metaMap, up, time.UnixMilli(now))
			if err != nil {
				return err
			}
			recordDirection(metaMap, up, m.Odds, m.Model, time.UnixMilli(now))
			metaJSON, err := json.Marshal(metaMap)
			if err != nil {
				return err
			}
			m.Meta = metaJSON
			if _, err := tx.Exec(`INSERT INTO matches(id, day, seq, match_date, no, ko, home, away, home_name, away_name, league, stage, hcap, odds_json, meta_json, model_json, gossip_json, ft_home, ft_away, ht_home, ht_away, result_calibrated, llm_generated, settled, updated_at)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,0,0,0,0,0,0,0,?)`,
				newID, daySlot, seq, mDate, up.MatchNo, ko, homeCode, awayCode, homeName, awayName, league, stage, hcap,
				string(oddsJSON), string(metaJSON), string(modelJSON), gossipJSON, now,
			); err != nil {
				return err
			}
			// The first observation is not necessarily the opening price. Never
			// backdate it or save model-generated handicap prices as observations.
			if priced(up.SPF[:]) {
				if _, err := tx.Exec(`INSERT INTO sp_snapshots(match_id, play, stage_label, sp_home, sp_draw, sp_away, captured_at) VALUES(?,?,?,?,?,?,?)`,
					newID, "spf", "首次采集", up.SPF[0], up.SPF[1], up.SPF[2], now); err != nil {
					return err
				}
			}
			if up.HasRQ {
				_, err := tx.Exec(`INSERT INTO sp_snapshots(match_id, play, stage_label, sp_home, sp_draw, sp_away, captured_at) VALUES(?,?,?,?,?,?,?)`,
					newID, "rq", "首次采集", up.RQ[0], up.RQ[1], up.RQ[2], now)
				return err
			}
			return nil
		})
		if err != nil {
			return updated, inserted, fmt.Errorf("insert match %d: %w", newID, err)
		}
		matches = append(matches, m)
		if observed != nil {
			*observed = append(*observed, m.ID)
		}
		inserted++
	}
	return updated, inserted, nil
}

func quoteChanged(previous []quant.SPSnapshot, prices [3]float64) bool {
	if len(previous) == 0 {
		return true
	}
	last := previous[len(previous)-1]
	return prices != [3]float64{last.SPHome, last.SPDraw, last.SPAway}
}

// CalendarStatus is deliberately small and contains no user or paid content.
type CalendarStatus struct {
	Revision    string `json:"revision"`
	CapturedAt  int64  `json:"capturedAt"`
	Interval    int    `json:"interval"`
	Failed      bool   `json:"failed"`
	ScoreFailed bool   `json:"scoreFailed,omitempty"`
	ScoredAt    int64  `json:"scoredAt,omitempty"`
}

func (s *Scheduler) CalendarStatus(ctx context.Context) (CalendarStatus, error) {
	var ver, captured int64
	err := s.Eng.Store.DB.QueryRowContext(ctx, `SELECT revision,
		COALESCE((SELECT captured_at FROM sp_snapshots WHERE match_id>=? ORDER BY id DESC LIMIT 1),0)
		FROM calendar_revision WHERE id=1`, firstLiveMatchID).Scan(&ver, &captured)
	if err != nil {
		return CalendarStatus{}, err
	}
	day := time.Now().In(time.FixedZone("CST", 8*3600)).Format(time.DateOnly)
	minutes := int(s.minutes.Load())
	if minutes < 1 {
		minutes = marketMinutes(s.Eng.Cfg.SyncIntervalMinutes, 24*time.Hour)
	}
	return CalendarStatus{Revision: day + "-" + strconv.FormatInt(ver, 10), CapturedAt: max(captured, s.checkedAt.Load()), Interval: minutes, Failed: s.feedFailed.Load(), ScoreFailed: s.scoreFailed.Load(), ScoredAt: s.scoredAt.Load()}, nil
}

// Slow model calls must not hold up the next scheduled quote refresh.
func (s *Scheduler) scheduledSync(ctx context.Context) {
	stats := s.syncMarkets(ctx)
	if !s.collecting.CompareAndSwap(false, true) {
		return
	}
	go func() {
		bg, cancel := context.WithTimeout(ctx, 3*time.Minute)
		if !s.Eng.sportsBusy.Load() {
			if _, err := s.Eng.SyncSportsData(bg, false); err != nil {
				log.Printf("[Scheduler] sports sync: %v", err)
			}
		}
		if !s.Eng.intelBusy.Load() {
			if result, err := s.Eng.refreshIntel(bg, nil, false, nil, true); err != nil {
				log.Printf("[Scheduler] news: %v", err)
			} else if result.Refreshed > 0 {
				log.Printf("[News] changed=%d", result.Refreshed)
			}
		}
		cancel()
		s.collecting.Store(false)
		if stats["spError"] == nil && !s.Eng.reportBusy.Load() {
			s.refreshReports(ctx, stats, true)
		}
	}()
}

// SyncOnce returns completed counts to the manual sync action.
func (s *Scheduler) SyncOnce(ctx context.Context) map[string]any {
	stats := s.syncMarkets(ctx)
	if stats["spError"] == nil {
		if err := s.syncScores(ctx); err != nil {
			stats["scoreError"] = "即时比分更新失败，已保留上次比分"
		}
		if err := s.Eng.trainTrials(ctx); err != nil {
			stats["trainingError"] = "残差模型训练未完成"
		}
		s.refreshReports(ctx, stats, false)
	}
	return stats
}

func (s *Scheduler) syncMarkets(ctx context.Context) map[string]any {
	stats := map[string]any{
		"spUpdated":  0,
		"spInserted": 0,
		"llmUpdated": 0,
		"apiChecks":  0,
		"at":         time.Now().UnixMilli(),
	}
	if !s.syncMu.TryLock() {
		stats["syncBusy"] = true
		stats["spError"] = "已有同步任务正在执行"
		return stats
	}
	defer s.syncMu.Unlock()

	// A successful partial response must not leave omitted fixtures executable.
	started := time.Now().UnixMilli()
	var observed []int
	if updates, err := s.Eng.Sports.FetchBestJingcaiPublic(ctx); err != nil {
		stats["spError"] = "体彩数据读取失败，已保留上次采集结果"
		log.Printf("[Scheduler] Jingcai fetch error: %v", err)
	} else if len(updates) > 0 {
		if src := strings.TrimSpace(updates[0].Source); src != "" {
			stats["spSource"] = src
		}
		updated, inserted, err := s.writeMarkets(ctx, updates, time.Now(), &observed)
		stats["spUpdated"] = updated
		stats["spInserted"] = inserted
		if err != nil {
			stats["spError"] = "赛事数据未能全部写入"
			log.Printf("[Scheduler] Sporttery sync error: %v", err)
		}
	}

	if err := s.markUnobserved(context.WithoutCancel(ctx), started, observed...); err != nil {
		stats["spError"] = "销售状态更新失败"
		log.Printf("[Scheduler] market availability: %v", err)
	}
	failed := stats["spError"] != nil
	at := time.Now()
	if !failed {
		s.checkedAt.Store(at.UnixMilli())
	}
	s.feedFailed.Store(failed)
	// Sample the projected calendar after omitted offers have been withdrawn.
	// An archive failure must not change feed health or the user's decision.
	if err := s.Eng.recordMarketPoll(ctx, at, observed, failed); err != nil {
		log.Printf("[Daily] market poll %d: %v", at.UnixMilli(), err)
	}

	return stats
}

func (s *Scheduler) markUnobserved(ctx context.Context, started int64, observed ...int) error {
	// Consecutive polls can share a millisecond. Keep only the rows present
	// in this batch, plus any newer writes outside this scheduled poll.
	ids, _ := json.Marshal(observed)
	_, err := s.Eng.Store.DB.ExecContext(ctx, `UPDATE matches SET meta_json=json_set(meta_json,
		'$.marketUnavailable',json('true'),'$.saleStatus','unknown','$.saleOpen',json('false'))
		WHERE id>=? AND settled=0 AND result_calibrated=0 AND json_extract(meta_json,'$.saleOpen')=1
		AND COALESCE(json_extract(meta_json,'$.marketObservedAt'),0)<=?
		AND id NOT IN (SELECT value FROM json_each(?) WHERE value IS NOT NULL)`, firstLiveMatchID, started, string(ids))
	return err
}

func (s *Scheduler) RefreshReports(ctx context.Context) {
	if !s.Eng.reportBusy.Load() {
		s.refreshReports(ctx, make(map[string]any), false)
	}
}

func (s *Scheduler) refreshReports(ctx context.Context, stats map[string]any, scheduled bool) {
	if s.Eng.EffectiveLLMConfig(ctx).Ready() {
		res, err := s.Eng.generateReports(ctx, nil, false, scheduled)
		if err != nil {
			stats["llmError"] = "AI 报告批量生成失败"
			log.Printf("[Scheduler] LLM batch skipped: %v", err)
		} else {
			stats["llmUpdated"] = res.Generated
			stats["llmSkipped"] = res.Skipped
			stats["llmFailed"] = res.Failed
			if res.Failed > 0 {
				log.Printf("[Scheduler] %d report(s) failed validation or generation", res.Failed)
			}
		}
	}
}
