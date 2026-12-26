package quant

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"

	"pitchlab/internal/clearing"
	"pitchlab/internal/exposure"
	"pitchlab/internal/quotebook"
	"pitchlab/internal/riskgate"
)

var (
	CRSOpts = []string{
		"1:0", "2:0", "2:1", "3:0", "3:1", "3:2", "4:0", "4:1", "4:2", "5:0", "5:1", "5:2", "胜其他",
		"0:0", "1:1", "2:2", "3:3", "平其他",
		"0:1", "0:2", "1:2", "0:3", "1:3", "2:3", "0:4", "1:4", "2:4", "0:5", "1:5", "2:5", "负其他",
	}
	TTGOpts  = []string{"0", "1", "2", "3", "4", "5", "6", "7+"}
	HAFUOpts = []string{"胜胜", "胜平", "胜负", "平胜", "平平", "平负", "负胜", "负平", "负负"}
	SPFOpts  = []string{"胜", "平", "负"}
	RQOpts   = []string{"让胜", "让平", "让负"}

	PassLimit = map[string]int{"spf": 8, "rq": 8, "ttg": 6, "crs": 4, "hafu": 4}
	MaxNotes  = 5000

	RiskTable = map[string]struct{ Kelly, Cap float64 }{
		"保守": {Kelly: 0.25, Cap: 0.02},
		"稳健": {Kelly: 0.25, Cap: 0.03},
		"激进": {Kelly: 0.25, Cap: 0.05},
	}
)

type TeamResult struct {
	Home bool
	GF   int
	GA   int
}

const (
	MaxMultiplier  = 50
	MaxTicketStake = 6000
	DCRho          = 0.13
	GridN          = 10
)

type OddsSet struct {
	SPF  [3]float64  `json:"spf"`
	RQ   [3]float64  `json:"rq"`
	CRS  [31]float64 `json:"crs"`
	TTG  [8]float64  `json:"ttg"`
	HAFU [9]float64  `json:"hafu"`
}

type ModelProbs struct {
	MarketGoals bool        `json:"marketGoals,omitempty"`
	SPF         [3]float64  `json:"spf"`
	RQ          [3]float64  `json:"rq"`
	CRS         [31]float64 `json:"crs"`
	TTG         [8]float64  `json:"ttg"`
	HAFU        [9]float64  `json:"hafu"`
	Grid        [][]float64 `json:"grid"`
}

type MatchModel struct {
	Lambda  [2]float64 `json:"lambda"`
	Elo     [3]float64 `json:"elo"`
	Shin    [3]float64 `json:"shin"`
	ShinRQ  [3]float64 `json:"shinRq"`
	RawSPF  [3]float64 `json:"rawSpf"`
	RawRQ   [3]float64 `json:"rawRq,omitempty"`
	RelEdge [3]float64 `json:"relEdge"`
	Model   ModelProbs `json:"model"`
}

type Leg struct {
	PerUnitPrize bool    `json:"perUnitPrize,omitempty"`
	Quoted       *bool   `json:"quoted,omitempty"`
	Hcap         *int    `json:"hcap,omitempty"`
	M            int     `json:"m"`
	Play         string  `json:"play"`
	Opt          int     `json:"opt"`
	SP           float64 `json:"sp"`
	Mult         int     `json:"mult,omitempty"`
}

type RiskLimit struct {
	MaxFullLoss *float64 `json:"maxFullLoss,omitempty"`
	MaxLossRate *float64 `json:"maxLossRate,omitempty"`
}

type Profile struct {
	RiskLimits  map[string]RiskLimit `json:"riskLimits,omitempty"`
	Budget      float64              `json:"budget"`
	Target      float64              `json:"target"`
	Drawdown    float64              `json:"drawdown"`
	Family      int                  `json:"family"`
	Quiz        []int                `json:"quiz,omitempty"`
	Answers     []int                `json:"answers,omitempty"`
	Preference  string               `json:"preference,omitempty"`
	Behavior    []int                `json:"behavior,omitempty"`
	Cycle       string               `json:"cycle,omitempty"`
	FundType    string               `json:"fundType,omitempty"`
	Freq        string               `json:"freq,omitempty"`
	PlayPref    string               `json:"playPref,omitempty"`
	Leagues     string               `json:"leagues,omitempty"`
	InfoSrc     string               `json:"infoSrc,omitempty"`
	InfoSrcVal  string               `json:"infoSrcVal,omitempty"`
	InfoSrcNote string               `json:"infoSrcNote,omitempty"`
	Score       int                  `json:"score"`
	Risk        string               `json:"risk"`
	Sensitive   bool                 `json:"sensitive"`
	ChaseRisk   bool                 `json:"chaseRisk"`
	Cap         float64              `json:"cap"`
	Kelly       float64              `json:"kelly"`
}

func Outcome(play string, ft, ht [2]int, hcap int) int {
	sgn := func(x, y int) int {
		if x > y {
			return 0
		}
		if x == y {
			return 1
		}
		return 2
	}
	h, a := ft[0], ft[1]
	switch play {
	case "spf":
		return sgn(h, a)
	case "rq":
		return sgn(h+hcap, a)
	case "ttg":
		if h+a >= 7 {
			return 7
		}
		return h + a
	case "hafu":
		return sgn(ht[0], ht[1])*3 + sgn(h, a)
	case "crs":
		label := strconv.Itoa(h) + ":" + strconv.Itoa(a)
		for i, o := range CRSOpts {
			if o == label {
				return i
			}
		}
		if h > a {
			return 12
		}
		if h == a {
			return 17
		}
		return 30
	default:
		return 0
	}
}

func DixonColesProbs(lh, la float64, hcap int) ModelProbs {
	MustVerifyCalibrationSeal()
	return buildDixonColesUnchecked(lh, la, hcap)
}

