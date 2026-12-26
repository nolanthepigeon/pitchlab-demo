package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"time"

	"pitchlab/internal/quant"
)

// A poll contains references, including an explicit empty set on a day
// without fixtures. Negative IDs cannot collide with demo or live matches.
// Keep these records outside forecast scoring and per-account publications.
const (
	pollSource     = "daily-poll"
	fixtureSource  = "daily-fixture"
	marketStrategy = "06.2"
)

type marketPoll struct {
	Day, Strategy, Active, Accepted string
	Failed                          bool
	Hours                           map[string][2]time.Duration `json:",omitempty"`
	Fixtures                        []marketObservation
}

// Observation times change even when the book is identical.
type marketObservation struct {
	ID                             int
	Row                            int64
	Seen                           bool
	Quote, Sale, Updated, Analysis int64
	Sports                         int64 `json:",omitempty"`
}

// Only facts used by the decision and fixture identity. Never include
// scores, editorial content, personal data or synthetic odds.
type observedFixture struct {
	MatchDate, No, KO, Home, Away, League string
	Hcap                                  int
	Settled, Calibrated                   bool
	SPF, RQ                               int64
	Prices                                map[string][]float64 `json:",omitempty"`
	Forecast                              *[3]float64          `json:",omitempty"`
	Meta                                  observedMeta
}

type observedMeta struct {
	marketFlags
	Fid500, Home500, Away500, SportteryID, DateBasis string
	LineupDependencies                               map[string][]string `json:",omitempty"`
	Analysis                                         struct {
		Method string
		AsOf   int64
	}
	Sports *struct {
		UpdatedAt              int64
		HomeLineup, AwayLineup *struct {
			Confirmed  bool
			ObservedAt int64
		}
		HomeInjuries, AwayInjuries []struct{ Player, Status string }
	} `json:",omitempty"`
}

// Reuse the exact historical price where available. A legacy or unmatched
// quote is retained as observed, never reconstructed from the next price.
func quoteRow(tx *sql.Tx, id int, play string, at int64, sp [3]float64) (int64, error) {
	var row int64
	err := tx.QueryRow(`SELECT id FROM sp_snapshots WHERE match_id=? AND play=? AND captured_at<=?
		AND sp_home=? AND sp_draw=? AND sp_away=? ORDER BY captured_at DESC,id DESC LIMIT 1`,
		id, play, at, sp[0], sp[1], sp[2]).Scan(&row)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return row, err
}

func (e *Engine) recordMarketPoll(ctx context.Context, at time.Time, seen []int, failed bool) error {
	return e.Store.Tx(ctx, func(tx *sql.Tx) error {
		now := at.UnixMilli()
		active, err := activeModel(tx)
		if err != nil {
			return err
		}
		accepted, err := dailyModelAt(tx, active, now)
		if err != nil {
			return err
		}
		local := at.In(beijingMarket)
		p := marketPoll{Day: local.Format(time.DateOnly), Strategy: marketStrategy,
			Active: active, Accepted: accepted, Failed: failed, Hours: SpecialSaleHours, Fixtures: []marketObservation{}}
		// The account calendar also keeps the previous day accessible
		// while any overnight game is pending. Never move it to today.
		ids, _ := json.Marshal(seen)
		rows, err := tx.Query(`SELECT id,match_date,no,ko,home_name,away_name,league,hcap,
			settled,result_calibrated,meta_json,odds_json,model_json FROM matches
			WHERE id>=? AND match_date<>'' AND (match_date>=? OR (match_date=? AND settled=0)
			OR id IN (SELECT value FROM json_each(?))) ORDER BY id`,
			firstLiveMatchID, p.Day, local.AddDate(0, 0, -1).Format(time.DateOnly), string(ids))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var o marketObservation
			var f observedFixture
			var meta, odds, model []byte
			if err := rows.Scan(&o.ID, &f.MatchDate, &f.No, &f.KO, &f.Home, &f.Away, &f.League, &f.Hcap,
				&f.Settled, &f.Calibrated, &meta, &odds, &model); err != nil {
				return err
			}
			o.Seen = slices.Contains(seen, o.ID)
			if f.MatchDate < p.Day && !o.Seen {
				prev := MatchRecord{MatchDate: f.MatchDate, KO: f.KO}
				projectMatchSchedule(&prev, nil)
				if !beforeKickoff(prev, at) {
					continue
				}
			}
			var book quant.OddsSet
			if json.Unmarshal(meta, &f.Meta) != nil || json.Unmarshal(odds, &book) != nil {
				// Preserve the missing fixture in scope, without issuing a stale reference.
				p.Fixtures = append(p.Fixtures, o)
				continue
			}
			m := &f.Meta
			o.Quote, o.Sale, o.Updated, o.Analysis = m.MarketObservedAt, m.SaleFact.ObservedAt, m.SaleFact.UpdatedAt, m.Analysis.AsOf
			m.MarketObservedAt, m.SaleFact.ObservedAt, m.SaleFact.UpdatedAt, m.Analysis.AsOf = 0, 0, 0, 0
			if len(m.LineupDependencies) == 0 {
				m.Sports = nil
			} else if m.Sports != nil {
				o.Sports, m.Sports.UpdatedAt = m.Sports.UpdatedAt, 0
			}
			if m.QuotedPlays["spf"] {
				f.SPF, err = quoteRow(tx, o.ID, "spf", now, book.SPF)
				if err != nil {
					return err
				}
				if accepted != "" && m.Analysis.Method == accepted && m.SaleOpen != nil && *m.SaleOpen {
					var mm quant.MatchModel
					if json.Unmarshal(model, &mm) == nil && mm.Shin == quant.PowerDeVig(book.SPF) && quant.ValidForecast(mm.Model.SPF) {
						f.Forecast = &mm.Model.SPF
					}
				}
			}
			if m.QuotedPlays["rq"] {
				f.RQ, err = quoteRow(tx, o.ID, "rq", now, book.RQ)
				if err != nil {
					return err
				}
			}
			f.Prices = map[string][]float64{}
			for play, prices := range map[string][]float64{"spf": book.SPF[:], "rq": book.RQ[:], "crs": book.CRS[:], "ttg": book.TTG[:], "hafu": book.HAFU[:]} {
				if m.QuotedPlays[play] && !(play == "spf" && f.SPF != 0 || play == "rq" && f.RQ != 0) {
					f.Prices[play] = prices
				}
			}
			raw, err := json.Marshal(f)
			if err != nil {
				return err
			}
			var last string
			err = tx.QueryRow(`SELECT id,features_json FROM model_eval_snapshots WHERE match_id=? AND source=? AND captured_at<=?
				ORDER BY captured_at DESC,id DESC LIMIT 1`, o.ID, fixtureSource, now).Scan(&o.Row, &last)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if last != string(raw) {
				res, err := tx.Exec(`INSERT INTO model_eval_snapshots(match_id,captured_at,source,features_json) VALUES(?,?,?,?)`, o.ID, now, fixtureSource, string(raw))
				if err != nil {
					return err
				}
				o.Row, err = res.LastInsertId()
				if err != nil {
					return err
				}
			}
			p.Fixtures = append(p.Fixtures, o)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		raw, err := json.Marshal(p)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO model_eval_snapshots(match_id,captured_at,source,features_json) VALUES(-1,?,?,?)`, now, pollSource, string(raw))
		return err
	})
}
