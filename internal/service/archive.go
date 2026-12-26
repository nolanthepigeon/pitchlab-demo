package service

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"pitchlab/internal/quant"
)

type ArchiveFilter struct {
	Category, View, From, To, League, BetID string
	MatchID, Page, PageSize                 int
	Version                                 int64
	Followed                                bool
}

type Archive struct {
	Category string        `json:"category"`
	View     string        `json:"view"`
	Items    []ArchiveItem `json:"items"`
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
	Total    int           `json:"total"`
	Stats    ArchiveStats  `json:"stats"`
}

type ArchiveFixture struct {
	MatchID     int      `json:"matchId,omitempty"`
	Date        string   `json:"date,omitempty"`
	No          string   `json:"no,omitempty"`
	Home        string   `json:"home,omitempty"`
	Away        string   `json:"away,omitempty"`
	League      string   `json:"league,omitempty"`
	KOISO       string   `json:"koIso,omitempty"`
	FT          string   `json:"ft,omitempty"`
	HT          string   `json:"ht,omitempty"`
	Corrections []string `json:"corrections,omitempty"`
}

type ArchiveCall struct {
	Version         int64    `json:"version,omitempty"`
	FirstVersion    int64    `json:"firstVersion,omitempty"`
	LatestVersion   int64    `json:"latestVersion,omitempty"`
	PreviousVersion int64    `json:"previousVersion,omitempty"`
	Verdict         string   `json:"verdict,omitempty"`
	Scores          []string `json:"scores,omitempty"`
	Hit             *bool    `json:"hit,omitempty"`
	ScoreHit        *bool    `json:"scoreHit,omitempty"`
	Locked          bool     `json:"locked"`
	Reason          string   `json:"reason,omitempty"`
}

type ArchiveLeg struct {
	quant.Leg
	ArchiveFixture
	ArchiveCall
	Label    string `json:"label,omitempty"`
	Counted  bool   `json:"counted"`
	selected bool
}

type ArchiveItem struct {
	ArchiveFixture
	ArchiveCall
	Kind           string          `json:"kind"`
	At             int64           `json:"at,omitempty"`
	Status         string          `json:"status"`
	Report         json.RawMessage `json:"report,omitempty"`
	Changes        []string        `json:"changes,omitempty"`
	Play           string          `json:"play,omitempty"`
	Source         string          `json:"source,omitempty"`
	Hcap           *int            `json:"hcap,omitempty"`
	PreviousHcap   *int            `json:"previousHcap,omitempty"`
	Prices         []float64       `json:"prices,omitempty"`
	PreviousPrices []float64       `json:"previousPrices,omitempty"`
	PreviousAt     int64           `json:"previousAt,omitempty"`
	Headline       string          `json:"headline,omitempty"`
	BetID          string          `json:"betId,omitempty"`
	Legs           []ArchiveLeg    `json:"legs,omitempty"`
	Passes         []string        `json:"passes,omitempty"`
	Multiple       int             `json:"multiple,omitempty"`
	Stake          float64         `json:"stake,omitempty"`
	Payout         *float64        `json:"payout,omitempty"`
	Net            *float64        `json:"net,omitempty"`
	SettledAt      int64           `json:"settledAt,omitempty"`
	Counted        bool            `json:"counted"`
}

type archiveMatch struct {
	ArchiveFixture
	record   MatchRecord
	selected bool
	status   string
	pick     archivePick
	plan     *ArchiveItem
	reports  []archiveEdition
}
type archiveReader struct {
	ArchiveFilter
	tx      *sql.Tx
	user    *UserState
	matches map[int]*archiveMatch
	items   []ArchiveItem
}

var archiveZone = time.FixedZone("北京时间", 8*3600)

func (e *Engine) ReadArchive(ctx context.Context, uid string, f ArchiveFilter, all bool) (Archive, error) {
	out := Archive{Category: f.Category, View: f.View, Page: f.Page, PageSize: f.PageSize}
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		u, err := e.loadUserTx(tx, uid)
		if err != nil {
			return err
		}
		r := archiveReader{ArchiveFilter: f, tx: tx, user: u, matches: map[int]*archiveMatch{}, items: []ArchiveItem{}}
		if err = r.fixtures(); err != nil {
			return err
		}
		if f.Category == "market" {
			if err = r.markets(); err != nil {
				return err
			}
		} else {
			if err = r.corrections(); err != nil {
				return err
			}
			if err = r.editions(); err != nil {
				return err
			}
			if f.BetID == "" && (f.Category == "report" || f.View != "saved") {
				if f.Category != "report" && f.Version == 0 {
					if err = r.daily(); err != nil {
						return err
					}
				}
				r.calls()
			}
			if f.Category == "strategy" || f.Category == "review" && f.View == "saved" {
				if err = r.saved(); err != nil {
					return err
				}
			}
		}
		out.Items = r.items
		return nil
	})
	if err != nil {
		return out, err
	}
	slices.SortStableFunc(out.Items, func(a, b ArchiveItem) int {
		return cmp.Or(cmp.Compare(b.At, a.At), cmp.Compare(a.MatchID, b.MatchID), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.BetID, b.BetID))
	})
	out.Total = len(out.Items)
	out.Stats = archiveStats(out.Items, f.View)
	if !all {
		if f.Page-1 > out.Total/f.PageSize {
			out.Items = []ArchiveItem{}
		} else {
			start := (f.Page - 1) * f.PageSize
			out.Items = out.Items[start : start+min(f.PageSize, out.Total-start)]
		}
	}
	return out, nil
}

