package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"pitchlab/internal/providers"
)

// Build A without even constructing a pricing prompt. Free-form news can
// contain bookmaker tips, so it is provided, with its sources, only to B.
func (e *Engine) footballInput(m MatchRecord, at time.Time) string {
	if m.IsDemo {
		return ""
	}
	details := matchMaterials(m, at, false)
	if details == "" {
		return ""
	}
	return fmt.Sprintf("比赛 %s %s %s，主队 %s，客队 %s。最近比赛按距开赛时间由近到远列出。%s", m.No, m.League, m.KOISO, m.HomeName, m.AwayName, details)
}

func (e *Engine) readFootball(ctx context.Context, m MatchRecord, settings providers.LLMSettings, input string, force bool) (*providers.FootballView, int64, error) {
	if input == "" {
		return nil, 0, nil
	}
	var last int64
	var oldInput, model, raw string
	err := e.Store.DB.QueryRowContext(ctx, "SELECT read_at,facts,model,reading_json FROM football_readings WHERE match_id=? ORDER BY read_at DESC LIMIT 1", m.ID).Scan(&last, &oldInput, &model, &raw)
	if err != nil && err != sql.ErrNoRows {
		return nil, 0, err
	}
	if !force && model == settings.EffectiveModel() && oldInput == input {
		var v providers.FootballView
		if json.Unmarshal([]byte(raw), &v) == nil && v.Direction != "" {
			v.Probabilities = nil
			return &v, last, nil
		}
	}
	v, err := e.LLM.GenerateFootballView(ctx, settings, input)
	if err != nil {
		return nil, 0, err
	}
	if v == nil {
		return nil, 0, fmt.Errorf("缺少独立球评")
	}
	blind := columnContext{Facts: input}
	v.Matchup, v.Counter, v.WatchFor = blind.checkedProse(v.Matchup), blind.checkedProse(v.Counter), blind.checkedProse(v.WatchFor)
	if v.Direction != "观察" && v.Matchup == "" {
		return nil, 0, fmt.Errorf("独立球评缺少可核对的依据")
	}
	at := max(time.Now().UnixMilli(), last+1)
	if !beforeKickoff(m, time.UnixMilli(at)) {
		return nil, 0, nil
	}
	// Record the unexposed estimate before a market-aware request can influence it.
	val, err := json.Marshal(v)
	if err != nil {
		return nil, 0, err
	}
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO football_readings(match_id,read_at,model,facts,reading_json) VALUES(?,?,?,?,?)", m.ID, at, settings.EffectiveModel(), input, string(val))
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	v.Probabilities = nil
	return v, at, nil
}

func revisionContext(old columnEdition, basis columnContext) string {
	var s strings.Builder
	if basis.Change != "" {
		fmt.Fprintf(&s, "\n记录变动（旧值只作比较）%s", basis.Change)
	}
	if old.At > 0 && old.KOISO == basis.KOISO && old.MatchDate == basis.MatchDate && old.Verdict != "" {
		// Never transfer a reference number from one edition to another.
		fmt.Fprintf(&s, "\n本场上次研判（北京时间 %s）观点为%s。旧稿对位与核验条件仅供比较，不作新证据：%s %s", quoteTime(old.At), old.Verdict, cleanEvidenceRefs(old.TacticalKey, 0), cleanEvidenceRefs(old.WatchFor, 0))
		if basis.sameFootball(old.columnContext) {
			fmt.Fprintf(&s, "\n本次球队材料未变。保留原足球判断 %s，只复核有变化的市场依据，不能因价格或资格改判。", old.Verdict)
		} else {
			s.WriteString("\n先核对改变的前提，交代新证据如何推翻或不足以推翻上次判断。")
		}
	}
	return s.String()
}

func (c columnContext) sameFootball(old columnContext) bool {
	return footballFacts(c.Facts) == footballFacts(old.Facts) && len(c.Evidence) == len(old.Evidence) &&
		!slices.ContainsFunc(c.Evidence, func(n providers.LiveIntelHighlight) bool { return !knownNews(old.Evidence, n) })
}

func (c *columnContext) editorialChange(old columnEdition, verdict string) {
	if verdict != "" && old.At > 0 && old.Verdict != "" && old.MatchDate == c.MatchDate && old.KOISO == c.KOISO {
		c.Summary = &readingSummary{PreviousJudgment: old.Verdict, JudgmentChanged: old.Verdict != verdict}
		if old.Verdict == verdict {
			if c.Change != "" {
				c.Change += "研判维持" + verdict + "。"
			}
			return
		}
		if c.Change == "" {
			c.Change = comparisonLabel("上次研判", old.At) + "，"
		}
		if c.sameFootball(old.columnContext) && old.At == c.PreviousAt {
			c.Change += "球队资料未变，复核意见有变化。"
		}
		c.Change += fmt.Sprintf("AI 观点由%s转为%s。", old.Verdict, verdict)
	}
}
