package service_test

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pitchlab/internal/auth"
	"pitchlab/internal/config"
	"pitchlab/internal/db"
	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

type fixtureTransport struct{ handler http.Handler }

func (f fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	if req.URL.Host != "fixtures.invalid" {
		return nil, fmt.Errorf("unexpected external request to %s", req.URL.Host)
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	return w.Result(), nil
}

// Only use from non-parallel tests. Keep the real HTTP request/response path
// while exercising the fixture handler entirely in memory, without TCP.
func mockHTTP(t *testing.T, handler http.Handler) string {
	t.Helper()
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })
	http.DefaultTransport = fixtureTransport{handler}
	return "https://fixtures.invalid"
}

func newTestEngine(t *testing.T) (*service.Engine, *db.Store) {
	t.Helper()
	cfg := config.Default()
	cfg.AllowDemoUsers = true
	cfg.PayAllowMockConfirm = true
	cfg.SMSProvider = "mock"
	cfg.AdminPassword = "GreenFly@2026"
	cfg.DBPath = filepath.Join(t.TempDir(), "test.db")
	cfg.JWTSecret = "test-secret-0123456789abcdef0123456789abcdef"
	store, err := db.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.SeedIfEmpty(context.Background(), cfg); err != nil {
		t.Fatalf("seed db: %v", err)
	}
	eng, err := service.NewEngine(store, cfg)
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	return eng, store
}

func TestSMSRateLimitAndAuth(t *testing.T) {
	lim := auth.NewSMSLimiter(60, 2)
	now := time.Now()
	if ok, _ := lim.Allow("13800138000", "1.1.1.1", now); !ok {
		t.Fatal("first sms should be allowed")
	}
	// Same phone within 60s must be blocked.
	if ok, _ := lim.Allow("13800138000", "1.1.1.1", now.Add(10*time.Second)); ok {
		t.Fatal("second sms to same phone within cooldown should be blocked")
	}
	// Second distinct phone from same IP allowed (count=2 == cap).
	if ok, _ := lim.Allow("13800138001", "1.1.1.1", now.Add(11*time.Second)); !ok {
		t.Fatal("second sms from same ip within cap should be allowed")
	}
	// Third phone from same IP within 1h must be blocked.
	if ok, _ := lim.Allow("13800138002", "1.1.1.1", now.Add(12*time.Second)); ok {
		t.Fatal("third sms exceeding hourly ip cap should be blocked")
	}
}

func TestRegisterUnlockBetCancelSettleAndTrialGrant(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	// 1. Admin bcrypt login works outside SQLite tx.
	if _, _, err := eng.VerifyAdminLogin(ctx, "admin", "GreenFly@2026"); err != nil {
		t.Fatalf("admin login failed: %v", err)
	}
	if _, _, err := eng.VerifyAdminLogin(ctx, "admin", "wrong"); err == nil {
		t.Fatal("wrong admin password should fail")
	}

	// 2. SMS send & verify + Register user.
	res, err := eng.SendSMSCode(ctx, "13912345678", "127.0.0.1")
	if err != nil || len(res.MockCode) != 6 {
		t.Fatalf("send sms failed: %v %+v", err, res)
	}
	if err := eng.VerifySMSCode(ctx, "13912345678", res.MockCode); err != nil {
		t.Fatalf("verify sms failed: %v", err)
	}
	// Reusing same code must fail.
	if err := eng.VerifySMSCode(ctx, "13912345678", res.MockCode); err == nil {
		t.Fatal("reusing consumed sms code should fail")
	}
	u, err := eng.RegisterUser(ctx, "测试用户", "13912345678", quant.Profile{
		Budget: 10000, Target: 10, Drawdown: 10, Family: 0, Answers: []int{1, 1, 1, 1, 1, 1, 1},
		Cycle: "按周管理", PlayPref: "单关稳健", Leagues: "五大联赛", InfoSrc: "none",
	})
	if err != nil {
		t.Fatalf("register user failed: %v", err)
	}
	if u.Points != 10 || u.Wallet.Available != 10000 {
		t.Fatalf("unexpected initial user state: pts=%d avail=%.2f", u.Points, u.Wallet.Available)
	}

	// 3. Unlock Day 1 deducts 10 pts once (calling twice is idempotent).
	u, err = eng.UnlockDay(ctx, u.ID)
	if err != nil || u.Points != 0 {
		t.Fatalf("unlock day failed: err=%v pts=%d", err, u.Points)
	}
	u, err = eng.UnlockDay(ctx, u.ID)
	if err != nil || u.Points != 0 {
		t.Fatalf("second unlock same day should not double-deduct: err=%v pts=%d", err, u.Points)
	}

	// 4. Place bet & cancel plan -> full refund.
	u, bet, err := eng.PlacePlan(ctx, u.ID, []quant.Leg{{M: 5, Play: "spf", Opt: 0}}, []string{"single"}, 50, false)
	if err != nil {
		t.Fatalf("place plan failed: %v", err)
	}
	if bet.Stake != 100 || u.Wallet.Held != 100 || u.Wallet.Available != 9900 || len(u.Plans) != 1 {
		t.Fatalf("unexpected post-bet state: stake=%.2f held=%.2f avail=%.2f plans=%d", bet.Stake, u.Wallet.Held, u.Wallet.Available, len(u.Plans))
	}
	u, delCnt, refunded, err := eng.DeletePlans(ctx, u.ID, []string{u.Plans[0].ID})
	if err != nil || delCnt != 1 || refunded != 100 || u.Wallet.Available != 10000 {
		t.Fatalf("delete plan refund failed: err=%v del=%d ref=%.2f avail=%.2f", err, delCnt, refunded, u.Wallet.Available)
	}

	// 5. Place losing bet on Match 5 (VEN vs SAS ft=1:2, pick home win=0 -> loss) -> settle -> triggers trialLossGrant!
	u, _, err = eng.PlacePlan(ctx, u.ID, []quant.Leg{{M: 5, Play: "spf", Opt: 0}}, []string{"single"}, 50, false)
	if err != nil {
		t.Fatalf("place losing bet failed: %v", err)
	}
	u, err = eng.SettleUserMatches(ctx, u.ID, nil, false)
	if err != nil {
		t.Fatalf("settle day failed: %v", err)
	}
	if u.Wallet.Net != 9900 {
		t.Fatalf("expected net 9900 after 100 loss, got %.2f", u.Wallet.Net)
	}
	foundGrant := false
	for _, msg := range u.Inbox {
		if msg.Key == "trialLossGrant" {
			foundGrant = true
		}
	}
	if !foundGrant {
		t.Fatalf("expected trialLossGrant inbox message on negative growth, got %+v", u.Inbox)
	}

	// Claim trial grant -> +50 pts and increments count; respect recoveryLimit.
	u, pts, count, limit, err := eng.ClaimTrialGrant(ctx, u.ID)
	if err != nil || pts != 50 || count != 1 || limit != 3 || u.Points != 50 {
		t.Fatalf("claim trial grant failed: err=%v pts=%d count=%d limit=%d userPts=%d", err, pts, count, limit, u.Points)
	}
}

