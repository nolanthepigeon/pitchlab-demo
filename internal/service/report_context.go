package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"pitchlab/internal/providers"
)

func prematchSports(m MatchRecord, at time.Time) string {
	return matchMaterials(m, at, true)
}

// The blind reading is built from structured football records only. Keep free
// news text, pricing and editorial cues for the second, market-aware request.
func matchMaterials(m MatchRecord, at time.Time, includeMarket bool) string {
	var meta struct {
		Sports *MatchSportsPayload `json:"sports"`
		H2H    [][]string          `json:"h2h"`
	}
	if json.Unmarshal(m.Meta, &meta) != nil || meta.Sports == nil || meta.Sports.UpdatedAt > at.UnixMilli() {
		return ""
	}
	sp := meta.Sports
	if sp.HomeLineup != nil && sp.HomeLineup.ObservedAt > at.UnixMilli() {
		sp.HomeLineup = nil
	}
	if sp.AwayLineup != nil && sp.AwayLineup.ObservedAt > at.UnixMilli() {
		sp.AwayLineup = nil
	}
	if sp.StandingsAt > at.UnixMilli() {
		sp.HomeStanding, sp.AwayStanding = nil, nil
	}
	// Preserve venue, availability and lineup status in both report and plan prompts.
	var detail strings.Builder
	writeTeamEvidence(&detail, "主队", sp.HomeForm, sp.HomeLineup, sp.HomeInjuries)
	writeTeamEvidence(&detail, "客队", sp.AwayForm, sp.AwayLineup, sp.AwayInjuries)
	sp.HomeForm, sp.AwayForm = nil, nil
	sp.HomeLineup, sp.AwayLineup = nil, nil
	sp.HomeInjuries, sp.AwayInjuries = nil, nil
	// There is no comparable quote timestamp for this independent feed.
	if !includeMarket {
		sp.IntlOdds = nil
		sp.Streaks = nil
		if detail.Len() == 0 && len(meta.H2H) == 0 && sp.HomeStanding == nil && sp.AwayStanding == nil &&
			sp.RestDaysHome == 0 && sp.RestDaysAway == 0 && sp.NextMatchHome == nil && sp.NextMatchAway == nil {
			return ""
		}
	}
	if line := sp.IntlOdds; line != nil {
		var values []string
		if line.Details != "" {
			values = append(values, line.Details)
		}
		if line.OverUnder > 0 {
			values = append(values, fmt.Sprintf("大小球 %g", line.OverUnder))
		}
		if priced([]float64{line.HomeDec, line.DrawDec, line.AwayDec}) {
			values = append(values, fmt.Sprintf("主平客 %.2f/%.2f/%.2f", line.HomeDec, line.DrawDec, line.AwayDec))
		}
		if len(values) > 0 {
			fmt.Fprintf(&detail, "\n国际盘口参考 %s %s（报价时间未标明，不推断走势）", line.Provider, strings.Join(values, "，"))
		}
		sp.IntlOdds = nil
	}
	m.Meta, _ = json.Marshal(meta)
	return SportsContextForPrompt(m) + detail.String()
}

func writeTeamEvidence(out *strings.Builder, side string, form []TeamFormEntry, lineup *MatchLineupSide, injuries []MatchInjuryItem) {
	if len(form) > 0 {
		fmt.Fprintf(out, "\n%s近期战绩（本队进球在前）", side)
		for _, f := range form {
			venue := "客场"
			if f.IsHome {
				venue = "主场"
			}
			fmt.Fprintf(out, " %s%s对%s %d:%d", f.Date, venue, f.Opp, f.GoalsFor, f.GoalsAgainst)
		}
	}
	confirmed := lineup != nil && !lineup.Reference && lineup.Confirmed
	if lineup != nil && (lineup.Formation != "" || len(lineup.XI) > 0) {
		label := "预计阵容"
		if lineup.Reference {
			label = "上场参考阵容"
		} else if confirmed {
			label = "本场确认首发"
		}
		fmt.Fprintf(out, "\n%s%s %s %s", side, label, lineup.Source, lineup.Formation)
		for _, p := range lineup.XI {
			fmt.Fprintf(out, " %s", p.Name)
			if p.Position != "" {
				fmt.Fprintf(out, "（%s）", p.Position)
			}
		}
	}
	for _, x := range injuries {
		if confirmed && slices.ContainsFunc(lineup.XI, func(p providers.ESPNPlayerBrief) bool {
			return strings.EqualFold(strings.TrimSpace(p.Name), strings.TrimSpace(x.Player))
		}) {
			continue
		}
		status := translateInjuryStatusCN(x.Status)
		fmt.Fprintf(out, "\n%s伤停 %s %s %s %s", side, x.Player, status, x.Reason, x.SourceLabel)
	}
}

