package service

import (
	"context"
	"pitchlab/internal/providers"
)

type SportsSyncStats struct {
	LeaguesSynced   int      `json:"leaguesSynced"`
	TeamsMatched    int      `json:"teamsMatched"`
	TeamsTotal      int      `json:"teamsTotal"`
	SchedulesSynced int      `json:"schedulesSynced"`
	ResultsUpdated  int      `json:"resultsUpdated"`
	InjuriesSynced  int      `json:"injuriesSynced"`
	LineupsSynced   int      `json:"lineupsSynced"`
	MatchesEnriched int      `json:"matchesEnriched"`
	APIQuotaRemain  int64    `json:"apiQuotaRemain"`
	Errors          []string `json:"errors,omitempty"`
}

type SplitRecord struct {
	Played int     `json:"played"`
	Wins   int     `json:"wins"`
	Draws  int     `json:"draws"`
	Losses int     `json:"losses"`
	GF     int     `json:"gf"`
	GA     int     `json:"ga"`
	Points int     `json:"points"`
	GPG    float64 `json:"gpg"`
	GAPG   float64 `json:"gapg"`
	WinPct float64 `json:"winPct"`
}

type TeamStandingSummary struct {
	LeagueSlug   string      `json:"leagueSlug"`
	GroupName    string      `json:"groupName,omitempty"`
	Rank         int         `json:"rank"`
	Played       int         `json:"played"`
	Wins         int         `json:"wins"`
	Draws        int         `json:"draws"`
	Losses       int         `json:"losses"`
	GF           int         `json:"gf"`
	GA           int         `json:"ga"`
	GD           int         `json:"gd"`
	Points       int         `json:"points"`
	Note         string      `json:"note,omitempty"`
	Home         SplitRecord `json:"home"`
	Away         SplitRecord `json:"away"`
	SeasonRating float64     `json:"elo,omitempty"`
}

type TeamFormEntry struct {
	EventID      string `json:"eventId,omitempty"`
	LeagueSlug   string `json:"leagueSlug,omitempty"`
	Date         string `json:"date"`
	Opp          string `json:"opp"`
	IsHome       bool   `json:"isHome"`
	GoalsFor     int    `json:"gf"`
	GoalsAgainst int    `json:"ga"`
	Result       string `json:"res"`
}

type LeagueTableItem struct {
	Rank   int    `json:"rank"`
	Name   string `json:"name"`
	TeamID string `json:"teamId"`
	Played int    `json:"played"`
	Wins   int    `json:"wins"`
	Draws  int    `json:"draws"`
	Losses int    `json:"losses"`
	GF     int    `json:"gf"`
	GA     int    `json:"ga"`
	GD     int    `json:"gd"`
	Points int    `json:"points"`
	IsHome bool   `json:"isHome,omitempty"`
	IsAway bool   `json:"isAway,omitempty"`
}

type MatchInjuryItem struct {
	Player      string `json:"player"`
	Reason      string `json:"reason"`
	Status      string `json:"status"`
	StatusCN    string `json:"statusCN,omitempty"`
	SourceURL   string `json:"sourceUrl,omitempty"`
	SourceLabel string `json:"sourceLabel,omitempty"`
}

type MatchLineupSide struct {
	Source     string                      `json:"source,omitempty"`
	EventID    string                      `json:"eventId,omitempty"`
	ObservedAt int64                       `json:"observedAt,omitempty"`
	Formation  string                      `json:"formation,omitempty"`
	Confirmed  bool                        `json:"confirmed"`
	Reference  bool                        `json:"reference,omitempty"`
	XI         []providers.ESPNPlayerBrief `json:"xi,omitempty"`
	Leaders    []providers.ESPNPlayerBrief `json:"leaders,omitempty"`
}

type UpcomingMatchBrief struct {
	Date      string `json:"date"`
	Opp       string `json:"opp"`
	IsHome    bool   `json:"isHome"`
	DaysAfter int    `json:"daysAfter"`
}

type StreakBadge struct {
	Side  string `json:"side"`
	Tone  string `json:"tone"`
	Label string `json:"label"`
}

type FactorCard struct {
	Kind      string `json:"kind"`
	Tag       string `json:"tag"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	Source    string `json:"source"`
	SourceURL string `json:"sourceUrl,omitempty"`
}

type MatchFactors struct {
	Home []FactorCard `json:"home,omitempty"`
	Away []FactorCard `json:"away,omitempty"`
}

type MatchSportsPayload struct {
	StandingsAt       int64                   `json:"standingsAt,omitempty"`
	VerificationURL   string                  `json:"verificationURL,omitempty"`
	HomeTeamID        string                  `json:"homeTeamId,omitempty"`
	AwayTeamID        string                  `json:"awayTeamId,omitempty"`
	HomeLogo          string                  `json:"homeLogo,omitempty"`
	AwayLogo          string                  `json:"awayLogo,omitempty"`
	HomeColor         string                  `json:"homeColor,omitempty"`
	AwayColor         string                  `json:"awayColor,omitempty"`
	Venue             string                  `json:"venue,omitempty"`
	Referee           string                  `json:"referee,omitempty"`
	IntlOdds          *providers.ESPNIntlOdds `json:"intlOdds,omitempty"`
	HomeStanding      *TeamStandingSummary    `json:"homeStanding,omitempty"`
	AwayStanding      *TeamStandingSummary    `json:"awayStanding,omitempty"`
	Table             []LeagueTableItem       `json:"table,omitempty"`
	HomeForm          []TeamFormEntry         `json:"homeForm,omitempty"`
	AwayForm          []TeamFormEntry         `json:"awayForm,omitempty"`
	RestDaysHome      int                     `json:"restDaysHome,omitempty"`
	RestDaysAway      int                     `json:"restDaysAway,omitempty"`
	NextMatchHome     *UpcomingMatchBrief     `json:"nextMatchHome,omitempty"`
	NextMatchAway     *UpcomingMatchBrief     `json:"nextMatchAway,omitempty"`
	HomeInjuries      []MatchInjuryItem       `json:"homeInjuries,omitempty"`
	AwayInjuries      []MatchInjuryItem       `json:"awayInjuries,omitempty"`
	InjurySourceURL   string                  `json:"injurySourceUrl,omitempty"`
	InjurySourceLabel string                  `json:"injurySourceLabel,omitempty"`
	HomeLineup        *MatchLineupSide        `json:"homeLineup,omitempty"`
	AwayLineup        *MatchLineupSide        `json:"awayLineup,omitempty"`
	Streaks           []StreakBadge           `json:"streaks,omitempty"`
	Factors           *MatchFactors           `json:"factors,omitempty"`
	StyleTags         []string                `json:"styleTags,omitempty"`
	UpdatedAt         int64                   `json:"updatedAt,omitempty"`
}

func (e *Engine) SyncSportsData(ctx context.Context, force bool) (SportsSyncStats, error) {
	return SportsSyncStats{}, nil
}

func (e *Engine) EnrichLiveMatchesFromSportsDB(ctx context.Context, teamsByID map[string]providers.ESPNTeam) (int, error) {
	return 0, nil
}

func (e *Engine) SportsSyncStatusSummary(ctx context.Context) map[string]any {
	return map[string]any{"enabled": false}
}
