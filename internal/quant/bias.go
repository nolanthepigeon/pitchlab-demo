package quant

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"time"
)

// SPSnapshot stores one pre-sale China Sports Lottery SP checkpoint for Plan 2 synthesis.
type SPSnapshot struct {
	MatchID    int     `json:"matchId"`
	Play       string  `json:"play"` // spf | rq
	StageLabel string  `json:"stageLabel"`
	SPHome     float64 `json:"spHome"`
	SPDraw     float64 `json:"spDraw"`
	SPAway     float64 `json:"spAway"`
	CapturedAt int64   `json:"capturedAt"`
}

// BetVolume aggregates real in-platform simulated bet volume per outcome [0,1,2].
type BetVolume struct {
	Stakes [3]float64
	Counts [3]int
}

type BiasRow struct {
	Label    string  `json:"label"`
	SP       float64 `json:"sp"`
	TradeIdx int     `json:"tradeIdx"`
	Share    float64 `json:"share"`
	PLIdx    int     `json:"plIdx"`
	HeatIdx  int     `json:"heatIdx"`
}

type BiasInterval struct {
	Label   string `json:"label"`
	HPL     int    `json:"hPl"`
	DPL     int    `json:"dPl"`
	APL     int    `json:"aPl"`
	TotalPL int    `json:"totalPl"`
}

type MarketBias struct {
	Play      string         `json:"play"`
	Source    string         `json:"source"` // "synthetic" (Plan 2) | "commercial" (Plan 1)
	TotalIdx  int            `json:"totalIdx"`
	TradeRank int            `json:"tradeRank"`
	LossRank  int            `json:"lossRank"`
	Rows      []BiasRow      `json:"rows"`
	Shares    [3]float64     `json:"shares"`
	Intervals []BiasInterval `json:"intervals"`
}

type IndexInput struct {
	MatchID     int
	League      string
	Hcap        int
	Play        string // spf | rq
	LatestSP    [3]float64
	Shin        [3]float64
	Snapshots   []SPSnapshot
	UserVolume  BetVolume
	DayRankHint int
	DayTotal    int
}

// IndexProvider supplies commercial market data or a modelled SP-based index.
type IndexProvider interface {
	ComputeBias(ctx context.Context, in IndexInput) (MarketBias, error)
}

// Synthetic indices use a common 10,000-point base, so fixtures can be
// compared without implying observed turnover or a measured market rank.
type SyntheticIndexProvider struct{}

const totalIdx = 10000

var chinaTime = time.FixedZone("CST", 8*3600)

func (SyntheticIndexProvider) ComputeBias(_ context.Context, in IndexInput) (MarketBias, error) {
	play := in.Play
	if play != "rq" {
		play = "spf"
	}
	labels := [3]string{"主胜", "平局", "客胜"}
	if play == "rq" {
		sign := ""
		if in.Hcap > 0 {
			sign = "+"
		}
		hstr := fmt.Sprintf("(%s%d)", sign, in.Hcap)
		labels = [3]string{"让胜" + hstr, "让平" + hstr, "让负" + hstr}
	}

	return syntheticBias(in, play, labels), nil
}