func (e *Engine) columnFacts(m MatchRecord) string {
	return columnBasis(m, time.Now()).Facts
}

type columnContext struct {
	teams         [2]string                      // transient for checking references across a plan's fixtures
	Summary       *readingSummary                `json:"summary,omitempty"`
	QuoteSource   string                         `json:"quoteSource,omitempty"`
	RQSource      string                         `json:"rqSource,omitempty"`
	SaleStatus    string                         `json:"saleStatus,omitempty"`
	SinglePlays   map[string]bool                `json:"singlePlays,omitempty"`
	PassPlays     map[string]bool                `json:"passPlays,omitempty"`
	Independent   *providers.FootballView        `json:"independent,omitempty"`
	ReadAt        int64                          `json:"readAt,omitempty"`
	Facts         string                         `json:"facts"`
	Evidence      []providers.LiveIntelHighlight `json:"evidence"`
	At            int64                          `json:"at"`
	KOISO         string                         `json:"koIso"`
	MatchDate     string                         `json:"matchDate"`
	Analysis      *matchAnalysis                 `json:"analysis,omitempty"`
	QuoteAt       int64                          `json:"quoteAt,omitempty"`
	SP            *[3]float64                    `json:"spf,omitempty"`
	RQQuote       string                         `json:"rqQuote,omitempty"`
	Probabilities [3]float64                     `json:"probabilities,omitzero"`
	Direction     string                         `json:"direction"`
	Change        string                         `json:"change,omitempty"`
	PreviousAt    int64                          `json:"previousAt,omitempty"`
}

// Snapshot for readers of this edition only. Execution and today's selection
// depend on the live fixture and the account, never on the editorial verdict.
type readingSummary struct {
	Judgment         string `json:"judgment"`
	Basis            string `json:"basis"`
	Risk             string `json:"risk"`
	WatchFor         string `json:"watchFor"`
	MarketCase       string `json:"marketCase,omitempty"`
	Change           string `json:"change,omitempty"`
	PreviousJudgment string `json:"previousJudgment,omitempty"`
	JudgmentChanged  bool   `json:"judgmentChanged"`
}

type columnEdition struct {
	columnContext
	providers.LLMReport
	HasHistory bool   `json:"hasHistory"`
	Source     string `json:"source"`
	Model      string `json:"model"`
}

var columnSides = [3]string{"主胜", "平局", "客胜"}

func quoteTime(at int64) string {
	return time.UnixMilli(at).In(time.FixedZone("CST", 8*3600)).Format("01-02 15:04")
}

