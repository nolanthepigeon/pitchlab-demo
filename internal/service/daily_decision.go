package service

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"pitchlab/internal/quant"
)

// The same object drives review, visibility and transaction-time validation.
type DailyDecision struct {
	Matches map[int]*DailyDecision `json:"matches,omitempty"`
	Tiers   map[string]DailyTier   `json:"tiers,omitempty"`
	Budget  *DailyFunds            `json:"budget,omitempty"`
	Scope   string                 `json:"scope,omitempty"`

	actions, studies [3]*quant.DailyPlan
	models           map[int]quant.MatchModel
	markets          []quant.DailyMarket
	remaining        float64
	Day              string           `json:"day"`
	Risk             string           `json:"risk"`
	Status           string           `json:"status"`
	Headline         string           `json:"headline"`
	Reason           string           `json:"reason,omitempty"`
	Change           string           `json:"change,omitempty"`
	OpenCount        int              `json:"openCount"`
	SingleCount      int              `json:"singleCount"`
	PassCount        int              `json:"passCount"`
	CandidateCount   int              `json:"candidateCount"`
	Focus            []DailyFocus     `json:"focus"`
	Research         *quant.DailyPlan `json:"research,omitempty"`
	Comparison       *quant.DailyPlan `json:"comparison,omitempty"`
	Contrast         string           `json:"contrast,omitempty"`
	Plan             *quant.DailyPlan `json:"plan,omitempty"`
}
type DailyFocus struct {
	M      int     `json:"m"`
	Play   string  `json:"play"`
	Opt    int     `json:"opt"`
	SP     float64 `json:"sp"`
	Prob   float64 `json:"prob"`
	Reason string  `json:"reason"`
}

func (d *DailyDecision) result(code, title, reason string) *DailyDecision {
	d.Status, d.Headline, d.Reason = code, title, reason
	if d.Tiers == nil {
		d.Tiers = map[string]DailyTier{}
		for _, risk := range dailyRiskLevels {
			d.Tiers[risk] = DailyTier{Status: code, Reason: reason}
		}
	}
	return d
}

type DailyTier struct {
	Status string          `json:"status"`
	Reason string          `json:"reason"`
	Limit  quant.RiskLimit `json:"limit"`
}

type DailyFunds struct {
	Available float64         `json:"available"`
	Held      float64         `json:"held"`
	Today     float64         `json:"today"`
	Month     float64         `json:"month"`
	Cap       float64         `json:"cap"`
	Remaining float64         `json:"remaining"`
	Exposure  map[int]float64 `json:"exposure"`
}

// Available already excludes pending stakes. Spend follows purchase time,
// never the fixture day. Each pending ticket counts once per affected match.
func dailyFunds(u *UserState, now time.Time) DailyFunds {
	w, p := u.Wallet, u.Profile
	a := DailyFunds{Available: w.Available, Held: w.Held, Exposure: map[int]float64{}}
	day := now.In(beijingMarket)
	for _, b := range u.Bets {
		if b.Epoch != u.Epoch || b.Status == "cancelled" || b.Status == "void" {
			continue
		}
		at := time.UnixMilli(b.At).In(day.Location())
		if at.Year() == day.Year() && at.Month() == day.Month() {
			a.Month += b.Stake
			if at.Day() == day.Day() {
				a.Today += b.Stake
			}
		}
		if b.Status == "pending" {
			seen := map[int]bool{}
			for _, l := range b.Legs {
				if !seen[l.M] {
					a.Exposure[l.M] += b.Stake
					seen[l.M] = true
				}
			}
		}
	}
	a.Cap = w.Net
	if p.Budget > 0 {
		a.Cap = min(a.Cap, p.Budget)
	}
	if p.Cap > 0 {
		a.Cap *= min(1, p.Cap)
	}
	available := min(w.Available, a.Cap)
	if p.Budget > 0 {
		available = min(available, p.Budget-a.Today)
		if p.FundType == "fun" {
			available = min(available, p.Budget-a.Month)
		}
	}
	if p.Drawdown > 0 && w.CurDD < 1 {
		// Restore the cent-denominated peak before subtracting the reserve.
		// Recovering 1,000.00 from a 7% drawdown must not turn 2.00 into 1.99.
		peakCents := math.Round(w.Net * 100 / (1 - w.CurDD))
		reserve := math.Ceil(math.Nextafter(peakCents*(100-p.Drawdown)/100, math.Inf(-1)))
		available = min(available, (math.Round(w.Available*100)-reserve)/100)
	}
	a.Remaining = max(0, math.Floor(math.Nextafter(available*100, math.Inf(1)))/100)
	return a
}

