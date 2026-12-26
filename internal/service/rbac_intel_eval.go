package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"pitchlab/internal/db"
	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
)

var ErrEvalQuotaExhausted = errors.New("今日免费及付费 AI 评估次数已用完")

// ---------- Membership Tiers & RBAC ----------

func resolveUserTierTx(tx *sql.Tx, tierID string) db.MembershipTier {
	var defTier, matched db.MembershipTier
	var hasDef, hasMatched bool
	rows, err := tx.Query(`SELECT id, name, badge_color, description, daily_eval_quota, perms_json, is_default, sort_order, created_at, updated_at
		FROM membership_tiers ORDER BY sort_order ASC, created_at ASC`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var t db.MembershipTier
			var pj string
			var isDef int
			if err := rows.Scan(&t.ID, &t.Name, &t.BadgeColor, &t.Description, &t.DailyEvalQuota, &pj, &isDef, &t.SortOrder, &t.CreatedAt, &t.UpdatedAt); err == nil {
				t.IsDefault = isDef != 0
				_ = json.Unmarshal([]byte(pj), &t.Permissions)
				if t.IsDefault && !hasDef {
					defTier = t
					hasDef = true
				}
				if !hasDef {
					defTier = t
				}
				if t.ID == tierID {
					matched = t
					hasMatched = true
				}
			}
		}
	}
	if !hasDef {
		defs := db.DefaultMembershipTiers()
		defTier = defs[0]
	}
	if !hasMatched {
		return defTier
	}
	return matched
}