func columnBasis(m MatchRecord, at time.Time) columnContext {
	var meta struct {
		marketFlags
		QuoteSources map[string]string `json:"quoteSources"`
		Analysis     *matchAnalysis    `json:"analysis"`
	}
	m.ProjectSaleStatus(at)
	_ = json.Unmarshal(m.Meta, &meta)
	c := columnContext{KOISO: m.KOISO, MatchDate: m.MatchDate, Analysis: meta.Analysis, Direction: "观察", Evidence: providers.PrematchEvidence(m.LiveIntel, at)}
	c.teams = [2]string{m.HomeName, m.AwayName}
	if m.LiveIntel != nil && m.LiveIntel.MatchID != 0 && m.LiveIntel.MatchID != m.ID {
		c.Evidence = nil
	}
	c.QuoteSource, c.RQSource, c.SaleStatus = meta.Source, meta.Source, meta.SaleStatus
	if src := meta.QuoteSources["spf"]; src != "" {
		c.QuoteSource = src
	}
	if src := meta.QuoteSources["rq"]; src != "" {
		c.RQSource = src
	}
	c.SinglePlays, c.PassPlays = meta.SinglePlays, meta.PassPlays
	var out strings.Builder
	fmt.Fprintf(&out, "赛事：%s %s %s (%s) 主队=%s 客队=%s\n", m.No, m.League, m.Stage, m.KOISO, m.HomeName, m.AwayName)
	hasSPF := meta.QuotedPlays["spf"]
	if meta.QuotedPlays == nil {
		hasSPF = meta.Analysis == nil || meta.Analysis.Play == "spf" || !meta.OfficialRQ
	}
	if hasSPF && priced(m.Odds.SPF[:]) {
		c.SP = &m.Odds.SPF
		c.Probabilities = m.Model.Model.SPF
		if snaps := m.SPSnapshots["spf"]; len(snaps) > 0 {
			s := snaps[len(snaps)-1]
			if s.CapturedAt <= at.UnixMilli() && [3]float64{s.SPHome, s.SPDraw, s.SPAway} == *c.SP {
				c.QuoteAt = s.CapturedAt
				fmt.Fprintf(&out, "采集时间 %s 北京时间，", quoteTime(c.QuoteAt))
			}
		}
		fmt.Fprintf(&out, "胜平负SP=%.2f/%.2f/%.2f\n", c.SP[0], c.SP[1], c.SP[2])
		p := c.Probabilities
		if p != [3]float64{} {
			fmt.Fprintf(&out, "本期胜平负概率（主胜/平局/客胜）=%.1f%%/%.1f%%/%.1f%%\n", p[0]*100, p[1]*100, p[2]*100)
		}
		if a := c.Analysis; a != nil {
			if a.Play == "spf" && a.Opt != nil && *a.Opt >= 0 && *a.Opt < len(columnSides) {
				c.Direction = columnSides[*a.Opt]
			}
		} else {
			for i, v := range p {
				if v > max(p[(i+1)%3], p[(i+2)%3]) {
					c.Direction = columnSides[i]
				}
			}
		}
	} else if meta.QuotedPlays == nil && m.Odds.SPF != [3]float64{} && !priced(m.Odds.SPF[:]) {
		fmt.Fprintln(&out, "胜平负报价不完整。")
	}
	if (meta.QuotedPlays["rq"] || meta.QuotedPlays == nil && (m.IsDemo || meta.OfficialRQ)) && priced(m.Odds.RQ[:]) {
		rq := m.Odds.RQ
		c.RQQuote = fmt.Sprintf("让球(%+d) SP %.2f / %.2f / %.2f。", m.Hcap, rq[0], rq[1], rq[2])
		fmt.Fprintln(&out, c.RQQuote)
		if p := m.Model.Model.RQ; p != [3]float64{} {
			fmt.Fprintf(&out, "本期让球概率（让胜/让平/让负）=%.1f%%/%.1f%%/%.1f%%\n", p[0]*100, p[1]*100, p[2]*100)
		}
	}
	if c.Analysis != nil && c.Analysis.Method != "M0" && c.SP != nil && m.Model.Shin != [3]float64{} {
		p := m.Model.Shin
		fmt.Fprintf(&out, "同期市场胜平负基准 %.1f%%/%.1f%%/%.1f%%。\n", p[0]*100, p[1]*100, p[2]*100)
	}
	fmt.Fprintf(&out, "本期研判：%s", c.basisText())
	if a := c.Analysis; a != nil && a.AsOf > 0 {
		fmt.Fprintf(&out, "测算时间 %s 北京时间。", quoteTime(a.AsOf))
	}
	if sports := prematchSports(m, at); sports != "" {
		out.WriteString("\n对位与反证材料：" + sports)
	}
	c.Facts = out.String()
	return c
}

func (c columnContext) prompt() string {
	decision, _ := json.Marshal(struct {
		Direction  string          `json:"direction"`
		SaleStatus string          `json:"saleStatus,omitempty"`
		Single     map[string]bool `json:"singlePlays,omitempty"`
		Pass       map[string]bool `json:"passPlays,omitempty"`
		Source     string          `json:"quoteSource,omitempty"`
		QuoteAt    int64           `json:"quoteAt,omitempty"`
	}{c.Direction, c.SaleStatus, c.SinglePlays, c.PassPlays, c.QuoteSource, c.QuoteAt})
	facts := c.Facts + "\n本场系统记录（非今日入选决定，资格只对应当次记录）：" + string(decision)
	if c.Independent != nil {
		v := *c.Independent
		v.Probabilities = nil
		raw, _ := json.Marshal(v)
		facts += "\n独立球评（未读赔率时形成，允许复核或推翻）：" + string(raw)
		if c.ReadAt > 0 {
			facts += " 形成于北京时间 " + quoteTime(c.ReadAt) + "。"
		}
		if c.Direction != "观察" && v.Direction != "观察" {
			if v.Direction == c.Direction {
				facts += "\n初判和本场测算同向。指出共识最脆弱的环节。"
			} else {
				facts += "\n初判和本场测算不同。说清各自依赖什么，采信哪条证据。"
			}
		}
	} else {
		facts += "\n没有独立初判。不得虚构此前球评、分歧或改口。"
	}
	if len(c.Evidence) == 0 {
		return facts
	}
	return facts + "\n赛前参考新闻摘要：\n" + citedEvidence(c.Evidence, 0)
}