func biasRows(labels [3]string, openSP, latest, shin [3]float64, volume BetVolume) []BiasRow {
	totalUserStake := volume.Stakes[0] + volume.Stakes[1] + volume.Stakes[2]
	// Synthesize share weights: Shin prior^(1.10) + SP drift slope + real in-platform bet tilt.
	var w [3]float64
	sumW := 0.0
	for i := 0; i < 3; i++ {
		userTilt := 0.0
		if totalUserStake > 0 {
			userTilt = (volume.Stakes[i]/totalUserStake - shin[i]) * 0.22
		}
		homeBias := 0.0
		if i == 0 {
			homeBias = 0.025
		}
		slope := 0.0
		if openSP[i] > 1 {
			slope = (openSP[i] - latest[i]) / openSP[i]
		}
		val := math.Pow(math.Max(0.04, shin[i]), 1.10) + slope*0.55 + userTilt + homeBias
		if val < 0.05 {
			val = 0.05
		}
		w[i] = val
		sumW += val
	}
	var shares [3]float64
	shares[0] = math.Round((w[0]/sumW)*1000) / 10
	shares[1] = math.Round((w[1]/sumW)*1000) / 10
	shares[2] = math.Round((100.0-shares[0]-shares[1])*10) / 10

	rows := make([]BiasRow, 3)
	for i := 0; i < 3; i++ {
		tradeIdx := int(math.Round(float64(totalIdx) * shares[i] / 100.0))
		plIdx := int(math.Round(float64(totalIdx) - float64(tradeIdx)*latest[i]))
		heatIdx := int(math.Round((shares[i] - shin[i]*100.0) * 2.4))
		rows[i] = BiasRow{
			Label:    labels[i],
			SP:       latest[i],
			TradeIdx: tradeIdx,
			Share:    shares[i],
			PLIdx:    plIdx,
			HeatIdx:  heatIdx,
		}
	}

	return rows
}

func syntheticBias(in IndexInput, play string, labels [3]string) MarketBias {
	openSP := in.LatestSP
	// Each point is an SP-only estimate as of that observation. Today's
	// simulated bets have no historical timestamps in IndexInput.
	intervals := make([]BiasInterval, 0, len(in.Snapshots))
	var last int64
	for _, sn := range in.Snapshots {
		if sn.CapturedAt <= last || sn.SPHome <= 1 || sn.SPDraw <= 1 || sn.SPAway <= 1 {
			continue
		}
		point := [3]float64{sn.SPHome, sn.SPDraw, sn.SPAway}
		if last == 0 {
			openSP = point
		}
		last = sn.CapturedAt
		at := biasRows(labels, openSP, point, ShinDeVig(point), BetVolume{})
		h, d, a := at[0].PLIdx, at[1].PLIdx, at[2].PLIdx
		intervals = append(intervals, BiasInterval{
			Label: time.UnixMilli(last).In(chinaTime).Format("01-02 15:04"),
			HPL:   h, DPL: d, APL: a, TotalPL: (h + d + a) / 3,
		})
	}
	if len(intervals) < 2 {
		intervals = intervals[:0]
	}
	rows := biasRows(labels, openSP, in.LatestSP, in.Shin, in.UserVolume)
	return MarketBias{
		Play:      play,
		Source:    "synthetic",
		TotalIdx:  totalIdx,
		Rows:      rows,
		Shares:    [3]float64{rows[0].Share, rows[1].Share, rows[2].Share},
		Intervals: intervals,
	}
}

// CommercialIndexProvider implements Plan 1 (direct commercial index data API),
// falling back gracefully to Plan 2 when unconfigured or temporarily unreachable.
type CommercialIndexProvider struct {
	BaseURL  string
	APIKey   string
	Client   *http.Client
	Fallback IndexProvider
}

func (p *CommercialIndexProvider) ComputeBias(ctx context.Context, in IndexInput) (MarketBias, error) {
	if p.BaseURL == "" || p.APIKey == "" {
		return p.Fallback.ComputeBias(ctx, in)
	}
	cli := p.Client
	if cli == nil {
		cli = &http.Client{Timeout: 4 * time.Second}
	}
	u := fmt.Sprintf("%s?match_id=%d&play=%s", p.BaseURL, in.MatchID, in.Play)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return p.Fallback.ComputeBias(ctx, in)
	}
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	resp, err := cli.Do(req)
	if err != nil {
		return p.Fallback.ComputeBias(ctx, in)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return p.Fallback.ComputeBias(ctx, in)
	}
	var out MarketBias
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || len(out.Rows) != 3 {
		return p.Fallback.ComputeBias(ctx, in)
	}
	out.Source = "commercial"
	return out, nil
}
