package providers

import (
	"context"
	"math"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"pitchlab/internal/config"
)

// ExternalSPUpdate carries a canonicalized match odds/status record supplied by
// an operator-qualified fixture ingress or sealed offline snapshot.
type ExternalSPUpdate struct {
	MatchNo                    string
	MatchDate                  string
	Kickoff                    string
	League                     string
	HomeName                   string
	AwayName                   string
	Hcap                       int
	officialLine               int
	SPF                        [3]float64
	RQ                         [3]float64
	HasRQ                      bool
	SingleSPF                  bool
	SingleRQ                   bool
	SingleKnown                bool
	FT                         *[2]int
	HT                         *[2]int
	Source                     string
	ExternalFixtureID          string
	OfficialID                 string
	HomeSourceID, AwaySourceID string
	SaleEnd                    time.Time
	Closed                     bool
	DateBasis                  string
	ObservedAt                 int64
	SaleFact                   SaleFact
	MatchStatus, MatchRaw      string
	QuoteSources               map[string]string
	SinglePlays, PassPlays     map[string]bool
	Scores                     [31]float64
	Totals                     [8]float64
	HalfFull                   [9]float64
}

func validSP(a [3]float64) bool {
	for _, x := range a {
		if x <= 1.0 || math.IsNaN(x) || math.IsInf(x, 0) {
			return false
		}
	}
	return true
}

// Normalize validates the structural odds invariant on an ingress update before
// persistence. It mutates only derived flags on the receiver and never fetches
// external data.
func (u *ExternalSPUpdate) Normalize() bool {
	if u == nil {
		return false
	}
	u.MatchNo = strings.TrimSpace(u.MatchNo)
	u.MatchDate = strings.TrimSpace(u.MatchDate)
	u.Kickoff = strings.TrimSpace(u.Kickoff)
	u.League = strings.TrimSpace(u.League)
	u.HomeName = strings.TrimSpace(u.HomeName)
	u.AwayName = strings.TrimSpace(u.AwayName)
	if u.MatchDate == "" || u.Kickoff == "" || u.HomeName == "" || u.AwayName == "" {
		return false
	}
	if _, err := time.Parse(time.DateOnly, u.MatchDate); err != nil {
		return false
	}
	hasSPF := validSP(u.SPF)
	hasRQ := validSP(u.RQ)
	u.HasRQ = hasRQ
	if !hasRQ && u.officialLine != 0 && u.Hcap == 0 {
		u.Hcap = u.officialLine
	}
	return hasSPF || hasRQ
}

// SportsAdapter owns the sealed external sports ingress boundary. All upstream
// synchronization calls are gated by EvaluateSealedProviderIngress and fail
// closed unless an operator-admitted target digest and qualification receipt
// are present.
type SportsAdapter struct {
	apiKey         string
	baseURL        string
	sportteryURL   string
	jczq500URL     string
	live500URL     string
	receiptSHA256  string
	cli            *http.Client
	ESPN           *ESPNClient
	apiQuotaRemain atomic.Int64
}

func NewSportsAdapter(cfg config.Config) *SportsAdapter {
	a := &SportsAdapter{
		apiKey:  strings.TrimSpace(cfg.SportsAPIKey),
		baseURL: strings.TrimRight(strings.TrimSpace(cfg.SportsAPIBaseURL), "/"),
		cli:     NewSafePublicHTTPClient(16 * time.Second),
		ESPN:    NewESPNClient(""),
	}
	a.apiQuotaRemain.Store(-1)
	return a
}

func (a *SportsAdapter) HasAPIFootballKey() bool          { return a != nil && a.apiKey != "" }
func (a *SportsAdapter) APIFootballQuotaRemaining() int64 { return a.apiQuotaRemain.Load() }
func (a *SportsAdapter) SetSportteryURL(u string)         { a.sportteryURL = strings.TrimSpace(u) }
func (a *SportsAdapter) Set500URL(u string)               { a.jczq500URL = strings.TrimSpace(u) }
func (a *SportsAdapter) SetLive500URL(u string)           { a.live500URL = strings.TrimSpace(u) }
func (a *SportsAdapter) SetQualificationReceipt(r string) { a.receiptSHA256 = strings.TrimSpace(r) }

func (a *SportsAdapter) FetchSportteryPublic(ctx context.Context) ([]ExternalSPUpdate, error) {
	if _, err := EvaluateSealedProviderIngress("sports.primary.market", a.sportteryURL, a.receiptSHA256); err != nil {
		return nil, err
	}
	return nil, ErrProviderManualGateRequired
}

func (a *SportsAdapter) Fetch500Public(ctx context.Context) ([]ExternalSPUpdate, error) {
	if _, err := EvaluateSealedProviderIngress("sports.secondary.schedule", a.jczq500URL, a.receiptSHA256); err != nil {
		return nil, err
	}
	return nil, ErrProviderManualGateRequired
}

func (a *SportsAdapter) FetchBestJingcaiPublic(ctx context.Context) ([]ExternalSPUpdate, error) {
	if _, err := EvaluateSealedProviderIngress("sports.primary.market", a.sportteryURL, a.receiptSHA256); err != nil {
		return nil, err
	}
	return nil, ErrProviderManualGateRequired
}

func (a *SportsAdapter) CheckAPIFootball(ctx context.Context, dateISO string) (int, error) {
	if _, err := EvaluateSealedProviderIngress("sports.structured.fixtures", a.baseURL, a.receiptSHA256); err != nil {
		return 0, err
	}
	return 0, ErrProviderManualGateRequired
}

type APIFootballFixture struct {
	FixtureID int
	LeagueID  int
	League    string
	Country   string
	LiveScore *[2]int
	DateISO   string
	Status    string
	Referee   string
	Venue     string
	HomeID    int
	HomeName  string
	AwayID    int
	AwayName  string
	HasFT     bool
	FTHome    int
	FTAway    int
	HasHT     bool
	HTHome    int
	HTAway    int
}

type APIFootballInjury struct {
	FixtureID  int
	TeamID     int
	TeamName   string
	PlayerName string
	Reason     string
	Type       string
}

type APIFootballLineup struct {
	TeamID    int
	TeamName  string
	Formation string
	StartXI   []ESPNPlayerBrief
}

func (a *SportsAdapter) FetchAPIFootballFixturesByDate(ctx context.Context, dateISO string, boundID ...int) ([]APIFootballFixture, error) {
	if _, err := EvaluateSealedProviderIngress("sports.structured.fixtures", a.baseURL, a.receiptSHA256); err != nil {
		return nil, err
	}
	return nil, ErrProviderManualGateRequired
}

func (a *SportsAdapter) FetchAPIFootballInjuriesByDate(ctx context.Context, dateISO string) ([]APIFootballInjury, error) {
	if _, err := EvaluateSealedProviderIngress("sports.structured.fixtures", a.baseURL, a.receiptSHA256); err != nil {
		return nil, err
	}
	return nil, ErrProviderManualGateRequired
}

func (a *SportsAdapter) FetchAPIFootballLineups(ctx context.Context, fixtureID int) ([]APIFootballLineup, error) {
	if _, err := EvaluateSealedProviderIngress("sports.structured.fixtures", a.baseURL, a.receiptSHA256); err != nil {
		return nil, err
	}
	return nil, ErrProviderManualGateRequired
}