type dailyFacts struct {
	LineupDependencies map[string][]string `json:"lineupDependencies"`

	marketFlags
	Analysis matchAnalysis `json:"analysis"`
}

func readDailyMarket(m MatchRecord, now time.Time) quant.DailyMarket {
	q := quant.DailyMarket{M: m.ID, Hcap: m.Hcap, Model: m.Model, Single: map[string]bool{}, Pass: map[string]bool{}}
	for _, item := range []struct {
		name   string
		prices []float64
	}{
		{"spf", m.Odds.SPF[:]}, {"rq", m.Odds.RQ[:]}, {"ttg", m.Odds.TTG[:]}, {"hafu", m.Odds.HAFU[:]}, {"crs", m.Odds.CRS[:]},
	} {
		if !priced(item.prices) {
			continue
		}
		play := item.name
		if (play == "spf" && !quant.ValidForecast(m.Model.Model.SPF)) || (play == "rq" && !quant.ValidForecast(m.Model.Model.RQ)) {
			continue
		}
		q.Single[play] = m.IsDemo || checkMarket(m.Meta, play, now, "single") == nil
		q.Pass[play] = m.IsDemo || checkMarket(m.Meta, play, now, "2x1") == nil
		if !q.Single[play] && !q.Pass[play] {
			continue
		}
		for opt, sp := range item.prices {
			l := quant.Leg{M: m.ID, Play: play, Opt: opt, SP: sp}
			if play == "rq" {
				l.Hcap = &m.Hcap
			}
			q.Legs = append(q.Legs, l)
		}
	}
	return q
}

func currentLineupPending(m MatchRecord, players []string) string {
	if len(players) == 0 {
		return ""
	}
	var info struct{ Sports MatchSportsPayload }
	if json.Unmarshal(m.Meta, &info) != nil {
		return ""
	}
	for i, side := range []*MatchLineupSide{info.Sports.HomeLineup, info.Sports.AwayLineup} {
		if side != nil && side.Confirmed {
			continue
		}
		for _, item := range [][]MatchInjuryItem{info.Sports.HomeInjuries, info.Sports.AwayInjuries}[i] {
			if item.Player != "" && slices.Contains(players, item.Player) && translateInjuryStatusCN(item.Status) == "出战待定" {
				return m.No + " " + item.Player
			}
		}
	}
	return ""
}

func displayRisk(risk string) string {
	if risk == "激进" {
		return "进取"
	}
	return risk
}
func splitReturns(p *quant.DailyPlan) string {
	clauses := make([]string, 0, len(p.Legs))
	for _, l := range p.Legs {
		net := math.Round((quant.FixedPrize(2, l.SP)-p.Stake)*100) / 100
		result := "持平"
		if net > 0 {
			result = fmt.Sprintf("净赚 %.2f 元", net)
		} else if net < 0 {
			result = fmt.Sprintf("净亏 %.2f 元", -net)
		}
		clauses = append(clauses, dailyChoiceLabel(l)+"时"+result)
	}
	return strings.Join(clauses, "，")
}
func dailyBasis(risk string) string {
	switch risk {
	case "保守":
		return "优先降低亏损的可能，再比较亏损幅度"
	case "稳健":
		return "兼顾整单盈利的机会和命中后的实际收益"
	default:
		return "结合命中机会，优先选择盈利空间较大的方案"
	}
}

func dailyChoiceLabel(l quant.Leg) string {
	switch l.Play {
	case "spf":
		return columnSides[l.Opt]
	case "rq":
		return fmt.Sprintf("主队%+d %s", *l.Hcap, quant.RQOpts[l.Opt])
	case "crs":
		return "比分 " + quant.CRSOpts[l.Opt]
	case "ttg":
		if l.Opt == len(quant.TTGOpts)-1 {
			return "总进球 7 球及以上"
		}
		return "总进球 " + quant.TTGOpts[l.Opt] + " 球"
	case "hafu":
		return "半全场 · " + quant.HAFUOpts[l.Opt]
	}
	return ""
}

