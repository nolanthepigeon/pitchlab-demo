package providers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// DefaultESPNBaseURL is intentionally empty in the sealed public release;
// upstream schedule endpoints must be explicitly supplied and admitted via the
// sealed provider allowlist before outbound synchronization is enabled.
const DefaultESPNBaseURL = ""

type ESPNClient struct {
	BaseURL string
	HTTP    *http.Client
}

func NewESPNClient(baseURL string) *ESPNClient {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	return &ESPNClient{
		BaseURL: b,
		HTTP:    NewSafePublicHTTPClient(16 * time.Second),
	}
}

type ESPNTeam struct {
	ID           string `json:"id"`
	LeagueSlug   string `json:"leagueSlug"`
	DisplayName  string `json:"displayName"`
	ShortName    string `json:"shortName"`
	Abbreviation string `json:"abbreviation"`
	LogoURL      string `json:"logoUrl"`
	ColorHex     string `json:"colorHex"`
	AltColorHex  string `json:"altColorHex"`
}

type ESPNPlayerBrief struct {
	Name     string `json:"name"`
	Position string `json:"position,omitempty"`
	Jersey   string `json:"jersey,omitempty"`
	Starter  bool   `json:"starter,omitempty"`
	Metric   string `json:"metric,omitempty"`
}

type ESPNIntlOdds struct {
	Provider  string  `json:"provider,omitempty"`
	Details   string  `json:"details,omitempty"`
	Spread    float64 `json:"spread,omitempty"`
	OverUnder float64 `json:"overUnder,omitempty"`
	HomeDec   float64 `json:"homeDec,omitempty"`
	DrawDec   float64 `json:"drawDec,omitempty"`
	AwayDec   float64 `json:"awayDec,omitempty"`
}

type ESPNTeamEvent struct {
	Date     string `json:"date"`
	Home     string `json:"home"`
	Away     string `json:"away"`
	Score    string `json:"score"`
	League   string `json:"league,omitempty"`
	Opponent string `json:"opponent,omitempty"`
	Result   string `json:"result,omitempty"`
}

func LeagueSlugsForCN(leagueCN string) []string { return nil }

func SameClub(a, b string) bool {
	na, nb := strings.TrimSpace(a), strings.TrimSpace(b)
	return na != "" && strings.EqualFold(na, nb)
}

func parseFlexibleScore(raw json.RawMessage) (int, bool) {
	s := strings.Trim(strings.TrimSpace(string(raw)), "\"")
	if s == "" || s == "null" {
		return 0, false
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}
