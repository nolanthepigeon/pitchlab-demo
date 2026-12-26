package service

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
)

// Keep the original prose and paragraph breaks. A citation outside this
// edition invalidates only the statement that relies on it.
func explanation(raw string, count int) string {
	return checkSentences(raw, count, nil)
}

// Money and model adjustments belong to the program. Football statistics can
// also contain decimals and percentages, so check those against the source.
var (
	programNumber   = regexp.MustCompile(`(?i)[¥￥]\s*\d|(?:\bSP|赔率|报价|返奖率|胜率|概率)[^\d，。]{0,8}\d|\d+(?:\.\d+)?\s*(?:个百分点|元|倍|成)`)
	programClaim    = regexp.MustCompile(`(?i)(?:模型|M[0-8]|系统概率)[^，。]*(?:上调|下调|调高|调低|加权|扣分|提高了|降低了)|(?:上调|下调|调高|调低)[^，。]*(?:模型|M[0-8])|(?:今日优选|本轮|今日)(?:已|暂|正式|没有|不|未)*(?:入选|选中|推荐|空仓|发布方案)|(?:建议|应该|可以|务必)(?:加码|加注|加仓|追损|翻倍)`)
	footballNumber  = regexp.MustCompile(`\d+(?:\.\d+)?\s*[%％]|\d+\.\d+|\d+(?:\s*[-:∶：比–]\s*\d+)+`)
	normalizeNumber = strings.NewReplacer("∶", ":", "：", ":", "比", ":", "-", ":", "–", ":", "％", "%", " ", "")
	absence         = regexp.MustCompile(`(?:确认|确定|已|将|本场)(?:因伤)?(?:缺阵|缺席|停赛|无缘出场)|因伤缺阵`)
	conditional     = regexp.MustCompile(`如果|若|假如|能否|是否|一旦|可能|尚未|未确认|假设`)
	sentenceEnd     = regexp.MustCompile(`[。！？!?\n]`)
	clauseEnd       = regexp.MustCompile(`[，；;,]`)
)

func footballNumbers(s string) []string {
	var numbers []string
	for _, token := range footballNumber.FindAllString(s, -1) {
		n := normalizeNumber.Replace(token)
		// A formation or a date is not a score.
		if strings.Count(n, ":") < 2 {
			numbers = append(numbers, n)
		}
	}
	return numbers
}

func (c columnContext) supports(clause string) bool {
	if programNumber.MatchString(clause) || programClaim.MatchString(clause) ||
		c.Independent == nil && (strings.Contains(clause, "独立初判") || strings.Contains(clause, "独立球评")) ||
		c.PreviousAt == 0 && (strings.Contains(clause, "上次研判") || strings.Contains(clause, "上期研判")) {
		return false
	}
	support := footballFacts(c.Facts)
	if support == "" && !strings.Contains(c.Facts, "本期研判") {
		support = c.Facts
	}
	// A citation binds this assertion to the cited extract, not any other
	// number in the same article. In particular, never match an SP as a goal average.
	if refs := evidenceRef.FindAllString(clause, -1); len(refs) > 0 {
		support = ""
		for _, ref := range refs {
			var n int
			fmt.Sscanf(ref, "[E%d]", &n)
			if n < 1 || n > len(c.Evidence) {
				return false
			}
			item := c.Evidence[n-1]
			if strings.TrimSpace(item.Title+item.Excerpt) == "" {
				return false
			}
			support += "\n" + item.Title + " " + item.Excerpt
		}
	}
	if absence.MatchString(clause) && !conditional.MatchString(clause) {
		if !absence.MatchString(support) {
			return false
		}
		for line := range strings.SplitSeq(support, "\n") {
			_, injury, ok := strings.Cut(line, "队伤停 ")
			if name, _, doubt := strings.Cut(injury, " 出战待定"); ok && doubt && name != "" && strings.Contains(clause, name) {
				return false
			}
		}
	}
	if numbers := footballNumbers(clause); len(numbers) > 0 {
		// The model is never asked for another prediction. A pasted score
		// footer can coincide with a real score from an unrelated match.
		if strings.Contains(clause, "比分预测") || strings.Contains(clause, "预测比分") {
			return false
		}
		known := footballNumbers(support)
		for _, number := range numbers {
			if !slices.Contains(known, number) {
				return false
			}
		}
	}
	return true
}

func (c columnContext) checkedProse(raw string) string {
	return checkSentences(raw, len(c.Evidence), c.supports)
}