// Model validation selects probabilities, never ticket eligibility. The
// actual quotes remain authoritative for every sale mode and market.
func applyDecisionBook(m *MatchRecord, f dailyFacts) {
	if f.QuotedPlays["spf"] && priced(m.Odds.SPF[:]) {
		market := quant.PowerDeVig(m.Odds.SPF)
		if m.dailyModel == "" || f.Analysis.Method != m.dailyModel || m.Model.Shin != market || !quant.ValidForecast(m.Model.Model.SPF) {
			cal := quant.EffectiveCalibration()
			proj := quant.ApplyReferenceCalibration(market, m.Odds.SPF)
			var blended [3]float64
			sum := 0.0
			for i := 0; i < 3; i++ {
				blended[i] = cal.BlendMarketWeight*market[i] + cal.BlendFundWeight*proj[i]
				sum += blended[i]
			}
			if sum > 0 {
				for i := 0; i < 3; i++ {
					blended[i] /= sum
				}
				m.Model.Model.SPF = blended
			} else {
				m.Model.Model.SPF = market
			}
		}
		m.Model.Shin = market
	}
	if f.QuotedPlays["rq"] && priced(m.Odds.RQ[:]) {
		m.Model.Model.RQ = quant.PowerDeVig(m.Odds.RQ)
		m.Model.ShinRQ = m.Model.Model.RQ
	}
	priceQuotedExtras(m, f.QuotedPlays)
}

type dailyBoard struct {
	first, second float64
	opt           int
	leaders       int
}

// One distinct leader per market. A tie supplies no directional preference.
// Don't use the main match page's "featured" threshold in this comparison.
func boardRanks(q quant.DailyMarket) map[string]dailyBoard {
	boards := map[string]dailyBoard{}
	for _, l := range q.Legs {
		r := boards[l.Play]
		p := quant.DailyLegProbability(q.Model, l)
		if p > r.first {
			r.second, r.first, r.opt = r.first, p, l.Opt
			r.leaders = 1
		} else if p == r.first {
			r.second = p
			r.leaders++
		} else if p > r.second {
			r.second = p
		}
		boards[l.Play] = r
	}
	return boards
}

func choiceNames(p *quant.DailyPlan, fixtures map[int]MatchRecord) string {
	var order []int
	groups := map[int][]string{}
	for _, l := range p.Legs {
		if groups[l.M] == nil {
			order = append(order, l.M)
		}
		groups[l.M] = append(groups[l.M], dailyChoiceLabel(l))
	}
	var names []string
	for _, id := range order {
		names = append(names, strings.TrimSpace(fixtures[id].No+" "+strings.Join(groups[id], "＋")))
	}
	return strings.Join(names, "、")
}

func planShape(p *quant.DailyPlan) int {
	switch {
	case len(p.Passes) > 1:
		return 4
	case p.Passes[0] == "single" && len(p.Legs) == 1:
		return 0
	case p.Passes[0] == "single":
		return 1
	case len(p.Legs) == 2:
		return 2
	default:
		return 3
	}
}

func DecideMatch(u *UserState, m MatchRecord, now time.Time) *DailyDecision {
	return decideSlate(u, []MatchRecord{m}, now, true)
}

func DecideDay(u *UserState, matches []MatchRecord, now time.Time) *DailyDecision {
	return decideSlate(u, matches, now, false)
}