func (e *Engine) ListTiers(ctx context.Context) ([]db.MembershipTier, error) {
	rows, err := e.Store.DB.QueryContext(ctx, `SELECT id, name, badge_color, description, daily_eval_quota, perms_json, is_default, sort_order, created_at, updated_at
		FROM membership_tiers ORDER BY sort_order ASC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []db.MembershipTier{}
	for rows.Next() {
		var t db.MembershipTier
		var pj string
		var isDef int
		if err := rows.Scan(&t.ID, &t.Name, &t.BadgeColor, &t.Description, &t.DailyEvalQuota, &pj, &isDef, &t.SortOrder, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.IsDefault = isDef != 0
		_ = json.Unmarshal([]byte(pj), &t.Permissions)
		out = append(out, t)
	}
	return out, rows.Err()
}

func normalizeTier(t db.MembershipTier) (db.MembershipTier, error) {
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		return t, fmt.Errorf("%w: 请填写会员等级名称", ErrBadRequest)
	}
	t.BadgeColor = strings.TrimSpace(t.BadgeColor)
	if t.BadgeColor == "" {
		t.BadgeColor = "#38bdf8"
	}
	t.Description = strings.TrimSpace(t.Description)
	if t.DailyEvalQuota < 0 {
		t.DailyEvalQuota = 0
	}
	if t.DailyEvalQuota > 1000 {
		t.DailyEvalQuota = 1000
	}
	return t, nil
}

func (e *Engine) CreateTier(ctx context.Context, t db.MembershipTier) (db.MembershipTier, error) {
	t, err := normalizeTier(t)
	if err != nil {
		return t, err
	}
	if strings.TrimSpace(t.ID) == "" {
		t.ID = newID("tier_")
	}
	now := time.Now().UnixMilli()
	t.CreatedAt = now
	t.UpdatedAt = now
	pj, _ := json.Marshal(t.Permissions)
	defInt := 0
	if t.IsDefault {
		defInt = 1
	}
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		if t.SortOrder == 0 {
			var maxSort int
			_ = tx.QueryRow(`SELECT COALESCE(MAX(sort_order), 0) FROM membership_tiers`).Scan(&maxSort)
			t.SortOrder = maxSort + 10
		}
		if t.IsDefault {
			_, _ = tx.Exec(`UPDATE membership_tiers SET is_default=0`)
		}
		_, err := tx.Exec(`INSERT INTO membership_tiers(id, name, badge_color, description, daily_eval_quota, perms_json, is_default, sort_order, created_at, updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?)`,
			t.ID, t.Name, t.BadgeColor, t.Description, t.DailyEvalQuota, string(pj), defInt, t.SortOrder, now, now)
		return err
	})
	return t, err
}

func (e *Engine) UpdateTier(ctx context.Context, id string, t db.MembershipTier) (db.MembershipTier, error) {
	t, err := normalizeTier(t)
	if err != nil {
		return t, err
	}
	t.ID = id
	now := time.Now().UnixMilli()
	t.UpdatedAt = now
	pj, _ := json.Marshal(t.Permissions)
	defInt := 0
	if t.IsDefault {
		defInt = 1
	}
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		if t.IsDefault {
			_, _ = tx.Exec(`UPDATE membership_tiers SET is_default=0 WHERE id<>?`, id)
		}
		res, err := tx.Exec(`UPDATE membership_tiers SET name=?, badge_color=?, description=?, daily_eval_quota=?, perms_json=?, is_default=?, sort_order=?, updated_at=? WHERE id=?`,
			t.Name, t.BadgeColor, t.Description, t.DailyEvalQuota, string(pj), defInt, t.SortOrder, now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
	return t, err
}

func (e *Engine) DeleteTier(ctx context.Context, id string) error {
	now := time.Now().UnixMilli()
	return e.Store.Tx(ctx, func(tx *sql.Tx) error {
		var total int
		if err := tx.QueryRow(`SELECT COUNT(1) FROM membership_tiers`).Scan(&total); err != nil {
			return err
		}
		if total <= 1 {
			return fmt.Errorf("%w: 系统至少需保留 1 个会员等级", ErrBadRequest)
		}
		var isDef int
		if err := tx.QueryRow(`SELECT is_default FROM membership_tiers WHERE id=?`, id).Scan(&isDef); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		var fallbackID string
		_ = tx.QueryRow(`SELECT id FROM membership_tiers WHERE id<>? ORDER BY is_default DESC, sort_order ASC LIMIT 1`, id).Scan(&fallbackID)
		if _, err := tx.Exec(`DELETE FROM membership_tiers WHERE id=?`, id); err != nil {
			return err
		}
		if isDef != 0 && fallbackID != "" {
			_, _ = tx.Exec(`UPDATE membership_tiers SET is_default=1, updated_at=? WHERE id=?`, now, fallbackID)
		}
		if fallbackID != "" {
			if _, err := tx.Exec(`UPDATE users SET pass_tier_id='' WHERE pass_tier_id=?`, id); err != nil {
				return err
			}
			_, _ = tx.Exec(`UPDATE users SET tier_id=?, updated_at=? WHERE tier_id=?`, fallbackID, now, id)
			_, _ = tx.Exec(`UPDATE packages SET tier_id='' WHERE tier_id=?`, id)
		}
		return nil
	})
}

func (e *Engine) AdminSetUserTier(ctx context.Context, uid, tierID, subUntil string, evalCredits *int) (*UserState, error) {
	tierID = strings.TrimSpace(tierID)
	if tierID == "" {
		return nil, fmt.Errorf("%w: 请选择目标会员等级", ErrBadRequest)
	}
	now := time.Now().UnixMilli()
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		var isDef int
		var tierName string
		if err := tx.QueryRow(`SELECT name, is_default FROM membership_tiers WHERE id=?`, tierID).Scan(&tierName, &isDef); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: 目标会员等级不存在", ErrBadRequest)
			}
			return err
		}
		var curLevel int
		var curSub string
		var curCredits int
		if err := tx.QueryRow(`SELECT level, sub_until, eval_credits FROM users WHERE id=? AND role='user'`, uid).Scan(&curLevel, &curSub, &curCredits); err != nil {
			return ErrNotFound
		}
		newLevel := 1
		if isDef != 0 {
			newLevel = 0
		} else if tierID == "tier_vip" {
			newLevel = 2
		}
		nextSub := curSub
		if subUntil != "__keep__" {
			nextSub = strings.TrimSpace(subUntil)
		}
		nextCredits := curCredits
		if evalCredits != nil && *evalCredits >= 0 {
			nextCredits = *evalCredits
		}
		if _, err := tx.Exec(`UPDATE users SET tier_id=?, level=?, sub_until=?, eval_credits=?, updated_at=? WHERE id=?`,
			tierID, newLevel, nextSub, nextCredits, now, uid); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,?,0,?)`,
			uid, fmt.Sprintf("管理员调整会员等级为「%s」", tierName), now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return e.GetUserState(ctx, uid)
}

// ---------- Custom External Intel Sources & Cached Live Intel ----------

func (e *Engine) ListIntelSources(ctx context.Context, onlyEnabled bool) ([]db.IntelSource, error) {
	q := `SELECT id, name, source_type, value, note, enabled, sort_order, created_at, updated_at FROM intel_sources`
	if onlyEnabled {
		q += ` WHERE enabled=1`
	}
	q += ` ORDER BY sort_order ASC, created_at ASC`
	rows, err := e.Store.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []db.IntelSource{}
	for rows.Next() {
		var s db.IntelSource
		var en int
		if err := rows.Scan(&s.ID, &s.Name, &s.SourceType, &s.Value, &s.Note, &en, &s.SortOrder, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		s.Enabled = en != 0
		out = append(out, s)
	}
	return out, rows.Err()
}

func normalizeIntelSource(s db.IntelSource) (db.IntelSource, error) {
	s.Name = strings.TrimSpace(s.Name)
	s.SourceType = strings.ToLower(strings.TrimSpace(s.SourceType))
	s.Value = strings.TrimSpace(s.Value)
	s.Note = strings.TrimSpace(s.Note)
	if s.Name == "" {
		return s, fmt.Errorf("%w: 请填写信息源名称", ErrBadRequest)
	}
	if s.SourceType != "website" && s.SourceType != "x_handle" && s.SourceType != "rss" {
		return s, fmt.Errorf("%w: 来源类型必须为 website / x_handle / rss", ErrBadRequest)
	}
	if s.Value == "" {
		return s, fmt.Errorf("%w: 请填写信息源地址或 X 账号", ErrBadRequest)
	}
	if s.SourceType == "website" || s.SourceType == "rss" {
		if _, err := providers.ValidatePublicURL(s.Value); err != nil {
			return s, fmt.Errorf("%w: %v", ErrBadRequest, err)
		}
	} else if s.SourceType == "x_handle" {
		h := providers.NormalizeXHandle(s.Value)
		if h == "" {
			return s, fmt.Errorf("%w: 无效的 X/Twitter 账号名", ErrBadRequest)
		}
		s.Value = "@" + h
	}
	return s, nil
}

func (e *Engine) CreateIntelSource(ctx context.Context, s db.IntelSource) (db.IntelSource, error) {
	s, err := normalizeIntelSource(s)
	if err != nil {
		return s, err
	}
	if strings.TrimSpace(s.ID) == "" {
		s.ID = newID("src_")
	}
	now := time.Now().UnixMilli()
	s.CreatedAt = now
	s.UpdatedAt = now
	en := 0
	if s.Enabled {
		en = 1
	}
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		if s.SortOrder == 0 {
			var maxSort int
			_ = tx.QueryRow(`SELECT COALESCE(MAX(sort_order), 0) FROM intel_sources`).Scan(&maxSort)
			s.SortOrder = maxSort + 10
		}
		_, err := tx.Exec(`INSERT INTO intel_sources(id, name, source_type, value, note, enabled, sort_order, created_at, updated_at)
			VALUES(?,?,?,?,?,?,?,?,?)`,
			s.ID, s.Name, s.SourceType, s.Value, s.Note, en, s.SortOrder, now, now)
		return err
	})
	return s, err
}