func (c columnContext) sameInputs(other columnContext) bool {
	return c.Facts == other.Facts && c.MatchDate == other.MatchDate && c.QuoteAt == other.QuoteAt && c.QuoteSource == other.QuoteSource &&
		c.SaleStatus == other.SaleStatus && c.RQSource == other.RQSource && reflect.DeepEqual(c.SinglePlays, other.SinglePlays) && reflect.DeepEqual(c.PassPlays, other.PassPlays) &&
		c.Probabilities == other.Probabilities && reflect.DeepEqual(c.Analysis, other.Analysis) &&
		slices.Equal(c.Evidence, other.Evidence) && reflect.DeepEqual(c.SP, other.SP)
}

func (c columnContext) basisText() string {
	// Keep the full published reason, including the fixture evidence after the verdict.
	lead, _ := c.headline()
	return lead + "\n" + c.methodText()
}

func (c columnContext) methodText() string {
	a := c.Analysis
	if a == nil {
		return "按本期赛前记录解读。"
	}
	var text string
	switch a.Method {
	case "M0":
		text = "M0 的概率仅由对应玩法的 SP 经幂法去水得到。战绩、伤停、阵容和国际盘口用于分析对位与反证。"
	case "power":
		text = "本期报价采用幂法去水。"
	case "":
		text = "按本期赛前记录解读。"
	default:
		text = "胜平负采用 " + a.Method + "。"
		if c.RQQuote != "" {
			text += "让球胜平负按让球 SP 单独去水。"
		}
	}
	text += a.Comparison
	if len(a.Sources) > 0 {
		text += "资料来源为" + strings.Join(a.Sources, "、") + "。"
	}
	return text
}

func comparisonLabel(subject string, at int64) string {
	if at <= 0 {
		return "较" + subject
	}
	return "较" + subject + "（北京时间 " + time.UnixMilli(at).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04") + "）"
}

// Earlier reports also embedded comparisons in the article and preview.
// Use the time stored on that edition, never the latest quote or wall clock.
func displayChange(text string, previousAt int64) string {
	if !strings.Contains(text, "上期") && !strings.Contains(text, "本期") {
		return text
	}
	lead := comparisonLabel("上次研判", previousAt)
	if previousAt > 0 {
		stamp := quoteTime(previousAt)
		text = strings.ReplaceAll(text, "较上期"+stamp, lead)
		text = strings.ReplaceAll(text, "较上期"+stamp[6:], lead)
	}
	return strings.NewReplacer("较上期", lead,
		"上期首位为", "上次研判概率最高的是", "本期出现唯一首位", "本次研判已有明确的领先方向",
		"上期专栏", "上次研判", "上期观点", "上次研判的观点", "上期判断", "上次判断",
		"上期", "上次研判", "本期", "本次").Replace(text)
}

// PreviousSP exposes just the last published comparison basis while a new
// article is pending. Never compare different feeds, fixtures or lines.
func (m MatchRecord) PreviousSP() json.RawMessage {
	var c columnContext
	var f marketFlags
	if json.Unmarshal(m.Gossip, &c) != nil || json.Unmarshal(m.Meta, &f) != nil || c.SP == nil ||
		c.KOISO == "" || c.KOISO != m.KOISO || c.MatchDate != m.MatchDate ||
		c.QuoteAt <= 0 || c.At < c.QuoteAt || f.MarketObservedAt <= c.At || !f.QuotedPlays["spf"] ||
		!priced(c.SP[:]) || !priced(m.Odds.SPF[:]) || *c.SP == m.Odds.SPF {
		return nil
	}
	src := f.QuoteSources["spf"]
	if src == "" {
		src = f.Source
	}
	if src == "" || src != c.QuoteSource {
		return nil
	}
	data, _ := json.Marshal(map[string]any{"at": c.At, "spf": c.SP})
	return data
}