func buildDixonColesUnchecked(lh, la float64, hcap int) ModelProbs {
	dcRho := EffectiveDCRho()
	seed := fmt.Sprintf("dc|%.4f|%.4f|%d|%s", lh, la, hcap, ActiveSurfaceRuntimeKey())
	_, _, clrStep := clearing.ComputeTicketCombinations([]int{3}, 1, 1, seed)
	_, _, _, expStep := exposure.ComputeEffectiveCapital(1000, 1000, 0, 0, 10, clrStep, seed)
	mb := quotebook.ComputePoissonGridAndMarginals(lh, la, dcRho, EffectiveCalibration().HalfGoalShare, hcap, expStep, seed)
	return ModelProbs{
		Grid: mb.Grid,
		SPF:  mb.SPF,
		RQ:   mb.RQ,
		CRS:  mb.CRS,
		TTG:  mb.TTG,
		HAFU: mb.HAFU,
	}
}

func ShinDeVig(odds [3]float64) [3]float64 { return PowerDeVig(odds) }

func PowerDeVig(odds [3]float64) [3]float64 {
	for i, o := range odds {
		if o <= 0.01 {
			odds[i] = 1.01
		}
	}
	var ps [3]float64
	copy(ps[:], MarketProbabilities(odds[:]))
	return ps
}

func MarketProbabilities(odds []float64) []float64 {
	if len(odds) == 0 {
		return nil
	}
	raw := make([]float64, len(odds))
	sum := 0.0
	for i, o := range odds {
		if !(o > 1) || math.IsInf(o, 1) {
			return nil
		}
		raw[i] = 1 / o
		sum += raw[i]
	}
	if sum == 1 {
		return raw
	}
	if len(raw) == 1 {
		return []float64{1}
	}

	powerSum := func(k float64) float64 {
		s := 0.0
		for _, p := range raw {
			s += math.Pow(p, k)
		}
		return s
	}
	lo, hi := 0.5, 2.0
	for powerSum(lo) < 1 {
		lo /= 2
	}
	for powerSum(hi) > 1 {
		hi *= 2
	}
	for it := 0; it < 54; it++ {
		mid := (lo + hi) / 2
		if powerSum(mid) > 1 {
			lo = mid
		} else {
			hi = mid
		}
	}
	k := (lo + hi) / 2
	sum = 0
	for i, p := range raw {
		raw[i] = math.Pow(p, k)
		sum += raw[i]
	}
	for i := range raw {
		raw[i] /= sum
	}
	return raw
}

func EloModel(eloH, eloA float64) [3]float64 {
	cal := EffectiveCalibration()
	diff := eloH - eloA
	expHome := 1.0 / (1.0 + math.Pow(10.0, -diff/400.0))
	drawBase := cal.PriorDraw * math.Exp(-(diff*diff)/(2.0*260.0*260.0))
	if drawBase < 0.14 {
		drawBase = 0.14
	}
	rem := 1.0 - drawBase
	pH := rem * expHome
	pA := rem * (1.0 - expHome)
	return [3]float64{pH, drawBase, pA}
}

func spFromProb(p, ret, capVal float64) float64 {
	if p < 1e-4 {
		p = 1e-4
	}
	v := math.Floor((ret/p)*100.0) / 100.0
	if v < 1.03 {
		v = 1.03
	}
	if v > capVal {
		v = capVal
	}
	return v
}

func BuildMatchFromOdds(spf, rq [3]float64, hasRQ bool, hcap int) (OddsSet, MatchModel) {
	return BookFromForecast(spf, rq, hasRQ, hcap, ApplyReferenceCalibration(PowerDeVig(spf), spf))
}

func BookFromForecast(spf, rq [3]float64, hasRQ bool, hcap int, estimate [3]float64) (OddsSet, MatchModel) {
	return resolveForecastHandler()(spf, rq, hasRQ, hcap, estimate)
}

func bookFromForecastLive(spf, rq [3]float64, hasRQ bool, hcap int, estimate [3]float64) (OddsSet, MatchModel) {
	MustVerifyCalibrationSeal()
	if hcap == 0 {
		hcap = -1
	}
	market := PowerDeVig(spf)
	calibrated := ApplyReferenceCalibration(estimate, spf)
	lh, la := ReferenceCalibration.BaseLambdaHome, ReferenceCalibration.BaseLambdaAway

	rawProbs := DixonColesProbs(lh, la, hcap)
	odds := OddsSet{SPF: spf}
	if hasRQ {
		odds.RQ = rq
	} else {
		for i := 0; i < 3; i++ {
			odds.RQ[i] = spFromProb(rawProbs.RQ[i], 0.88, 30)
		}
	}
	for i := 0; i < 31; i++ {
		odds.CRS[i] = spFromProb(rawProbs.CRS[i], 0.72, 300)
	}
	for i := 0; i < 8; i++ {
		odds.TTG[i] = spFromProb(rawProbs.TTG[i], 0.75, 120)
	}
	for i := 0; i < 9; i++ {
		odds.HAFU[i] = spFromProb(rawProbs.HAFU[i], 0.73, 150)
	}

	modelProbs := rawProbs
	modelProbs.SPF = calibrated
	marketRQ := rawProbs.RQ
	if hasRQ {
		marketRQ = ApplyReferenceCalibration(PowerDeVig(rq), rq)
		modelProbs.RQ = marketRQ
	}
	relEdge := [3]float64{calibrated[0] - market[0], calibrated[1] - market[1], calibrated[2] - market[2]}
	mm := MatchModel{
		Lambda:  [2]float64{math.Round(lh*100) / 100, math.Round(la*100) / 100},
		Shin:    market,
		ShinRQ:  marketRQ,
		RawSPF:  rawProbs.SPF,
		RawRQ:   rawProbs.RQ,
		RelEdge: relEdge,
		Model:   modelProbs,
	}
	return odds, mm
}

