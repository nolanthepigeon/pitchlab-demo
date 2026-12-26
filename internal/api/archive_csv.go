package api

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"pitchlab/internal/service"
)

func csvText(s string) string {
	// Excel trims whitespace/control prefixes before deciding a cell is a formula.
	t := strings.TrimLeftFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) })
	if t != "" && strings.ContainsRune("=+-@＝＋－＠", []rune(t)[0]) {
		return "'" + s
	}
	if strings.HasPrefix(t, "0") || strings.Contains(t, ":") {
		return "\t" + s
	}
	return s
}
func csvTime(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).In(time.FixedZone("北京时间", 8*3600)).Format("2006-01-02 15:04:05.000")
}
func csvVersion(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return strconv.FormatInt(ms, 10)
}
func csvHit(hit *bool) string {
	if hit == nil {
		return ""
	}
	if *hit {
		return "命中"
	}
	return "未中"
}
func csvAmount(amount *float64) string {
	if amount == nil {
		return ""
	}
	return fmt.Sprintf("%.2f", *amount)
}
func csvBoard(prices []float64, line *int) string {
	var parts []string
	if line != nil {
		parts = append(parts, fmt.Sprintf("让球%+d", *line))
	}
	for _, p := range prices {
		parts = append(parts, fmt.Sprintf("%.2f", p))
	}
	return strings.Join(parts, " / ")
}

func writeArchiveCSV(w io.Writer, data service.Archive) {
	_, _ = io.WriteString(w, "\ufeff")
	c := csv.NewWriter(w)
	c.UseCRLF = true
	defer c.Flush()
	_ = c.Write([]string{"行类型", "视角", "计入统计", "单号", "竞彩日", "场次ID", "编号", "联赛", "主队", "客队", "开球时间（北京）", "发布或保存时间（北京）", "版本（毫秒）", "当时主判", "候选比分", "主判命中", "比分命中", "玩法选项", "SP", "过关方式", "倍数", "投入", "半场", "全场", "回款", "净额", "状态", "结算时间（北京）", "说明", "更正记录", "报价来源", "前次采集时间（北京）", "前次SP", "关联研判时间（北京）", "主判样本数", "主判命中数", "比分样本数", "比分命中数"})
	kinds := map[string]string{"report": "系统研判", "market": "盘口异动", "match": "本场策略", "daily": "今日策略模拟", "observe": "观察", "empty": "空仓", "saved": "个人单据"}
	for _, it := range data.Items {
		kind := kinds[it.Kind]
		if it.Kind == "match" && data.Category == "review" {
			kind = "赛事复盘"
		}
		var cells [13][]string
		appendFixture := func(m service.ArchiveFixture, a service.ArchiveCall, play, sp string) {
			ko, _ := time.Parse(time.RFC3339, m.KOISO)
			id := ""
			if m.MatchID > 0 {
				id = strconv.Itoa(m.MatchID)
			}
			for i, v := range []string{m.Date, id, m.No, m.League, m.Home, m.Away, csvTime(ko.UnixMilli()), a.Verdict, play, sp, m.HT, m.FT, csvTime(a.Version)} {
				cells[i] = append(cells[i], v)
			}
		}
		var hits, scoreHits, scores, versions, reasons []string
		var samples, hitsN, scoreSamples, scoreHitsN int
		tally := func(a service.ArchiveCall) {
			if a.Hit != nil {
				samples++
				if *a.Hit {
					hitsN++
				}
			}
			if a.ScoreHit != nil {
				scoreSamples++
				if *a.ScoreHit {
					scoreHitsN++
				}
			}
		}
		if len(it.Legs) == 0 {
			if it.Counted {
				tally(it.ArchiveCall)
			}
			appendFixture(it.ArchiveFixture, it.ArchiveCall, it.Play, csvBoard(it.Prices, it.Hcap))
		} else {
			for _, l := range it.Legs {
				sp := ""
				if l.SP > 1 {
					sp = fmt.Sprintf("%.2f", l.SP)
				}
				label := l.Play + " " + l.Label
				if l.Mult > 0 {
					label += fmt.Sprintf(" ×%d", l.Mult)
				}
				appendFixture(l.ArchiveFixture, l.ArchiveCall, label, sp)
				if it.Kind == "saved" {
					if l.Counted {
						tally(l.ArchiveCall)
					}
					hits = append(hits, csvHit(l.Hit))
					scoreHits = append(scoreHits, csvHit(l.ScoreHit))
					scores = append(scores, strings.Join(l.Scores, "/"))
					versions = append(versions, csvVersion(l.Version))
					if l.Reason != "" {
						reasons = append(reasons, l.No+" "+l.Reason)
					}
				}
			}
		}
		join := func(v []string) string { return strings.Join(v, " | ") }
		cell := func(i int) string { return csvText(join(cells[i])) }
		hit, scoreHit, score, version := csvHit(it.Hit), csvHit(it.ScoreHit), strings.Join(it.Scores, "/"), csvVersion(it.Version)
		if it.Kind == "saved" {
			hit, scoreHit, score, version = join(hits), join(scoreHits), join(scores), join(versions)
		}
		mult, stake := "", ""
		if it.Multiple > 0 {
			mult = strconv.Itoa(it.Multiple)
		}
		if it.Stake > 0 {
			stake = csvAmount(&it.Stake)
		}
		counted := "否"
		if it.Counted {
			counted = "是"
		}
		if it.Reason != "" && (len(reasons) == 0 || it.Status == "cancelled") {
			reasons = append(reasons, it.Reason)
		}
		if !it.Locked && (it.Kind == "daily" || it.Kind == "empty" || it.Kind == "observe") {
			reasons = append(reasons, it.Changes...)
		}
		link := ""
		if it.Kind == "saved" || it.Kind == "report" {
			link = cell(12)
		}
		_ = c.Write([]string{kind, data.View, counted, csvText(it.BetID), cell(0), cell(1), cell(2), cell(3), cell(4), cell(5), cell(6), csvTime(it.At), version, cell(7), csvText(score), hit, scoreHit, cell(8), cell(9), csvText(join(it.Passes)), mult, stake, cell(10), cell(11), csvAmount(it.Payout), csvAmount(it.Net), csvText(it.Status), csvTime(it.SettledAt), csvText(join(reasons)), csvText(join(it.Corrections)), csvText(it.Source), csvTime(it.PreviousAt), csvBoard(it.PreviousPrices, it.PreviousHcap), link, strconv.Itoa(samples), strconv.Itoa(hitsN), strconv.Itoa(scoreSamples), strconv.Itoa(scoreHitsN)})
	}
}
