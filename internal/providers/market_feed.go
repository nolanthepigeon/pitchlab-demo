package providers

import (
	"context"
	"strings"
)

// FixtureScore represents an official settled or in-progress scoreboard row
// verified through a sealed fixture feed.
type FixtureScore struct {
	ID, HomeID, AwayID, Status  string
	League, Home, Away, Kickoff string
	FT                          [2]int
	HT                          *[2]int
	Finished                    bool
}

// SaleFact preserves the observed sale-state provenance for a fixture without
// allowing lower-precedence snapshots to overwrite a verified terminal state.
type SaleFact struct {
	Status     string `json:"status"`
	Source     string `json:"source"`
	Raw        string `json:"raw,omitempty"`
	Active     string `json:"active,omitempty"`
	Ended      string `json:"ended,omitempty"`
	UpdatedAt  int64  `json:"updatedAt,omitempty"`
	ObservedAt int64  `json:"observedAt"`
}

func saleRank(status string) int {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "finished", "settled", "ended":
		return 4
	case "live", "playing", "in_play":
		return 3
	case "selling", "open":
		return 2
	case "pending", "paused", "suspended":
		return 1
	default:
		return 0
	}
}

// ResolveSale deterministically reconciles an existing SaleFact with a new
// observation while preserving terminal provenance.
func ResolveSale(old, next SaleFact) SaleFact {
	if strings.TrimSpace(next.Status) == "" {
		return old
	}
	if strings.TrimSpace(old.Status) == "" {
		return next
	}
	if next.ObservedAt > 0 && old.ObservedAt > 0 && next.ObservedAt < old.ObservedAt {
		return old
	}
	if saleRank(old.Status) >= 4 && saleRank(next.Status) < 4 {
		return old
	}
	return next
}

// SameLeague checks canonicalized league label identity.
func SameLeague(a, b string) bool {
	na := strings.ToLower(strings.TrimSpace(a))
	nb := strings.ToLower(strings.TrimSpace(b))
	if na == "" || nb == "" {
		return true
	}
	return na == nb || strings.Contains(na, nb) || strings.Contains(nb, na)
}

func (a *SportsAdapter) FetchScores(ctx context.Context) ([]FixtureScore, error) {
	if _, err := EvaluateSealedProviderIngress("sports.official.scores", a.live500URL, a.receiptSHA256); err != nil {
		return nil, err
	}
	return nil, ErrProviderManualGateRequired
}

func (a *SportsAdapter) Fetch500PendingSchedule(ctx context.Context) ([]ExternalSPUpdate, error) {
	if _, err := EvaluateSealedProviderIngress("sports.secondary.schedule", a.live500URL, a.receiptSHA256); err != nil {
		return nil, err
	}
	return nil, ErrProviderManualGateRequired
}
