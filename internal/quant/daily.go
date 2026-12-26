package quant

import (
	"cmp"
	"math"
	"slices"
)

func DailyLegProbability(m MatchModel, l Leg) float64 {
	return legModelProb(m, l.Play, l.Opt)
}

type DailyMarket struct {
	HoldInstead func([]Leg, []string) bool `json:"-"`
	Exclude     func([]Leg, []string) bool `json:"-"`
	Exposure    map[int]float64            `json:"-"`
	ReviewOnly  map[string]bool            `json:"reviewOnly,omitempty"`
	M           int                        `json:"m"`
	Hcap        int                        `json:"hcap"`
	Model       MatchModel                 `json:"model"`
	Legs        []Leg                      `json:"legs"`
	Single      map[string]bool            `json:"single"`
	Pass        map[string]bool            `json:"pass"`
}

type DailyOutcome struct {
	Prize float64 `json:"prize"`
	Prob  float64 `json:"prob"`
}

type DailyPlan struct {
	GainShare     float64        `json:"gainShare"`
	FullLoss      float64        `json:"fullLoss"`
	PartialLoss   float64        `json:"partialLoss"`
	AvgGain       float64        `json:"avgGain,omitempty"`
	AvgLoss       float64        `json:"avgLoss,omitempty"`
	MedianGain    float64        `json:"medianGain,omitempty"`
	MedianLoss    float64        `json:"medianLoss,omitempty"`
	PeakGainShare float64        `json:"peakGainShare,omitempty"`
	Bounds        *OutcomeBounds `json:"bounds,omitempty"`
	Legs          []Leg          `json:"legs"`
	Passes        []string       `json:"passes"`
	Mult          int            `json:"mult"`
	NoteCount     int            `json:"noteCount"`
	Stake         float64        `json:"stake"`
	Hit           float64        `json:"hit"`
	Profit        float64        `json:"profit"`
	Flat          float64        `json:"flat"`
	Loss          float64        `json:"loss"`
	MaxLoss       float64        `json:"maxLoss"`
	EV            float64        `json:"ev"`
	MaxPrize      float64        `json:"maxPrize"`
	MinHitPrize   float64        `json:"minHitPrize"`
	Known         bool           `json:"known"`
	Outcomes      []DailyOutcome `json:"outcomes,omitempty"`
}

func dailyQuote(l Leg) bool {
	if !(l.SP > 1) || math.IsInf(l.SP, 0) || l.Quoted != nil && !*l.Quoted || l.Opt < 0 {
		return false
	}
	switch l.Play {
	case "spf":
		return l.Opt < len(SPFOpts)
	case "rq":
		return l.Opt < len(RQOpts) && l.Hcap != nil && *l.Hcap != 0
	case "ttg":
		return l.Opt < len(TTGOpts)
	case "crs":
		return l.Opt < len(CRSOpts)
	case "hafu":
		return l.Opt < len(HAFUOpts)
	}
	return false
}

func EvaluateDaily(legs []Leg, passes []string, mult int, models map[int]MatchModel) DailyPlan {
	MustVerifyCalibrationSeal()
	for i, l := range legs {
		if !dailyQuote(l) {
			return DailyPlan{}
		}
		if l.Play == "rq" {
			for _, q := range legs[:i] {
				if q.M == l.M && q.Play == l.Play && *q.Hcap != *l.Hcap {
					return DailyPlan{}
				}
			}
		}
	}
	info, odds := expandPlan(legs, passes, mult, models)
	if info.Count == 0 || info.Overflow || len(info.Passes) != len(passes) {
		return DailyPlan{}
	}
	p := DailyPlan{Legs: legs, Passes: info.Passes, Mult: mult, NoteCount: info.Count,
		Stake: info.Stake, MaxPrize: info.MaxPrize, MinHitPrize: info.MinHitPrize, MaxLoss: info.Stake}

	forced := 0
	for _, cases := range odds.ticket.games {
		if !slices.ContainsFunc(cases, func(c matchCase) bool { return len(c.hits) == 0 }) {
			forced++
		}
	}
	if forced >= odds.ticket.k && forced > 0 {
		p.MaxLoss = math.Max(0, math.Round((p.Stake-p.MinHitPrize)*100)/100)
	}
	if models == nil {
		return p
	}

	for _, l := range legs {
		m := models[l.M]
		if !dailyMarginalKnown(m, l) {
			return p
		}
	}
	if odds.unknownHit {
		p.Bounds = odds.bounds
		return p
	}
	var outcomes []DailyOutcome
	ok := odds.ticket.eachPayout(math.Inf(1), func(cents, prob float64) {
		prize := cents / 100
		for i, o := range outcomes {
			if o.Prize == prize {
				outcomes[i].Prob += prob
				return
			}
		}
		outcomes = append(outcomes, DailyOutcome{prize, prob})
	})
	if ok {
		p.setOutcomes(outcomes)
	}
	return p
}