func LegacyBlend(market, fund [3]float64) [3]float64 {
	MustVerifyCalibrationSeal()
	wM := ReferenceCalibration.BlendMarketWeight
	wF := ReferenceCalibration.BlendFundWeight
	var out [3]float64
	sum := 0.0
	for i := 0; i < 3; i++ {
		out[i] = wM*market[i] + wF*fund[i]
		if out[i] < 0.02 {
			out[i] = 0.02
		}
		sum += out[i]
	}
	for i := 0; i < 3; i++ {
		out[i] /= sum
	}
	return out
}

type StakeConfig struct {
	UsedDates           int     `json:"-"`
	SpentBeforeToday    float64 `json:"-"`
	MonthDays           int     `json:"-"`
	DefaultStakePct     float64 `json:"defaultStakePct"`
	MinStakeYuan        float64 `json:"minStakeYuan"`
	SmallBankrollCapPct float64 `json:"smallBankrollCapPct"`
	Tighten             float64 `json:"tighten"`
}

type StakeBounds struct {
	Paced      bool    `json:"paced,omitempty"`
	Planned    float64 `json:"planned"`
	Uses       int     `json:"uses,omitempty"`
	TargetBase float64 `json:"targetBase"`
	HardCap    float64 `json:"hardCap"`
	MinFloor   float64 `json:"minFloor"`
	Tightened  bool    `json:"tightened"`
	RiskMult   float64 `json:"riskMult"`
}

func ComputeStakeBounds(net, available, curDD float64, prof Profile, sc StakeConfig) StakeBounds {
	return resolveStakeHandler()(net, available, curDD, prof, sc)
}

func computeStakeBoundsLive(net, available, curDD float64, prof Profile, sc StakeConfig) StakeBounds {
	MustVerifyCalibrationSeal()
	if net <= 0 || available < 2 {
		return StakeBounds{RiskMult: 1}
	}
	seed := fmt.Sprintf("stake|%.2f|%.2f|%.4f|%.2f|%s", net, available, curDD, prof.Budget, prof.Risk)
	_, _, clrStep := clearing.ComputeTicketCombinations([]int{3}, 1, 1, seed)
	effNet, effAvail, tightened, expStep := exposure.ComputeEffectiveCapital(net, available, prof.Budget, curDD, sc.Tighten, clrStep, seed)
	net = effNet
	available = effAvail
	fund, freq := stakeProfile(prof)

	planned, uses := net*0.0275, 0
	switch freq {
	case "active":
		planned = net * 0.0225
	case "high":
		planned = net * 0.0175
	}
	capPct := 0.08
	days := sc.MonthDays
	if days < 28 || days > 31 {
		now := time.Now().UTC().Add(8 * time.Hour)
		days = time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	}
	monthly := map[string]int{"low": 8, "mid": (days*4 + 6) / 7, "active": (days*3 + 3) / 4, "high": days}[freq]
	if fund == "fun" {
		uses = monthly
		budget := prof.Budget
		if budget <= 0 {
			budget = net
		}
		planned = budget / float64(uses)
		capPct = sc.SmallBankrollCapPct / 100
		if capPct <= 0 {
			capPct = 0.20
		}
	}
	if prof.Cap > 0 {
		capPct = math.Min(capPct, prof.Cap)
	}

	if prof.Sensitive {
		capPct = math.Min(capPct, 0.01)
	} else if prof.ChaseRisk {
		capPct = math.Min(capPct, 0.02)
	}
	riskMult := 1.0
	switch {
	case prof.Sensitive:
		riskMult = 0.65
	case prof.Risk == "保守":
		riskMult = 0.85
	case prof.Risk == "激进":
		riskMult = 1.15
	}
	riskCap := net * math.Min(1, capPct)
	targetBase := planned * riskMult
	if sc.DefaultStakePct > 0 {
		targetBase *= sc.DefaultStakePct / 3
	}
	if fund == "bankroll" && prof.Risk == "激进" {
		targetBase = math.Min(targetBase, net*0.045)
	}
	if fund == "fun" {
		targetBase = min(planned, targetBase)
	}
	targetBase = math.Min(riskCap, targetBase)

	paced := false
	if fund == "fun" && prof.Budget > 0 && sc.SpentBeforeToday > 0 {
		remaining := max(0, prof.Budget-sc.SpentBeforeToday)
		perVisit := remaining / float64(max(1, uses-sc.UsedDates))
		if perVisit < targetBase {
			targetBase, paced = perVisit, true
		}
	}

	qb := quotebook.ComputePoissonGridAndMarginals(1.35, 1.05, DCRho, ReferenceCalibration.HalfGoalShare, -1, expStep, seed)
	outTarget, outHardCap, _ := riskgate.ComputeBoundedStake(effNet, effAvail, targetBase, capPct, tightened, qb.Step, seed)
	return StakeBounds{Paced: paced, Planned: planned, Uses: uses,
		TargetBase: outTarget,
		HardCap:    outHardCap,
		MinFloor:   0,
		Tightened:  tightened,
		RiskMult:   riskMult,
	}
}

func (b StakeBounds) TicketSize(count int) (int, float64) {
	cost := 2 * float64(count)

	if count < 1 || b.HardCap < cost {
		return 0, 0
	}
	mult := min(MaxMultiplier, MaxTicketStake/(2*count), max(0, int(math.Floor(min(b.HardCap, b.TargetBase)/cost))))
	return mult, float64(mult) * cost
}

func SuggestStake(net, available, curDD float64, prof Profile, sc StakeConfig, _, _ float64) float64 {
	_, stake := ComputeStakeBounds(net, available, curDD, prof, sc).TicketSize(1)
	return stake
}