func decideSlate(u *UserState, matches []MatchRecord, now time.Time, local bool) *DailyDecision {
	d := &DailyDecision{Day: u.CurrentDate, Risk: u.Profile.Risk, Focus: []DailyFocus{}}
	if local && len(matches) == 1 && matches[0].MatchDate != "" {
		d.Day = matches[0].MatchDate
	}
	var markets []quant.DailyMarket
	fixtures := map[int]MatchRecord{}
	boards := map[int]map[string]dailyBoard{}
	waiting := map[int]map[string]string{}
	reviewOnly := map[int]map[string]bool{}
	var future, paused, offHours, missing, seen bool
	var unquotedSPF, missingNames []string
	matches = slices.Clone(matches)
	slices.SortStableFunc(matches, func(a, b MatchRecord) int { return strings.Compare(a.No, b.No) })
	for _, m := range matches {
		if m.MatchDate != d.Day {
			continue
		}
		if _, duplicate := fixtures[m.ID]; duplicate {
			continue
		}
		seen = true
		m.ProjectSaleStatus(now)
		if m.Voided || m.Settled || m.ResultCalibrated || containsInt(u.Settled, m.ID) {
			continue
		}
		var f dailyFacts
		if json.Unmarshal(m.Meta, &f) != nil && !m.IsDemo {
			missing = true
			continue
		}
		if !m.IsDemo {
			if _, err := time.Parse(time.RFC3339, m.KOISO); err != nil {
				missing = true
				continue
			}
			if !beforeKickoff(m, now) || (f.LiveStatus != "" && f.LiveStatus != "未开赛") {
				continue
			}
			switch f.SaleStatus {
			case "pending":
				future = true
				continue
			case "paused":
				paused = true
				continue
			case "off_hours":
				offHours = true
				continue
			case "closed":
				continue
			case "open":
			default:
				missing = true
				continue
			}
			if f.SaleOpen == nil || !*f.SaleOpen {
				missing = true
				continue
			}
			if !f.QuotedPlays["spf"] || !priced(m.Odds.SPF[:]) {
				unquotedSPF = append(unquotedSPF, m.No)
			}
			applyDecisionBook(&m, f)
		}
		q := readDailyMarket(m, now)
		if len(q.Legs) == 0 {
			missingNames = append(missingNames, m.No)
			missing = true
			continue
		}
		if q.Single["spf"] {
			d.SingleCount++
		}
		if q.Pass["spf"] {
			d.PassCount++
		}
		d.OpenCount++
		fixtures[m.ID] = m
		boards[m.ID] = boardRanks(q)
		waiting[m.ID] = map[string]string{}
		q.ReviewOnly = map[string]bool{}
		for play, r := range boards[m.ID] {
			waiting[m.ID][play] = currentLineupPending(m, f.LineupDependencies[play])
			if waiting[m.ID][play] != "" || r.first == r.second {
				q.ReviewOnly[play] = true
			}
		}
		reviewOnly[m.ID] = q.ReviewOnly
		markets = append(markets, q)
	}
	if d.OpenCount == 0 {
		if paused {
			return d.result("paused", "暂停销售", "保留赛前分析，复售后重新核价。")
		}
		if offHours {
			return d.result("off_hours", "非销售时段", "下个销售窗口重新核验资格和报价。")
		}
		if missing || !seen {
			reason := "赛程、开售资格和报价齐备后再作比较。"
			if len(missingNames) > 0 {
				reason = strings.Join(missingNames, "、") + " 缺少可核实的报价或玩法资格。数据更新后重新核对。"
			}
			return d.result("data", "等待数据更新", reason)
		}
		if future {
			return d.result("upcoming", "等待开售", "本轮赛程已公布，开售后按最新报价比较。")
		}
		return d.result("closed", "本轮已停售", "本轮转入赛果跟踪，可在账本查看已保存的方案。")
	}
	funds := dailyFunds(u, now)
	d.Budget = &funds
	budget := funds.Remaining
	sel := newDailySelector(budget, nil)
	var limits [3]quant.RiskLimit
	for i, risk := range dailyRiskLevels {
		limits[i] = u.Profile.RiskLimits[risk]
	}
	sel.limits, sel.held, sel.daily = &limits, funds.Exposure, !local
	for _, b := range u.Bets {
		if b.Epoch == u.Epoch && b.Status == "pending" {
			sel.pending = append(sel.pending, b)
		}
	}
	if len(sel.pending) > 0 && !local {
		markets[0].Exposure = funds.Exposure
		markets[0].Exclude = func(legs []quant.Leg, passes []string) bool { return sel.existing(legs, passes) != nil }
	}
	d.Scope = "同场单选或分两注，每注 2 元"
	if !local {
		d.Scope += "。跨场比较二串一、三串一和三串四，每场选一项，按各场结果相互独立估算"
	}

	quant.DailyCandidates(markets, func(p quant.DailyPlan) {
		if !p.Known || p.Stake <= 0 || p.Profit <= 0 {
			return
		}
		d.CandidateCount++
		ready, within, depends := true, true, false
		for _, l := range p.Legs {
			if funds.Exposure[l.M]+p.Stake > funds.Cap {
				within = false
			}
			if !reviewOnly[l.M][l.Play] {
				continue
			}
			if who := waiting[l.M][l.Play]; who != "" {
				depends = true
				ready = local
				continue
			}
			if local {
				continue
			}
			// A split covering every tied leader makes no directional choice.
			rank := boards[l.M][l.Play]
			covered := 0
			for _, other := range p.Legs {
				if l.M == other.M && l.Play == other.Play && quant.DailyLegProbability(fixtures[l.M].Model, other) == rank.first {
					covered++
				}
			}
			if covered != rank.leaders {
				ready = false
			}
		}
		var excluded *dailyLeaders
		switch {
		case p.Stake > budget:
			excluded = &sel.unaffordable
		case !within:
			excluded = &sel.limited
		case !ready && depends:
			excluded = &sel.awaiting
		case !ready:
			excluded = &sel.tied
		}
		sel.collect(p, true, excluded)
	}, limits)
	markets[0].Exclude = nil
	markets[0].Exposure = nil
	d.models = map[int]quant.MatchModel{}
	for _, m := range markets {
		d.models[m.M] = m.Model
	}
	d.actions = sel.choices(true)
	related := d.compareHeld(sel)
	d.studies = sel.choices(false)
	d.Tiers = map[string]DailyTier{}
	var examples [3]*quant.DailyPlan
	for i, risk := range dailyRiskLevels {
		d.Tiers[risk], examples[i] = sel.explain(i, d.actions[i], fixtures, waiting, funds)
	}
	ix := slices.Index(dailyRiskLevels[:], d.Risk)
	if ix < 0 {
		return d.result("data", "等待数据更新", "请选择有效的风险档位。")
	}
	d.Plan, d.Research = d.actions[ix], d.studies[ix]
	d.markets = markets
	d.remaining = budget
	ref := examples[ix]
	if ref != nil {
		d.Comparison = sel.next(ix, d.Plan)
		if d.Comparison != nil {
			d.Contrast = decisionTradeoff(d.Plan, d.Comparison, fixtures, ix) + related[ix]
		}
		if d.Plan != nil && !local {
			d.Contrast += structureCost(d.Plan, markets, d.models, fixtures)
		}
		// Keep ineligible examples out of Comparison. The current outcome
		// supporting the reason is distinct from the all-market study winner.
		if d.Plan == nil {
			d.Research = ref
		}
		blocked := sel.blocked.first(ix)
		if candidate := sel.declined.first(ix); blocked == nil && candidate != nil && !limits[ix].Accepts(candidate) {
			blocked = candidate
		}
		if blocked != nil && d.Plan != nil {
			d.Contrast += choiceNames(blocked, fixtures) + " 未入选，" + limitReason(blocked, limits[ix]) + "。"
		}
		for _, l := range ref.Legs {
			m := fixtures[l.M]
			var f dailyFacts
			_ = json.Unmarshal(m.Meta, &f)
			prob := quant.DailyLegProbability(m.Model, l)
			label := m.No + " " + m.HomeName + "对" + m.AwayName
			rank := boards[l.M][l.Play]
			mode := "可单关及过关"
			if !m.IsDemo {
				if checkMarket(m.Meta, l.Play, now, "single") != nil {
					mode = "可过关"
					if yes, known := f.SinglePlays[l.Play]; known && !yes {
						mode = "仅开放过关"
					}
				} else if checkMarket(m.Meta, l.Play, now, "2x1") != nil {
					mode = "可单关"
					if yes, known := f.PassPlays[l.Play]; known && !yes {
						mode = "仅开放单关"
					}
				}
			}
			why := fmt.Sprintf("%s，%s，SP %.2f。", label, mode, l.SP)
			if rank.first == rank.second {
				why += "该玩法首位并列，无法区分并列方向。"
			} else if rank.opt == l.Opt {
				why += fmt.Sprintf("该选项估计概率比次选高 %.2f 个百分点。", 100*(rank.first-rank.second))
			} else {
				other := l
				other.Opt = rank.opt
				why += fmt.Sprintf("同玩法里，%s 概率更高，需比较两种结果下的整单盈亏。", dailyChoiceLabel(other))
			}
			var col columnContext
			if u.Permissions.CanViewGossip && m.LLMGenerated && json.Unmarshal(m.Gossip, &col) == nil && !m.OutdatedColumn() {
				if col.Change != "" && col.PreviousAt > 0 && d.Change == "" {
					d.Change = m.No + " " + displayChange(col.Change, col.PreviousAt)
				}
				if u.Permissions.CanViewAiAnalysis && col.Independent != nil {
					if l.Play == "spf" && col.Independent.Direction != "" && col.Independent.Direction != dailyChoiceLabel(l) && col.Independent.Direction != "观察" {
						why += " 独立球评倾向" + col.Independent.Direction + "。"
					}
					if col.Independent.WatchFor != "" {
						why += " 临场关注" + col.Independent.WatchFor
					}
				}
			}
			if who := waiting[m.ID][l.Play]; who != "" {
				why += who + " 出场待定。"
			}
			if l.Play == "spf" {
				snaps := m.SPSnapshots["spf"]
				for i := len(snaps) - 1; i >= 0; i-- {
					x := snaps[i]
					sp := [3]float64{x.SPHome, x.SPDraw, x.SPAway}[l.Opt]
					if sp <= 1 || sp == l.SP || x.CapturedAt > now.UnixMilli() {
						continue
					}
					if sp > l.SP {
						why += fmt.Sprintf(" 较北京时间 %s 的 %.2f 回落。", quoteTime(x.CapturedAt), sp)
					}
					break
				}
			}
			d.Focus = append(d.Focus, DailyFocus{l.M, l.Play, l.Opt, l.SP, prob, why})
		}
	}
	scope := fmt.Sprintf("本轮在售 %d 场，胜平负可单关 %d 场、可过关 %d 场。", d.OpenCount, d.SingleCount, d.PassCount)
	if len(unquotedSPF) > 0 {
		scope += strings.Join(unquotedSPF, "、") + " 暂无胜平负报价。"
	}
	if len(missingNames) > 0 {
		scope += strings.Join(missingNames, "、") + " 待核实报价或资格。"
	}
	title := "今日优选"
	if local {
		title = "本场优选"
		scope = ""
		if d.SingleCount == 0 && d.PassCount > 0 {
			scope = "胜平负仅支持与其他场次过关。"
		} else if len(unquotedSPF) > 0 {
			scope = "本场暂无胜平负报价。"
		}
	}
	tier := d.Tiers[d.Risk]
	if d.Plan != nil {
		p := d.Plan
		basis := dailyBasis(d.Risk)
		text := scope + fmt.Sprintf("%s档%s。", displayRisk(d.Risk), basis)
		if local && len(p.Legs) == 2 && p.Legs[0].Play == p.Legs[1].Play {
			text = scope + fmt.Sprintf("两项各投 2 元，%s。", splitReturns(p))
		} else if local && len(p.Legs) == 1 {
			text += fmt.Sprintf("按 2 元模拟，命中后净赚 %.2f 元。", p.MaxPrize-p.Stake)
		}
		if !local {
			text += missedAccount(p)
			if p.MedianGain > 0 && p.MaxLoss > p.MedianGain {
				text += fmt.Sprintf("一次最大亏损相当于 %.1f 次典型盈利（%.2f 元）。", p.MaxLoss/p.MedianGain, p.MedianGain)
			}
			if p.PartialLoss > 0 {
				text += fmt.Sprintf("命中仍亏的概率 %.1f%%。", 100*p.PartialLoss)
			}
			if seen := sel.reserved.first(ix); seen != nil {
				d.Contrast += choiceNames(seen, fixtures) + " 已在清单中，不再重复加入。"
			}
		}
		if local {
			for _, l := range p.Legs {
				if who := waiting[l.M][l.Play]; who != "" {
					text += who + " 出场待定，首发公布后再核对。"
					break
				}
			}
		}
		if len(p.Legs) > 1 && len(p.Passes) == 1 && p.Passes[0] != "single" {
			text += "各场都命中才有回款。"
		} else if local && p.Hit > p.Profit && !(len(p.Legs) == 2 && p.Legs[0].Play == p.Legs[1].Play) {
			text += "部分命中仍可能持平或亏损。"
		}
		name := choiceNames(p, fixtures)
		if local {
			name = strings.TrimSpace(strings.TrimPrefix(name, fixtures[p.Legs[0].M].No))
		}
		return d.result("recommend", title+"｜"+name, text)
	}
	if d.CandidateCount == 0 {
		if len(markets) != 1 || len(markets[0].Legs) == 0 || slices.ContainsFunc(markets[0].Legs, func(l quant.Leg) bool { return markets[0].Single[l.Play] }) {
			return d.result("data", "等待数据更新", scope+"在售玩法的报价或赛果概率尚未齐备。")
		}
		q := markets[0]
		m := fixtures[q.M]
		for _, l := range q.Legs {
			if rank := boards[q.M][l.Play]; rank.opt == l.Opt && rank.first > rank.second {
				d.Focus = append(d.Focus, DailyFocus{l.M, l.Play, l.Opt, l.SP, rank.first, m.No + " " + dailyChoiceLabel(l) + " 在该玩法领先，等待另一场可过关的赛事。"})
				break
			}
		}
		detail := m.No + " 仅确认过关资格。"
		if q.Pass["spf"] {
			detail = m.No + " 胜平负仅支持与其他场次过关。"
		}
		return d.result("restricted", "暂无独立单关方案", scope+detail)
	}
	headline := map[string]string{"budget": "可用预算不足", "held": "已有待结方案", "lineup": "等待关键首发", "empty": "本轮暂不入选", "risk": "超出个人风险上限"}[tier.Status]
	reason := scope + tier.Reason
	if ref != nil && tier.Status == "empty" {
		d.Contrast = missedAccount(ref)
	}
	return d.result(tier.Status, headline, reason)
}