// FormatPublishedChange only updates reader-facing prose. Leave stored
// editions, source citations, and inputs used for model comparison untouched.
func FormatPublishedChange(report, meta json.RawMessage) (json.RawMessage, json.RawMessage) {
	review := strings.Contains(string(meta), `"columnReview"`)
	if !review && !strings.Contains(string(report), "上期") && !strings.Contains(string(report), "本期") {
		return report, meta
	}
	var edition map[string]json.RawMessage
	if json.Unmarshal(report, &edition) != nil {
		return report, meta
	}
	if review && edition != nil {
		addColumnReview(edition, meta)
	}
	var previousAt int64
	_ = json.Unmarshal(edition["previousAt"], &previousAt)
	update := func(fields map[string]json.RawMessage, keys ...string) json.RawMessage {
		for _, key := range keys {
			if value, ok := fields[key]; ok {
				fields[key] = json.RawMessage(displayChange(string(value), previousAt))
			}
		}
		body, _ := json.Marshal(fields)
		return body
	}
	if len(meta) > 0 {
		var fields map[string]json.RawMessage
		if json.Unmarshal(meta, &fields) == nil && fields["note"] != nil {
			meta = update(fields, "note")
		}
	}
	return update(edition, "summary", "change", "preview", "tactics", "tacticalKey", "marketCase", "watchFor", "cards", "articles"), meta
}