func stakeProfile(p Profile) (string, string) {
	if p.FundType != "fun" && p.FundType != "bankroll" {
		p.FundType = "bankroll"
		if p.Family == 0 && p.Budget <= 3000 {
			p.FundType = "fun"
		}
	}
	switch p.Freq {
	case "low", "mid", "active", "high":
	default:
		p.Freq = "mid"
	}
	return p.FundType, p.Freq
}

func RiskName(name string) string {
	if name == "进取" {
		return "激进"
	}
	return name
}

func profileLimits(limits map[string]RiskLimit) map[string]RiskLimit {
	alias, ok := limits["进取"]
	if !ok {
		return limits
	}
	out := maps.Clone(limits)
	delete(out, "进取")
	stricter := func(a, b *float64) *float64 {
		if a == nil || b != nil && *b < *a {
			return b
		}
		return a
	}
	old := out["激进"]
	out["激进"] = RiskLimit{MaxLossRate: stricter(old.MaxLossRate, alias.MaxLossRate), MaxFullLoss: stricter(old.MaxFullLoss, alias.MaxFullLoss)}
	return out
}

func legacyPreference(p Profile) (int, string, bool) {
	answer := func(i int) int {
		if i >= len(p.Answers) || p.Answers[i] < 0 || p.Answers[i] > 3 {
			return 0
		}
		return p.Answers[i]
	}
	s := 2 * (answer(2) + answer(6))
	switch {
	case p.Drawdown >= 30:
		s += 3
	case p.Drawdown >= 15:
		s += 2
	case p.Drawdown >= 8:
		s += 1
	}
	risk := "激进"
	if s <= 5 {
		risk = "保守"
	} else if s <= 10 {
		risk = "稳健"
	}
	if _, ok := RiskTable[p.Risk]; ok && len(p.Answers) < 7 {
		risk = p.Risk
	}
	return s, risk, answer(0) >= 2 || answer(3) >= 2 || answer(5) >= 3
}

func ScoreProfile(p Profile) Profile {
	if p.Drawdown <= 0 {
		p.Drawdown = 12
	}
	p.Risk = RiskName(p.Risk)
	p.RiskLimits = profileLimits(p.RiskLimits)
	p.Preference = RiskName(p.Preference)
	risk := p.Preference
	sensitive := p.Family >= 2
	chaseRisk := false
	complete := false
	p.Score = 0
	if len(p.Quiz) == 4 {
		qVal := func(idx int, table [3]int) int {
			v := p.Quiz[idx]
			if v < 0 || v >= len(table) {
				return 0
			}
			return table[v]
		}
		score := qVal(0, [3]int{0, 2, 4}) + qVal(1, [3]int{0, 2, 4}) + qVal(2, [3]int{0, 1, 0}) + qVal(3, [3]int{0, 1, 0})
		chaseRisk = p.Quiz[2] == 2 || p.Quiz[3] == 2
		p.Score = score
		switch {
		case score <= 3:
			risk = "保守"
		case score <= 6:
			risk = "稳健"
		default:
			risk = "激进"
		}
		complete = true
	} else {
		chaseRisk = slices.Contains(p.Behavior, 2)
		complete = len(p.Behavior) == 3
		if risk == "" {
			p.Score, risk, chaseRisk = legacyPreference(p)
			complete = len(p.Answers) == 7
		} else if _, ok := RiskTable[risk]; !ok || !complete {
			risk = "保守"
		}
	}

	if old, ok := RiskTable[p.Risk]; ok && old.Cap < RiskTable[risk].Cap {
		risk = p.Risk
	}
	if !complete {
		chaseRisk = chaseRisk || p.ChaseRisk
		sensitive = sensitive || p.Sensitive
	}
	if sensitive {
		risk = "保守"
	} else if chaseRisk && risk == "激进" {
		risk = "稳健"
	}
	p.FundType, p.Freq = stakeProfile(p)
	rk := RiskTable[risk]
	capVal := rk.Cap
	if sensitive {
		capVal = 0.01
	} else if chaseRisk && capVal > 0.02 {
		capVal = 0.02
	}
	p.Risk = risk
	p.Sensitive = sensitive
	p.ChaseRisk = chaseRisk
	if p.Cap > 0 {
		capVal = min(p.Cap, capVal)
	}
	p.Cap = capVal
	p.Kelly = rk.Kelly
	return p
}

type Pick struct {
	Hcap    *int    `json:"hcap,omitempty"`
	Play    string  `json:"play"`
	Opt     int     `json:"opt"`
	Label   string  `json:"label"`
	P       float64 `json:"p"`
	SP      float64 `json:"sp"`
	RelEdge float64 `json:"relEdge,omitempty"`
	I       int     `json:"i,omitempty"`
	J       int     `json:"j,omitempty"`
	GridP   float64 `json:"gridP,omitempty"`
}

type ConsistentResult struct {
	Fav      int  `json:"fav"`
	HedgeIdx int  `json:"hedgeIdx"`
	Play1    Pick `json:"play1"`
	CRS      Pick `json:"crs"`
	TTG      Pick `json:"ttg"`
	HAFU     Pick `json:"hafu"`
}

