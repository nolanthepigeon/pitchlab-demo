package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"pitchlab/internal/providers"
	"strings"
	"time"
)

var _ = providers.DefaultESPNBaseURL

type ExperimentReport struct {
	Slot        string `json:"slot"`
	ActiveModel string `json:"activeModel"`
	History     []any  `json:"history"`
	Recent      []any  `json:"recent"`
}

func (e *Engine) ExperimentReport(ctx context.Context, slot string) (ExperimentReport, error) {
	return ExperimentReport{Slot: slot, ActiveModel: "M0", History: []any{}, Recent: []any{}}, nil
}

func (e *Engine) SwitchForecast(ctx context.Context, model, expected, reason, operator string) error {
	return errors.New("experiment switching disabled")
}

type forecastSet map[string][3]float64

var models = []string{"M0"}
var trialSlots = []string{"pre"}

func activeModel(tx *sql.Tx) (string, error) { return "M0", nil }

func modelName(id string) string {
	if id == "M0" {
		return "M0"
	}
	return ""
}

func dailyRiskStress(args ...any) any                                          { return nil }
func recordColumnReview(tx *sql.Tx, id int) error                              { return nil }
func scoreTrial(tx *sql.Tx, id int, at int64) error                            { return nil }
func SportsContextForPrompt(m MatchRecord) string                              { return "" }
func addColumnReview(edition map[string]json.RawMessage, meta json.RawMessage) {}
func (e *Engine) trainTrials(ctx context.Context) error                        { return nil }
func (e *Engine) isSyncFresh(ctx context.Context, key string, ttl time.Duration) bool {
	return false
}
func (e *Engine) setSyncStamp(ctx context.Context, key string, val any) {}

type sportsPair struct {
	match   MatchRecord
	kickoff time.Time
	ids     fixtureIDs
}

func (e *Engine) applySportsStatus(ctx context.Context, p sportsPair, status string, ft *[2]int) error {
	return nil
}

type fixtureIDs struct {
	Event   string `json:"espn,omitempty"`
	Slug    string `json:"league,omitempty"`
	Home    string `json:"espnHome,omitempty"`
	Away    string `json:"espnAway,omitempty"`
	Fixture int    `json:"apiFootball,omitempty"`
	League  int    `json:"apiLeague,omitempty"`
	H       int    `json:"apiHome,omitempty"`
	A       int    `json:"apiAway,omitempty"`
}

func readFixtureIDs(m MatchRecord) fixtureIDs {
	var meta struct {
		IDs fixtureIDs `json:"sportsIds"`
	}
	_ = json.Unmarshal(m.Meta, &meta)
	return meta.IDs
}

func translateInjuryStatusCN(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "missing fixture", "out", "本场缺阵":
		return "本场缺阵"
	case "questionable", "doubtful", "出战待定":
		return "出战待定"
	}
	return ""
}

const editionsSQL = "WITH editions(match_id,at,doc) AS (\n SELECT id,json_extract(gossip_json,'$.at'),gossip_json FROM matches\n WHERE llm_generated=1 AND json_extract(gossip_json,'$.verdict') IS NOT NULL\n UNION ALL\n SELECT match_id,published_at,report_json FROM match_report_history\n WHERE json_extract(report_json,'$.verdict') IS NOT NULL\n) "

func (m MatchRecord) OutdatedColumn() bool {
	return false
}