func (u *UserState) AttachDaily(matches []MatchRecord, now time.Time) {
	d := DecideDay(u, matches, now)
	if !u.Permissions.CanUseAutoRecommend || !u.FullSubscription && !slices.Contains(u.UnlockedDates, d.Day) {
		d = &DailyDecision{Day: d.Day, Risk: d.Risk, Status: d.Status, Headline: d.Headline, OpenCount: d.OpenCount, Focus: []DailyFocus{}}
		if d.Status == "recommend" {
			d.Headline = "今日优选已出炉"
		}
	}
	if u.Permissions.CanUseAutoRecommend {
		d.Matches = map[int]*DailyDecision{}
		for _, m := range matches {
			if m.MatchDate != "" && (u.FullSubscription || slices.Contains(u.UnlockedDates, m.MatchDate)) {
				d.Matches[m.ID] = DecideMatch(u, m, now)
			}
		}
	}
	u.DailyDecision = d
}

func matchesDaily(p *quant.DailyPlan, legs []quant.Leg, passes []string, multiple int) bool {
	if p == nil || p.Mult != multiple || !slices.Equal(p.Passes, passes) || len(legs) != len(p.Legs) {
		return false
	}
	for _, a := range p.Legs {
		if !slices.ContainsFunc(legs, func(b quant.Leg) bool {
			return a.M == b.M && a.Play == b.Play && a.Opt == b.Opt && a.Mult == b.Mult && a.SP == b.SP && (a.Play != "rq" || a.Hcap != nil && b.Hcap != nil && *a.Hcap == *b.Hcap)
		}) {
			return false
		}
	}
	return true
}