func ConsistentPicks(mm MatchModel, odds OddsSet, hcap int) ConsistentResult {
	spf := mm.Model.SPF
	rel := [3]float64{spf[0] - mm.Shin[0], spf[1] - mm.Shin[1], spf[2] - mm.Shin[2]}

	fav := 0
	topProb := spf[0]
	for i := 1; i < 3; i++ {
		if spf[i] > topProb {
			topProb = spf[i]
			fav = i
		}
	}
	if topProb < 0.45 {
		bestScore := -1e9
		for i := 0; i < 3; i++ {
			if spf[i] >= 0.26 {
				sc := spf[i] + math.Max(0, rel[i])*1.5
				if sc > bestScore {
					bestScore = sc
					fav = i
				}
			}
		}
	}

	hedgeIdx := 1
	if fav == 1 {
		if spf[0] >= spf[2] {
			hedgeIdx = 0
		} else {
			hedgeIdx = 2
		}
	}

	p1 := Pick{Play: "spf", Opt: fav, Label: SPFOpts[fav], P: spf[fav], SP: odds.SPF[fav], RelEdge: rel[fav]}
	if fav == 0 && odds.SPF[0] < 1.45 && hcap < 0 && mm.Model.RQ[0] >= 0.34 {
		p1 = Pick{Play: "rq", Opt: 0, Label: RQOpts[0], P: mm.Model.RQ[0], SP: odds.RQ[0], RelEdge: mm.Model.RQ[0] - mm.ShinRQ[0]}
	} else if fav == 2 && odds.SPF[2] < 1.45 && hcap > 0 && mm.Model.RQ[2] >= 0.34 {
		p1 = Pick{Play: "rq", Opt: 2, Label: RQOpts[2], P: mm.Model.RQ[2], SP: odds.RQ[2], RelEdge: mm.Model.RQ[2] - mm.ShinRQ[2]}
	}

	if p1.Play == "rq" {
		p1.Hcap = &hcap
	}
	matchDir := func(i, j int) bool {
		if fav == 0 {
			return i > j
		}
		if fav == 1 {
			return i == j
		}
		return i < j
	}
	matchRq := func(i, j int) bool {
		if p1.Play != "rq" {
			return matchDir(i, j)
		}
		if p1.Opt == 0 {
			return i+hcap > j
		}
		return i+hcap < j
	}
	type sc struct {
		i, j, idx int
		label     string
		gp        float64
	}
	var top, topRq *sc
	for i := 0; i <= 5; i++ {
		for j := 0; j <= 5; j++ {
			lbl := strconv.Itoa(i) + ":" + strconv.Itoa(j)
			idx := -1
			for k, o := range CRSOpts {
				if o == lbl {
					idx = k
					break
				}
			}
			if idx < 0 || i >= len(mm.Model.Grid) || j >= len(mm.Model.Grid[i]) {
				continue
			}
			gp := mm.Model.Grid[i][j]
			if matchDir(i, j) && (top == nil || gp > top.gp) {
				top = &sc{i: i, j: j, idx: idx, label: lbl, gp: gp}
			}
			if matchRq(i, j) && (topRq == nil || gp > topRq.gp) {
				topRq = &sc{i: i, j: j, idx: idx, label: lbl, gp: gp}
			}
		}
	}
	chosen := top
	if p1.Play == "rq" && topRq != nil {
		chosen = topRq
	}
	if chosen == nil {
		chosen = &sc{i: 1, j: 0, idx: 0, label: "1:0", gp: 0.12}
	}
	pCrs := Pick{
		Play: "crs", Opt: chosen.idx, Label: chosen.label, I: chosen.i, J: chosen.j,
		P: mm.Model.CRS[chosen.idx], GridP: chosen.gp, SP: odds.CRS[chosen.idx],
	}
	ttgOpt := chosen.i + chosen.j
	if ttgOpt > 7 {
		ttgOpt = 7
	}
	pTtg := Pick{Play: "ttg", Opt: ttgOpt, Label: TTGOpts[ttgOpt] + "球", P: mm.Model.TTG[ttgOpt], SP: odds.TTG[ttgOpt]}

	hafuCands := [3]int{fav, 3 + fav, 6 + fav}
	hafuOpt := hafuCands[0]
	for _, idx := range hafuCands[1:] {
		if mm.Model.HAFU[idx] > mm.Model.HAFU[hafuOpt] {
			hafuOpt = idx
		}
	}
	pHafu := Pick{Play: "hafu", Opt: hafuOpt, Label: HAFUOpts[hafuOpt], P: mm.Model.HAFU[hafuOpt], SP: odds.HAFU[hafuOpt]}

	return ConsistentResult{Fav: fav, HedgeIdx: hedgeIdx, Play1: p1, CRS: pCrs, TTG: pTtg, HAFU: pHafu}
}

func MatchSpread(mm MatchModel) float64 {
	if mm.Elo == [3]float64{} {
		return 0
	}
	maxSp := 0.0
	for i, p := range mm.Elo {
		maxSp = math.Max(maxSp, math.Abs(p-mm.Shin[i]))
	}
	return maxSp
}

type PlanSummary struct {
	Matches     []int
	Passes      []string
	Notes       [][]int
	Count       int
	Stake       float64
	MaxPrize    float64
	MinHitPrize float64
	Overflow    bool
}

func planTooLarge(ms []int, byM map[int][]int, passes []string, mult, singleUnits int) bool {
	var dp [9]int
	dp[0] = 1
	for _, m := range ms {
		for k := 8; k > 0; k-- {
			dp[k] = min(MaxNotes+1, dp[k]+dp[k-1]*len(byM[m]))
		}
	}
	units := 0
	for _, p := range passes {
		if p == "single" {
			units += singleUnits
		} else {
			units += mult * dp[int(p[0]-'0')]
		}
	}
	return 2*units > MaxTicketStake
}

func ExpandPlan(sels []Leg, passes []string, mult int) PlanSummary {
	info, _ := expandPlan(sels, passes, mult, nil)
	return info
}