func (c columnContext) changes(prev columnContext, m MatchRecord) string {
	var parts []string
	old := prev.SP
	prefix := comparisonLabel("上次研判", prev.At)
	if prev.At == 0 {
		old = nil
	}
	if prev.At == 0 && c.QuoteAt > 0 && !m.IsDemo && c.QuoteSource == "" {
		snaps := m.SPSnapshots["spf"]
		if len(snaps) > 1 {
			s := snaps[len(snaps)-2]
			old = &[3]float64{s.SPHome, s.SPDraw, s.SPAway}
			if s.CapturedAt <= 0 || s.CapturedAt >= c.QuoteAt {
				return ""
			}
			prefix = comparisonLabel("上一笔报价", s.CapturedAt)
		}
	}
	if prev.At > 0 && (prev.KOISO != c.KOISO || prev.MatchDate != c.MatchDate) {
		return prefix + "，赛程已调整。"
	}
	sameSource := prev.At == 0 || prev.QuoteSource == c.QuoteSource
	if !sameSource {
		parts = append(parts, "报价来源变化，不比较涨跌")
	} else if old != nil && c.SP != nil {
		for i, v := range *c.SP {
			if v != old[i] {
				parts = append(parts, fmt.Sprintf("%s SP 从 %.2f %s %.2f", columnSides[i], old[i], map[bool]string{true: "升至", false: "降至"}[v > old[i]], v))
			}
		}
	} else if prev.At > 0 && old != nil {
		parts = append(parts, "本次缺少完整胜平负报价")
	} else if prev.At > 0 && c.SP != nil {
		parts = append(parts, fmt.Sprintf("本次取得胜平负 SP %.2f / %.2f / %.2f", c.SP[0], c.SP[1], c.SP[2]))
	}
	if prev.At > 0 {
		if prev.RQSource == c.RQSource && prev.RQQuote != c.RQQuote && c.RQQuote != "" {
			if prev.RQQuote == "" {
				parts = append(parts, "本次取得"+strings.TrimSuffix(c.RQQuote, "。"))
			} else {
				parts = append(parts, strings.TrimSuffix(prev.RQQuote, "。")+" → "+strings.TrimSuffix(c.RQQuote, "。"))
			}
		}
		if a, b := prev.Analysis, c.Analysis; a != nil && b != nil {
			if a.Method != b.Method && a.Method != "" && b.Method != "" {
				parts = append(parts, "测算方法由 "+a.Method+" 切换至 "+b.Method)
			}
			if a.Featured != b.Featured {
				if b.Featured {
					parts = append(parts, "由观察转为精选")
				} else {
					parts = append(parts, "由精选转为观察")
				}
			}
		}
		if prev.Direction != "" && prev.Direction != c.Direction {
			if c.Direction == "观察" {
				parts = append(parts, "胜平负由"+prev.Direction+"领先转为观察")
			} else if prev.Direction == "观察" {
				parts = append(parts, "胜平负概率最高的是"+c.Direction)
			} else {
				parts = append(parts, "胜平负概率最高的方向由"+prev.Direction+"转为"+c.Direction)
			}
		} else if prev.SP != nil && c.SP != nil && prev.Probabilities != c.Probabilities {
			parts = append(parts, "胜平负概率已更新")
		}
		oldAvailability := availability(prev.Facts)
		for _, line := range availability(c.Facts) {
			if !slices.Contains(oldAvailability, line) {
				parts = append(parts, line)
			}
		}
		for i, news := range c.Evidence {
			if !knownNews(prev.Evidence, news) {
				parts = append(parts, fmt.Sprintf("新增报道《%s》[E%d]", news.Title, i+1))
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return prefix + "，" + strings.Join(parts, "，") + "。"
}

func (c columnContext) headline() (string, string) {
	// The stored reason already states the selection and its category.
	var lead string
	if c.Analysis != nil {
		lead = strings.TrimSpace(c.Analysis.Reason)
	}
	p := c.Probabilities
	for i, label := range columnSides {
		if label == c.Direction {
			if lead == "" {
				category := "观察"
				if c.Analysis != nil && c.Analysis.Featured {
					category = "精选"
				}
				lead = fmt.Sprintf("%s %.1f%%，三项最高，列入%s。", label, p[i]*100, category)
			}
			j, k := (i+1)%3, (i+2)%3
			return lead, fmt.Sprintf("另外两项为%s %.1f%%、%s %.1f%%。", columnSides[j], p[j]*100, columnSides[k], p[k]*100)
		}
	}
	if lead == "" {
		lead = "本场列入观察。"
	}
	if c.SP == nil {
		return lead, "胜平负报价尚不完整。"
	}
	return lead, "胜平负各项中，最高概率并列。"
}

func (c *columnContext) compose(rep *providers.LLMReport) {
	clean := c.checkedProse
	counter := clean(rep.Preview)
	if counter == "" && c.Independent != nil && c.Independent.Direction == rep.Verdict {
		counter = clean(c.Independent.Counter)
	}
	rep.MarketCase = clean(rep.MarketCase)
	rep.WatchFor = clean(rep.WatchFor)
	if rep.WatchFor == "" && c.Independent != nil && c.Independent.Direction == rep.Verdict {
		rep.WatchFor = clean(c.Independent.WatchFor)
	}
	rep.TacticalKey = clean(rep.TacticalKey)
	for i := range rep.Tactics {
		rep.Tactics[i] = clean(rep.Tactics[i])
	}
	if rep.TacticalKey == "" {
		rep.TacticalKey = strings.Join(rep.Tactics[:], "")
	}
	if c.Summary == nil {
		c.Summary = &readingSummary{}
	}
	c.Summary.Judgment, c.Summary.Basis, c.Summary.Risk = rep.Verdict, rep.TacticalKey, counter
	c.Summary.MarketCase, c.Summary.WatchFor, c.Summary.Change = rep.MarketCase, rep.WatchFor, c.Change
	rep.Preview = rep.TacticalKey
	for _, line := range []string{rep.MarketCase, counter, rep.WatchFor, c.Change, c.basisText()} {
		if line != "" && !strings.Contains(rep.Preview, line) {
			rep.Preview = strings.TrimSpace(rep.Preview + "\n" + line)
		}
	}
	market := ""
	if c.SP != nil {
		stamp := "本次研判"
		if c.QuoteAt > 0 {
			stamp = "北京时间 " + quoteTime(c.QuoteAt)
		}
		market = fmt.Sprintf("%s，胜平负 SP %.2f / %.2f / %.2f。", stamp, c.SP[0], c.SP[1], c.SP[2])
	}
	market += c.RQQuote
	if market == "" {
		market = "本次研判时，胜平负和让球胜平负均缺少完整报价。"
	}
	if rep.MarketCase != "" {
		market += " " + rep.MarketCase
	}
	basis := c.methodText()
	if rep.WatchFor != "" && !strings.Contains(counter, rep.WatchFor) {
		counter += " " + rep.WatchFor
	}
	anchors := map[string]string{"locker": rep.TacticalKey, "media": market, "analysts": basis, "domestic": strings.TrimSpace(counter) + c.Change}
	for i := range rep.Cards {
		card := &rep.Cards[i]
		card.Sub, card.FullTitle = clean(card.Sub), clean(card.FullTitle)
		if card.FullTitle == "" {
			card.FullTitle = card.CatTitle
		}
		anchor := anchors[card.Key]
		var body []string
		if anchor != "" {
			body = append(body, anchor)
		}
		if card.Key == "locker" {
			for i, t := range rep.Tactics {
				if t != "" && !strings.Contains(anchor, t) {
					body = append(body, [2]string{"主队看点　", "客队看点　"}[i]+t)
				}
			}
		}
		for _, v := range card.FullParagraphs {
			if s := clean(v); s != "" && !strings.Contains(anchor, s) && !slices.Contains(body, s) {
				body = append(body, s)
			}
		}
		if len(body) == 0 {
			body = append(body, basis)
		}
		card.FullParagraphs = body
		items := []providers.GossipItem{{Head: card.CatTitle, Title: card.FullTitle, Body: body[0], Meta: "赛前研判"}}
		for _, it := range card.Items {
			it.Head, it.Title, it.Body, it.Meta = clean(it.Head), clean(it.Title), clean(it.Body), clean(it.Meta)
			if it.Title != "" && it.Body != "" && it.Body != body[0] {
				if refs := evidenceRef.FindAllString(it.Meta, -1); len(refs) > 0 {
					it.Meta = strings.Join(refs, "")
				} else {
					it.Meta = "专栏视角"
				}
				items = append(items, it)
			}
		}
		card.Items = items
	}
}

func hasReportQuote(m MatchRecord) bool {
	var flags marketFlags
	_ = json.Unmarshal(m.Meta, &flags)
	o, q := m.Odds, flags.QuotedPlays
	return (q["spf"] || m.IsDemo && q == nil) && priced(o.SPF[:]) ||
		(q["rq"] || q == nil && flags.OfficialRQ) && m.Hcap != 0 && priced(o.RQ[:]) ||
		q["crs"] && priced(o.CRS[:]) || q["ttg"] && priced(o.TTG[:]) || q["hafu"] && priced(o.HAFU[:])
}

func beforeReportCutoff(m MatchRecord) bool {
	var flags marketFlags
	_ = json.Unmarshal(m.Meta, &flags)
	if m.Settled || (!m.IsDemo && m.ResultCalibrated) || m.Voided || flags.LiveStatus != "" && flags.LiveStatus != "未开赛" {
		return false
	}
	if m.IsDemo {
		return true
	}
	t, err := time.Parse(time.RFC3339, m.KOISO)
	return err == nil && t.After(time.Now())
}

var evidenceRef = regexp.MustCompile("(?i)\\[E[0-9]+\\]|\\bE[0-9]+\\b")

func cleanEvidenceRefs(text string, count int) string {
	return strings.TrimSpace(evidenceRef.ReplaceAllStringFunc(text, func(tag string) string {
		i, err := strconv.Atoi(strings.Trim(tag, "[]Ee"))
		if err != nil || i < 1 || i > count {
			return ""
		}
		return fmt.Sprintf("[E%d]", i)
	}))
}

// Check the same projection as publication, including facts that can change
// independently of odds while the provider is answering.
func (e *Engine) columnCurrent(tx *sql.Tx, m MatchRecord, basis columnContext) (bool, error) {
	var odds, model, meta string
	var ko, date, no string
	var previousAt, quoteAt int64
	err := tx.QueryRow(`SELECT odds_json,model_json,meta_json,ko,match_date,no,league,stage,hcap,settled,result_calibrated,
		coalesce(nullif(trim(home_name),''),?),coalesce(nullif(trim(away_name),''),?),`+voidedSQL+`,
		coalesce(json_extract(gossip_json,'$.at'),0),
		coalesce((SELECT max(captured_at) FROM sp_snapshots WHERE match_id=matches.id AND play='spf'),0)
		FROM matches WHERE id=? AND home=? AND away=?`, m.HomeName, m.AwayName, m.ID, m.Home, m.Away).Scan(&odds, &model, &meta, &ko, &date, &no, &m.League, &m.Stage, &m.Hcap, &m.Settled, &m.ResultCalibrated, &m.HomeName, &m.AwayName, &m.Voided, &previousAt, &quoteAt)
	if err != nil {
		return false, err
	}
	if previousAt != basis.PreviousAt || !m.IsDemo && (ko != m.KO || date != m.MatchDate || no != m.No || basis.SP != nil && quoteAt != basis.QuoteAt) {
		return false, nil
	}
	m.Meta = json.RawMessage(meta)
	if !beforeReportCutoff(m) {
		return false, nil
	}
	if err := json.Unmarshal([]byte(odds), &m.Odds); err != nil {
		return false, err
	}
	if err := json.Unmarshal([]byte(model), &m.Model); err != nil {
		return false, err
	}
	var intel providers.LiveIntelReport
	var highlights string
	err = tx.QueryRow(`SELECT provider,highlights_json,updated_at FROM match_live_intel
		WHERE match_id=? AND provider IN ('public_verified','public_digest','xai_grok')
		ORDER BY cache_date DESC,updated_at DESC LIMIT 1`, m.ID).Scan(&intel.Provider, &highlights, &intel.UpdatedAt)
	if err != nil && err != sql.ErrNoRows {
		return false, err
	}
	m.LiveIntel = nil
	if err == nil {
		_ = json.Unmarshal([]byte(highlights), &intel.Highlights)
		m.LiveIntel = &intel
	}
	return hasReportQuote(m) && basis.sameInputs(columnBasis(m, time.Now())), nil
}

// Only legacy reports stored their copy in meta.note. Never fill gaps in a
// versioned edition from the fixture, whose analysis may already have changed.
const columnSnapshotSQL = `json_insert(CASE WHEN json_type(gossip_json,'$.analysis') IS NULL THEN json_insert(gossip_json,
 '$.tacticalKey',json_extract(meta_json,'$.note.key'),
 '$.preview',json_extract(meta_json,'$.note.preview'),
 '$.tactics',json_extract(meta_json,'$.note.tac')) ELSE gossip_json END,
 '$.articles',json((SELECT json_group_object(card_key,json_object('title',title,'paragraphs',json(paragraphs_json))) FROM match_card_articles WHERE match_id=matches.id)))`

func archiveColumn(tx *sql.Tx, m MatchRecord) error {
	_, err := tx.Exec(`INSERT INTO match_report_history(match_id,published_at,report_json)
 SELECT id,coalesce(json_extract(gossip_json,'$.at'),0),`+columnSnapshotSQL+`
 FROM matches WHERE id=? AND llm_generated=1 AND json_array_length(gossip_json,'$.cards')>0`, m.ID)
	return err
}

func (e *Engine) ColumnHistory(ctx context.Context, matchID int) ([]json.RawMessage, error) {
	// A superseded edition stays on the fixture until the next publication.
	// Read both locations in one SQLite snapshot so a concurrent publication
	// cannot make the same edition appear twice or disappear.
	rows, err := e.Store.DB.QueryContext(ctx, `
 SELECT report_json, meta, odds, model, day, ko, hcap FROM (
   SELECT published_at, report_json, '' AS meta, '' AS odds, '' AS model, '' AS day, '' AS ko, 0 AS hcap
     FROM match_report_history WHERE match_id=?1
   UNION ALL
   SELECT coalesce(json_extract(gossip_json,'$.at'),0),`+columnSnapshotSQL+`,meta_json,odds_json,model_json,match_date,ko,hcap
     FROM matches WHERE id=?1 AND id>=?2 AND match_date<>'' AND llm_generated=1
       AND settled=0 AND `+voidedSQL+`=0 AND json_array_length(gossip_json,'$.cards')>0
 ) ORDER BY published_at DESC`, matchID, firstLiveMatchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reports := []json.RawMessage{}
	for rows.Next() {
		var raw, meta, odds, model string
		var m MatchRecord
		if err := rows.Scan(&raw, &meta, &odds, &model, &m.MatchDate, &m.KO, &m.Hcap); err != nil {
			return nil, err
		}
		if meta != "" {
			projectMatchSchedule(&m, nil)
			m.LLMGenerated, m.Gossip, m.Meta = true, json.RawMessage(raw), json.RawMessage(meta)
			if json.Unmarshal([]byte(odds), &m.Odds) != nil || json.Unmarshal([]byte(model), &m.Model) != nil || !m.OutdatedColumn() {
				continue
			}
		}
		display, _ := FormatPublishedChange(json.RawMessage(raw), nil)
		reports = append(reports, display)
	}
	return reports, rows.Err()
}