func (e *Engine) UpdateIntelSource(ctx context.Context, id string, s db.IntelSource) (db.IntelSource, error) {
	s, err := normalizeIntelSource(s)
	if err != nil {
		return s, err
	}
	s.ID = id
	now := time.Now().UnixMilli()
	s.UpdatedAt = now
	en := 0
	if s.Enabled {
		en = 1
	}
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE intel_sources SET name=?, source_type=?, value=?, note=?, enabled=?, sort_order=?, updated_at=? WHERE id=?`,
			s.Name, s.SourceType, s.Value, s.Note, en, s.SortOrder, now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
	return s, err
}

func (e *Engine) DeleteIntelSource(ctx context.Context, id string) error {
	return e.Store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`DELETE FROM intel_sources WHERE id=?`, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (e *Engine) GetCachedMatchLiveIntel(ctx context.Context, matchID int, cacheDate string) (*providers.LiveIntelReport, error) {
	var rep providers.LiveIntelReport
	var injJ, hiJ, citJ string
	var err error
	if cacheDate != "" {
		err = e.Store.DB.QueryRowContext(ctx, `SELECT match_id, cache_date, provider, summary, home_status, away_status, injuries_json, highlights_json, citations_json, updated_at
			FROM match_live_intel WHERE match_id=? AND cache_date=?`, matchID, cacheDate).Scan(
			&rep.MatchID, &rep.CacheDate, &rep.Provider, &rep.Summary, &rep.HomeStatus, &rep.AwayStatus, &injJ, &hiJ, &citJ, &rep.UpdatedAt,
		)
	} else {
		err = e.Store.DB.QueryRowContext(ctx, `SELECT match_id, cache_date, provider, summary, home_status, away_status, injuries_json, highlights_json, citations_json, updated_at
			FROM match_live_intel WHERE match_id=? ORDER BY cache_date DESC, updated_at DESC LIMIT 1`, matchID).Scan(
			&rep.MatchID, &rep.CacheDate, &rep.Provider, &rep.Summary, &rep.HomeStatus, &rep.AwayStatus, &injJ, &hiJ, &citJ, &rep.UpdatedAt,
		)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !providers.GroundedIntelProvider(rep.Provider) {
		return nil, nil
	}
	_ = json.Unmarshal([]byte(injJ), &rep.Injuries)
	_ = json.Unmarshal([]byte(hiJ), &rep.Highlights)
	_ = json.Unmarshal([]byte(citJ), &rep.Citations)
	if rep.Injuries == nil {
		rep.Injuries = []string{}
	}
	if rep.Highlights == nil {
		rep.Highlights = []providers.LiveIntelHighlight{}
	}
	if rep.Citations == nil {
		rep.Citations = []providers.LiveIntelCitation{}
	}
	return &rep, nil
}

type IntelRefreshSummary struct {
	Refreshed int      `json:"refreshed"`
	Cached    int      `json:"cached"`
	Failed    int      `json:"failed"`
	Provider  string   `json:"provider"`
	Errors    []string `json:"errors,omitempty"`
}

// RefreshLiveIntel fetches & caches external real-time intel strictly keyed by (matchId + YYYY-MM-DD date).
// Passing nil pubCli uses the SSRF-protected production public HTTP client.
func (e *Engine) RefreshLiveIntel(ctx context.Context, matchID *int, force bool, pubCli *http.Client) (IntelRefreshSummary, error) {
	return e.refreshIntel(ctx, matchID, force, pubCli, false)
}

func newsInterval(until time.Duration) time.Duration {
	switch {
	case until <= 0 || until > 48*time.Hour:
		return 0
	case until <= 90*time.Minute:
		return 15 * time.Minute
	case until <= 3*time.Hour:
		return 30 * time.Minute
	case until <= 6*time.Hour:
		return time.Hour
	default:
		return 3 * time.Hour
	}
}

func (e *Engine) refreshIntel(ctx context.Context, matchID *int, force bool, pubCli *http.Client, automatic bool) (IntelRefreshSummary, error) {
	if !e.intelBusy.CompareAndSwap(false, true) {
		return IntelRefreshSummary{}, fmt.Errorf("%w: 赛前情报正在更新", ErrBadRequest)
	}
	defer e.intelBusy.Store(false)
	if pubCli == nil {
		pubCli = e.newsClient
	}
	settings := e.EffectiveLLMConfig(ctx)
	// Scheduled news feeds the market review directly. Paid searches remain explicit.
	if automatic {
		settings = providers.LLMSettings{}
	}
	sources, err := e.ListIntelSources(ctx, true)
	if err != nil {
		return IntelRefreshSummary{}, err
	}
	srcInputs := make([]providers.IntelSourceInput, 0, len(sources))
	for _, s := range sources {
		srcInputs = append(srcInputs, providers.IntelSourceInput{
			ID: s.ID, Name: s.Name, SourceType: s.SourceType, Value: s.Value, Note: s.Note, Enabled: s.Enabled,
		})
	}
	matches, err := e.ListMatches(ctx)
	if err != nil {
		return IntelRefreshSummary{}, err
	}
	todayCST := time.Now().In(time.FixedZone("CST", 8*3600)).Format(time.DateOnly)
	out := IntelRefreshSummary{Provider: settings.NormalizedProvider()}
	var feed []providers.FetchedSnippet
	var warnings []string
	fetched := false
	now := time.Now()
	if automatic {
		var interval time.Duration
		for _, m := range matches {
			if m.IsDemo || !beforeReportCutoff(m) {
				continue
			}
			ko, _ := time.Parse(time.RFC3339, m.KOISO)
			if d := newsInterval(ko.Sub(now)); d > 0 && (interval == 0 || d < interval) {
				interval = d
			}
		}
		if interval == 0 || e.isSyncFresh(ctx, "news:public", interval) {
			return out, nil
		}
	}

	for _, m := range matches {
		if matchID != nil && m.ID != *matchID {
			continue
		}
		if matchID == nil && m.Settled {
			continue
		}
		if automatic {
			ko, _ := time.Parse(time.RFC3339, m.KOISO)
			if m.IsDemo || !beforeReportCutoff(m) || newsInterval(ko.Sub(now)) == 0 {
				continue
			}
		} else if !force {
			if cached, _ := e.GetCachedMatchLiveIntel(ctx, m.ID, todayCST); cached != nil {
				out.Cached++
				continue
			}
		}
		prompt := fmt.Sprintf("比赛日期：%s | 赛事：%s %s %s (%s)\n主队：%s (%s) vs 客队：%s (%s)\n仅核对本场赛前消息、人员状态及出处，不作赛果预测。",
			m.MatchDate, m.No, m.League, m.Stage, m.KO, m.HomeName, m.Home, m.AwayName, m.Away)

		var rep *providers.LiveIntelReport
		if settings.NormalizedProvider() == "xai_grok" && settings.Ready() {
			rep, err = e.LLM.FetchLiveIntelGrok(ctx, settings, m.ID, todayCST, prompt, srcInputs)
		} else {
			kws := []string{m.HomeName, m.AwayName}
			if !fetched {
				feed, warnings = providers.FetchPublicFeed(ctx, srcInputs, pubCli)
				fetched = true
				if ctx.Err() != nil {
					return out, ctx.Err()
				}
				e.setSyncStamp(ctx, "news:public", map[string]int{"entries": len(feed), "warnings": len(warnings)})
				if automatic {
					log.Printf("[News] entries=%d source_errors=%d", len(feed), len(warnings))
				}
			}
			var snippets []providers.FetchedSnippet
			if automatic {
				snippets = providers.MatchNews(feed, kws)
			} else {
				snippets = providers.TeamSnippets(feed, kws)
			}
			if automatic && (len(snippets) == 0 || !beforeReportCutoff(m)) {
				continue
			}
			rep, err = e.LLM.DigestIntel(ctx, settings, m.ID, todayCST, prompt, snippets, warnings)
			if automatic && rep != nil && m.LiveIntel != nil {
				prior := providers.PrematchEvidence(m.LiveIntel, time.Now())
				if slices.Equal(prior, providers.PrematchEvidence(rep, time.Now())) {
					out.Cached++
					continue
				}
			}
		}
		if err != nil || rep == nil {
			out.Failed++
			if err != nil {
				out.Errors = append(out.Errors, fmt.Sprintf("%s: %v", m.No, err))
			}
			continue
		}
		injJ, _ := json.Marshal(rep.Injuries)
		hiJ, _ := json.Marshal(rep.Highlights)
		citJ, _ := json.Marshal(rep.Citations)
		now := time.Now().UnixMilli()
		if err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
			_, err := tx.Exec(`INSERT INTO match_live_intel(match_id, cache_date, provider, summary, home_status, away_status, injuries_json, highlights_json, citations_json, updated_at)
				VALUES(?,?,?,?,?,?,?,?,?,?)
				ON CONFLICT(match_id, cache_date) DO UPDATE SET provider=excluded.provider, summary=excluded.summary,
				home_status=excluded.home_status, away_status=excluded.away_status, injuries_json=excluded.injuries_json,
				highlights_json=excluded.highlights_json, citations_json=excluded.citations_json, updated_at=excluded.updated_at`,
				m.ID, todayCST, rep.Provider, rep.Summary, rep.HomeStatus, rep.AwayStatus, string(injJ), string(hiJ), string(citJ), now)
			if err != nil {
				return err
			}
			_, err = tx.Exec(`UPDATE calendar_revision SET revision=revision+1 WHERE id=1`)
			return err
		}); err != nil {
			out.Failed++
			out.Errors = append(out.Errors, fmt.Sprintf("%s: %v", m.No, err))
			continue
		}
		out.Refreshed++
	}
	if matchID != nil && out.Refreshed == 0 && out.Cached == 0 && out.Failed == 0 {
		return out, ErrNotFound
	}
	return out, nil
}

// ---------- Self-Selected Plan AI Feasibility Evaluation + Quota + Rollback ----------

type PlanEvaluationRecord struct {
	Reused      bool                    `json:"reused,omitempty"`
	ID          string                  `json:"id"`
	UserID      string                  `json:"userId"`
	MatchDate   string                  `json:"matchDate"`
	Legs        []quant.Leg             `json:"legs"`
	Passes      []string                `json:"passes"`
	Multiple    int                     `json:"multiple"`
	Stake       float64                 `json:"stake"`
	Metrics     quant.PlanEvalMetrics   `json:"metrics"`
	Diagnosis   providers.PlanDiagnosis `json:"diagnosis"`
	QuotaSource string                  `json:"quotaSource"` // none | free | credit
	Provider    string                  `json:"provider"`    // quant | openai_compat | xai_grok
	CreatedAt   int64                   `json:"createdAt"`
}

func buildDeterministicDiagnosis(m quant.PlanEvalMetrics, legDescs []string, intelNotes []string) providers.PlanDiagnosis {
	verdict := "谨慎可行"
	switch {
	case m.SuggestedStake <= 0:
		verdict = "当前不可执行"
	case m.RiskScore >= 75:
		verdict = "风险偏高"
	case m.RiskScore >= 58 || m.Stake > m.SuggestedStake*1.35:
		verdict = "建议调仓"
	case !m.ProfitProbUnavailable && m.RiskScore <= 38 && m.ProfitProb >= 0.45:
		verdict = "结构较稳健"
	}
	probability := func(label string, value float64, unavailable bool, profit bool) string {
		if m.Bounds != nil {
			r := m.Bounds.Hit
			if profit {
				r = m.Bounds.Profit
			}
			if r[1]-r[0] < 1e-9 {
				return fmt.Sprintf("%s %.1f%%", label, r[0]*100)
			}
			return fmt.Sprintf("%s %.1f%%–%.1f%%", label, r[0]*100, r[1]*100)
		}
		if unavailable {
			return label + "未计算"
		}
		return fmt.Sprintf("%s %.1f%%", label, value*100)
	}
	amount := fmt.Sprintf("模拟投入 ¥%.0f", m.Stake)
	if m.BankrollSharePct > 0 {
		amount += fmt.Sprintf("，占虚拟净值 %.1f%%", m.BankrollSharePct)
	}
	summary := fmt.Sprintf("%s，%s。%d 场 %d 注，%s。风险评分 %d/100（%s）。",
		probability("整单净盈利概率", m.ProfitProb, m.ProfitProbUnavailable, true),
		probability("至少命中一注的概率", m.JointHitProb, m.HitProbUnavailable, false), m.MatchCount, m.NoteCount, amount, m.RiskScore, m.RiskLevel)
	if m.ProfitCondition != "" {
		summary = strings.TrimRight(m.ProfitCondition, "。") + "。" + summary
	}

	var risks []string
	if m.SuggestedStake <= 0 {
		risks = append(risks, "当前可用资金或风控额度不足以覆盖最低投入。")
	}
	if m.BankrollSharePct > 8 {
		risks = append(risks, fmt.Sprintf("单次投入占净值 %.1f%%，连续亏损会放大回撤。", m.BankrollSharePct))
	}
	if !m.HitProbUnavailable && m.JointHitProb < 0.35 {
		risks = append(risks, fmt.Sprintf("全部未命中的概率为 %.1f%%。", (1-m.JointHitProb)*100))
	}
	if m.MinHitNet < 0 {
		risks = append(risks, fmt.Sprintf("最低命中回款 ¥%.2f，仍亏损 ¥%.2f。", m.MinHitPrize, -m.MinHitNet))
	} else if m.MinHitPrize > 0 && m.MinHitNet == 0 {
		risks = append(risks, fmt.Sprintf("最低命中回款 ¥%.2f，刚好收回投入。", m.MinHitPrize))
	}
	if len(risks) == 0 && !m.HitProbUnavailable && m.JointHitProb < 1 {
		risks = append(risks, fmt.Sprintf("全部未命中时，净亏损为 ¥%.0f。", m.Stake))
	}

	advice := "当前不可执行，建议投入 ¥0。"
	if m.SuggestedStake > 0 {
		advice = fmt.Sprintf("整单参考投入 ¥%.0f", m.SuggestedStake)
		if !m.Weighted {
			advice += fmt.Sprintf("（%d 倍）", m.SuggestedMult)
		}
		advice += "。"
	}

	return providers.PlanDiagnosis{
		Verdict:      verdict,
		Summary:      summary,
		RiskPoints:   risks,
		SizingAdvice: advice,
		IntelNotes:   intelNotes,
		Selections:   legDescs,
	}
}

// Match the actual ticket independently of selection order. The stored
// source and per-unit settlement flags are assigned by the server.
func sameEvaluationLegs(a, b []quant.Leg) bool {
	if len(a) != len(b) {
		return false
	}
	type option struct {
		m, opt int
		play   string
	}
	want := make(map[option]quant.Leg, len(a))
	for _, l := range a {
		want[option{l.M, l.Opt, l.Play}] = l
	}
	for _, l := range b {
		k := option{l.M, l.Opt, l.Play}
		w, ok := want[k]
		if !ok || w.SP != l.SP || w.Mult != l.Mult || l.Play == "rq" && (w.Hcap == nil || l.Hcap == nil || *w.Hcap != *l.Hcap) {
			return false
		}
		delete(want, k)
	}
	return len(want) == 0
}

const evaluationSelect = `SELECT id, user_id, match_date, legs_json, passes_json, multiple, stake, metrics_json, diagnosis_json, quota_source, provider, created_at
	FROM plan_evaluations WHERE user_id=?`

func scanEvaluation(row interface{ Scan(...any) error }) (*PlanEvaluationRecord, error) {
	var r PlanEvaluationRecord
	var legs, passes, metrics, diagnosis []byte
	if err := row.Scan(&r.ID, &r.UserID, &r.MatchDate, &legs, &passes, &r.Multiple, &r.Stake, &metrics, &diagnosis, &r.QuotaSource, &r.Provider, &r.CreatedAt); err != nil {
		return nil, err
	}
	for _, field := range []struct {
		raw []byte
		dst any
	}{{legs, &r.Legs}, {passes, &r.Passes}, {metrics, &r.Metrics}, {diagnosis, &r.Diagnosis}} {
		if err := json.Unmarshal(field.raw, field.dst); err != nil {
			return nil, err
		}
	}
	return &r, nil
}

func (e *Engine) GetPlanEvaluation(ctx context.Context, uid, id string) (*PlanEvaluationRecord, error) {
	r, err := scanEvaluation(e.Store.DB.QueryRowContext(ctx, evaluationSelect+" AND id=?", uid, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return r, err
}

// A missing association is normal. No date or history page limit applies.
func (e *Engine) FindPlanEvaluationTx(tx *sql.Tx, uid string, legs []quant.Leg, passes []string, multiple int) (*PlanEvaluationRecord, error) {
	plans := []PlanRecord{{Legs: legs, Passes: passes, Multiple: multiple}}
	if err := linkEvaluationsTx(tx, uid, plans); err != nil {
		return nil, err
	}
	if plans[0].EvaluationID == "" {
		return nil, nil
	}
	return scanEvaluation(tx.QueryRow(evaluationSelect+" AND id=?", uid, plans[0].EvaluationID))
}

// Scan only the owner's ticket fields in one pass. Page length and date are not ticket identity.
func linkEvaluationsTx(tx *sql.Tx, uid string, plans []PlanRecord) error {
	type group struct{ mult, size int }
	waiting := map[group][]int{}
	for i, p := range plans {
		k := group{p.Multiple, len(p.Legs)}
		waiting[k] = append(waiting[k], i)
	}
	rows, err := tx.Query(`SELECT id,provider,multiple,legs_json,passes_json FROM plan_evaluations
        WHERE user_id=? ORDER BY provider='quant', created_at DESC, rowid DESC`, uid)
	if err != nil {
		return err
	}
	defer rows.Close()
	left := len(plans)
	for left > 0 && rows.Next() {
		var id, provider string
		var mult int
		var l, p []byte
		if err := rows.Scan(&id, &provider, &mult, &l, &p); err != nil {
			return err
		}
		var ps []string
		var ls []quant.Leg
		if json.Unmarshal(l, &ls) != nil || json.Unmarshal(p, &ps) != nil {
			continue
		}
		slices.Sort(ps)
		for _, i := range waiting[group{mult, len(ls)}] {
			plan := &plans[i]
			if plan.EvaluationID != "" || len(ps) != len(plan.Passes) || !sameEvaluationLegs(plan.Legs, ls) {
				continue
			}
			want := slices.Clone(plan.Passes)
			slices.Sort(want)
			if slices.Equal(ps, want) {
				plan.EvaluationID, plan.EvaluationProvider = id, provider
				left--
			}
		}
	}
	return rows.Err()
}

func (e *Engine) EvaluatePlan(ctx context.Context, uid string, reqLegs []quant.Leg, passes []string, multiple int) (*PlanEvaluationRecord, *UserState, error) {
	if len(reqLegs) == 0 {
		return nil, nil, fmt.Errorf("%w: 请先在计算器中选择至少一个比赛选项", ErrBadRequest)
	}
	if multiple < 1 || multiple > quant.MaxMultiplier {
		return nil, nil, fmt.Errorf("%w: 倍数需为 1–%d 的整数", ErrBadRequest, quant.MaxMultiplier)
	}
	// GET returns a saved diagnosis. POST requests AI when only a rule diagnosis exists.
	llmCfg := e.EffectiveLLMConfig(ctx)
	var uSnap *UserState
	var prior *PlanEvaluationRecord
	if err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		uSnap, err = e.loadUserTx(tx, uid)
		if err != nil {
			return err
		}
		prior, err = e.FindPlanEvaluationTx(tx, uid, reqLegs, passes, multiple)
		return err
	}); err != nil {
		return nil, nil, err
	}
	if prior != nil && (prior.Provider != "quant" || !llmCfg.Ready()) {
		prior.Reused = true
		return prior, uSnap, nil
	}
	if !uSnap.Permissions.CanUsePlanEvaluate {
		return nil, nil, fmt.Errorf("%w: 当前会员等级（%s）未开通自选方案评估", ErrForbidden, uSnap.TierName)
	}
	sysCfg, err := e.GetSystemConfig(ctx)
	if err != nil {
		return nil, nil, err
	}
	matches, err := e.ListMatches(ctx)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[int]MatchRecord, len(matches))
	models := make(map[int]quant.MatchModel, len(matches))
	for _, m := range matches {
		byID[m.ID] = m
		models[m.ID] = m.Model
	}

	// Authoritatively resolve SPs from DB and collect cached live intel for involved matches.
	legs := make([]quant.Leg, 0, len(reqLegs))
	var legDescs []string
	var intelNotes []string
	var evidence strings.Builder
	var matchFacts strings.Builder
	var materials []columnContext
	var planEvidence []providers.LiveIntelHighlight
	seenIntelM := map[int]bool{}
	clock := time.Now()
	for _, rl := range reqLegs {
		m, ok := byID[rl.M]
		if !ok {
			return nil, nil, fmt.Errorf("%w: 赛事不存在", ErrBadRequest)
		}
		if m.Settled || containsInt(uSnap.Settled, m.ID) || !m.IsDemo && m.MatchDate < uSnap.CurrentDate {
			return nil, nil, fmt.Errorf("%w: %s 已截止模拟", ErrBadRequest, m.No)
		}
		l, err := preparePlanLeg(m, rl, passes, clock)
		if err != nil {
			return nil, nil, err
		}
		l.PerUnitPrize = true
		legs = append(legs, l)
		option := selectedOption(l)
		if l.Mult > 0 && containsStr(passes, "single") {
			option += fmt.Sprintf(" 单关 %d 倍", l.Mult)
		}
		legDescs = append(legDescs, fmt.Sprintf("选项%d %s %s 对 %s，%s，SP %.2f", len(legs), m.No, m.HomeName, m.AwayName, option, l.SP))
		if !seenIntelM[m.ID] {
			seenIntelM[m.ID] = true
			basis := columnBasis(m, clock)
			fmt.Fprintln(&matchFacts, basis.Facts)
			if rows := basis.Evidence; len(rows) > 0 && len(planEvidence) < 8 {
				rows = rows[:min(len(rows), 8-len(planEvidence))]
				fmt.Fprintf(&evidence, "%s %s 对 %s 赛前新闻：\n%s", m.No, m.HomeName, m.AwayName, citedEvidence(rows, len(planEvidence)))
				planEvidence = append(planEvidence, rows...)
				for _, ev := range rows {
					intelNotes = append(intelNotes, fmt.Sprintf("%s · %s：%s", m.No, ev.Source, ev.Title))
				}
				basis.Evidence = rows
			} else {
				basis.Evidence = nil
			}
			materials = append(materials, basis)
		}
	}
	info := quant.ExpandPlan(legs, passes, multiple)
	if info.Overflow {
		return nil, nil, fmt.Errorf("%w: 每张票最高 %d 元，请减少选项或倍数", ErrBadRequest, quant.MaxTicketStake)
	}
	if info.Count == 0 || len(info.Passes) != len(passes) {
		return nil, nil, fmt.Errorf("%w: 请选择有效的过关方式", ErrBadRequest)
	}

	todayCST := time.Now().In(time.FixedZone("CST", 8*3600)).Format(time.DateOnly)
	// Demo requests may omit SP. Compare after resolving their actual prices.
	if !sameEvaluationLegs(reqLegs, legs) {
		if err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
			prior, err = e.FindPlanEvaluationTx(tx, uid, legs, info.Passes, multiple)
			return err
		}); err != nil {
			return nil, nil, err
		}
		if prior != nil && (prior.Provider != "quant" || !llmCfg.Ready()) {
			prior.Reused = true
			return prior, uSnap, nil
		}
	}
	if llmCfg.Ready() && uSnap.EvalFreeRemaining == 0 && uSnap.EvalCredits == 0 {
		return nil, nil, ErrEvalQuotaExhausted
	}

	// Step 2: Compute 100% deterministic quantitative hard metrics (NEVER invented by LLM!).
	sc := quant.StakeConfig{
		DefaultStakePct:     sysCfg.DefaultStakePct,
		MinStakeYuan:        float64(sysCfg.MinStakeYuan),
		SmallBankrollCapPct: sysCfg.SmallBankrollCapPct,
		Tighten:             float64(sysCfg.Tighten),
	}
	metrics := quant.ComputePlanEvalMetrics(legs, info.Passes, multiple, models, uSnap.Wallet.Net, uSnap.Wallet.Available, uSnap.Wallet.CurDD, uSnap.Profile, sc)

	// Step 3: Run AI diagnosis OUTSIDE SQLite Tx.
	diag := buildDeterministicDiagnosis(metrics, legDescs, intelNotes)
	diag.IntelEvidence = planEvidence
	diag.Notes = planNoteText(legs, info, multiple)
	providerUsed := "quant"
	if llmCfg.Ready() {
		var pb strings.Builder
		fmt.Fprintf(&pb, "方案测算时间 %s。只分析下列选项在场上怎样成立或落空，金额和收益由计算器显示。每条引用紧跟对应球队的事实。\n", clock.Format(time.RFC3339))
		fmt.Fprintf(&pb, "自选选项：%s\n过关方式：%s\n", strings.Join(legDescs, "；"), strings.Join(info.Passes, ","))
		fmt.Fprintf(&pb, "未单列倍数的注单按 %d 倍计算。\n", multiple)
		fmt.Fprintf(&pb, "程序测算结果（只读）\n执行结论 %s。%s\n", diag.Verdict, metrics.ProfitCondition)
		if len(diag.Notes) <= 32 {
			pb.WriteString(strings.Join(diag.Notes, "\n") + "\n")
		} else {
			pb.WriteString("本次未附逐注明细，只分析已列选项的比赛条件。\n")
		}
		pb.WriteString("逐场赛前资料仅作解释。自选选项以上方清单为准，不随本场研判改变。\n" + matchFacts.String())
		if evidence.Len() > 0 {
			pb.WriteString("赛前参考资讯：\n" + evidence.String())
		}
		aiDiag, err := e.LLM.GeneratePlanDiagnosis(ctx, llmCfg, pb.String())
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		// The model contributes only commentary. The calculation, selections,
		// verdict and sizing advice all come from this ticket.
		if err == nil && aiDiag != nil && appendPlanComment(&diag, aiDiag, materials...) {
			providerUsed = llmCfg.NormalizedProvider()
		}
	}

	// Charge only the delivered AI result, in the transaction saving it.
	rec := PlanEvaluationRecord{
		ID:          newID("ev_"),
		UserID:      uid,
		MatchDate:   todayCST,
		Legs:        legs,
		Passes:      info.Passes,
		Multiple:    multiple,
		Stake:       metrics.Stake,
		Metrics:     metrics,
		Diagnosis:   diag,
		QuotaSource: "none",
		Provider:    providerUsed,
		CreatedAt:   time.Now().UnixMilli(),
	}
	legsJ, _ := json.Marshal(rec.Legs)
	passesJ, _ := json.Marshal(rec.Passes)
	metricsJ, _ := json.Marshal(rec.Metrics)
	diagJ, _ := json.Marshal(rec.Diagnosis)
	if err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		existing, err := e.FindPlanEvaluationTx(tx, uid, legs, info.Passes, multiple)
		if err != nil {
			return err
		}
		if existing != nil && (existing.Provider != "quant" || providerUsed == "quant") {
			rec = *existing
			rec.Reused = true
			return nil
		}
		current, err := e.loadUserTx(tx, uid)
		if err != nil {
			return err
		}
		if !current.Permissions.CanUsePlanEvaluate {
			return fmt.Errorf("%w: 方案评估权限已变更", ErrForbidden)
		}
		fresh := make(map[int]MatchRecord)
		for _, l := range legs {
			if _, ok := fresh[l.M]; ok {
				continue
			}
			m := byID[l.M]
			var odds, meta []byte
			err = tx.QueryRow(`SELECT match_date,ko,hcap,odds_json,meta_json,result_calibrated,settled,`+voidedSQL+` FROM matches WHERE id=?`, l.M).
				Scan(&m.MatchDate, &m.KO, &m.Hcap, &odds, &meta, &m.ResultCalibrated, &m.Settled, &m.Voided)
			if err != nil {
				return err
			}
			m.Meta = meta
			m.Odds = quant.OddsSet{}
			if err := json.Unmarshal(odds, &m.Odds); err != nil {
				return err
			}
			if m.Settled || containsInt(current.Settled, m.ID) || !m.IsDemo && (m.MatchDate < current.CurrentDate || m.MatchDate != byID[l.M].MatchDate || m.KO != byID[l.M].KO) {
				return fmt.Errorf("%w: 赛程或结算状态已变更，请重新核对", ErrBadRequest)
			}
			fresh[l.M] = m
		}
		now := time.Now()
		for _, l := range legs {
			checked, err := preparePlanLeg(fresh[l.M], l, info.Passes, now)
			if err != nil {
				return err
			}
			if checked.SP != l.SP || l.Play == "rq" && *checked.Hcap != *l.Hcap {
				return fmt.Errorf("%w: 报价或让球已变更，请重新核对", ErrBadRequest)
			}
		}
		rec.CreatedAt = now.UnixMilli()
		if providerUsed != "quant" {
			if current.EvalFreeRemaining > 0 {
				rec.QuotaSource = "free"
				_, err = tx.Exec(`UPDATE users SET eval_free_used_date=?, eval_free_used_count=?, updated_at=? WHERE id=?`,
					BaseRelativeDays()[1].Date, current.EvalFreeUsed+1, rec.CreatedAt, uid)
			} else if uSnap.EvalFreeRemaining > 0 {
				return fmt.Errorf("%w: 今日免费次数已用完，请刷新后确认剩余次数", ErrBadRequest)
			} else if current.EvalCredits > 0 {
				rec.QuotaSource = "credit"
				_, err = tx.Exec(`UPDATE users SET eval_credits=eval_credits-1, updated_at=? WHERE id=?`, rec.CreatedAt, uid)
			} else {
				return ErrEvalQuotaExhausted
			}
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(`INSERT INTO plan_evaluations(id, user_id, match_date, legs_json, passes_json, multiple, stake, metrics_json, diagnosis_json, quota_source, provider, created_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
			rec.ID, rec.UserID, rec.MatchDate, string(legsJ), string(passesJ), rec.Multiple, rec.Stake, string(metricsJ), string(diagJ), rec.QuotaSource, rec.Provider, rec.CreatedAt)
		return err
	}); err != nil {
		return nil, nil, err
	}

	uAfter, err := e.GetUserState(ctx, uid)
	return &rec, uAfter, err
}