func dailyMarginalKnown(m MatchModel, l Leg) bool {
	p := DailyLegProbability(m, l)
	if p != 0 {
		return p > 0 && p <= 1
	}
	for i := range len(CRSOpts) {
		if legModelProb(m, l.Play, i) > 0 {
			return true
		}
	}
	return false
}

func (p *DailyPlan) setOutcomes(outcomes []DailyOutcome) {
	p.measure(outcomes)
	if !p.Known {
		return
	}
	p.Outcomes = outcomes

	if p.Profit > 0 {
		var mass float64
		for _, o := range outcomes {
			if o.Prize <= p.Stake {
				continue
			}
			mass += o.Prob
			if mass >= p.Profit/2 {
				p.MedianGain = math.Round((o.Prize-p.Stake)*100) / 100
				break
			}
		}
		peak := outcomes[len(outcomes)-1]
		p.PeakGainShare = peak.Prob * (peak.Prize - p.Stake) / (p.Profit * p.AvgGain)
	}
	if p.Loss > 0 {
		var mass float64
		for _, o := range slices.Backward(outcomes) {
			if o.Prize >= p.Stake {
				continue
			}
			if o.Prize > 0 {
				p.PartialLoss += o.Prob
			}
			mass += o.Prob
			if p.MedianLoss == 0 && mass >= p.Loss/2 {
				p.MedianLoss = math.Round((p.Stake-o.Prize)*100) / 100
			}
		}
	}
}

func (p *DailyPlan) measure(outcomes []DailyOutcome) {
	sum := 0.
	for _, o := range outcomes {
		if !(o.Prob >= 0) {
			return
		}
		sum += o.Prob
	}
	if math.Abs(sum-1) > 1e-6 {
		return
	}
	slices.SortFunc(outcomes, func(a, b DailyOutcome) int { return cmp.Compare(a.Prize, b.Prize) })
	p.Known = true

	for i, o := range outcomes {
		prob := o.Prob / sum
		outcomes[i].Prob = prob
		if o.Prize > 0 {
			p.Hit += prob
		} else {
			p.FullLoss += prob
		}
		switch {
		case o.Prize > p.Stake:
			p.Profit += prob
			p.AvgGain += prob * (o.Prize - p.Stake)
			p.GainShare += prob * (o.Prize - p.Stake) / o.Prize
		case o.Prize == p.Stake:
			p.Flat += prob
		default:
			p.Loss += prob
			p.AvgLoss += prob * (p.Stake - o.Prize)
		}
		p.EV += prob * (o.Prize - p.Stake)
	}
	if p.Profit > 0 {
		p.AvgGain /= p.Profit
	}
	if p.Loss > 0 {
		p.AvgLoss /= p.Loss
	}
}

func (l RiskLimit) Configured() bool { return l.MaxFullLoss != nil || l.MaxLossRate != nil }
func (l RiskLimit) Valid() bool {
	valid := func(x *float64) bool { return x == nil || (*x >= 0 && *x <= 1) }
	return valid(l.MaxFullLoss) && valid(l.MaxLossRate)
}
func (l RiskLimit) AllowsLoss(full, loss float64) bool {
	return l.Valid() && (l.MaxFullLoss == nil || full <= *l.MaxFullLoss) && (l.MaxLossRate == nil || loss <= *l.MaxLossRate)
}
func (l RiskLimit) Accepts(p *DailyPlan) bool { return p.Known && l.AllowsLoss(p.FullLoss, p.Loss) }

func (p *DailyPlan) DailyFit(tier int) bool {
	if !p.Known || p.Stake <= 0 || p.Profit <= 0 {
		return false
	}
	if tier == 0 {
		return p.Profit+p.Flat > p.Loss
	}
	lost := p.Loss * p.AvgLoss
	covered := p.Stake - lost
	if tier == 2 && covered <= lost {
		for _, o := range p.Outcomes {
			covered += o.Prob * min(p.MaxLoss, max(0, o.Prize-p.Stake))
		}
	}
	return covered > lost
}

func (p *DailyPlan) RiskKey(i int, held int) [10]float64 {
	gain, down := p.Profit*p.AvgGain/p.Stake, p.Loss*p.AvgLoss/p.Stake
	key := [10]float64{-p.Loss, -p.FullLoss, -down, -p.MaxLoss / p.Stake, p.Profit, p.GainShare, gain, p.Hit, -float64(held), -p.Stake}
	if i == 1 {
		key[0], key[5] = key[5], key[0]
	}
	if i == 2 {
		key[0], key[6] = key[6], key[0]
	}
	return key
}