func (d *DailyDecision) compareHeld(sel *dailySelector) (related [3]string) {
	if len(sel.pending) == 0 {
		return
	}
	for i, p := range d.actions {
		if p == nil {
			continue
		}
		alt := sel.next(i, p)
		if alt == nil || p.Stake != alt.Stake {
			continue
		}
		shared := map[int]bool{}
		for _, q := range []*quant.DailyPlan{p, alt} {
			for _, leg := range q.Legs {
				shared[leg.M] = true
			}
		}
		// Include transitive overlaps. Independent background positions add
		// the same independent distribution to both alternatives.
		var held []quant.DailyPlan
		seenBets := make([]bool, len(sel.pending))
		for {
			n := len(held)
			for j, b := range sel.pending {
				if seenBets[j] || !slices.ContainsFunc(b.Legs, func(l quant.Leg) bool { return shared[l.M] }) {
					continue
				}
				seenBets[j] = true
				for _, l := range b.Legs {
					shared[l.M] = true
				}
				held = append(held, quant.DailyPlan{Legs: b.Legs, Passes: b.Passes, Mult: b.Multiple, Stake: b.Stake})
			}
			if len(held) == n {
				break
			}
		}
		if len(held) == 0 {
			continue
		}
		v := quant.CompareHeld(held, p, alt, d.models)
		if !v.Known {
			related[i] = "已有方案涉及相同场次，暂缺合并计算所需的完整数据。"
			continue
		}
		if v.PreferSecond {
			d.actions[i] = alt
			v.Loss[0], v.Loss[1] = v.Loss[1], v.Loss[0]
			related[i] = "计入已存方案后，主选在各个盈亏水平上达到目标的机会都不低于备选。"
		}
		related[i] += fmt.Sprintf("连同相关的 %d 张待结单，选主方案时合计亏损概率 %.1f%%，选备选时 %.1f%%。", len(held), 100*v.Loss[0], 100*v.Loss[1])
	}
	return
}