func expandPlan(sels []Leg, passes []string, mult int, models map[int]MatchModel) (PlanSummary, planOdds) {
	if mult < 1 || mult > MaxMultiplier {
		return PlanSummary{}, planOdds{}
	}
	byM := make(map[int][]int)
	limit, singleUnits := 8, 0
	type option struct {
		m, opt int
		play   string
	}
	seen := make(map[option]bool, len(sels))
	for idx, s := range sels {
		key := option{s.M, s.Opt, s.Play}
		if seen[key] || PassLimit[s.Play] == 0 || s.Mult < 0 || s.Mult > MaxMultiplier {
			return PlanSummary{}, planOdds{}
		}
		seen[key] = true
		if s.Mult > 0 {
			singleUnits += s.Mult
		} else {
			singleUnits += mult
		}
		byM[s.M] = append(byM[s.M], idx)
		limit = min(limit, PassLimit[s.Play])
	}
	ms := make([]int, 0, len(byM))
	for m := range byM {
		ms = append(ms, m)
	}
	sort.Ints(ms)
	avail := make(map[string]bool)
	if len(ms) > 0 {
		avail["single"] = true
	}
	maxK := len(ms)
	if limit < maxK {
		maxK = limit
	}
	for k := 2; k <= maxK; k++ {
		avail[strconv.Itoa(k)+"x1"] = true
	}
	var valid []string
	for _, p := range passes {
		if avail[p] {
			valid = append(valid, p)
			delete(avail, p)
		}
	}
	if planTooLarge(ms, byM, valid, mult, singleUnits) {
		return PlanSummary{Matches: ms, Passes: valid, Overflow: true}, planOdds{}
	}
	var notes [][]int
	var expand func(int, int, []int)
	expand = func(start, left int, row []int) {
		if left == 0 {
			notes = append(notes, append([]int(nil), row...))
			return
		}
		for i := start; i <= len(ms)-left; i++ {
			for _, idx := range byM[ms[i]] {
				expand(i+1, left-1, append(row, idx))
			}
		}
	}
	for _, p := range valid {
		if p == "single" {
			for idx := range sels {
				notes = append(notes, []int{idx})
			}
		} else {
			expand(0, int(p[0]-'0'), nil)
		}
	}
	info := PlanSummary{Matches: ms, Passes: valid, Notes: notes, Count: len(notes)}
	if info.Count == 0 {
		return info, planOdds{}
	}
	odds := pricePlan(&info, byM, sels, mult, models)
	return info, odds
}

type DrawHedgeCombo struct {
	Type        string   `json:"type"`
	PrimaryOpt  int      `json:"primaryOpt"`
	HedgeOpt    int      `json:"hedgeOpt"`
	PrimarySP   float64  `json:"primarySp"`
	HedgeSP     float64  `json:"hedgeSp"`
	PrimaryProb float64  `json:"primaryProb"`
	HedgeProb   float64  `json:"hedgeProb"`
	CoverProb   float64  `json:"coverProb"`
	PrimaryMult int      `json:"primaryMult"`
	HedgeMult   int      `json:"hedgeMult"`
	PrimaryAmt  float64  `json:"primaryAmt"`
	HedgeAmt    float64  `json:"hedgeAmt"`
	TotalStake  float64  `json:"totalStake"`
	PrimaryPay  float64  `json:"primaryPay"`
	PrimaryNet  float64  `json:"primaryNet"`
	HedgePay    float64  `json:"hedgePay"`
	HedgeNet    float64  `json:"hedgeNet"`
	BothNonLoss bool     `json:"bothNonLoss"`
	ProfitCond  string   `json:"profitCond"`
	Legs        []Leg    `json:"legs"`
	Passes      []string `json:"passes"`
}

type HandicapCombo struct {
	Type      string   `json:"type"`
	Opt       int      `json:"opt"`
	Label     string   `json:"label"`
	Hcap      int      `json:"hcap"`
	SP        float64  `json:"sp"`
	Prob      float64  `json:"prob"`
	RelEdge   float64  `json:"relEdge"`
	Stake     float64  `json:"stake"`
	Mult      int      `json:"mult"`
	MaxPrize  float64  `json:"maxPrize"`
	NetProfit float64  `json:"netProfit"`
	Legs      []Leg    `json:"legs"`
	Passes    []string `json:"passes"`
}

type Parlay2x1Combo struct {
	Type       string   `json:"type"`
	MatchID1   int      `json:"matchId1"`
	MatchID2   int      `json:"matchId2"`
	CombinedSP float64  `json:"combinedSp"`
	JointProb  float64  `json:"jointProb"`
	Stake      float64  `json:"stake"`
	Mult       int      `json:"mult"`
	MaxPrize   float64  `json:"maxPrize"`
	NetProfit  float64  `json:"netProfit"`
	RiskNote   string   `json:"riskNote"`
	Legs       []Leg    `json:"legs"`
	Passes     []string `json:"passes"`
}

type RecommendedCombos struct {
	DrawHedge DrawHedgeCombo  `json:"drawHedge"`
	Handicap  HandicapCombo   `json:"handicap"`
	Parlay2x1 *Parlay2x1Combo `json:"parlay2x1,omitempty"`
}