func (r *archiveReader) fixtures() error {
	// A combination matches if one and the same leg meets every filter. Keep
	// the rest of its fixtures for whole-ticket amounts and settlement.
	rows, err := r.tx.Query(`SELECT id,match_date,no,coalesce(nullif(home_name,''),home),coalesce(nullif(away_name,''),away),league,ko,
 ft_home,ft_away,ht_home,ht_away,`+knownHalfSQL+`,result_calibrated,settled,`+voidedSQL+`,
 coalesce(json_extract(nullif(meta_json,''),'$.recommendation'),'{}'),coalesce(json_extract(nullif(meta_json,''),'$.liveStatus'),''),EXISTS(SELECT 1 FROM match_follows f WHERE f.match_id=matches.id AND f.user_id=?)
 FROM matches WHERE id>=? AND match_date<>''`, r.user.ID, firstLiveMatchID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		a := &archiveMatch{}
		m := &a.record
		var followed bool
		var pick string
		if err := rows.Scan(&m.ID, &m.MatchDate, &m.No, &m.HomeName, &m.AwayName, &m.League, &m.KO, &m.FT[0], &m.FT[1], &m.HT[0], &m.HT[1], &m.HTKnown, &m.ResultCalibrated, &m.Settled, &m.Voided, &pick, &a.status, &followed); err != nil {
			return err
		}
		_ = json.Unmarshal([]byte(pick), &a.pick)
		projectMatchSchedule(m, nil)
		a.ArchiveFixture = ArchiveFixture{MatchID: m.ID, Date: m.MatchDate, No: m.No, Home: m.HomeName, Away: m.AwayName, League: m.League, KOISO: m.KOISO}
		if matchHasConfirmedResult(*m) {
			a.FT = archiveScore(m.FT)
			if m.HTKnown {
				a.HT = archiveScore(m.HT)
			}
		}
		a.selected = (r.MatchID == 0 || r.MatchID == m.ID) && (r.League == "" || r.League == m.League) && (!r.Followed || followed) && r.inRange(a.Date)
		r.matches[m.ID] = a
	}
	return rows.Err()
}

func (r *archiveReader) inRange(d string) bool { return d >= r.From && (r.To == "" || d <= r.To) }

func (r *archiveReader) corrections() error {
	rows, err := r.tx.Query("SELECT match_id,at,old_ft,old_ht,ft,ht,reason FROM archive_results ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var at int64
		var of, oh, ft, ht, reason string
		if err := rows.Scan(&id, &at, &of, &oh, &ft, &ht, &reason); err != nil {
			return err
		}
		if m := r.matches[id]; m != nil {
			m.Corrections = append(m.Corrections, fmt.Sprintf("%s %s 全场 %s → %s，半场 %s → %s", time.UnixMilli(at).In(archiveZone).Format(time.DateTime), reason, of, ft, cmp.Or(oh, "未知"), cmp.Or(ht, "未知")))
		}
	}
	return rows.Err()
}

func (r *archiveReader) markets() error {
	rows, err := r.tx.Query(`SELECT s.match_id,s.play,s.sp_home,s.sp_draw,s.sp_away,s.captured_at,coalesce(a.source,''),a.hcap
 FROM sp_snapshots s LEFT JOIN archive_sp a ON s.id=a.snapshot_id WHERE s.play IN ('spf','rq') AND (?1=0 OR s.match_id=?1)
 ORDER BY s.match_id,s.play,s.captured_at,s.id`, r.MatchID)
	if err != nil {
		return err
	}
	defer rows.Close()
	var prev ArchiveItem
	for rows.Next() {
		var id int
		p := ArchiveItem{Kind: "market", Prices: make([]float64, 3), Status: "single"}
		if err := rows.Scan(&id, &p.Play, &p.Prices[0], &p.Prices[1], &p.Prices[2], &p.At, &p.Source, &p.Hcap); err != nil {
			return err
		}
		m := r.matches[id]
		if m == nil || !m.selected || !priced(p.Prices) {
			continue
		}
		p.ArchiveFixture = m.ArchiveFixture
		if p.Source == "" || p.At <= 0 || p.Play == "rq" && (p.Hcap == nil || *p.Hcap == 0) {
			p.Status, p.Reason = "unknown", "来源、采集时间或让球线缺失，无法比较"
		} else if prev.MatchID == id && prev.Play == p.Play && prev.Source == p.Source && prev.Status != "unknown" && prev.At < p.At {
			if p.Hcap != nil && *p.Hcap != *prev.Hcap {
				p.Status = "line"
			} else if !slices.Equal(p.Prices, prev.Prices) {
				p.Status = "change"
			} else {
				prev = p
				continue
			}
			p.PreviousAt, p.PreviousHcap, p.PreviousPrices = prev.At, prev.Hcap, prev.Prices
		}
		r.items = append(r.items, p)
		prev = p
	}
	return rows.Err()
}