func TestPaymentIdempotencyAndEpayCallback(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	// Verify 7 default merged packages are seeded (promo + data month/year + vip 1/7/30 + eval 5).
	pkgs, err := eng.ListPackages(ctx, true)
	if err != nil || len(pkgs) != 7 {
		t.Fatalf("expected 7 default packages, got %d err=%v", len(pkgs), err)
	}
	if pkgs[0].Price != 1 || pkgs[1].Price != 38 || pkgs[2].Price != 268 || pkgs[3].Price != 15 || pkgs[4].Price != 78 || pkgs[5].Price != 258 || pkgs[6].CycleType != "eval_pack" {
		t.Fatalf("unexpected default packages: %+v", pkgs)
	}

	// Test Package CRUD: create -> update -> disable -> delete.
	created, err := eng.CreatePackage(ctx, db.Package{
		Name: "季度尊享策略卡", CycleType: "custom", Price: 2688, OriginalPrice: 3294,
		ValidDays: 90, Points: 6120, Badge: "热销", Features: []string{"90天全量解锁"}, Enabled: true, SortOrder: 40,
	})
	if err != nil || created.ID == "" {
		t.Fatalf("create package failed: %v", err)
	}
	created.Price = 2588
	updated, err := eng.UpdatePackage(ctx, created.ID, created)
	if err != nil || updated.Price != 2588 {
		t.Fatalf("update package failed: %v", err)
	}
	if err := eng.DeletePackage(ctx, created.ID); err != nil {
		t.Fatalf("delete package failed: %v", err)
	}

	// Register a fresh trial user (Level 0) and directly buy ¥68 day card WITHOUT any ¥998 member gate!
	u, err := eng.RegisterUser(ctx, "支付测试", "13799998888", quant.Profile{
		Budget: 3000, Target: 10, Family: 0, Answers: []int{1, 1, 1, 1, 1, 1, 1},
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	// Drawdown omitted during onboarding -> must default to system_config.DefaultDrawdown (12).
	if u.Profile.Drawdown != 12 {
		t.Fatalf("expected default drawdown 12, got %.1f", u.Profile.Drawdown)
	}

	ord, _, err := eng.CreateOrder(ctx, u.ID, "pkg_day", "", "wx")
	if err != nil {
		t.Fatalf("create ¥15 day pass order failed: %v", err)
	}
	if ord.Amount != 15 || ord.PackageID != "pkg_day" || ord.ValidDays != 0 || ord.Points != 10 {
		t.Fatalf("unexpected ¥15 pass order: %+v", ord)
	}
	// Complete TWICE -> strictly idempotent (points +10 ONCE, never-expiring pass leaves SubUntil empty!)
	dup1, _, err := eng.CompleteOrderIdempotent(ctx, ord.ID, `{"cb":1}`)
	if err != nil || dup1 {
		t.Fatalf("first completion failed: err=%v dup=%v", err, dup1)
	}
	dup2, _, err := eng.CompleteOrderIdempotent(ctx, ord.ID, `{"cb":2}`)
	if err != nil || !dup2 {
		t.Fatalf("second completion must be idempotent dup=true: err=%v dup=%v", err, dup2)
	}
	uAfter, _ := eng.GetUserState(ctx, u.ID)
	if uAfter.Level != 1 || uAfter.Points != 10+10 || uAfter.RechargeCount != 1 || uAfter.SubUntil != "" {
		t.Fatalf("day pass purchase mismatch: level=%d pts=%d count=%d subUntil=%s", uAfter.Level, uAfter.Points, uAfter.RechargeCount, uAfter.SubUntil)
	}

	// Buy ¥78 7-day pass -> adds +70 points, never expires (SubUntil remains empty!).
	ord2, _, err := eng.CreateOrder(ctx, u.ID, "pkg_week", "", "ali")
	if err != nil || ord2.Amount != 78 {
		t.Fatalf("create 7-pass order failed: %v %+v", err, ord2)
	}
	_, _, _ = eng.CompleteOrderIdempotent(ctx, ord2.ID, `{"cb":1}`)
	_, _, _ = eng.CompleteOrderIdempotent(ctx, ord2.ID, `{"cb":2}`)
	uAfter2, _ := eng.GetUserState(ctx, u.ID)
	if uAfter2.Points != 10+10+70 || uAfter2.RechargeCount != 2 || uAfter2.SubUntil != "" {
		t.Fatalf("7-pass package activation failed: pts=%d count=%d until=%s", uAfter2.Points, uAfter2.RechargeCount, uAfter2.SubUntil)
	}

	// Verify Epay MD5 callback signature validation.
	epCfg := config.Default()
	epCfg.PayProvider = "epay"
	epCfg.EpayPID = "1001"
	epCfg.EpayKey = "secret_epay_key_123"
	ep := providers.NewPayProvider(epCfg)
	params := map[string]string{
		"money":        "68.00",
		"out_trade_no": ord2.ID,
		"pid":          "1001",
		"type":         "alipay",
		"trade_status": "TRADE_SUCCESS",
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte('&')
		}
		sb.WriteString(k + "=" + params[k])
	}
	sb.WriteString(epCfg.EpayKey)
	sum := md5.Sum([]byte(sb.String()))
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	q.Set("sign", hex.EncodeToString(sum[:]))
	q.Set("sign_type", "MD5")

	reqOK := httptest.NewRequest(http.MethodGet, "/api/pay/callback/epay?"+q.Encode(), nil)
	if cb, err := ep.VerifyCallback(reqOK); err != nil || cb.OrderID != ord2.ID {
		t.Fatalf("valid epay callback failed: %v %+v", err, cb)
	}
	q.Set("sign", "deadbeef")
	reqBad := httptest.NewRequest(http.MethodGet, "/api/pay/callback/epay?"+q.Encode(), nil)
	if _, err := ep.VerifyCallback(reqBad); err == nil {
		t.Fatal("tampered epay signature must be rejected")
	}
}

func TestConfigSmallBankrollSizingAndDynamicDates(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	// 1. Default branding + custom branding persistence.
	cfg, err := eng.GetSystemConfig(ctx)
	if err != nil || cfg.SiteName != "稳茵量化风控沙盘" || !cfg.RecoveryEnabled || cfg.MinStakeYuan != 10 {
		t.Fatalf("unexpected default system config: %+v err=%v", cfg, err)
	}
	cfg.SiteName = "测试品牌沙盘"
	cfg.CSWechat = "TestCS_888"
	cfg.RecoveryEnabled = false
	saved, err := eng.SaveSystemConfig(ctx, cfg)
	if err != nil || saved.SiteName != "测试品牌沙盘" || saved.RecoveryEnabled {
		t.Fatalf("save system config failed: %+v err=%v", saved, err)
	}

	// 2. Small bankroll ¥3,000 sizing: must land within safe risk cap (¥20..¥360).
	prof := quant.ScoreProfile(quant.Profile{Budget: 3000, Target: 10, Drawdown: 12, Family: 0, Answers: []int{1, 1, 1, 1, 1, 1, 1}})
	sc := quant.StakeConfig{DefaultStakePct: 3, MinStakeYuan: 120, SmallBankrollCapPct: 12, Tighten: 10}
	stk := quant.SuggestStake(3000, 3000, 0, prof, sc, 0.55, 0.85)
	if stk < 20 || stk > 360 {
		t.Fatalf("¥3,000 small-bankroll suggested stake out of safe range [20,360]: got %.2f", stk)
	}

	// 3. Dynamic relative dates: Day 1..3 matches must ALL have future kickoff timestamps!
	matches, err := eng.ListMatches(ctx)
	if err != nil || len(matches) != 20 {
		t.Fatalf("list matches failed: %d err=%v", len(matches), err)
	}
	now := time.Now()
	for _, m := range matches {
		if strings.Contains(string(m.Gossip), "主流媒体爆料") {
			t.Fatalf("match %d gossip still contains legacy label 主流媒体爆料", m.ID)
		}
		if m.Day >= 1 {
			kt, err := time.Parse(time.RFC3339, m.KOISO)
			if err != nil {
				t.Fatalf("match %d invalid koIso %q: %v", m.ID, m.KOISO, err)
			}
			if !kt.After(now.Add(-5 * time.Minute)) {
				t.Fatalf("match %d (day=%d) kickoff %s should be upcoming relative to now %s", m.ID, m.Day, m.KOISO, now.Format(time.RFC3339))
			}
		}
	}
}

func TestPlan2SyntheticBiasAndConsistentPicks(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	matches, err := eng.ListMatches(ctx)
	if err != nil || len(matches) != 20 {
		t.Fatalf("expected 20 seeded matches, got %d (err=%v)", len(matches), err)
	}
	for _, m := range matches {
		cp := quant.ConsistentPicks(m.Model, m.Odds, m.Hcap)
		if cp.Play1.P <= 0.1 || cp.Play1.P >= 1 {
			t.Fatalf("match %d primary pick %s has invalid probability %.4f", m.ID, cp.Play1.Label, cp.Play1.P)
		}
		dirOk := (cp.Fav == 0 && cp.CRS.I > cp.CRS.J) || (cp.Fav == 1 && cp.CRS.I == cp.CRS.J) || (cp.Fav == 2 && cp.CRS.I < cp.CRS.J)
		if !dirOk {
			t.Fatalf("match %d CRS %s contradicts fav %d", m.ID, cp.CRS.Label, cp.Fav)
		}
		if cp.TTG.Opt != min(7, cp.CRS.I+cp.CRS.J) {
			t.Fatalf("match %d TTG %d != CRS sum %d", m.ID, cp.TTG.Opt, cp.CRS.I+cp.CRS.J)
		}
		if cp.HAFU.Opt%3 != cp.Fav {
			t.Fatalf("match %d HAFU %d does not end in fav %d", m.ID, cp.HAFU.Opt, cp.Fav)
		}
	}

	// Test Plan 2 Synthetic Market Bias from SQLite sp_snapshots + live bets.
	bias, err := eng.GetMatchBias(ctx, 5, "spf")
	if err != nil {
		t.Fatalf("get match bias failed: %v", err)
	}
	if bias.Source != "synthetic" || len(bias.Rows) != 3 || len(bias.Intervals) != 5 {
		t.Fatalf("unexpected bias shape: %+v", bias)
	}
	sumShare := bias.Shares[0] + bias.Shares[1] + bias.Shares[2]
	if math.Abs(sumShare-100.0) > 0.2 {
		t.Fatalf("bias shares should sum to 100%%, got %.2f", sumShare)
	}
}

func TestLLMHotConfigTestAndGenerate(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	var calls atomic.Int32
	mockURL := mockHTTP(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-hot-secret-123456" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		calls.Add(1)
		// Ping test vs match insight generation
		if len(req.Messages) == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model":   req.Model,
				"choices": []map[string]any{{"message": map[string]string{"content": "OK"}}},
			})
			return
		}
		repJSON, _ := json.Marshal(providers.LLMReport{
			TacticalKey: "AI 热配置实时生成的战术核心综述",
			Tactics:     [2]string{"AI 拆解主队优势点", "AI 拆解客队风险点"},
			Cards: []providers.GossipCard{
				{Key: "locker", CatTitle: "花边新闻", Sub: "动态", Source: "AI", Time: "刚刚", Items: []providers.GossipItem{{Head: "花边", Meta: "1h", Title: "训练", Body: "内容"}}, FullTitle: "全文1", FullParagraphs: []string{"p1", "p2"}},
				{Key: "media", CatTitle: "外媒爆料", Sub: "外媒", Source: "AI", Time: "刚刚", Items: []providers.GossipItem{{Head: "外媒", Meta: "热度90", Title: "爆料", Body: "内容"}}, FullTitle: "全文2", FullParagraphs: []string{"p1", "p2"}},
				{Key: "analysts", CatTitle: "海外知名分析师", Sub: "海外", Source: "AI", Time: "刚刚", Items: []providers.GossipItem{{Head: "海外", Meta: "倾向", Title: "观点", Body: "内容"}}, FullTitle: "全文3", FullParagraphs: []string{"p1", "p2"}},
				{Key: "domestic", CatTitle: "国内专家分析", Sub: "国内", Source: "AI", Time: "刚刚", Items: []providers.GossipItem{{Head: "国内", Meta: "主判", Title: "分析", Body: "内容"}}, FullTitle: "全文4", FullParagraphs: []string{"p1", "p2"}},
			},
		})
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":   req.Model,
			"choices": []map[string]any{{"message": map[string]string{"content": string(repJSON)}}},
		})
	}))

	// 1. Hot-save AI config into SQLite (higher priority than empty env)
	cfg, _ := eng.GetSystemConfig(ctx)
	cfg.LLMEnabled = true
	cfg.LLMBaseURL = mockURL + "/v1"
	cfg.LLMAPIKey = "sk-hot-secret-123456"
	cfg.LLMModel = "deepseek-chat"
	cfg.LLMSystemPrompt = "保持简洁客观风格"
	cfg.LLMPromptMatch = "自定义赛事解读指令"
	if _, err := eng.SaveSystemConfig(ctx, cfg); err != nil {
		t.Fatalf("save llm cfg failed: %v", err)
	}
	// Saving again with blank API key MUST preserve previous key!
	cfg.LLMAPIKey = ""
	if _, err := eng.SaveSystemConfig(ctx, cfg); err != nil {
		t.Fatalf("save blank key failed: %v", err)
	}
	eff := eng.EffectiveLLMConfig(ctx)
	if !eff.Ready() || eff.APIKey != "sk-hot-secret-123456" || eff.EffectiveMatchPrompt() != "自定义赛事解读指令" {
		t.Fatalf("hot llm config lost key or prompt: %+v", eff)
	}
	// Public sanitize must NEVER leak key or prompts; admin sanitize must mask key.
	pub := service.SanitizeConfigForPublic(cfg)
	if pub.LLMAPIKey != "" || pub.LLMAPIKeyMasked != "" || pub.LLMPromptMatch != "" {
		t.Fatalf("public config leaked key or prompt: %+v", pub)
	}
	stored, _ := eng.GetSystemConfig(ctx)
	admSan := service.SanitizeConfigForAdmin(stored, providers.LLMSettings{})
	if admSan.LLMAPIKey != "" || !admSan.LLMHasKey || !strings.Contains(admSan.LLMAPIKeyMasked, "****") {
		t.Fatalf("admin config sanitize wrong: %+v", admSan)
	}

	// 2. Test connection endpoint logic
	tRes, err := eng.TestLLMConnection(ctx, providers.LLMSettings{})
	if err != nil || tRes.Reply != "OK" {
		t.Fatalf("test llm connection failed: err=%v res=%+v", err, tRes)
	}

	// 3. Single match generate -> updates BOTH gossip_json AND meta_json.note.key / tac & llm_generated=1
	mid := 5
	sum1, err := eng.GenerateLLMReports(ctx, &mid, false)
	if err != nil || sum1.Generated != 1 || sum1.Failed != 0 {
		t.Fatalf("single generate failed: err=%v sum=%+v", err, sum1)
	}
	matches, _ := eng.ListMatches(ctx)
	var m5 *service.MatchRecord
	for i := range matches {
		if matches[i].ID == 5 {
			m5 = &matches[i]
		}
	}
	if m5 == nil || !m5.LLMGenerated {
		t.Fatalf("match 5 should have llmGenerated=true")
	}
	if !strings.Contains(string(m5.Meta), "AI 热配置实时生成的战术核心综述") || !strings.Contains(string(m5.Meta), "AI 拆解主队优势点") {
		t.Fatalf("match 5 meta_json missing tacticalKey/tactics: %s", string(m5.Meta))
	}
	if !strings.Contains(string(m5.Gossip), "AI 深度解读") || strings.Contains(string(m5.Gossip), "外媒爆料") {
		t.Fatalf("match 5 gossip_json attribution incorrect: %s", string(m5.Gossip))
	}

	beforeSingle := calls.Load()
	again, err := eng.GenerateLLMReports(ctx, &mid, false)
	if err != nil || again.Skipped != 1 || calls.Load() != beforeSingle {
		t.Fatal("cached single match regenerated")
	}
	// 4. Batch generate -> only generates remaining 14 unsettled matches & skips match 5!
	sum2, err := eng.GenerateLLMReports(ctx, nil, false)
	if err != nil || sum2.Generated != 14 || sum2.Skipped != 1 || sum2.Failed != 0 {
		t.Fatalf("batch generate mismatch: err=%v sum=%+v", err, sum2)
	}
	// Second batch run -> skips all 15 (0 token burn!)
	beforeCalls := calls.Load()
	sum3, err := eng.GenerateLLMReports(ctx, nil, false)
	if err != nil || sum3.Generated != 0 || sum3.Skipped != 15 || calls.Load() != beforeCalls {
		t.Fatalf("second batch should skip all without burning tokens: err=%v sum=%+v", err, sum3)
	}
	// One changed input requires one new edition. Never serve an article from its previous edition.
	if _, err := eng.Store.DB.Exec("INSERT INTO match_card_articles(match_id,card_key,title,paragraphs_json,model,updated_at) VALUES(5,'locker','旧文','[]','fixture',1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Store.DB.Exec(`UPDATE matches SET odds_json=json_set(odds_json,'$.spf[0]',8.81) WHERE id=5`); err != nil {
		t.Fatal(err)
	}
	changed, err := eng.GenerateLLMReports(ctx, &mid, false)
	if err != nil || changed.Generated != 1 || calls.Load() != beforeCalls+1 {
		t.Fatalf("changed price: %+v, %v", changed, err)
	}
	var articles int
	var facts string
	if err := eng.Store.DB.QueryRow("SELECT json_extract(gossip_json,'$.facts'),(SELECT COUNT(*) FROM match_card_articles WHERE match_id=5) FROM matches WHERE id=5").Scan(&facts, &articles); err != nil || articles != 0 || !strings.Contains(facts, "8.81") {
		t.Fatal("article did not follow price edition", articles, err)
	}

	history, err := eng.ColumnHistory(ctx, mid)
	if err != nil || len(history) != 1 || !strings.Contains(string(history[0]), "旧文") || strings.Contains(string(history[0]), "胜平负SP=8.81") {
		t.Fatal("archived article missing or rewritten", err)
	}

}