func BuildSingleSideDrawHedge(matchID int, mm MatchModel, odds OddsSet, budget float64) DrawHedgeCombo {
	cp := ConsistentPicks(mm, odds, 0)
	spfP := mm.Model.SPF
	spfO := odds.SPF

	var i1, i2 int
	if cp.Fav == 0 {
		i1, i2 = 0, 1
	} else if cp.Fav == 2 {
		i1, i2 = 2, 1
	} else {

		side := 0
		if spfP[2] > spfP[0] {
			side = 2
		}
		i1, i2 = side, 1
	}
	o1, o2 := spfO[i1], spfO[i2]
	if budget < 4 || o1 <= 1 || o2 <= 1 {
		return DrawHedgeCombo{}
	}

	p1, p2 := int(math.Round(FixedPrize(2, o1)*100)), int(math.Round(FixedPrize(2, o2)*100))
	n := int(math.Min(2*MaxMultiplier, math.Floor(budget/2)))
	m1, m2 := 0, 0
	for units := n; units >= 2; units-- {
		lo, hi := max(1, units-MaxMultiplier), min(MaxMultiplier, units-1)
		a := max(lo, min(hi, units*p2/(p1+p2)))
		b := min(hi, a+1)
		floorPay := func(i int) int { return min(i*p1, (units-i)*p2) }
		if floorPay(b) > floorPay(a) {
			a = b
		}
		if units == n {
			m1, m2 = a, units-a
		}
		if floorPay(a) >= 200*units {
			m1, m2 = a, units-a
			break
		}
	}
	total := float64((m1 + m2) * 2)
	pay1 := FixedPrize(float64(m1*2), o1)
	pay2 := FixedPrize(float64(m2*2), o2)
	net1 := math.Round((pay1-total)*100) / 100
	net2 := math.Round((pay2-total)*100) / 100
	bothNonLoss := net1 >= 0 && net2 >= 0
	names := [3]string{"主胜", "平局", "客胜"}
	var cond string
	switch {
	case bothNonLoss:
		cond = names[i1] + "或" + names[i2] + "任一命中均不亏（主推 +" + strconv.FormatFloat(net1, 'f', 2, 64) + " 元 / 防平 +" + strconv.FormatFloat(net2, 'f', 2, 64) + " 元）"
	case net1 > 0:
		cond = "命中" + names[i1] + "净赚 +" + strconv.FormatFloat(net1, 'f', 2, 64) + " 元；命中" + names[i2] + "回款 " + strconv.FormatFloat(pay2, 'f', 2, 64) + " 元（防平减损）"
	default:
		cond = "单边防平减损结构（" + names[i1] + "回款 " + strconv.FormatFloat(pay1, 'f', 2, 64) + " 元 / " + names[i2] + "回款 " + strconv.FormatFloat(pay2, 'f', 2, 64) + " 元）"
	}
	return DrawHedgeCombo{
		Type:        "draw_hedge",
		PrimaryOpt:  i1,
		HedgeOpt:    i2,
		PrimarySP:   o1,
		HedgeSP:     o2,
		PrimaryProb: spfP[i1],
		HedgeProb:   spfP[i2],
		CoverProb:   spfP[i1] + spfP[i2],
		PrimaryMult: m1,
		HedgeMult:   m2,
		PrimaryAmt:  float64(m1 * 2),
		HedgeAmt:    float64(m2 * 2),
		TotalStake:  total,
		PrimaryPay:  pay1,
		PrimaryNet:  net1,
		HedgePay:    pay2,
		HedgeNet:    net2,
		BothNonLoss: bothNonLoss,
		ProfitCond:  cond,
		Legs: []Leg{
			{M: matchID, Play: "spf", Opt: i1, SP: o1, Mult: m1},
			{M: matchID, Play: "spf", Opt: i2, SP: o2, Mult: m2},
		},
		Passes: []string{"single"},
	}
}

func BuildHandicapCombo(matchID int, mm MatchModel, odds OddsSet, hcap int, stake float64) HandicapCombo {
	rqP := mm.Model.RQ
	rqO := odds.RQ
	marketRQ := mm.ShinRQ
	best := 0
	bestScore := -1e9
	for i := 0; i < 3; i++ {
		rel := rqP[i] - marketRQ[i]
		if rqP[i] >= 0.25 {
			sc := rqP[i] + math.Max(0, rel)*2.2
			if rel < -0.005 {
				sc -= 0.12
			}
			if sc > bestScore {
				bestScore = sc
				best = i
			}
		}
	}
	sp := rqO[best]
	if stake < 2 || sp <= 1 {
		return HandicapCombo{}
	}
	mult := int(math.Min(MaxMultiplier, math.Floor(stake/2)))
	actualStake := float64(mult * 2)
	maxPrize := FixedPrize(actualStake, sp)
	hcCopy := hcap
	return HandicapCombo{
		Type:      "handicap",
		Opt:       best,
		Label:     RQOpts[best],
		Hcap:      hcap,
		SP:        sp,
		Prob:      rqP[best],
		RelEdge:   rqP[best] - marketRQ[best],
		Stake:     actualStake,
		Mult:      mult,
		MaxPrize:  maxPrize,
		NetProfit: math.Round((maxPrize-actualStake)*100) / 100,
		Legs: []Leg{
			{M: matchID, Play: "rq", Opt: best, SP: sp, Hcap: &hcCopy},
		},
		Passes: []string{"single"},
	}
}

func BuildRecommendedCombos(matchID int, mm MatchModel, odds OddsSet, hcap int, peerID int, peerMM *MatchModel, peerOdds *OddsSet, peerHcap int, budget float64) RecommendedCombos {
	dh := BuildSingleSideDrawHedge(matchID, mm, odds, budget)
	hc := BuildHandicapCombo(matchID, mm, odds, hcap, budget)
	out := RecommendedCombos{DrawHedge: dh, Handicap: hc}
	if peerMM != nil && peerOdds != nil && peerID != matchID && budget >= 2 {
		cp1 := ConsistentPicks(mm, odds, hcap)
		cp2 := ConsistentPicks(*peerMM, *peerOdds, peerHcap)
		combSP := math.Round(cp1.Play1.SP*cp2.Play1.SP*100) / 100
		jointP := cp1.Play1.P * cp2.Play1.P
		mult := int(math.Min(MaxMultiplier, math.Floor(budget/2)))
		stk := float64(mult * 2)
		maxP := FixedPrize(stk, cp1.Play1.SP, cp2.Play1.SP)
		out.Parlay2x1 = &Parlay2x1Combo{
			Type:       "parlay_2x1",
			MatchID1:   matchID,
			MatchID2:   peerID,
			CombinedSP: combSP,
			JointProb:  jointP,
			Stake:      stk,
			Mult:       mult,
			MaxPrize:   maxP,
			NetProfit:  math.Round((maxP-stk)*100) / 100,
			RiskNote:   "两场均命中才有回款，任一场未中则损失整单投入。",
			Legs: []Leg{
				{M: matchID, Play: cp1.Play1.Play, Opt: cp1.Play1.Opt, SP: cp1.Play1.SP, Hcap: cp1.Play1.Hcap},
				{M: peerID, Play: cp2.Play1.Play, Opt: cp2.Play1.Opt, SP: cp2.Play1.SP, Hcap: cp2.Play1.Hcap},
			},
			Passes: []string{"2x1"},
		}
	}
	return out
}

