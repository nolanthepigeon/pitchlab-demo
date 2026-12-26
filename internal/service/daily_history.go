package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"maps"
	"math"
	"slices"
	"time"

	"pitchlab/internal/quant"
)

// This check selects the source for the 1X2 marginal only. In its
// absence the official board remains the common comparison basis.
func validatedDailyModel(tx *sql.Tx) (string, error) {
	model, err := activeModel(tx)
	if err != nil {
		return "", err
	}
	return dailyModelAt(tx, model, time.Now().UnixMilli())
}

func dailyModelAt(tx *sql.Tx, model string, at int64) (string, error) {
	if model == "M0" || modelName(model) == "" {
		return "", nil
	}
	rows, err := tx.Query(`SELECT t.fixture_date,t.forecasts_json,t.outcome FROM forecast_trials t
 JOIN matches m ON t.match_id=m.id AND t.fixture_date=m.match_date
 WHERE t.slot='close' AND t.outcome BETWEEN 0 AND 2 AND t.captured_at<t.deadline
 AND t.scored_at>=t.deadline AND t.scored_at<=? ORDER BY t.fixture_date,t.match_id`, at)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var pairs []quant.EvalPair
	for rows.Next() {
		var r quant.EvalPair
		var raw string
		if err := rows.Scan(&r.Day, &raw, &r.Outcome); err != nil {
			return "", err
		}
		var guesses forecastSet
		if json.Unmarshal([]byte(raw), &guesses) != nil {
			continue
		}
		var base, alt bool
		r.Market, base = guesses["M0"]
		r.Forecast, alt = guesses[model]
		if base && alt {
			pairs = append(pairs, r)
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if !dailyAdvantage(pairs) {
		return "", nil
	}
	return model, nil
}

// Compare paired Brier differences in independent day blocks, allowing
// arbitrary dependence within the day. Each match difference has a known
// width 2*(max(p-q)-min(p-q)) over possible outcomes. Hoeffding's upper
// bound uses the same family-wise level as the existing forecast report.
// This is a conservative evidence screen, not a profit estimate.
func dailyAdvantage(pairs []quant.EvalPair) bool {
	type block struct{ width, diff, logDiff float64 }
	days := map[string]block{}
	for _, p := range pairs {
		if p.Day == "" || p.Outcome < 0 || p.Outcome > 2 {
			continue
		}
		a, b := p.Forecast, p.Market
		if !quant.ValidForecast(a) || !quant.ValidForecast(b) {
			continue
		}
		q1, l1, _ := quant.ScoreForecast(a, p.Outcome)
		q0, l0, _ := quant.ScoreForecast(b, p.Outcome)
		x, y, z := a[0]-b[0], a[1]-b[1], a[2]-b[2]
		g := days[p.Day]
		g.width += 2 * (max(x, y, z) - min(x, y, z))
		g.diff += q1 - q0
		g.logDiff += l1 - l0
		days[p.Day] = g
	}
	var widthSq, diff, logs float64
	for _, day := range slices.Sorted(maps.Keys(days)) {
		g := days[day]
		widthSq += g.width * g.width
		diff += g.diff
		logs += g.logDiff
	}
	family := float64((len(models) - 1) * len(trialSlots))
	return logs < 0 && diff+math.Sqrt(widthSq*math.Log(family/.05)/2) < 0
}

// Compare the three preferences under the same budget and pre-existing
// exposure. Store changes only. An archive write never changes the selection.
func (e *Engine) PublishDaily(ctx context.Context, u *UserState, matches []MatchRecord) {
	e.publishDailyAt(ctx, u, matches, time.Now())
}

func (e *Engine) publishDailyAt(ctx context.Context, u *UserState, matches []MatchRecord, at time.Time) {
	u.AttachDaily(matches, at)
	d := u.DailyDecision
	if u.IsDemo || d == nil || len(d.markets) == 0 {
		return
	}
	if err := e.recordDaily(ctx, u, matches, at); err != nil {
		log.Printf("[Daily] archive: %v", err)
	}
}
func (e *Engine) recordDaily(ctx context.Context, u *UserState, matches []MatchRecord, at time.Time) error {
	d := u.DailyDecision
	var cutoff int64
	type snapshot struct {
		Market   quant.DailyMarket `json:"market"`
		SaleEnd  string            `json:"saleEnd"`
		KO       string            `json:"ko"`
		Analysis matchAnalysis     `json:"analysis"`
		Source   string            `json:"source"`
		Accepted string            `json:"accepted,omitempty"`
	}
	var records []snapshot
	fixtures := map[int]MatchRecord{}
	for _, m := range matches {
		fixtures[m.ID] = m
	}
	for _, q := range d.markets {
		m := fixtures[q.M]
		if m.IsDemo {
			return nil
		}
		var f struct {
			dailyFacts
			Source string
		}
		if err := json.Unmarshal(m.Meta, &f); err != nil {
			return err
		}
		for _, text := range []string{m.KOISO, f.SaleEnd} {
			if text == "" {
				continue
			}
			end, err := time.Parse(time.RFC3339, text)
			if err != nil {
				return err
			}
			if cutoff == 0 || cutoff > end.UnixMilli() {
				cutoff = end.UnixMilli()
			}
		}
		records = append(records, snapshot{q, f.SaleEnd, m.KOISO, f.Analysis, f.Source, m.dailyModel})
	}
	if cutoff <= at.UnixMilli() {
		return nil
	}
	dayOnly := *d
	dayOnly.Matches = nil // Per-match changes on other dates do not reissue this decision.
	decision, err := json.Marshal(dayOnly)
	if err != nil {
		return err
	}
	market, err := json.Marshal(records)
	if err != nil {
		return err
	}
	comparison, err := json.Marshal(map[string]any{
		"remaining": d.remaining, "actions": d.actions, "studies": d.studies,
		"held": u.Wallet.Held, "available": u.Wallet.Available,
		"actionStress": dailyRiskStress(d.actions, d.models), "studyStress": dailyRiskStress(d.studies, d.models),
	})
	if err != nil {
		return err
	}
	_, err = e.Store.DB.ExecContext(ctx, `INSERT INTO daily_decisions(user_id,fixture_date,as_of,cutoff,decision_json,market_json,comparison_json)
 SELECT ?,?,?,?,?,?,? WHERE NOT EXISTS(
 SELECT 1 FROM (SELECT as_of,decision_json,market_json,comparison_json FROM daily_decisions WHERE user_id=? AND fixture_date=? ORDER BY id DESC LIMIT 1)
 WHERE as_of>=? OR (decision_json=? AND market_json=? AND comparison_json=?))`,
		u.ID, d.Day, at.UnixMilli(), cutoff, string(decision), string(market), string(comparison),
		u.ID, d.Day, at.UnixMilli(), string(decision), string(market), string(comparison))
	return err
}