// Keep punctuation for surviving clauses. Never split a decimal, score or
// formation. The legacy reference-only path validates whole sentences.
func checkSentences(raw string, count int, supported func(string) bool) string {
	var out strings.Builder
	valid := func(s string) bool {
		for _, ref := range evidenceRef.FindAllString(s, -1) {
			if cleanEvidenceRefs(ref, count) == "" {
				return false
			}
		}
		return supported == nil || supported(cleanEvidenceRefs(s, count))
	}
	start := 0
	for _, end := range append(sentenceEnd.FindAllStringIndex(raw, -1), []int{len(raw), len(raw)}) {
		line, stop := raw[start:end[0]], raw[end[0]:end[1]]
		start = end[1]
		if supported == nil {
			if valid(line) {
				out.WriteString(line + stop)
			}
			continue
		}
		pos, wrote := 0, false
		separator := ""
		for _, split := range append(clauseEnd.FindAllStringIndex(line, -1), []int{len(line), len(line)}) {
			clause := line[pos:split[0]]
			if strings.TrimSpace(clause) != "" && valid(clause) {
				if wrote {
					out.WriteString(separator)
				}
				out.WriteString(clause)
				wrote = true
			}
			separator, pos = line[split[0]:split[1]], split[1]
		}
		if wrote || stop == "\n" {
			out.WriteString(stop)
		}
	}
	return cleanEvidenceRefs(out.String(), count)
}

func appendPlanComment(diag *providers.PlanDiagnosis, ai *providers.PlanDiagnosis, materials ...columnContext) bool {
	added := false
	clean := func(text string) string {
		return checkSentences(text, len(diag.IntelEvidence), func(clause string) bool {
			c := columnContext{Evidence: diag.IntelEvidence}
			offset := 0
			for _, match := range materials {
				named := false
				for _, name := range match.teams {
					named = named || name != "" && strings.Contains(clause, name)
				}
				if named || len(materials) == 1 {
					c.Facts += "\n" + footballFacts(match.Facts)
					for _, ref := range evidenceRef.FindAllString(clause, -1) {
						var n int
						fmt.Sscanf(ref, "[E%d]", &n)
						if n <= offset || n > offset+len(match.Evidence) {
							return false
						}
					}
				}
				offset += len(match.Evidence)
			}
			for _, leg := range diag.Selections {
				option, _, _ := strings.Cut(leg, "，SP ")
				c.Facts += "\n" + option
			}
			return c.supports(clause)
		})
	}
	if s := clean(ai.Summary); s != "" && !strings.Contains(diag.Summary, s) {
		diag.Summary += "\n" + s
		added = true
	}
	for _, risk := range ai.RiskPoints {
		if s := clean(risk); s != "" && !strings.Contains(diag.Summary, s) && !slices.Contains(diag.RiskPoints, s) {
			diag.RiskPoints = append(diag.RiskPoints, s)
			added = true
		}
	}
	return added
}

// preparePlanLeg has already checked the option and fixed the handicap and SP.
func selectedOption(l quant.Leg) string {
	switch l.Play {
	case "spf":
		return "全场胜平负·" + []string{"主胜", "平局", "客胜"}[l.Opt]
	case "rq":
		return fmt.Sprintf("让球胜平负·%s（主队全场进球数 %+d 后与客队比较）", quant.RQOpts[l.Opt], *l.Hcap)
	case "ttg":
		return "全场双方总进球·" + quant.TTGOpts[l.Opt]
	case "hafu":
		return "半全场·" + quant.HAFUOpts[l.Opt]
	default:
		return "全场比分·" + quant.CRSOpts[l.Opt]
	}
}

// Use exactly the expanded combinations and per-note rounding used by settlement.
func planNoteText(legs []quant.Leg, info quant.PlanSummary, multiple int) []string {
	rows := make([]string, 0, len(info.Notes))
	// Only distinct singles from one market on one match are mutually exclusive.
	exclusive := len(legs) > 1 && len(info.Notes) == len(legs)
	seen := map[int]bool{}
	for _, l := range legs {
		exclusive = exclusive && l.M == legs[0].M && l.Play == legs[0].Play && !seen[l.Opt]
		seen[l.Opt] = true
	}
	for i, note := range info.Notes {
		units := multiple
		if len(note) == 1 && legs[note[0]].Mult > 0 {
			units = legs[note[0]].Mult
		}
		var options []string
		var prices []float64
		for _, j := range note {
			options = append(options, fmt.Sprintf("选项%d", j+1))
			prices = append(prices, legs[j].SP)
		}
		stake := float64(2 * units)
		prize := quant.FixedPrize(stake, prices...)
		line := fmt.Sprintf("第%d注 %s，投入 ¥%.0f，该注命中回款 ¥%.2f", i+1, strings.Join(options, " × "), stake, prize)
		if exclusive && len(note) == 1 && prize < info.Stake {
			line += fmt.Sprintf("，%s命中时整单仍亏 ¥%.2f", selectedOption(legs[note[0]]), info.Stake-prize)
		}
		rows = append(rows, line)
	}
	return rows
}