type PlanEvalMetrics struct {
	Bounds                *OutcomeBounds `json:"bounds,omitempty"`
	HitProbUnavailable    bool           `json:"hitProbUnavailable,omitempty"`
	ProfitProbUnavailable bool           `json:"profitProbUnavailable,omitempty"`
	MatchCount            int            `json:"matchCount"`
	NoteCount             int            `json:"noteCount"`
	Weighted              bool           `json:"weighted"`
	Stake                 float64        `json:"stake"`
	MaxPrize              float64        `json:"maxPrize"`
	MinHitPrize           float64        `json:"minHitPrize"`
	MaxNet                float64        `json:"maxNet"`
	MinHitNet             float64        `json:"minHitNet"`
	JointHitProb          float64        `json:"jointHitProb"`
	ProfitProb            float64        `json:"profitProb"`
	ExpectedReturnPct     float64        `json:"expectedReturnPct"`
	BankrollSharePct      float64        `json:"bankrollSharePct"`
	SuggestedStake        float64        `json:"suggestedStake"`
	SuggestedMult         int            `json:"suggestedMult"`
	RiskScore             int            `json:"riskScore"`
	RiskLevel             string         `json:"riskLevel"`
	ProfitCondition       string         `json:"profitCondition"`
}

func legModelProb(mm MatchModel, play string, opt int) float64 {
	switch play {
	case "spf":
		if opt >= 0 && opt < len(mm.Model.SPF) {
			return mm.Model.SPF[opt]
		}
	case "rq":
		if opt >= 0 && opt < len(mm.Model.RQ) {
			return mm.Model.RQ[opt]
		}
	case "crs":
		if opt >= 0 && opt < len(mm.Model.CRS) {
			return mm.Model.CRS[opt]
		}
	case "ttg":
		if opt >= 0 && opt < len(mm.Model.TTG) {
			return mm.Model.TTG[opt]
		}
	case "hafu":
		if opt >= 0 && opt < len(mm.Model.HAFU) {
			return mm.Model.HAFU[opt]
		}
	}
	return 0
}

func ComputePlanEvalMetrics(sels []Leg, passes []string, mult int, models map[int]MatchModel, net, available, curDD float64, prof Profile, sc StakeConfig, account ...StakeBounds) PlanEvalMetrics {
	if models == nil {
		models = map[int]MatchModel{}
	}
	info, result := expandPlan(sels, passes, mult, models)
	if info.Count == 0 || info.Overflow {
		return PlanEvalMetrics{}
	}
	minHitPrize := info.MinHitPrize
	jointHitProb, profitProb := result.hit, result.profit
	evSum := result.expected
	maxNet := math.Round((info.MaxPrize-info.Stake)*100) / 100
	minHitNet := math.Round((minHitPrize-info.Stake)*100) / 100
	expRetPct := 0.0
	if info.Stake > 0 {
		expRetPct = math.Round(((evSum-info.Stake)/info.Stake)*10000) / 100
	}
	sharePct := 0.0
	if net > 0 {
		sharePct = math.Round((info.Stake/net)*10000) / 100
	}

	bounds := ComputeStakeBounds(net, available, curDD, prof, sc)
	if len(account) > 0 {
		bounds = account[0]
	}
	sugMult, sugStake := bounds.TicketSize(info.Count)

	risk := 20.0
	floor := profitProb
	if result.bounds != nil {
		floor = result.bounds.Profit[0]
	}
	risk += (1.0 - floor) * 42.0
	if sharePct > 3 {
		risk += math.Min(32, (sharePct-3)*2.2)
	}
	if bounds.HardCap > 0 && info.Stake > bounds.HardCap {
		risk += 14.0
	}
	if bounds.Tightened {
		risk += 6.0
	}
	riskScore := max(5, min(98, int(math.Round(risk))))
	if sugMult == 0 {
		riskScore = max(78, riskScore)
	}
	riskLevel := "低风险"
	switch {
	case riskScore >= 78:
		riskLevel = "高风险"
	case riskScore >= 62:
		riskLevel = "偏高风险"
	case riskScore >= 45:
		riskLevel = "中等风险"
	case riskScore >= 28:
		riskLevel = "中低风险"
	}

	money := func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }
	cond := "合计回款超过 " + money(info.Stake) + " 元即盈利，最高净赚 " + money(maxNet) + " 元"
	if maxNet <= 0 {
		cond = "最高回款 " + money(info.MaxPrize) + " 元，无法实现净盈利"
	} else if minHitNet > 0 {
		cond = "任一注命中即盈利，最低净赚 " + money(minHitNet) + " 元"
	}

	return PlanEvalMetrics{
		Bounds:                result.bounds,
		MatchCount:            len(info.Matches),
		NoteCount:             info.Count,
		Weighted:              result.weighted,
		HitProbUnavailable:    result.unknownHit,
		ProfitProbUnavailable: result.unknownProfit,
		Stake:                 info.Stake,
		MaxPrize:              info.MaxPrize,
		MinHitPrize:           minHitPrize,
		MaxNet:                maxNet,
		MinHitNet:             minHitNet,
		JointHitProb:          math.Round(jointHitProb*10000) / 10000,
		ProfitProb:            math.Round(profitProb*10000) / 10000,
		ExpectedReturnPct:     expRetPct,
		BankrollSharePct:      sharePct,
		SuggestedStake:        math.Round(sugStake*100) / 100,
		SuggestedMult:         sugMult,
		RiskScore:             riskScore,
		RiskLevel:             riskLevel,
		ProfitCondition:       cond,
	}
}