func (e *Engine) ListPlanEvaluations(ctx context.Context, uid string, limit int) ([]PlanEvaluationRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := e.Store.DB.QueryContext(ctx, evaluationSelect+" ORDER BY created_at DESC LIMIT ?", uid, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlanEvaluationRecord{}
	for rows.Next() {
		r, err := scanEvaluation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// ---------- Legacy Demo Match Detection & Safe Cleanup ----------

// CountDemoMatches returns the number of legacy built-in demo seed matches (id < firstLiveMatchID or empty match_date).
func (e *Engine) CountDemoMatches(ctx context.Context) (int, error) {
	var n int
	err := e.Store.DB.QueryRowContext(ctx, `SELECT COUNT(1) FROM matches WHERE id < ? OR match_date = ''`, firstLiveMatchID).Scan(&n)
	return n, err
}

// CleanupDemoMatches removes ONLY legacy built-in demo seed fixtures (id < firstLiveMatchID or empty match_date)
// and their snapshots/live-intel/global-demo-notices without ever touching real Sporttery fixtures or user ledgers/bets.
func (e *Engine) CleanupDemoMatches(ctx context.Context) (int, error) {
	var deleted int
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT COUNT(1) FROM matches WHERE id < ? OR match_date = ''`, firstLiveMatchID).Scan(&deleted); err != nil {
			return err
		}
		if deleted == 0 {
			return nil
		}
		if _, err := tx.Exec(`DELETE FROM sp_snapshots WHERE match_id IN (SELECT id FROM matches WHERE id < ? OR match_date = '')`, firstLiveMatchID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM match_live_intel WHERE match_id IN (SELECT id FROM matches WHERE id < ? OR match_date = '')`, firstLiveMatchID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM notifications WHERE user_id = '' AND match_id < ?`, firstLiveMatchID); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM matches WHERE id < ? OR match_date = ''`, firstLiveMatchID)
		return err
	})
	return deleted, err
}