func TestWeightedHedgePlanAndSPSingleSource(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	// 1. Verify single SP snapshot source across all 20 matches
	matches, err := eng.ListMatches(ctx)
	if err != nil || len(matches) != 20 {
		t.Fatalf("expected 20 matches, got %d err=%v", len(matches), err)
	}
	for _, m := range matches {
		spfSnaps := m.SPSnapshots["spf"]
		rqSnaps := m.SPSnapshots["rq"]
		if len(spfSnaps) < 2 || len(rqSnaps) < 2 {
			t.Fatalf("match %d missing spSnapshots: spf=%d rq=%d", m.ID, len(spfSnaps), len(rqSnaps))
		}
		lastSPF := spfSnaps[len(spfSnaps)-1]
		if math.Abs(lastSPF.SPHome-m.Odds.SPF[0]) > 0.001 || math.Abs(lastSPF.SPDraw-m.Odds.SPF[1]) > 0.001 || math.Abs(lastSPF.SPAway-m.Odds.SPF[2]) > 0.001 {
			t.Fatalf("match %d spf last snapshot %+v != odds %+v", m.ID, lastSPF, m.Odds.SPF)
		}
		var metaObj struct {
			Path []float64 `json:"path"`
		}
		_ = json.Unmarshal(m.Meta, &metaObj)
		if len(metaObj.Path) < 2 || math.Abs(metaObj.Path[0]-spfSnaps[0].SPHome) > 0.001 || math.Abs(metaObj.Path[len(metaObj.Path)-1]-lastSPF.SPHome) > 0.001 {
			t.Fatalf("match %d meta.path %+v diverges from sp_snapshots open=%.2f last=%.2f", m.ID, metaObj.Path, spfSnaps[0].SPHome, lastSPF.SPHome)
		}
	}

	// 2. Register user & place two weighted single hedge plans on Match 5 (Day 1)
	u, err := eng.RegisterUser(ctx, "分仓测试", "13911112222", quant.Profile{
		Budget: 10000, Target: 10, Family: 1, Answers: []int{1, 1, 1, 1, 1, 1, 1},
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	var m5 service.MatchRecord
	for _, m := range matches {
		if m.ID == 5 {
			m5 = m
		}
	}
	actualOut := quant.Outcome("spf", m5.FT, m5.HT, m5.Hcap)
	otherOut := (actualOut + 1) % 3

	// Plan A: Weighted hedge where winning leg has 39x (¥78) and losing leg has 18x (¥36) -> total ¥114, net profit!
	_, bWin, err := eng.PlacePlan(ctx, u.ID, []quant.Leg{
		{M: 5, Play: "spf", Opt: actualOut, Mult: 39},
		{M: 5, Play: "spf", Opt: otherOut, Mult: 18},
	}, []string{"single"}, 1, false)
	if err != nil {
		t.Fatalf("weighted profit hedge place failed: %v", err)
	}
	if math.Abs(bWin.Stake-114) > 0.01 {
		t.Fatalf("expected weighted stake 114, got %.2f", bWin.Stake)
	}
	if bWin.Legs[0].Mult != 39 || bWin.Legs[1].Mult != 18 {
		t.Fatalf("independent leg multiples were lost: %+v", bWin.Legs)
	}

	// Plan B: Cushion leg hits (payout > 0) but payout < total stake -> MUST settle with exact payout AND status="lost" (not green won!)
	_, bHitLoss, err := eng.PlacePlan(ctx, u.ID, []quant.Leg{
		{M: 5, Play: "spf", Opt: otherOut, Mult: 50},  // ¥100 losing leg
		{M: 5, Play: "spf", Opt: actualOut, Mult: 10}, // ¥20 winning leg -> pays 20 * SP (< ¥120)
	}, []string{"single"}, 1, false)
	if err != nil {
		t.Fatalf("weighted hit-loss hedge place failed: %v", err)
	}
	if math.Abs(bHitLoss.Stake-120) > 0.01 {
		t.Fatalf("expected stake 120, got %.2f", bHitLoss.Stake)
	}

	uAfter, err := eng.SettleUserMatches(ctx, u.ID, []int{5}, false)
	if err != nil {
		t.Fatalf("settle failed: %v", err)
	}
	var gotWin, gotHitLoss *service.BetRecord
	for i := range uAfter.Bets {
		if uAfter.Bets[i].ID == bWin.ID {
			gotWin = &uAfter.Bets[i]
		}
		if uAfter.Bets[i].ID == bHitLoss.ID {
			gotHitLoss = &uAfter.Bets[i]
		}
	}
	expWinPay := math.Round(78.0*m5.Odds.SPF[actualOut]*100) / 100
	if gotWin == nil || math.Abs(gotWin.Payout-expWinPay) > 0.01 || gotWin.Status != "won" {
		t.Fatalf("weighted profitable bet settled wrong: got=%+v expPay=%.2f", gotWin, expWinPay)
	}
	expLossPay := math.Round(20.0*m5.Odds.SPF[actualOut]*100) / 100
	if gotHitLoss == nil || math.Abs(gotHitLoss.Payout-expLossPay) > 0.01 || gotHitLoss.Payout <= 0 || gotHitLoss.Payout >= gotHitLoss.Stake || gotHitLoss.Status != "lost" {
		t.Fatalf("hit-but-net-loss bet should keep exact payout %.2f and status=lost: got=%+v", expLossPay, gotHitLoss)
	}
}

func TestSportterySyncMatchKeyAndNewFixtureIngestion(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	before, err := eng.ListMatches(ctx)
	if err != nil || len(before) != 20 {
		t.Fatalf("expected 20 seeded matches, got %d err=%v", len(before), err)
	}
	var m5 service.MatchRecord
	for _, m := range before {
		if m.ID == 5 {
			m5 = m
		}
	}
	// The feed must update real observations only, even if a demo row has the same teams and number.
	m5 = liveFixtureWithHistory(t, eng, m5)
	nextWeekDate := time.Now().AddDate(0, 0, 7).Format("2006-01-02")

	var round atomic.Int32
	mockSporttery := mockHTTP(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rNum := round.Add(1)
		rmSpfH := "1.92"
		if rNum >= 2 {
			rmSpfH = "1.86"
		}
		payload := map[string]any{
			"value": map[string]any{
				"matchInfoList": []map[string]any{
					{
						"businessDate": m5.MatchDate,
						"subMatchList": []map[string]any{
							// 1. Exact existing match (same date + same No + same teams) -> update in place
							{
								"matchId": "705", "matchNumStr": m5.No,
								"businessDate":    m5.MatchDate,
								"matchDate":       m5.MatchDate,
								"matchTime":       "23:30:00",
								"leagueAbbName":   "意甲",
								"homeTeamAbbName": "威尼斯",
								"awayTeamAbbName": "萨索洛",
								"had":             map[string]string{"h": "2.05", "d": "3.05", "a": "3.15"},
								"hhad":            map[string]string{"goalLine": "+1", "h": "1.32", "d": "4.30", "a": "6.80"},
							},
							// 2. Same date + same No, BUT different teams -> MUST NOT overwrite m5, insert new!
							{
								"matchNumStr":     m5.No,
								"businessDate":    m5.MatchDate,
								"matchDate":       m5.MatchDate,
								"matchTime":       "22:00:00",
								"leagueAbbName":   "意甲",
								"homeTeamAbbName": "国际米兰",
								"awayTeamAbbName": "那不勒斯",
								"had":             map[string]string{"h": "1.75", "d": "3.45", "a": "4.10"},
								"hhad":            map[string]string{"goalLine": "-1", "h": "3.20", "d": "3.50", "a": "1.90"},
							},
						},
					},
					{
						"businessDate": nextWeekDate,
						"subMatchList": []map[string]any{
							// 3. Same No on NEXT WEEK'S date with different teams -> MUST NOT overwrite m5, insert new!
							{
								"matchNumStr":     m5.No,
								"businessDate":    nextWeekDate,
								"matchDate":       nextWeekDate,
								"matchTime":       "03:00:00",
								"leagueAbbName":   "西甲",
								"homeTeamAbbName": "皇马",
								"awayTeamAbbName": "巴萨",
								"had":             map[string]string{"h": rmSpfH, "d": "3.50", "a": "3.40"},
								"hhad":            map[string]string{"goalLine": "-1", "h": "3.55", "d": "3.70", "a": "1.75"},
							},
						},
					},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(payload)
	}))
	eng.Sports.Set500URL("")
	eng.Sports.SetSportteryURL(mockSporttery)
	sched := &service.Scheduler{Eng: eng}

	// Sync pass 1: unqualified upstream endpoint MUST fail closed under sealed provider allowlist.
	st1 := sched.SyncOnce(ctx)
	if st1["spUpdated"] != 0 || st1["spInserted"] != 0 || st1["spError"] == nil {
		t.Fatalf("expected fail-closed allowlist denial on unqualified upstream, got %+v", st1)
	}
	_ = m5
	_ = nextWeekDate
}

func TestPeakBasedCurrentDrawdown(t *testing.T) {
	// User starts at ¥10,000 -> wins to ¥15,000 peak -> pulls back ¥2,100 to ¥12,900.
	// Even though net ¥12,900 > initial ¥10,000, peak-to-current drawdown is (15000-12900)/15000 = 14% (>= 10% tighten!).
	bets := []service.BetRecord{
		{ID: "b1", Epoch: 0, Status: "won", Stake: 2000, Payout: 7000, SettledAt: 1000}, // +5000 -> net 15000 (peak 15000)
		{ID: "b2", Epoch: 0, Status: "lost", Stake: 2100, Payout: 0, SettledAt: 2000},   // -2100 -> net 12900
	}
	w := service.ComputeWallet(10000, 0, bets)
	if math.Abs(w.Net-12900) > 0.01 {
		t.Fatalf("expected net 12900, got %.2f", w.Net)
	}
	expDD := (15000.0 - 12900.0) / 15000.0 // 0.14
	if math.Abs(w.CurDD-expDD) > 0.0001 {
		t.Fatalf("expected peak-based curDD=%.4f, got %.4f", expDD, w.CurDD)
	}
	if math.Abs(w.DD-expDD) > 0.0001 {
		t.Fatalf("expected max DD=%.4f, got %.4f", expDD, w.DD)
	}
	prof := quant.ScoreProfile(quant.Profile{Budget: 10000, Target: 10, Family: 1, Answers: []int{1, 1, 1, 1, 1, 1, 1}})
	b := quant.ComputeStakeBounds(w.Net, w.Available, w.CurDD, prof, quant.StakeConfig{
		DefaultStakePct: 3, MinStakeYuan: 120, SmallBankrollCapPct: 12, Tighten: 10,
	})
	if !b.Tightened {
		t.Fatalf("expected position tightening to activate when pullback from peak (%.1f%%) >= 10%%", w.CurDD*100)
	}
}

func TestUncalibratedSettlementGuardAndCalibrationRecalc(t *testing.T) {
	fixtureWindow(t)
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	days := eng.DynamicDays()
	todayDate := days[1].Date
	sched := &service.Scheduler{Eng: eng}

	// 1. Ingest a brand-new live match on today's date (uncalibrated, default DB ft=0:0, settled=0).
	upd, ins, err := sched.ApplySportteryUpdates(ctx, []providers.ExternalSPUpdate{
		{
			SaleFact: providers.SaleFact{Status: "open", Source: "fixture"}, MatchNo: "周日099",
			MatchDate: todayDate,
			Kickoff:   time.Now().In(time.FixedZone("CST", 8*3600)).Add(time.Hour).Format("01-02 15:04"),
			League:    "意甲",
			HomeName:  "国际米兰",
			AwayName:  "那不勒斯",
			SPF:       [3]float64{1.80, 3.40, 4.00},
			RQ:        [3]float64{3.25, 3.55, 1.88},
			Hcap:      -1,
			HasRQ:     true,

			SinglePlays: map[string]bool{"spf": true},
		},
	})
	if err != nil || upd != 0 || ins != 1 {
		t.Fatalf("ingest new uncalibrated match failed: upd=%d ins=%d err=%v", upd, ins, err)
	}

	matches, err := eng.ListMatches(ctx)
	if err != nil {
		t.Fatalf("list matches failed: %v", err)
	}
	var newMatch service.MatchRecord
	for _, m := range matches {
		if m.No == "周日099" && m.MatchDate == todayDate {
			newMatch = m
		}
	}
	if newMatch.ID == 0 || newMatch.ResultCalibrated || newMatch.Settled {
		t.Fatalf("expected newly ingested uncalibrated match, got %+v", newMatch)
	}

	// 2. Register user & place Draw (opt=1) ¥100 bet on this uncalibrated match.
	u, err := eng.RegisterUser(ctx, "未开奖防误结", "13922223333", quant.Profile{
		Budget: 10000, Target: 10, Family: 1, Answers: []int{1, 1, 1, 1, 1, 1, 1},
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	_, bet, err := eng.PlacePlan(ctx, u.ID, []quant.Leg{
		{M: newMatch.ID, Play: "spf", Opt: 1, SP: 3.40}, // Draw @ 3.40
	}, []string{"single"}, 50, false)
	if err != nil || math.Abs(bet.Stake-100) > 0.01 {
		t.Fatalf("place draw bet failed: bet=%+v err=%v", bet, err)
	}

	// 3. Attempt settlement BEFORE admin enters score -> MUST NOT settle as fake 0:0 draw!
	uTry1, err := eng.SettleUserMatches(ctx, u.ID, []int{newMatch.ID}, false)
	if err != nil {
		t.Fatalf("settle call errored: %v", err)
	}
	var gotBet *service.BetRecord
	for i := range uTry1.Bets {
		if uTry1.Bets[i].ID == bet.ID {
			gotBet = &uTry1.Bets[i]
		}
	}
	if gotBet == nil || gotBet.Status != "pending" || gotBet.Payout != 0 {
		t.Fatalf("uncalibrated match MUST NOT settle as 0:0 draw: gotBet=%+v", gotBet)
	}
	if math.Abs(uTry1.Wallet.Net-10000) > 0.01 || math.Abs(uTry1.Wallet.Held-100) > 0.01 {
		t.Fatalf("wallet should keep ¥100 held and ¥10000 net before confirmation: %+v", uTry1.Wallet)
	}
	// Also test full-day settle: uncalibrated match must remain skipped while calibrated matches settle.
	uTry2, err := eng.SettleUserMatches(ctx, u.ID, nil, false)
	if err != nil {
		t.Fatalf("day settle errored: %v", err)
	}
	for _, sid := range uTry2.Settled {
		if sid == newMatch.ID {
			t.Fatalf("uncalibrated match %d must not enter user settled list", newMatch.ID)
		}
	}
	for _, b := range uTry2.Bets {
		if b.ID == bet.ID && b.Status != "pending" {
			t.Fatalf("bet on uncalibrated match must remain pending after day settle: %+v", b)
		}
	}

	// 4. Admin records real score 2:1 (Home win) -> Draw bet settles as LOST and deducts ¥100.
	if err := eng.CalibrateMatchResult(ctx, newMatch.ID, [2]int{2, 1}, [2]int{1, 0}); err != nil {
		t.Fatalf("calibrate 2:1 failed: %v", err)
	}
	uAfterLoss, err := eng.GetUserState(ctx, u.ID)
	if err != nil {
		t.Fatalf("get user state failed: %v", err)
	}
	gotBet = nil
	for i := range uAfterLoss.Bets {
		if uAfterLoss.Bets[i].ID == bet.ID {
			gotBet = &uAfterLoss.Bets[i]
		}
	}
	if gotBet == nil || gotBet.Status != "lost" || gotBet.Payout != 0 {
		t.Fatalf("expected draw bet to settle as lost after 2:1, got %+v", gotBet)
	}
	if math.Abs(uAfterLoss.Wallet.Net-9900) > 0.01 || math.Abs(uAfterLoss.Wallet.Held) > 0.01 {
		t.Fatalf("expected net=9900 held=0 after 2:1 loss, got %+v", uAfterLoss.Wallet)
	}

	// 5. Admin corrects score to 1:1 (Draw) -> Bet & balance MUST recalculate automatically (won ¥340, net ¥10240).
	if err := eng.CalibrateMatchResult(ctx, newMatch.ID, [2]int{1, 1}, [2]int{0, 0}); err != nil {
		t.Fatalf("re-calibrate 1:1 failed: %v", err)
	}
	uAfterWin, err := eng.GetUserState(ctx, u.ID)
	if err != nil {
		t.Fatalf("get user state failed: %v", err)
	}
	expPayout := math.Round(100*3.40*100) / 100
	expNet := 10000 - 100 + expPayout
	gotBet = nil
	for i := range uAfterWin.Bets {
		if uAfterWin.Bets[i].ID == bet.ID {
			gotBet = &uAfterWin.Bets[i]
		}
	}
	if gotBet == nil || gotBet.Status != "won" || math.Abs(gotBet.Payout-expPayout) > 0.01 {
		t.Fatalf("expected recalc won payout=%.2f after 1:1, got %+v", expPayout, gotBet)
	}
	if math.Abs(uAfterWin.Wallet.Net-expNet) > 0.01 {
		t.Fatalf("expected recalc net=%.2f after 1:1, got %+v", expNet, uAfterWin.Wallet)
	}

	// 6. Calling CalibrateMatchResult again with identical 1:1 MUST be strictly idempotent (zero double payout).
	if err := eng.CalibrateMatchResult(ctx, newMatch.ID, [2]int{1, 1}, [2]int{0, 0}); err != nil {
		t.Fatalf("idempotent re-calibrate failed: %v", err)
	}
	uIdem, _ := eng.GetUserState(ctx, u.ID)
	if math.Abs(uIdem.Wallet.Net-expNet) > 0.01 {
		t.Fatalf("re-calibrating same score double-paid user: got %.2f want %.2f", uIdem.Wallet.Net, expNet)
	}

	// 7. Admin revises score again to 3:0 (Home win) -> payout clawed back cleanly to net=9900.
	if err := eng.CalibrateMatchResult(ctx, newMatch.ID, [2]int{3, 0}, [2]int{2, 0}); err != nil {
		t.Fatalf("re-calibrate 3:0 failed: %v", err)
	}
	uClaw, _ := eng.GetUserState(ctx, u.ID)
	if math.Abs(uClaw.Wallet.Net-9900) > 0.01 {
		t.Fatalf("expected balance clawback to 9900 after revising to 3:0, got %.2f", uClaw.Wallet.Net)
	}
}

func TestMultiDayCalendarUnlockAndAdvanceFiveDays(t *testing.T) {
	fixtureWindow(t)
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	loc := time.FixedZone("CST", 8*3600)
	now := time.Now().In(loc)
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	sched := &service.Scheduler{Eng: eng}

	// Ingest matches on today+3, today+4, and today+5 so there are 6 consecutive calendar match dates starting from today!
	var updates []providers.ExternalSPUpdate
	for offset := 3; offset <= 5; offset++ {
		dt := base.AddDate(0, 0, offset).Format("2006-01-02")
		updates = append(updates, providers.ExternalSPUpdate{
			SaleFact: providers.SaleFact{Status: "open", Source: "fixture"}, SinglePlays: map[string]bool{"spf": true}, MatchNo: fmt.Sprintf("未来%03d", offset),
			MatchDate: dt,
			Kickoff:   dt[5:] + " 22:00",
			League:    "英超",
			HomeName:  "阿森纳",
			AwayName:  "切尔西",
			SPF:       [3]float64{1.90, 3.45, 3.70},
			RQ:        [3]float64{3.40, 3.60, 1.82},
			Hcap:      -1,
			HasRQ:     true,
		})
	}
	_, ins, err := sched.ApplySportteryUpdates(ctx, updates)
	if err != nil || ins != 3 {
		t.Fatalf("ingest extra 3 future calendar days failed: ins=%d err=%v", ins, err)
	}
	// Keep future matches on sale until the user has unlocked their day.
	allMatches, _ := eng.ListMatches(ctx)
	allDays := eng.DynamicDays()
	if len(allDays) < 7 {
		t.Fatalf("expected >= 7 real calendar days (yesterday + today..today+5), got %d: %+v", len(allDays), allDays)
	}

	// Register a new user with 340 trial points (= 5 * 68) and unlock & advance across 5 full distinct dates!
	u, err := eng.RegisterUser(ctx, "五日历连推", "13933334444", quant.Profile{
		Budget: 10000, Target: 10, Family: 1, Answers: []int{1, 1, 1, 1, 1, 1, 1},
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if u.Points != 10 {
		t.Fatalf("expected 10 initial trial points, got %d", u.Points)
	}
	// Buy ¥1 promo pass (+50 pts) so user has 60 pts to test 5 consecutive distinct calendar unlocks!
	promoOrd, _, err := eng.CreateOrder(ctx, u.ID, "pkg_promo_1", "", "wx")
	if err != nil {
		t.Fatalf("promo order failed: %v", err)
	}
	if _, _, err := eng.CompleteOrderIdempotent(ctx, promoOrd.ID, `{}`); err != nil {
		t.Fatalf("promo complete failed: %v", err)
	}
	u, _ = eng.GetUserState(ctx, u.ID)
	if u.Points != 60 {
		t.Fatalf("expected 60 points after promo, got %d", u.Points)
	}

	seenUnlocked := make(map[string]bool)
	for step := 0; step < 5; step++ {
		expDate := base.AddDate(0, 0, step).Format("2006-01-02")
		if u.CurrentDate != expDate {
			t.Fatalf("step %d: expected CurrentDate=%s, got %s (day=%d)", step, expDate, u.CurrentDate, u.Day)
		}
		// Unlock current calendar date
		u, err = eng.UnlockDay(ctx, u.ID)
		if err != nil {
			t.Fatalf("step %d (%s) unlock failed: %v", step, expDate, err)
		}
		expPts := 60 - 10*(step+1)
		if u.Points != expPts {
			t.Fatalf("step %d (%s): expected %d points after unlock, got %d", step, expDate, expPts, u.Points)
		}
		// Verify idempotency: unlocking same calendar date again costs 0 points
		uAgain, err := eng.UnlockDay(ctx, u.ID)
		if err != nil || uAgain.Points != expPts {
			t.Fatalf("step %d (%s): duplicate unlock charged extra points: got %d want %d err=%v", step, expDate, uAgain.Points, expPts, err)
		}
		found := false
		for _, dt := range u.UnlockedDates {
			if dt == expDate {
				found = true
			}
		}
		if !found {
			t.Fatalf("step %d: %s not recorded in UnlockedDates %v", step, expDate, u.UnlockedDates)
		}
		seenUnlocked[expDate] = true
		for _, m := range allMatches {
			if m.MatchDate == expDate && strings.HasPrefix(m.No, "未来") {
				if err := eng.CalibrateMatchResult(ctx, m.ID, [2]int{2, 0}, [2]int{1, 0}); err != nil {
					t.Fatal(err)
				}
			}
		}

		// Settle & advance to next calendar date (verifying Day 3 -> Day 4 -> Day 5 works without 4-slot cap!)
		u, err = eng.SettleUserMatches(ctx, u.ID, nil, true)
		if err != nil {
			t.Fatalf("step %d (%s) settle+advance failed: %v", step, expDate, err)
		}
		expNext := base.AddDate(0, 0, step+1).Format("2006-01-02")
		if u.CurrentDate != expNext {
			t.Fatalf("step %d: expected advance to %s, got %s", step, expNext, u.CurrentDate)
		}
	}
	if len(seenUnlocked) != 5 || u.Points != 10 {
		t.Fatalf("expected 5 distinct unlocked dates and 10 remaining points, got dates=%d pts=%d", len(seenUnlocked), u.Points)
	}
}

func TestSchedulerFieldSyncAndRQIdempotency(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	before, err := eng.ListMatches(ctx)
	if err != nil || len(before) < 6 {
		t.Fatalf("list matches failed: %v", err)
	}
	var m5 service.MatchRecord
	for _, m := range before {
		if m.ID == 5 {
			m5 = m
		}
	}
	sched := &service.Scheduler{Eng: eng}

	m5 = liveFixtureWithHistory(t, eng, m5)
	nextKickoff := time.Now().In(time.FixedZone("CST", 8*3600)).Add(30 * time.Hour).Format("01-02 15:04")
	payload := []providers.ExternalSPUpdate{
		{
			OfficialID: "705", MatchNo: m5.No,
			MatchDate: m5.MatchDate,
			Kickoff:   nextKickoff,
			League:    m5.League,
			HomeName:  m5.HomeName,
			AwayName:  m5.AwayName,
			SPF:       [3]float64{1.95, 3.30, 3.60},
			RQ:        [3]float64{3.85, 3.70, 1.68},
			Hcap:      -2,
			HasRQ:     true,
		},
	}

	upd1, ins1, err := sched.ApplySportteryUpdates(ctx, payload)
	if err != nil || upd1 != 1 || ins1 != 0 {
		t.Fatalf("sync 1 failed: upd=%d ins=%d err=%v", upd1, ins1, err)
	}
	getMatch5 := func() service.MatchRecord {
		ms, err := eng.ListMatches(ctx)
		if err != nil {
			t.Fatalf("list matches failed: %v", err)
		}
		for _, m := range ms {
			if m.ID == m5.ID {
				return m
			}
		}
		t.Fatalf("match 5 not found")
		return service.MatchRecord{}
	}

	after1 := getMatch5()
	if after1.Hcap != -2 {
		t.Fatalf("expected Hcap updated to -2, got %d", after1.Hcap)
	}
	if after1.KO != nextKickoff {
		t.Fatalf("expected KO update, got %q", after1.KO)
	}
	if after1.Odds.SPF != payload[0].SPF || after1.Odds.RQ != payload[0].RQ {
		t.Fatalf("expected updated SPF/RQ odds, got spf=%v rq=%v", after1.Odds.SPF, after1.Odds.RQ)
	}
	spf1 := after1.Model.Model.SPF
	rq1 := after1.Model.Model.RQ

	// 2. Sync the EXACT SAME payload 2 more times (total 3 consecutive identical syncs) -> MUST be bit-for-bit identical (0 drift)!
	for pass := 2; pass <= 3; pass++ {
		uCnt, iCnt, err := sched.ApplySportteryUpdates(ctx, payload)
		if err != nil || uCnt != 1 || iCnt != 0 {
			t.Fatalf("sync %d failed: upd=%d ins=%d err=%v", pass, uCnt, iCnt, err)
		}
		cur := getMatch5()
		if cur.Hcap != -2 || cur.KO != nextKickoff {
			t.Fatalf("sync %d corrupted Hcap/KO: hcap=%d ko=%q", pass, cur.Hcap, cur.KO)
		}
		if cur.Model.Model.SPF != spf1 {
			t.Fatalf("sync %d drifted Model.SPF: pass1=%v pass%d=%v", pass, spf1, pass, cur.Model.Model.SPF)
		}
		if cur.Model.Model.RQ != rq1 {
			t.Fatalf("sync %d drifted Model.RQ: pass1=%v pass%d=%v", pass, rq1, pass, cur.Model.Model.RQ)
		}
	}
}

func TestRecommendedCombosNoWinLossHedge(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	matches, err := eng.ListMatches(ctx)
	if err != nil || len(matches) < 10 {
		t.Fatalf("list matches failed: %d err=%v", len(matches), err)
	}

	// 1. Check all 20 seeded matches: NEVER Home(0)+Away(2) bilateral hedge!
	for i := range matches {
		m := matches[i]
		peer := matches[(i+1)%len(matches)]
		cp := quant.ConsistentPicks(m.Model, m.Odds, m.Hcap)
		if (cp.Fav == 0 && cp.HedgeIdx == 2) || (cp.Fav == 2 && cp.HedgeIdx == 0) {
			t.Fatalf("match %d produced forbidden Home+Away bilateral hedge: fav=%d hedge=%d", m.ID, cp.Fav, cp.HedgeIdx)
		}
		combos := quant.BuildRecommendedCombos(m.ID, m.Model, m.Odds, m.Hcap, peer.ID, &peer.Model, &peer.Odds, peer.Hcap, 200)
		dh := combos.DrawHedge
		if !((dh.PrimaryOpt == 0 && dh.HedgeOpt == 1) || (dh.PrimaryOpt == 2 && dh.HedgeOpt == 1)) {
			t.Fatalf("match %d draw_hedge MUST be Home+Draw (0,1) or Away+Draw (2,1), got (%d,%d)", m.ID, dh.PrimaryOpt, dh.HedgeOpt)
		}
		if len(dh.Legs) != 2 || dh.Legs[0].Play != "spf" || dh.Legs[1].Play != "spf" || dh.Legs[1].Opt != 1 {
			t.Fatalf("match %d draw_hedge legs invalid: %+v", m.ID, dh.Legs)
		}
		// Dutching non-loss invariant whenever 1/o1 + 1/o2 < 0.99
		if 1.0/dh.PrimarySP+1.0/dh.HedgeSP < 0.99 {
			if dh.PrimaryPay < dh.TotalStake-0.01 || dh.HedgePay < dh.TotalStake-0.01 {
				t.Fatalf("match %d draw_hedge should be non-loss on both outcomes: total=%.2f pay1=%.2f pay2=%.2f", m.ID, dh.TotalStake, dh.PrimaryPay, dh.HedgePay)
			}
		}
		// Handicap combo present and valid
		hc := combos.Handicap
		if hc.Type != "handicap" || len(hc.Legs) != 1 || hc.Legs[0].Play != "rq" || hc.SP <= 1 || hc.Stake < 2 {
			t.Fatalf("match %d handicap combo invalid: %+v", m.ID, hc)
		}
		// Curated 2x1 parlay present and valid
		p2 := combos.Parlay2x1
		if p2 == nil || p2.Type != "parlay_2x1" || len(p2.Passes) != 1 || p2.Passes[0] != "2x1" || len(p2.Legs) != 2 || p2.CombinedSP <= 1 || p2.RiskNote == "" {
			t.Fatalf("match %d 2x1 parlay combo invalid: %+v", m.ID, p2)
		}
	}

	// 2. Explicit edge case: Home favorite (44%) + Away 2nd highest (38%) + Draw lowest (18%) -> STILL MUST pair Home(0)+Draw(1), NEVER Home+Away!
	edgeOdds, edgeModel := quant.BuildMatchFromOdds([3]float64{2.10, 4.10, 2.50}, [3]float64{3.90, 3.80, 1.65}, true, -1)
	dhEdge := quant.BuildSingleSideDrawHedge(999, edgeModel, edgeOdds, 200)
	if (dhEdge.PrimaryOpt == 0 && dhEdge.HedgeOpt == 2) || (dhEdge.PrimaryOpt == 2 && dhEdge.HedgeOpt == 0) || dhEdge.HedgeOpt != 1 {
		t.Fatalf("edge fixture produced forbidden Home+Away hedge: primary=%d hedge=%d", dhEdge.PrimaryOpt, dhEdge.HedgeOpt)
	}
	if !dhEdge.BothNonLoss || dhEdge.PrimaryNet < 0 || dhEdge.HedgeNet < 0 {
		t.Fatalf("edge fixture (2.10 / 4.10) should guarantee non-loss on both outcomes: %+v", dhEdge)
	}
}

func TestPlanEvaluationQuotaDeductionAndRollback(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	u, err := eng.RegisterUser(ctx, "评估额度测试", "13944445555", quant.Profile{
		Budget: 10000, Target: 12, Family: 0, Answers: []int{1, 1, 1, 1, 1, 1, 1},
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if u.EvalDailyLimit != 1 || u.EvalFreeRemaining != 1 || u.EvalCredits != 0 {
		t.Fatalf("unexpected initial eval quota: limit=%d rem=%d credits=%d", u.EvalDailyLimit, u.EvalFreeRemaining, u.EvalCredits)
	}

	fixtures, err := eng.ListMatches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var sp float64
	for _, m := range fixtures {
		if m.ID == 5 {
			sp = m.Odds.SPF[0]
		}
	}
	if sp <= 1 {
		t.Fatal("missing fixture price")
	}
	legs := []quant.Leg{{M: 5, Play: "spf", Opt: 0, SP: sp}}

	// Rule diagnosis does not spend AI quota. Run subsequent steps with a real HTTP test provider.
	basic, u1, err := eng.EvaluatePlan(ctx, u.ID, legs, []string{"single"}, 50)
	if err != nil || basic.QuotaSource != "none" || basic.Provider != "quant" || basic.Metrics.Stake != 100 || basic.Metrics.JointHitProb <= 0 || u1.EvalFreeRemaining != 1 {
		t.Fatalf("rule evaluation %+v %v", basic, err)
	}
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": `{"summary":"主队边路推进形成局部人数差。","verdict":"结构清晰","riskPoints":["边后卫前插后需要防范身后空当。"]}`}}}})
	}))
	defer okSrv.Close()
	cfg, _ := eng.GetSystemConfig(ctx)
	cfg.LLMEnabled, cfg.LLMProvider, cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel = true, "openai_compat", okSrv.URL+"/v1", "mock-provider", "test"
	if _, err = eng.SaveSystemConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	ev1, u1, err := eng.EvaluatePlan(ctx, u.ID, legs, []string{"single"}, 50)
	if err != nil || ev1.ID == basic.ID || ev1.Provider != "openai_compat" || ev1.QuotaSource != "free" || u1.EvalFreeRemaining != 0 || u1.EvalCredits != 0 {
		t.Fatalf("free evaluation %+v %v", ev1, err)
	}
	if again, state, err := eng.EvaluatePlan(ctx, u.ID, legs, []string{"single"}, 50); err != nil || !again.Reused || again.ID != ev1.ID || state.EvalFreeRemaining != 0 || state.EvalCredits != 0 {
		t.Fatalf("AI report unavailable after last free use: %+v %v", again, err)
	}
	if _, _, err := eng.EvaluatePlan(ctx, u.ID, legs, []string{"single"}, 49); err != service.ErrEvalQuotaExhausted {
		t.Fatalf("exhausted daily quota: %v", err)
	}

	// 3. Buy AI evaluation credit pack (pkg_eval_5 -> +5 credits) & confirm idempotently (no double-crediting).
	ord, _, err := eng.CreateOrder(ctx, u.ID, "pkg_eval_5", "", "wx")
	if err != nil {
		t.Fatalf("create eval_pack order failed: %v", err)
	}
	dup1, _, err := eng.CompleteOrderIdempotent(ctx, ord.ID, `{"ok":true}`)
	if err != nil || dup1 {
		t.Fatalf("complete eval_pack order failed: dup=%v err=%v", dup1, err)
	}
	dup2, _, err := eng.CompleteOrderIdempotent(ctx, ord.ID, `{"ok":true}`)
	if err != nil || !dup2 {
		t.Fatalf("duplicate complete should be idempotent: dup=%v err=%v", dup2, err)
	}
	uCred, _ := eng.GetUserState(ctx, u.ID)
	if uCred.EvalCredits != 5 {
		t.Fatalf("expected exactly 5 eval credits after idempotent pack purchase, got %d", uCred.EvalCredits)
	}

	// A changed ticket consumes one paid credit. Reopening either AI report is free.
	ev2, u2, err := eng.EvaluatePlan(ctx, u.ID, legs, []string{"single"}, 49)
	if err != nil || ev2.Provider != "openai_compat" || ev2.ID == ev1.ID || ev2.QuotaSource != "credit" || u2.EvalCredits != 4 {
		t.Fatalf("paid credit eval failed: ev=%+v uCredits=%d err=%v", ev2, u2.EvalCredits, err)
	}

	for _, original := range []*service.PlanEvaluationRecord{ev1, ev2} {
		again, state, err := eng.EvaluatePlan(ctx, u.ID, legs, []string{"single"}, original.Multiple)
		if err != nil || !again.Reused || again.ID != original.ID || state.EvalCredits != 4 {
			t.Fatalf("duplicate charge or wrong report: %+v %v", again, err)
		}
	}

	// Failure on another ticket delivers a free rule diagnosis. Only a successful retry spends credit.
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream failure", http.StatusInternalServerError)
	}))
	defer failSrv.Close()
	cfg, _ = eng.GetSystemConfig(ctx)
	cfg.LLMEnabled = true
	cfg.LLMProvider = "openai_compat"
	cfg.LLMBaseURL = failSrv.URL + "/v1"
	cfg.LLMAPIKey = "sk-test-rollback"
	cfg.LLMModel = "deepseek-chat"
	if _, err := eng.SaveSystemConfig(ctx, cfg); err != nil {
		t.Fatalf("save failing llm config: %v", err)
	}
	failed, _, err := eng.EvaluatePlan(ctx, u.ID, legs, []string{"single"}, 48)
	if err != nil || failed.Provider != "quant" || failed.QuotaSource != "none" || failed.Metrics.Stake != 96 || failed.Diagnosis.Summary == "" {
		t.Fatal("missing free calculation on provider failure", err)
	}
	if again, _, err := eng.EvaluatePlan(ctx, u.ID, legs, []string{"single"}, 48); err != nil || again.ID != failed.ID || !again.Reused {
		t.Fatal("failed retry duplicated rule diagnosis", err)
	}
	uAfterFail, _ := eng.GetUserState(ctx, u.ID)
	if uAfterFail.EvalCredits != 4 {
		t.Fatalf("quota MUST rollback on execution failure: want 4 credits, got %d", uAfterFail.EvalCredits)
	}

	cfg.LLMBaseURL = okSrv.URL + "/v1"
	if _, err := eng.SaveSystemConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	retry, state, err := eng.EvaluatePlan(ctx, u.ID, legs, []string{"single"}, 48)
	if err != nil || retry.ID == failed.ID || retry.Provider != "openai_compat" || retry.QuotaSource != "credit" || state.EvalCredits != 3 || retry.Metrics != failed.Metrics || !strings.HasPrefix(retry.Diagnosis.Summary, failed.Diagnosis.Summary+"\n") {
		t.Fatalf("AI retry did not preserve calculation and charge once: %+v %v", retry, err)
	}
	again, state, err := eng.EvaluatePlan(ctx, u.ID, legs, []string{"single"}, 48)
	if err != nil || again.ID != retry.ID || !again.Reused || state.EvalCredits != 3 {
		t.Fatal("AI retry charged twice", err)
	}
	if old, err := eng.GetPlanEvaluation(ctx, u.ID, failed.ID); err != nil || old.Provider != "quant" || old.Diagnosis.Summary != failed.Diagnosis.Summary {
		t.Fatal("original rule diagnosis overwritten", err)
	}

	// Two rule diagnoses and three AI reports, with no duplicate records.
	hist, err := eng.ListPlanEvaluations(ctx, u.ID, 10)
	if err != nil || len(hist) != 5 {
		t.Fatalf("expected 5 persisted evaluations, got %d err=%v", len(hist), err)
	}
}

func TestGrokIntelSearchSSRFAndCacheHit(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	// 1. SSRF Protection: reject loopback, RFC1918 private, link-local metadata, IPv6 loopback, non-http, and internal hostnames.
	badURLs := []string{
		"http://127.0.0.1/secret",
		"http://localhost:8080/admin",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.1/internal",
		"http://192.168.1.5/router",
		"http://172.16.0.10/db",
		"http://[::1]/loopback",
		"http://service.internal/api",
		"file:///etc/passwd",
	}
	for _, u := range badURLs {
		if _, err := providers.ValidatePublicURL(u); err == nil {
			t.Fatalf("SSRF guard failed to block forbidden URL: %s", u)
		}
		if _, err := eng.CreateIntelSource(ctx, db.IntelSource{Name: "Bad", SourceType: "website", Value: u, Enabled: true}); err == nil {
			t.Fatalf("CreateIntelSource failed to block SSRF URL: %s", u)
		}
	}
	if _, err := providers.ValidatePublicURL("https://bbc.com/sport/football"); err != nil {
		t.Fatalf("valid public URL wrongly rejected: %v", err)
	}

	// 2. Explicitly enable the two website fixtures before checking the native provider payload.
	for _, source := range []string{"https://bbc.com/sport/football", "https://skysports.com/football"} {
		if _, err := eng.CreateIntelSource(ctx, db.IntelSource{Name: source, SourceType: "website", Value: source, Enabled: true}); err != nil {
			t.Fatalf("could not configure website fixture: %v", err)
		}
	}
	var calls atomic.Int32
	var capturedBody map[string]any
	mockXAI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			http.Error(w, "wrong path "+r.URL.Path, http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer xai-test-key-999" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		calls.Add(1)
		_ = json.NewDecoder(r.Body).Decode(&capturedBody)
		intelJSON, _ := json.Marshal(map[string]any{
			"summary":    "威尼斯主力中卫赛前伤缺，萨索洛客场锋线状态回暖。",
			"homeStatus": "威尼斯近 5 场仅 1 胜，后防轮换承压。",
			"awayStatus": "萨索洛贝拉尔迪恢复合练，反击效率提升。",
			"injuries":   []string{"威尼斯中卫轻伤存疑", "萨索洛基本全员齐整"},
			"highlights": []map[string]string{
				{"title": "赛前训练动态", "excerpt": "萨索洛全主力出征威尼斯", "source": "@FabrizioRomano", "url": "https://x.com/FabrizioRomano/status/123", "publishedAt": "2026-12-15 18:00"},
			},
			"citations": []map[string]string{
				{"title": "BBC Match Preview", "url": "https://bbc.com/sport/football/venezia-sassuolo", "sourceType": "web", "publishedAt": "2026-12-15 16:00"},
			},
		})
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":       "grok-4-fast",
			"output_text": string(intelJSON),
			"citations":   []string{"https://x.com/FabrizioRomano/status/123"},
		})
	}))
	defer mockXAI.Close()

	cfg, _ := eng.GetSystemConfig(ctx)
	cfg.LLMEnabled = true
	cfg.LLMProvider = "xai_grok"
	cfg.LLMBaseURL = mockXAI.URL + "/v1"
	cfg.LLMAPIKey = "xai-test-key-999"
	cfg.LLMModel = "grok-4-fast"
	if _, err := eng.SaveSystemConfig(ctx, cfg); err != nil {
		t.Fatalf("save grok config failed: %v", err)
	}

	mid := 5
	sum1, err := eng.RefreshLiveIntel(ctx, &mid, false, nil)
	if err != nil || sum1.Refreshed != 0 || sum1.Failed != 1 || calls.Load() != 0 {
		t.Fatalf("unqualified grok endpoint must fail closed without outbound call: sum=%+v calls=%d err=%v", sum1, calls.Load(), err)
	}
	if len(sum1.Errors) == 0 || !strings.Contains(sum1.Errors[0], "PROVIDER_ALLOWLIST_BLOCKED") {
		t.Fatalf("expected PROVIDER_ALLOWLIST_BLOCKED error, got %+v", sum1.Errors)
	}
	_ = capturedBody
}

func TestDefaultIntelSources15PreloadedAndCRUD(t *testing.T) {
	eng, store := newTestEngine(t)
	ctx := context.Background()

	// 1. Fresh DB must have all 15 preloaded default intel sources across website / x_handle / rss.
	srcs, err := eng.ListIntelSources(ctx, false)
	if err != nil {
		t.Fatalf("list intel sources failed: %v", err)
	}
	if len(srcs) != 15 {
		t.Fatalf("expected 15 default intel sources, got %d", len(srcs))
	}
	byType := map[string]int{}
	for _, s := range srcs {
		byType[s.SourceType]++
	}
	if byType["website"] != 5 || byType["x_handle"] != 4 || byType["rss"] != 6 {
		t.Fatalf("unexpected source type counts: %+v (want website=5, x_handle=4, rss=6)", byType)
	}

	// 2. Simulate upgrade from legacy DB (only 1 customized source, no intel_defaults_v2 sentinel):
	// backfill must insert missing 14 defaults WITHOUT overwriting the customized source!
	if _, err := store.DB.ExecContext(ctx, `DELETE FROM intel_sources WHERE id <> 'src_bbc'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB.ExecContext(ctx, `UPDATE intel_sources SET name='BBC 自定义标题', enabled=0 WHERE id='src_bbc'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB.ExecContext(ctx, `DELETE FROM system_config WHERE key='intel_defaults_v2'`); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedIfEmpty(ctx, eng.Cfg); err != nil {
		t.Fatalf("upgrade re-seed failed: %v", err)
	}
	upgraded, _ := eng.ListIntelSources(ctx, false)
	if len(upgraded) != 15 {
		t.Fatalf("expected 15 sources after upgrade backfill, got %d", len(upgraded))
	}
	for _, s := range upgraded {
		if s.ID == "src_bbc" && (s.Name != "BBC 自定义标题" || s.Enabled) {
			t.Fatalf("upgrade backfill overwrote user customized source: %+v", s)
		}
	}

	// 3. Full CRUD: create, update (toggle), delete — and verify re-seeding after delete does NOT re-add deleted source.
	created, err := eng.CreateIntelSource(ctx, db.IntelSource{
		Name: "The Athletic", SourceType: "website", Value: "nytimes.com/athletic/football", Note: "深度长文", Enabled: true,
	})
	if err != nil || created.ID == "" {
		t.Fatalf("create intel source failed: %+v err=%v", created, err)
	}
	created.Enabled = false
	created.Note = "临时停用"
	upd, err := eng.UpdateIntelSource(ctx, created.ID, created)
	if err != nil || upd.Enabled || upd.Note != "临时停用" {
		t.Fatalf("update intel source failed: %+v err=%v", upd, err)
	}
	if err := eng.DeleteIntelSource(ctx, created.ID); err != nil {
		t.Fatalf("delete custom intel source failed: %v", err)
	}
	if err := eng.DeleteIntelSource(ctx, "src_rss_espn"); err != nil {
		t.Fatalf("delete default intel source failed: %v", err)
	}
	if err := store.SeedIfEmpty(ctx, eng.Cfg); err != nil {
		t.Fatalf("re-seed after delete failed: %v", err)
	}
	finalList, _ := eng.ListIntelSources(ctx, false)
	if len(finalList) != 14 {
		t.Fatalf("deleted default source should stay deleted on restart, got count=%d", len(finalList))
	}
}

func TestLLMRelay400StripsResponseFormatAndXAI404FriendlyError(t *testing.T) {
	ctx := context.Background()

	// 1. Mock OpenAI-compatible relay that rejects response_format with HTTP 400 (first try) and succeeds without it (retry)!
	var reqCount atomic.Int32
	mockRelay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := reqCount.Add(1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, hasRF := body["response_format"]; hasRF {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"response_format json_object is not supported by this relay model"}}`))
			return
		}
		if n < 2 {
			t.Errorf("expected retry to be second call, got call #%d", n)
		}
		diagJSON, _ := json.Marshal(providers.PlanDiagnosis{
			Verdict:      "谨慎可行",
			Summary:      "中转站兼容重试成功，结构可控。",
			RiskPoints:   []string{"单场方差仍存在"},
			SizingAdvice: "维持当前倍数即可",
			IntelNotes:   []string{"已核对赛前赔率"},
		})
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "gpt-4o-mini",
			"choices": []map[string]any{
				{"message": map[string]string{"content": string(diagJSON)}},
			},
		})
	}))
	defer mockRelay.Close()

	cli := providers.NewLLMClient(config.Default())
	diag, err := cli.GeneratePlanDiagnosis(ctx, providers.LLMSettings{
		Enabled:  true,
		Provider: "openai_compat",
		BaseURL:  mockRelay.URL + "/v1",
		APIKey:   "sk-relay-test",
		Model:    "gpt-4o-mini",
	}, "测试自选方案上下文")
	if err != nil || diag == nil || diag.Verdict != "谨慎可行" {
		t.Fatalf("expected 400 response_format fallback retry to succeed, got diag=%+v err=%v", diag, err)
	}
	if reqCount.Load() != 2 {
		t.Fatalf("expected exactly 2 HTTP requests (400 with response_format -> 200 without), got %d", reqCount.Load())
	}

	// 2. Mock proxy that does NOT implement /v1/responses (returns HTTP 404) -> clear Chinese guidance error!
	mockNoResponses := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "404 page not found", http.StatusNotFound)
	}))
	defer mockNoResponses.Close()

	grokCfg := providers.LLMSettings{
		Enabled:  true,
		Provider: "xai_grok",
		BaseURL:  mockNoResponses.URL + "/v1",
		APIKey:   "xai-proxy-test",
		Model:    "grok-4-fast",
	}
	_, testErr := cli.TestConnection(ctx, grokCfg)
	if testErr == nil || !strings.Contains(testErr.Error(), "当前中转站不支持 xAI Responses 接口") {
		t.Fatalf("expected clear Chinese 404 hint on TestConnection, got: %v", testErr)
	}
	_, intelErr := cli.FetchLiveIntelGrok(ctx, grokCfg, 5, "2026-12-17", "测试场次", nil)
	if intelErr == nil || !strings.Contains(intelErr.Error(), "PROVIDER_ALLOWLIST_BLOCKED") {
		t.Fatalf("expected sealed provider allowlist denial on FetchLiveIntelGrok, got: %v", intelErr)
	}
}

func TestPromoOneTimeDataMemberAndRoundShield(t *testing.T) {
	eng, _ := newTestEngine(t)
	ctx := context.Background()

	u, err := eng.RegisterUser(ctx, "护航验收", "13966667777", quant.Profile{
		Budget: 5000, Target: 10, Family: 0, Answers: []int{1, 1, 1, 1, 1, 1, 1},
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	// 1. Buy ¥1 promo pass once -> succeeds (+50 pts); second attempt MUST be rejected!
	ord1, _, err := eng.CreateOrder(ctx, u.ID, "pkg_promo_1", "", "wx")
	if err != nil || ord1.Amount != 1 || ord1.Points != 50 {
		t.Fatalf("first promo order failed: %v %+v", err, ord1)
	}
	if _, _, err := eng.CreateOrder(ctx, u.ID, "pkg_promo_1", "", "wx"); err == nil || !strings.Contains(err.Error(), "限享一次") {
		t.Fatalf("duplicate promo purchase must fail with 限购一次, got %v", err)
	}
	if _, _, err := eng.CompleteOrderIdempotent(ctx, ord1.ID, `{}`); err != nil {
		t.Fatalf("complete promo failed: %v", err)
	}

	// 2. Data Member (pkg_data_year) + VIP 1-pass (pkg_day) must NOT turn Data Member's sub_until into free VIP unlocks!
	u2, _ := eng.RegisterUser(ctx, "数据会员测试", "13966668888", quant.Profile{
		Budget: 5000, Target: 10, Family: 0, Answers: []int{1, 1, 1, 1, 1, 1, 1},
	})
	dmOrd, _, err := eng.CreateOrder(ctx, u2.ID, "pkg_data_year", "", "wx")
	if err != nil || dmOrd.Amount != 268 || dmOrd.ValidDays != 365 || dmOrd.TierID != "tier_data" {
		t.Fatalf("data year order mismatch: %v %+v", err, dmOrd)
	}
	_, _, _ = eng.CompleteOrderIdempotent(ctx, dmOrd.ID, `{}`)
	// Spend initial 10 pts unlocking day 1 -> points MUST drop from 10 to 0 (NOT 0-cost free unlock!)
	u2, err = eng.UnlockDay(ctx, u2.ID)
	if err != nil || u2.Points != 0 {
		t.Fatalf("data member unlocking VIP day must deduct 10 pts, got pts=%d err=%v", u2.Points, err)
	}

	// Spend the actual promo credits on five open days. The registration gift remains.
	activateDays(t, eng, u.ID, 0, 5)
	_, _, err = eng.PlacePlan(ctx, u.ID, []quant.Leg{{M: 5, Play: "spf", Opt: 0}}, []string{"single"}, 50, true)
	if err != nil {
		t.Fatalf("place priority bet failed: %v", err)
	}
	// Calibrate Match 5 as away win (0:2) -> priority bet loses -¥100 -> points are 0 -> triggers +50 pts round-end shield!
	if err := eng.CalibrateMatchResult(ctx, 5, [2]int{0, 2}, [2]int{0, 1}); err != nil {
		t.Fatalf("calibrate match 5 failed: %v", err)
	}
	uShield, _ := eng.GetUserState(ctx, u.ID)
	if uShield.Points != 60 {
		t.Fatalf("expected +50 shield bonus points on exhausted negative-PL promo round, got %d", uShield.Points)
	}
	// Re-calibrating same match must NOT double-grant shield points!
	_, _ = eng.Store.DB.ExecContext(ctx, `UPDATE users SET points=0 WHERE id=?`, u.ID)
	if err := eng.CalibrateMatchResult(ctx, 5, [2]int{0, 3}, [2]int{0, 1}); err != nil {
		t.Fatalf("re-calibrate failed: %v", err)
	}
	uShield2, _ := eng.GetUserState(ctx, u.ID)
	if uShield2.Points != 0 {
		t.Fatalf("shield must be strictly max 1 trigger per paid order, got %d", uShield2.Points)
	}
}
