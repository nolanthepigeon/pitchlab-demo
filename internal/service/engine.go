package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"math/big"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/bcrypt"

	"pitchlab/internal/auth"
	"pitchlab/internal/config"
	"pitchlab/internal/db"
	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
)

var (
	phoneRe         = regexp.MustCompile(`^1[3-9]\d{9}$`)
	ErrNotFound     = errors.New("记录不存在")
	ErrUnauthorized = errors.New("未登录或会话已失效")
	ErrForbidden    = errors.New("无权执行此操作")
	ErrBadRequest   = errors.New("请求参数无效")
	ErrQuoteChanged = errors.New("套餐信息已变更，请核对最新价格与权益后重试，本次未创建订单")
)

var idSeq atomic.Uint64

func newID(prefix string) string {
	return fmt.Sprintf("%s%s%x", prefix, strconv.FormatInt(time.Now().UnixMilli(), 36), idSeq.Add(1))
}

func maskPhone(p string) string {
	if len(p) == 11 {
		return p[:3] + "****" + p[7:]
	}
	return p
}

// ---------- Data Transfer Objects matching frontend contract ----------

type InboxMsg struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Body  string `json:"body"`
	At    int64  `json:"at"`
}

type CRMNote struct {
	At   int64  `json:"at"`
	By   string `json:"by"`
	Text string `json:"text"`
}

type BetRecord struct {
	ID         string      `json:"id"`
	Epoch      int         `json:"epoch"`
	Day        int         `json:"day"`
	Kind       string      `json:"kind"`
	Legs       []quant.Leg `json:"legs"`
	Notes      [][]int     `json:"notes"`
	Passes     []string    `json:"passes"`
	Multiple   int         `json:"multiple"`
	Count      int         `json:"count"`
	Stake      float64     `json:"stake"`
	MaxPrize   float64     `json:"maxPrize"`
	Odds       float64     `json:"odds"`
	Mode       string      `json:"mode"`
	IsPriority bool        `json:"isPriority"`
	Source     string      `json:"source,omitempty"`
	Status     string      `json:"status"`
	Payout     float64     `json:"payout"`
	At         int64       `json:"at"`
	SettledAt  int64       `json:"settledAt,omitempty"`

	ReviewReason string  `json:"reviewReason,omitempty"`
	passOrderID  *string // nil only for records predating order attribution
	RecordFenceMeta
}

type PlanRecord struct {
	EvaluationID       string      `json:"evaluationId,omitempty"`
	EvaluationProvider string      `json:"evaluationProvider,omitempty"`
	ID                 string      `json:"id"`
	At                 int64       `json:"at"`
	Day                int         `json:"day"`
	Epoch              int         `json:"epoch"`
	Legs               []quant.Leg `json:"legs"`
	Passes             []string    `json:"passes"`
	Multiple           int         `json:"multiple"`
	Count              int         `json:"count"`
	Stake              float64     `json:"stake"`
	MaxPrize           float64     `json:"maxPrize"`
	BetID              string      `json:"betId"`
	IsPriority         bool        `json:"isPriority"`
	Source             string      `json:"source,omitempty"`
}

type SnapshotRecord struct {
	Epoch   int     `json:"epoch"`
	Label   string  `json:"label"`
	Initial float64 `json:"initial"`
	Net     float64 `json:"net"`
	Ret     float64 `json:"ret"`
	DD      float64 `json:"dd"`
	Bets    int     `json:"bets"`
	Hits    int     `json:"hits"`
	At      int64   `json:"at"`
}

type OrderRecord struct {
	ID          string  `json:"id"`
	UID         string  `json:"uid"`
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	PackageID   string  `json:"packageId,omitempty"`
	PackageName string  `json:"packageName,omitempty"`
	ValidDays   int     `json:"validDays"`
	TierID      string  `json:"tierId,omitempty"`
	EvalCredits int     `json:"evalCredits,omitempty"`
	Provider    string  `json:"provider"`
	Channel     string  `json:"channel"`
	Amount      float64 `json:"amount"`
	Points      int     `json:"points"`
	Seq         int     `json:"seq"`
	Status      string  `json:"status"`
	At          int64   `json:"at"`
	PaidAt      int64   `json:"paidAt,omitempty"`
	ProcessedAt int64   `json:"processedAt,omitempty"`
	UnlockDate  string  `json:"unlockDate,omitempty"`
	Live        bool    `json:"live"`
	RecordFenceMeta
}

type NotificationRecord struct {
	Read    bool     `json:"read"`
	Version int64    `json:"version,omitempty"`
	Source  string   `json:"source,omitempty"`
	PlanIDs []string `json:"planIds,omitempty"`
	ID      int64    `json:"id"`
	Tag     string   `json:"tag"`
	Title   string   `json:"title"`
	Body    string   `json:"body"`
	MatchID int      `json:"mid"`
	At      int64    `json:"at"`
}

type WalletStats struct {
	Initial   float64 `json:"initial"`
	PL        float64 `json:"pl"`
	Held      float64 `json:"held"`
	Net       float64 `json:"net"`
	Available float64 `json:"available"`
	Ret       float64 `json:"ret"`
	DD        float64 `json:"dd"`
	CurDD     float64 `json:"curDD"`
	Hits      int     `json:"hits"`
	Done      int     `json:"done"`
	Count     int     `json:"count"`
}

type UserState struct {
	dayCost           int
	DailyDecision     *DailyDecision     `json:"dailyDecision,omitempty"`
	ID                string             `json:"id"`
	Name              string             `json:"name"`
	Phone             string             `json:"phone"`
	Created           int64              `json:"created"`
	Profile           quant.Profile      `json:"profile"`
	Level             int                `json:"level"`
	TierID            string             `json:"tierId"`
	BaseTierID        string             `json:"baseTierId"`
	PassTierID        string             `json:"passTierId,omitempty"`
	DataSubscription  bool               `json:"dataSubscription"`
	FullSubscription  bool               `json:"fullSubscription"`
	TierName          string             `json:"tierName"`
	TierBadgeColor    string             `json:"tierBadgeColor"`
	Permissions       db.TierPermissions `json:"permissions"`
	Points            int                `json:"points"`
	EvalDailyLimit    int                `json:"evalDailyLimit"`
	EvalFreeUsed      int                `json:"evalFreeUsed"`
	EvalFreeRemaining int                `json:"evalFreeRemaining"`
	EvalCredits       int                `json:"evalCredits"`
	Epoch             int                `json:"epoch"`
	Initial           float64            `json:"initial"`
	Day               int                `json:"day"`
	CurrentDate       string             `json:"currentDate"`
	Unlocked          []int              `json:"unlocked"`
	UnlockedDates     []string           `json:"unlockedDates"`
	Settled           []int              `json:"settled"`
	Bets              []BetRecord        `json:"bets"`
	Events            [][3]any           `json:"events"`
	RechargeCount     int                `json:"rechargeCount"`
	RecoveryUsed      map[string]bool    `json:"recoveryUsed"`
	RecoveryMode      bool               `json:"recoveryMode"`
	TrialDone         bool               `json:"trialDone"`
	TrialGrantCount   int                `json:"trialGrantCount"`
	LastGrantDay      int                `json:"lastGrantDay"`
	LastGrantDate     string             `json:"lastGrantDate,omitempty"`
	PendingReonboard  bool               `json:"pendingReonboard"`
	Snapshots         []SnapshotRecord   `json:"snapshots"`
	SubUntil          string             `json:"subUntil"`
	NudgedDay         int                `json:"nudgedDay"`
	Low               float64            `json:"low"`
	Inbox             []InboxMsg         `json:"inbox"`
	Breakers          int                `json:"breakers"`
	Plans             []PlanRecord       `json:"plans"`
	IsDemo            bool               `json:"isDemo,omitempty"`
	Wallet            WalletStats        `json:"wallet"`
	RecordFenceMeta
	passRounds []*passRound
	passDays   map[string]*passRound
}

type MatchRecord struct {
	dailyModel  string                        // private: eligible promoted model for value comparison
	IsDemo      bool                          `json:"isDemo"`
	ID          int                           `json:"id"`
	Day         int                           `json:"day"`
	Seq         int                           `json:"seq"`
	MatchDate   string                        `json:"matchDate,omitempty"`
	No          string                        `json:"no"`
	KO          string                        `json:"ko"`
	KOISO       string                        `json:"koIso"`
	Home        string                        `json:"home"`
	Away        string                        `json:"away"`
	HomeName    string                        `json:"homeName,omitempty"`
	AwayName    string                        `json:"awayName,omitempty"`
	League      string                        `json:"league"`
	Stage       string                        `json:"stage"`
	Hcap        int                           `json:"hcap"`
	FT          [2]int                        `json:"ft"`
	HT          [2]int                        `json:"ht"`
	HTKnown     bool                          `json:"htKnown"`
	Voided      bool                          `json:"voided,omitempty"`
	Odds        quant.OddsSet                 `json:"odds"`
	Model       quant.MatchModel              `json:"model"`
	SPSnapshots map[string][]quant.SPSnapshot `json:"spSnapshots,omitempty"`
	Meta        json.RawMessage               `json:"meta"`
	Gossip      json.RawMessage               `json:"gossip"`
	LiveIntel   *providers.LiveIntelReport    `json:"liveIntel,omitempty"`
	RecordFenceMeta
	ResultCalibrated bool `json:"resultCalibrated"`
	LLMGenerated     bool `json:"llmGenerated"`
	Settled          bool `json:"settled"`
}

type Engine struct {
	reportBusy   atomic.Bool
	sportsBusy   atomic.Bool
	intelBusy    atomic.Bool
	newsClient   *http.Client
	Store        *db.Store
	Cfg          config.Config
	SMS          providers.SMSProvider
	Pay          providers.PayProvider
	LLM          *providers.LLMClient
	Sports       *providers.SportsAdapter
	Index        quant.IndexProvider
	SMSLimit     *auth.SMSLimiter
	Days         []db.DayInfo
	RuntimeEpoch string
}

func NewEngine(store *db.Store, cfg config.Config) (*Engine, error) {
	calSHA, promptSHA, err := verifyRuntimeSeals()
	if err != nil {
		return nil, err
	}
	bundle, err := db.LoadSeedBundle()
	if err != nil {
		return nil, err
	}
	var idxProvider quant.IndexProvider = quant.SyntheticIndexProvider{}
	if strings.ToLower(cfg.IndexProvider) == "commercial" {
		idxProvider = &quant.CommercialIndexProvider{
			BaseURL:  cfg.CommercialIndexURL,
			APIKey:   cfg.CommercialIndexKey,
			Fallback: quant.SyntheticIndexProvider{},
		}
	}
	return &Engine{
		Store:        store,
		Cfg:          cfg,
		SMS:          providers.NewSMSProvider(cfg),
		Pay:          providers.NewPayProvider(cfg),
		LLM:          providers.NewLLMClient(cfg),
		newsClient:   providers.NewSafePublicHTTPClient(8 * time.Second),
		Sports:       providers.NewSportsAdapter(cfg),
		Index:        idxProvider,
		SMSLimit:     auth.NewSMSLimiter(cfg.SMSRatePhoneSec, cfg.SMSRateIPHourly),
		Days:         bundle.Days,
		RuntimeEpoch: ComputeServiceRuntimeEpoch("", calSHA, promptSHA),
	}, nil
}

// ---------- System Config ----------

func (e *Engine) GetSystemConfig(ctx context.Context) (db.SystemConfig, error) {
	def := db.DefaultSystemConfig()
	var raw string
	err := e.Store.DB.QueryRowContext(ctx, `SELECT value_json FROM system_config WHERE key='main'`).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return def, nil
		}
		return def, err
	}
	// Unmarshal directly onto DefaultSystemConfig so any newly introduced keys inherit clean defaults
	// while explicit saved values (including false or empty strings) are respected.
	c := db.DefaultSystemConfig()
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return def, nil
	}
	if strings.TrimSpace(c.SiteName) == "" {
		c.SiteName = def.SiteName
	}
	if strings.TrimSpace(c.SiteEnName) == "" {
		c.SiteEnName = def.SiteEnName
	}
	if strings.TrimSpace(c.SiteSubtitle) == "" {
		c.SiteSubtitle = def.SiteSubtitle
	}
	if strings.TrimSpace(c.SiteTagline) == "" {
		c.SiteTagline = def.SiteTagline
	}
	if strings.TrimSpace(c.FooterDisclaimer) == "" {
		c.FooterDisclaimer = def.FooterDisclaimer
	}
	if strings.TrimSpace(c.AIName) == "" {
		c.AIName = def.AIName
	}
	if c.TrialDays < 1 {
		c.TrialDays = def.TrialDays
	}
	if c.DefaultVirtualBudget < 100 {
		c.DefaultVirtualBudget = def.DefaultVirtualBudget
	}
	if c.DefaultDrawdown < 1 || c.DefaultDrawdown > 50 {
		c.DefaultDrawdown = def.DefaultDrawdown
	}
	if c.DefaultStakePct <= 0 {
		c.DefaultStakePct = def.DefaultStakePct
	}
	if c.MinStakeYuan < 2 {
		c.MinStakeYuan = def.MinStakeYuan
	}
	if c.SmallBankrollCapPct < c.DefaultStakePct {
		c.SmallBankrollCapPct = def.SmallBankrollCapPct
	}
	if c.Copy == nil {
		c.Copy = def.Copy
	} else {
		for k, v := range def.Copy {
			if _, ok := c.Copy[k]; !ok {
				c.Copy[k] = v
			}
		}
	}
	// A fresh system_config contains placeholder settings. Until configured
	// in the admin panel, take the startup URL, key and model as one unit.
	if !c.LLMConfigured && !c.LLMEnabled && c.LLMAPIKey == "" && c.LLMBaseURL == def.LLMBaseURL && c.LLMModel == def.LLMModel {
		if startup := e.LLM.FallbackSettings(); startup.Ready() {
			c.LLMEnabled, c.LLMBaseURL, c.LLMModel = true, startup.BaseURL, startup.Model
		}
	}
	// Keep recoveryLimit and recoveryMaxCount in sync.
	if c.RecoveryMaxCount > 0 && c.RecoveryLimit == 0 {
		c.RecoveryLimit = c.RecoveryMaxCount
	}
	if c.RecoveryLimit > 0 {
		c.RecoveryMaxCount = c.RecoveryLimit
	}
	return c, nil
}

func maskAPIKey(k string) string {
	k = strings.TrimSpace(k)
	if k == "" {
		return ""
	}
	if len(k) <= 8 {
		return "****"
	}
	return k[:4] + "****" + k[len(k)-4:]
}

func SanitizeConfigForPublic(c db.SystemConfig) db.SystemConfig {
	c.LLMAPIKey = ""
	c.LLMAPIKeyMasked = ""
	c.LLMHasKey = false
	c.LLMSystemPrompt = ""
	c.LLMPromptMatch = ""
	c.LLMPromptEval = ""
	c.LLMPromptIntel = ""
	return c
}

func SanitizeConfigForAdmin(c db.SystemConfig, envFallback providers.LLMSettings) db.SystemConfig {
	key := strings.TrimSpace(c.LLMAPIKey)
	if key == "" && strings.TrimSpace(envFallback.APIKey) != "" {
		c.LLMHasKey = true
		c.LLMAPIKeyMasked = maskAPIKey(envFallback.APIKey) + "（环境变量）"
	} else {
		c.LLMHasKey = key != ""
		c.LLMAPIKeyMasked = maskAPIKey(key)
	}
	c.LLMAPIKey = ""
	if strings.TrimSpace(c.LLMPromptMatch) == "" {
		c.LLMPromptMatch = providers.DefaultMatchInsightsPrompt
	}
	if strings.TrimSpace(c.LLMPromptEval) == "" {
		c.LLMPromptEval = providers.DefaultPlanEvalPrompt
	}
	if strings.TrimSpace(c.LLMPromptIntel) == "" {
		c.LLMPromptIntel = providers.DefaultLiveIntelPrompt
	}
	return c
}

func (e *Engine) EffectiveLLMConfig(ctx context.Context) providers.LLMSettings {
	sysCfg, err := e.GetSystemConfig(ctx)
	fb := e.LLM.FallbackSettings()
	if err != nil {
		return fb
	}
	// system_config takes priority over startup env/yaml.
	prov := strings.TrimSpace(sysCfg.LLMProvider)
	if prov == "" {
		prov = "openai_compat"
	}
	key := strings.TrimSpace(sysCfg.LLMAPIKey)
	base := strings.TrimSpace(sysCfg.LLMBaseURL)
	model := strings.TrimSpace(sysCfg.LLMModel)
	if base == "" {
		if prov == "xai_grok" {
			base = "https://api.x.ai/v1"
		} else {
			base = fb.BaseURL
		}
	}
	if model == "" {
		if prov == "xai_grok" {
			model = "grok-4-fast"
		} else {
			model = fb.Model
		}
	}
	enabled := sysCfg.LLMEnabled
	if key == "" && strings.TrimRight(base, "/") == strings.TrimRight(fb.BaseURL, "/") {
		key = fb.APIKey
	}
	return providers.LLMSettings{
		Enabled:      enabled,
		Provider:     prov,
		BaseURL:      base,
		APIKey:       key,
		Model:        model,
		CustomPrompt: sysCfg.LLMSystemPrompt,
		PromptMatch:  sysCfg.LLMPromptMatch,
		PromptEval:   sysCfg.LLMPromptEval,
		PromptIntel:  sysCfg.LLMPromptIntel,
	}
}

func (e *Engine) TestLLMConnection(ctx context.Context, override providers.LLMSettings) (providers.LLMTestResult, error) {
	eff := e.EffectiveLLMConfig(ctx)
	s := eff
	if strings.TrimSpace(override.Provider) != "" {
		s.Provider = strings.TrimSpace(override.Provider)
	}
	if strings.TrimSpace(override.BaseURL) != "" {
		s.BaseURL = strings.TrimRight(strings.TrimSpace(override.BaseURL), "/")
		if s.BaseURL != strings.TrimRight(eff.BaseURL, "/") && strings.TrimSpace(override.APIKey) == "" {
			return providers.LLMTestResult{}, fmt.Errorf("%w: 更换模型接口地址请重新填写 API Key", ErrBadRequest)
		}
	}
	if strings.TrimSpace(override.APIKey) != "" {
		s.APIKey = strings.TrimSpace(override.APIKey)
	}
	if strings.TrimSpace(override.Model) != "" {
		s.Model = strings.TrimSpace(override.Model)
	}
	s.Enabled = true
	return e.LLM.TestConnection(ctx, s)
}

type LLMGenSummary struct {
	Generated int      `json:"generated"`
	Skipped   int      `json:"skipped"`
	Failed    int      `json:"failed"`
	Errors    []string `json:"errors,omitempty"`
}

func citedEvidence(rows []providers.LiveIntelHighlight, offset int) string {
	var b strings.Builder
	for i, src := range rows {
		fmt.Fprintf(&b, "[E%d] %s · %s · %s · %s\n摘录：%s\n", offset+i+1, src.Source, src.PublishedAt, src.Title, src.URL, src.Excerpt)
	}
	return b.String()
}

func logReportFailure(m MatchRecord, stage string, err error) {
	var transport *url.Error
	if errors.As(err, &transport) {
		err = transport.Err
	}
	log.Printf("[Reports] match=%d %s %s: %v", m.ID, m.No, stage, err)
}

func (e *Engine) GenerateLLMReports(ctx context.Context, matchID *int, force bool) (LLMGenSummary, error) {
	return e.generateReports(ctx, matchID, force, false)
}
func (e *Engine) generateReports(ctx context.Context, matchID *int, force, scheduled bool) (LLMGenSummary, error) {
	var out LLMGenSummary
	if !e.reportBusy.CompareAndSwap(false, true) {
		return out, fmt.Errorf("%w: 已有研判任务正在执行", ErrBadRequest)
	}
	defer e.reportBusy.Store(false)
	settings := e.EffectiveLLMConfig(ctx)
	if !settings.Ready() {
		return out, fmt.Errorf("%w: AI 报告引擎未启用或缺少 API Base URL / API Key / 模型名称", ErrBadRequest)
	}
	matches, err := e.ListMatches(ctx)
	if err != nil {
		return out, err
	}
	for _, m := range matches {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if matchID != nil && m.ID != *matchID {
			continue
		}
		if matchID == nil && m.Settled {
			continue
		}
		if !beforeReportCutoff(m) || !hasReportQuote(m) {
			out.Skipped++
			continue
		}
		var previous columnEdition
		_ = json.Unmarshal(m.Gossip, &previous)
		basis := columnBasis(m, time.Now())
		if !m.IsDemo && basis.SP != nil && len(m.SPSnapshots["spf"]) > 0 && basis.QuoteAt == 0 {
			out.Skipped++
			continue
		}
		football := e.footballInput(m, time.Now())
		complete := football == "" || previous.Independent != nil && previous.Verdict != "" && previous.Model == settings.EffectiveModel()
		if m.LLMGenerated && !force && complete && (previous.sameInputs(basis) || scheduled && !basis.reviewDue(previous.columnContext, time.Now()) ||
			!basis.urgentSince(previous.columnContext) && !basis.newFacts(previous.columnContext)) {
			out.Skipped++
			continue
		}
		basis.PreviousAt = previous.At
		basis.Change = basis.changes(previous.columnContext, m)
		view, readAt, readErr := e.readFootball(ctx, m, settings, football, force)
		if readErr != nil {
			logReportFailure(m, "independent", readErr)
			out.Errors = append(out.Errors, fmt.Sprintf("%s 独立球评: %v", m.No, readErr))
			out.Failed++
			continue
		}
		if !beforeReportCutoff(m) {
			out.Skipped++
			continue
		}
		basis.Independent, basis.ReadAt = view, readAt
		summary := basis.prompt() + revisionContext(previous, basis)
		// Network call strictly OUTSIDE any SQLite write transaction.
		rep, err := e.LLM.GenerateMarketReview(ctx, settings, summary, view != nil)
		if err != nil {
			logReportFailure(m, "market-review", err)
			out.Failed++
			out.Errors = append(out.Errors, fmt.Sprintf("%s: %v", m.No, err))
			continue
		}
		if rep == nil || len(rep.Cards) != 4 {
			out.Failed++
			out.Errors = append(out.Errors, fmt.Sprintf("%s: AI 返回格式不完整", m.No))
			continue
		}
		if rep.Recovered != "" {
			log.Printf("[Reports] match=%d %s recovered: %s", m.ID, m.No, rep.Recovered)
		}
		basis.editorialChange(previous, rep.Verdict)
		basis.compose(rep)
		if !m.IsDemo && (rep.Verdict == "" || rep.TacticalKey == "" || rep.WatchFor == "" || basis.Summary.Risk == "") {
			out.Failed++
			out.Errors = append(out.Errors, m.No+" 研判缺少可核对的主判、依据、风险或观察条件")
			continue
		}
		// Re-read the publishing inputs inside the write transaction. A new
		// lineup or model can change the judgment even with unchanged SP.
		published := false
		if err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
			current, err := e.columnCurrent(tx, m, basis)
			if err != nil || !current {
				return err
			}
			basis.At = max(time.Now().UnixMilli(), previous.At+1, basis.ReadAt)
			gj, err := json.Marshal(columnEdition{columnContext: basis, LLMReport: *rep, HasHistory: m.LLMGenerated, Source: "llm", Model: settings.EffectiveModel()})
			if err != nil {
				return err
			}
			if m.LLMGenerated {
				if err := archiveColumn(tx, m); err != nil {
					return err
				}
			}
			res, err := tx.Exec(`UPDATE matches SET gossip_json=?, meta_json=json_set(meta_json,
				'$.note.key', ?, '$.note.preview', ?, '$.note.tac', json_array(?,?)), llm_generated=1, updated_at=? WHERE id=?`,
				string(gj), rep.TacticalKey, rep.Preview, rep.Tactics[0], rep.Tactics[1], basis.At, m.ID)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return ErrNotFound
			}
			if err := notifyColumnTx(tx, m.ID, previous, basis); err != nil {
				return err
			}
			published = true
			_, err = tx.Exec("DELETE FROM match_card_articles WHERE match_id=?", m.ID)
			return err
		}); err != nil {
			logReportFailure(m, "publish", err)
			out.Failed++
			out.Errors = append(out.Errors, fmt.Sprintf("%s: %v", m.No, err))
			continue
		}
		if published {
			out.Generated++
		} else {
			out.Skipped++
		}
	}
	if matchID != nil && out.Generated == 0 && out.Failed == 0 && out.Skipped == 0 {
		return out, ErrNotFound
	}
	return out, nil
}

// Expand a published card only from its own edition's facts and evidence.
func (e *Engine) GetOrGenerateCardArticle(ctx context.Context, matchID int, cardKey string) (*providers.CardArticle, error) {
	titles := map[string]string{"locker": "赛前概览", "media": "盘口观察", "analysts": "模型拆解", "domestic": "焦点提示"}
	cardTitle, ok := titles[cardKey]
	if !ok {
		return nil, fmt.Errorf("%w: 无效的栏目标识", ErrBadRequest)
	}
	// 2. Load match & inspect existing card fullParagraphs
	matches, err := e.ListMatches(ctx)
	if err != nil {
		return nil, err
	}
	var target *MatchRecord
	for i := range matches {
		if matches[i].ID == matchID {
			target = &matches[i]
			break
		}
	}
	if target == nil || target.OutdatedColumn() {
		return nil, ErrNotFound
	}
	var gossip columnEdition
	_ = json.Unmarshal(target.Gossip, &gossip)
	display := func(article *providers.CardArticle) *providers.CardArticle {
		article.Title = displayChange(article.Title, gossip.PreviousAt)
		for i, p := range article.Paragraphs {
			article.Paragraphs[i] = displayChange(p, gossip.PreviousAt)
		}
		return article
	}
	// 1. Check SQLite cache
	var cachedTitle, cachedParas, cachedModel string
	if err := e.Store.DB.QueryRowContext(ctx, `SELECT title, paragraphs_json, model FROM match_card_articles WHERE match_id=? AND card_key=? AND updated_at>=?`, matchID, cardKey, gossip.At).Scan(&cachedTitle, &cachedParas, &cachedModel); err == nil && cachedTitle != "" {
		var paras []string
		if json.Unmarshal([]byte(cachedParas), &paras) == nil && len(paras) > 0 {
			return display(&providers.CardArticle{CardKey: cardKey, Title: cachedTitle, Paragraphs: paras, Model: cachedModel}), nil
		}
	}
	var card *providers.GossipCard
	for i := range gossip.Cards {
		if gossip.Cards[i].Key == cardKey {
			card = &gossip.Cards[i]
			break
		}
	}
	if card == nil || len(card.FullParagraphs) == 0 {
		return nil, ErrNotFound
	}
	original := &providers.CardArticle{CardKey: cardKey, Title: card.FullTitle, Paragraphs: card.FullParagraphs}
	// Never rebuild a missing historical context from today's match.
	if gossip.Summary != nil || gossip.Facts == "" || gossip.Direction == "" || !beforeReportCutoff(*target) || !hasReportQuote(*target) || !gossip.sameInputs(columnBasis(*target, time.Now())) {
		return display(original), nil
	}
	settings := e.EffectiveLLMConfig(ctx)
	if !settings.Ready() || len(card.FullParagraphs) >= 3 {
		return display(original), nil
	}
	summary := gossip.prompt()
	if gossip.Verdict != "" {
		summary += "\n已发布的专栏观点：" + gossip.Verdict + "。" + gossip.MarketCase + " " + gossip.WatchFor
	}
	var brief strings.Builder
	for _, it := range card.Items {
		fmt.Fprintf(&brief, "- [%s] %s：%s\n", it.Head, it.Title, it.Body)
	}
	art, err := e.LLM.GenerateCardArticle(ctx, settings, cardKey, cardTitle, summary, brief.String())
	if err != nil || !beforeReportCutoff(*target) {
		return display(original), nil
	}
	paragraphs := slices.Clone(original.Paragraphs)
	for _, v := range art.Paragraphs {
		if s := gossip.checkedProse(v); s != "" && !slices.Contains(paragraphs, s) {
			paragraphs = append(paragraphs, s)
		}
	}
	if len(paragraphs) == len(original.Paragraphs) {
		return display(original), nil
	}
	art.Title, art.Paragraphs = original.Title, paragraphs
	pJ, _ := json.Marshal(art.Paragraphs)
	res, err := e.Store.DB.ExecContext(ctx, `INSERT OR REPLACE INTO match_card_articles(match_id, card_key, title, paragraphs_json, model, updated_at)
		SELECT ?,?,?,?,?,? WHERE EXISTS(SELECT 1 FROM matches WHERE id=? AND settled=0 AND result_calibrated=0 AND json_extract(gossip_json,'$.at')=?)`,
		matchID, cardKey, art.Title, string(pJ), art.Model, time.Now().UnixMilli(), matchID, gossip.At)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return display(original), nil
	}
	return display(art), nil
}

func (e *Engine) SaveSystemConfig(ctx context.Context, c db.SystemConfig) (db.SystemConfig, error) {
	def := db.DefaultSystemConfig()
	prev, readErr := e.GetSystemConfig(ctx)
	if readErr != nil {
		return c, readErr
	}
	c.LLMConfigured = true
	if strings.TrimSpace(c.LLMAPIKey) == "" && strings.TrimSpace(c.LLMBaseURL) != "" &&
		strings.TrimRight(strings.TrimSpace(c.LLMBaseURL), "/") != strings.TrimRight(prev.LLMBaseURL, "/") &&
		(prev.LLMAPIKey != "" || (c.LLMEnabled && e.LLM.Enabled())) {
		return c, fmt.Errorf("%w: 更换模型接口地址请重新填写 API Key", ErrBadRequest)
	}
	// Keep previously saved API key when form leaves API key blank!
	c.LLMAPIKey = strings.TrimSpace(c.LLMAPIKey)
	if c.LLMAPIKey == "" {
		c.LLMAPIKey = prev.LLMAPIKey
	}
	c.LLMProvider = strings.TrimSpace(c.LLMProvider)
	if c.LLMProvider != "xai_grok" {
		c.LLMProvider = "openai_compat"
	}
	c.LLMBaseURL = strings.TrimRight(strings.TrimSpace(c.LLMBaseURL), "/")
	if c.LLMBaseURL == "" {
		if c.LLMProvider == "xai_grok" {
			c.LLMBaseURL = "https://api.x.ai/v1"
		} else {
			c.LLMBaseURL = prev.LLMBaseURL
		}
	}
	c.LLMModel = strings.TrimSpace(c.LLMModel)
	if c.LLMModel == "" {
		if c.LLMProvider == "xai_grok" {
			c.LLMModel = "grok-4-fast"
		} else {
			c.LLMModel = def.LLMModel
		}
	}
	if c.TrialDailyEvalQuota < 0 {
		c.TrialDailyEvalQuota = 0
	}
	if c.SingleEvalPrice <= 0 {
		c.SingleEvalPrice = def.SingleEvalPrice
	}
	c.LLMSystemPrompt = strings.TrimSpace(c.LLMSystemPrompt)
	c.LLMPromptMatch = strings.TrimSpace(c.LLMPromptMatch)
	if c.LLMPromptMatch == providers.DefaultMatchInsightsPrompt {
		c.LLMPromptMatch = ""
	}
	c.LLMPromptEval = strings.TrimSpace(c.LLMPromptEval)
	if c.LLMPromptEval == providers.DefaultPlanEvalPrompt {
		c.LLMPromptEval = ""
	}
	c.LLMPromptIntel = strings.TrimSpace(c.LLMPromptIntel)
	if c.LLMPromptIntel == providers.DefaultLiveIntelPrompt {
		c.LLMPromptIntel = ""
	}
	c.LLMAPIKeyMasked = ""
	c.LLMHasKey = false
	c.SiteName = strings.TrimSpace(c.SiteName)
	if c.SiteName == "" {
		c.SiteName = def.SiteName
	}
	c.SiteEnName = strings.TrimSpace(c.SiteEnName)
	if c.SiteEnName == "" {
		c.SiteEnName = def.SiteEnName
	}
	c.SiteSubtitle = strings.TrimSpace(c.SiteSubtitle)
	if c.SiteSubtitle == "" {
		c.SiteSubtitle = def.SiteSubtitle
	}
	c.SiteTagline = strings.TrimSpace(c.SiteTagline)
	if c.SiteTagline == "" {
		c.SiteTagline = def.SiteTagline
	}
	c.FooterDisclaimer = strings.TrimSpace(c.FooterDisclaimer)
	if c.FooterDisclaimer == "" {
		c.FooterDisclaimer = def.FooterDisclaimer
	}
	c.AIName = strings.TrimSpace(c.AIName)
	if c.AIName == "" {
		c.AIName = def.AIName
	}
	c.CSWechat = strings.TrimSpace(c.CSWechat)
	c.CSHours = strings.TrimSpace(c.CSHours)
	c.CSQr = strings.TrimSpace(c.CSQr)
	if c.TrialDays < 1 {
		c.TrialDays = def.TrialDays
	}
	if c.DefaultVirtualBudget < 100 {
		c.DefaultVirtualBudget = def.DefaultVirtualBudget
	}
	if c.DayCost < 1 {
		c.DayCost = def.DayCost
	}
	if c.TrialPoints < 0 {
		c.TrialPoints = def.TrialPoints
	}
	if c.RecoveryPoints < 0 {
		c.RecoveryPoints = def.RecoveryPoints
	}
	if c.RecoveryLimit < 0 {
		c.RecoveryLimit = 0
	}
	c.RecoveryMaxCount = c.RecoveryLimit
	if c.DefaultDrawdown < 1 || c.DefaultDrawdown > 50 {
		c.DefaultDrawdown = def.DefaultDrawdown
	}
	if c.DefaultStakePct <= 0 || c.DefaultStakePct > 50 {
		c.DefaultStakePct = def.DefaultStakePct
	}
	if c.MinStakeYuan < 2 {
		c.MinStakeYuan = def.MinStakeYuan
	}
	if c.SmallBankrollCapPct < c.DefaultStakePct || c.SmallBankrollCapPct > 80 {
		c.SmallBankrollCapPct = math.Max(def.SmallBankrollCapPct, c.DefaultStakePct)
	}
	if c.Tighten < 1 || c.Tighten > 80 {
		c.Tighten = def.Tighten
	}
	if c.Copy == nil {
		c.Copy = def.Copy
	}
	raw, _ := json.Marshal(c)
	now := time.Now().UnixMilli()
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO system_config(key, value_json, updated_at) VALUES('main',?,?)
			ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json, updated_at=excluded.updated_at`, string(raw), now); err != nil {
			return err
		}
		// Keep default trial tier daily_eval_quota synchronized when admin updates trialDailyEvalQuota.
		if c.TrialDailyEvalQuota != prev.TrialDailyEvalQuota {
			_, _ = tx.Exec(`UPDATE membership_tiers SET daily_eval_quota=?, updated_at=? WHERE is_default=1`, c.TrialDailyEvalQuota, now)
		}
		return nil
	})
	return c, err
}

func (e *Engine) ResetSystemConfig(ctx context.Context) (db.SystemConfig, error) {
	c := db.DefaultSystemConfig()
	prev, err := e.GetSystemConfig(ctx)
	if err != nil {
		return c, err
	}
	c.LLMBaseURL, c.LLMModel = prev.LLMBaseURL, prev.LLMModel
	return e.SaveSystemConfig(ctx, c)
}

// ---------- Packages CRUD ----------

func (e *Engine) ListPackages(ctx context.Context, onlyEnabled bool) ([]db.Package, error) {
	q := `SELECT id, name, cycle_type, price, original_price, valid_days, points, tier_id, eval_credits, badge, features_json, enabled, sort_order, created_at, updated_at FROM packages`
	if onlyEnabled {
		q += ` WHERE enabled=1`
	}
	q += ` ORDER BY sort_order, created_at, rowid`
	rows, err := e.Store.DB.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []db.Package{}
	for rows.Next() {
		var p db.Package
		var fj string
		var en int
		if err := rows.Scan(&p.ID, &p.Name, &p.CycleType, &p.Price, &p.OriginalPrice, &p.ValidDays, &p.Points, &p.TierID, &p.EvalCredits, &p.Badge, &fj, &en, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		p.Enabled = en != 0
		_ = json.Unmarshal([]byte(fj), &p.Features)
		if p.Features == nil {
			p.Features = []string{}
		}
		out = append(out, p)
	}
	return out, nil
}

func (e *Engine) GetPackage(ctx context.Context, id string) (db.Package, error) {
	var p db.Package
	var fj string
	var en int
	err := e.Store.DB.QueryRowContext(ctx, `SELECT id, name, cycle_type, price, original_price, valid_days, points, tier_id, eval_credits, badge, features_json, enabled, sort_order, created_at, updated_at FROM packages WHERE id=?`, id).Scan(
		&p.ID, &p.Name, &p.CycleType, &p.Price, &p.OriginalPrice, &p.ValidDays, &p.Points, &p.TierID, &p.EvalCredits, &p.Badge, &fj, &en, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	p.Enabled = en != 0
	_ = json.Unmarshal([]byte(fj), &p.Features)
	if p.Features == nil {
		p.Features = []string{}
	}
	return p, nil
}

func normalizePackage(p db.Package) (db.Package, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, fmt.Errorf("%w: 请填写套餐名称", ErrBadRequest)
	}
	p.CycleType = strings.TrimSpace(p.CycleType)
	if p.CycleType == "" {
		p.CycleType = "custom"
	}
	if !providers.ValidPaymentAmount(p.Price) {
		return p, fmt.Errorf("%w: 套餐售价必须大于 0，最多保留两位小数", ErrBadRequest)
	}
	if p.OriginalPrice < 0 {
		p.OriginalPrice = 0
	}
	if p.EvalCredits < 0 {
		p.EvalCredits = 0
	}
	p.TierID = strings.TrimSpace(p.TierID)
	switch p.CycleType {
	case "pass", "promo_pass":
		p.ValidDays = 0
	case "eval_pack":
		if p.EvalCredits < 1 {
			return p, fmt.Errorf("%w: AI 评估次数包必须包含至少 1 次评估额度", ErrBadRequest)
		}
		p.ValidDays = 0
		p.TierID = ""
	default:
		if p.ValidDays < 1 {
			return p, fmt.Errorf("%w: 有效天数必须至少为 1 天", ErrBadRequest)
		}
	}
	if p.Points < 0 {
		p.Points = 0
	}
	p.Badge = strings.TrimSpace(p.Badge)
	cleanFeats := make([]string, 0, len(p.Features))
	for _, f := range p.Features {
		if s := strings.TrimSpace(f); s != "" {
			cleanFeats = append(cleanFeats, s)
		}
	}
	p.Features = cleanFeats
	return p, nil
}

func (e *Engine) CreatePackage(ctx context.Context, p db.Package) (db.Package, error) {
	p, err := normalizePackage(p)
	if err != nil {
		return p, err
	}
	if strings.TrimSpace(p.ID) == "" {
		p.ID = newID("pkg_")
	}
	now := time.Now().UnixMilli()
	p.CreatedAt = now
	p.UpdatedAt = now
	fj, _ := json.Marshal(p.Features)
	en := 0
	if p.Enabled {
		en = 1
	}
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		if p.SortOrder == 0 {
			var maxSort int
			_ = tx.QueryRow(`SELECT COALESCE(MAX(sort_order), 0) FROM packages`).Scan(&maxSort)
			p.SortOrder = maxSort + 10
		}
		_, err := tx.Exec(`INSERT INTO packages(id, name, cycle_type, price, original_price, valid_days, points, tier_id, eval_credits, badge, features_json, enabled, sort_order, created_at, updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			p.ID, p.Name, p.CycleType, p.Price, p.OriginalPrice, p.ValidDays, p.Points, p.TierID, p.EvalCredits, p.Badge, string(fj), en, p.SortOrder, now, now)
		return err
	})
	return p, err
}

func (e *Engine) UpdatePackage(ctx context.Context, id string, p db.Package) (db.Package, error) {
	p, err := normalizePackage(p)
	if err != nil {
		return p, err
	}
	p.ID = id
	now := time.Now().UnixMilli()
	p.UpdatedAt = now
	fj, _ := json.Marshal(p.Features)
	en := 0
	if p.Enabled {
		en = 1
	}
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE packages SET name=?, cycle_type=?, price=?, original_price=?, valid_days=?, points=?, tier_id=?, eval_credits=?, badge=?, features_json=?, enabled=?, sort_order=?, updated_at=? WHERE id=?`,
			p.Name, p.CycleType, p.Price, p.OriginalPrice, p.ValidDays, p.Points, p.TierID, p.EvalCredits, p.Badge, string(fj), en, p.SortOrder, now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return p, err
	}
	return e.GetPackage(ctx, id)
}

// Move adjacent packages in one transaction, including when their ranks tie.
func (e *Engine) MovePackage(ctx context.Context, id string, direction int) error {
	return e.Store.Tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT id, sort_order FROM packages ORDER BY sort_order, created_at, rowid`)
		if err != nil {
			return err
		}
		defer rows.Close()
		var ids []string
		var ranks []int
		for rows.Next() {
			var key string
			var rank int
			if err := rows.Scan(&key, &rank); err != nil {
				return err
			}
			ids = append(ids, key)
			ranks = append(ranks, rank)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		i := slices.Index(ids, id)
		if i < 0 {
			return ErrNotFound
		}
		j := i + direction
		if (direction != -1 && direction != 1) || j < 0 || j >= len(ids) {
			return fmt.Errorf("%w: 套餐已在列表边界", ErrBadRequest)
		}
		ids[i], ids[j] = ids[j], ids[i]
		now := time.Now().UnixMilli()
		for k, key := range ids {
			old := ranks[k]
			if k > 0 {
				ranks[k] = max(old, ranks[k-1]+1)
			}
			if k == i || k == j || ranks[k] != old {
				if _, err := tx.Exec(`UPDATE packages SET sort_order=?, updated_at=? WHERE id=?`, ranks[k], now, key); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (e *Engine) DeletePackage(ctx context.Context, id string) error {
	return e.Store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`DELETE FROM packages WHERE id=?`, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ---------- SMS Auth & User Management ----------

func (e *Engine) smsDigest(phone, code string, created int64) string {
	mac := hmac.New(sha256.New, []byte(e.Cfg.JWTSecret))
	fmt.Fprintf(mac, "sms:%s:%s:%d:%s", e.SMS.Name(), phone, created, code)
	return fmt.Sprintf("%x", mac.Sum(nil))
}

func (e *Engine) SendSMSCode(ctx context.Context, phone, ip string) (providers.SMSResult, error) {
	phone = strings.TrimSpace(phone)
	if !phoneRe.MatchString(phone) {
		return providers.SMSResult{}, fmt.Errorf("%w: 请输入正确的 11 位中国大陆手机号", ErrBadRequest)
	}
	if e.SMS.Name() == "disabled" {
		return providers.SMSResult{}, fmt.Errorf("%w: 短信服务尚未开通，请联系管理员", ErrBadRequest)
	}
	if ok, msg := e.SMSLimit.Allow(phone, ip, time.Now()); !ok {
		return providers.SMSResult{}, fmt.Errorf("%w: %s", ErrBadRequest, msg)
	}
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return providers.SMSResult{}, err
	}
	code := fmt.Sprintf("%06d", 100000+n.Int64())
	now := time.Now().UnixMilli()
	exp := now + 5*60*1000

	// Call SMS gateway OUTSIDE SQLite write transaction.
	res, err := e.SMS.SendCode(ctx, phone, code)
	if err != nil {
		return providers.SMSResult{}, fmt.Errorf("短信发送失败: %w", err)
	}
	if err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM sms_codes WHERE phone=? OR expires_at<=?`, phone, now); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO sms_codes(phone, code, expires_at, used, created_at) VALUES(?,?,?,0,?)`, phone, e.smsDigest(phone, code, now), exp, now)
		return err
	}); err != nil {
		return providers.SMSResult{}, err
	}
	return res, nil
}

func (e *Engine) VerifySMSCode(ctx context.Context, phone, code string) error {
	phone = strings.TrimSpace(phone)
	code = strings.TrimSpace(code)
	if !phoneRe.MatchString(phone) || len(code) != 6 {
		return fmt.Errorf("%w: 手机号或验证码格式不正确", ErrBadRequest)
	}
	const maxAttempts = 5
	invalid := fmt.Errorf("%w: 验证码不正确或已失效", ErrBadRequest)
	var matched bool
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		var id, created, exp int64
		var digest string
		var used, attempts int
		err := tx.QueryRow(`SELECT id, created_at, expires_at, code, used, failed_attempts FROM sms_codes WHERE phone=? ORDER BY id DESC LIMIT 1`, phone).
			Scan(&id, &created, &exp, &digest, &used, &attempts)
		if errors.Is(err, sql.ErrNoRows) {
			return invalid
		}
		if err != nil {
			return err
		}
		if used != 0 || attempts >= maxAttempts || e.SMS.Name() == "disabled" {
			return invalid
		}
		if time.Now().UnixMilli() >= exp {
			return fmt.Errorf("%w: 验证码已过期，请重新获取", ErrBadRequest)
		}
		matched = hmac.Equal([]byte(digest), []byte(e.smsDigest(phone, code, created)))
		if !matched {
			// Commit this counter even though the caller will get a validation error.
			_, err = tx.Exec(`UPDATE sms_codes SET failed_attempts=failed_attempts+1 WHERE id=?`, id)
			return err
		}
		_, err = tx.Exec(`UPDATE sms_codes SET used=1, code='' WHERE id=?`, id)
		return err
	})
	if err != nil {
		return err
	}
	if !matched {
		return invalid
	}
	return nil
}

func (e *Engine) FindUserIDByPhone(ctx context.Context, phone string) (string, bool, error) {
	var id string
	err := e.Store.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE phone=? AND role='user' AND (is_demo=0 OR ?)`, strings.TrimSpace(phone), e.Cfg.AllowDemoUsers).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, true, nil
}

func validateRiskLimit(risk string, limit quant.RiskLimit) error {
	if !slices.Contains(dailyRiskLevels[:], quant.RiskName(risk)) {
		return fmt.Errorf("%w: 请选择有效的风险档位", ErrBadRequest)
	}
	if !limit.Valid() {
		return fmt.Errorf("%w: 历史风险上限无效", ErrBadRequest)
	}
	return nil
}

func validateRiskLimits(limits map[string]quant.RiskLimit) error {
	for risk, limit := range limits {
		if err := validateRiskLimit(risk, limit); err != nil {
			return err
		}
	}
	return nil
}

// ValidateOnboarding mirrors the required questionnaire fields on both public forms.
func ValidateOnboarding(p quant.Profile) error {
	if err := validateRiskLimits(p.RiskLimits); err != nil {
		return err
	}
	if p.Budget < 100 || p.Budget > 1e8 || p.Target < 1 || p.Target > 50 || p.Drawdown < 0 || p.Drawdown > 50 {
		return fmt.Errorf("%w: 请检查虚拟预算、收益率和回撤设置", ErrBadRequest)
	}
	if p.Family < 0 || p.Family > 3 {
		return fmt.Errorf("%w: 请选择亏损对生活的影响", ErrBadRequest)
	}
	if p.Preference != "" || p.Behavior != nil {
		if !slices.Contains(dailyRiskLevels[:], quant.RiskName(p.Preference)) || len(p.Behavior) != 3 ||
			!containsStr([]string{"fun", "bankroll"}, p.FundType) || !containsStr([]string{"low", "mid", "high"}, p.Freq) {
			return fmt.Errorf("%w: 请检查模拟计划、风险偏好和行为选择", ErrBadRequest)
		}
		for _, answer := range p.Behavior {
			if answer < 0 || answer > 2 {
				return fmt.Errorf("%w: 行为选择无效", ErrBadRequest)
			}
		}
	} else {
		if len(p.Answers) != 7 {
			return fmt.Errorf("%w: 请完整填写风控测评", ErrBadRequest)
		}
		for _, answer := range p.Answers {
			if answer < 0 || answer > 3 {
				return fmt.Errorf("%w: 风控测评选项无效", ErrBadRequest)
			}
		}
	}
	if !containsStr([]string{"", "按周管理", "按月管理", "长期复利"}, p.Cycle) ||
		!containsStr([]string{"", "单关稳健", "2串1组合", "防冷对冲", "高赔博弈"}, p.PlayPref) ||
		!containsStr([]string{"", "五大联赛", "欧冠欧联", "日职韩职澳超", "竞彩全赛事"}, p.Leagues) {
		return fmt.Errorf("%w: 请检查模拟周期、偏好策略和关注赛事", ErrBadRequest)
	}
	if !containsStr([]string{"none", "web", "app"}, p.InfoSrc) ||
		(p.InfoSrc != "none" && strings.TrimSpace(p.InfoSrcVal) == "") ||
		len([]rune(p.InfoSrcVal)) > 512 || len([]rune(p.InfoSrcNote)) > 512 {
		return fmt.Errorf("%w: 请检查信息源与备注，每项最多 512 字", ErrBadRequest)
	}
	return nil
}

func (e *Engine) RegisterUser(ctx context.Context, name, phone string, prof quant.Profile) (*UserState, error) {
	name = strings.TrimSpace(name)
	phone = strings.TrimSpace(phone)
	if name == "" {
		return nil, fmt.Errorf("%w: 请填写称呼", ErrBadRequest)
	}
	if !phoneRe.MatchString(phone) {
		return nil, fmt.Errorf("%w: 请填写正确的 11 位手机号", ErrBadRequest)
	}
	if prof.Budget < 100 || prof.Budget > 1e8 {
		return nil, fmt.Errorf("%w: 初始虚拟预算需在 100 元至 1 亿元之间", ErrBadRequest)
	}
	if prof.Preference != "" || prof.Behavior != nil {
		if err := ValidateOnboarding(prof); err != nil {
			return nil, err
		}
		// Only the legacy registration contract carried custom limits.
		prof.Answers, prof.RiskLimits = nil, nil
		prof.Risk, prof.Cap = "", 0
	} else if err := validateRiskLimits(prof.RiskLimits); err != nil {
		return nil, err
	}
	sysCfg, err := e.GetSystemConfig(ctx)
	if err != nil {
		return nil, err
	}
	prof.Drawdown = float64(sysCfg.DefaultDrawdown)
	prof.Cycle = "按周管理"
	scored := quant.ScoreProfile(prof)
	pj, err := json.Marshal(scored)
	if err != nil {
		return nil, err
	}
	uid := newID("u")
	now := time.Now().UnixMilli()
	baseDays := BaseRelativeDays()
	todayDate := baseDays[1].Date
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(1) FROM users WHERE phone=?`, phone).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			return fmt.Errorf("%w: 该手机号已注册，请直接登录", ErrBadRequest)
		}
		defaultTier := resolveUserTierTx(tx, "")
		if _, err := tx.Exec(`INSERT INTO users(id, name, phone, role, level, tier_id, points, epoch, initial_balance, low_balance, current_day, current_match_date, unlocked_days_json, unlocked_dates_json, settled_matches_json, profile_json, created_at, updated_at)
			VALUES(?,?,?,'user',0,?,?,0,?,?,1,?,'[]','[]','[]',?,?,?)`,
			uid, name, phone, defaultTier.ID, sysCfg.TrialPoints, scored.Budget, scored.Budget, todayDate, string(pj), now, now); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,?,?,?)`, uid, "注册赠送", sysCfg.TrialPoints, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return e.GetUserState(ctx, uid)
}

func (e *Engine) VerifyAdminLogin(ctx context.Context, username, password string) (string, string, error) {
	var id, name, hash string
	err := e.Store.DB.QueryRowContext(ctx, `SELECT id, name, password_hash FROM users WHERE (phone=? OR name=?) AND role='admin' LIMIT 1`, username, username).Scan(&id, &name, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", fmt.Errorf("%w: 管理员账号或密码错误", ErrUnauthorized)
	}
	if err != nil {
		return "", "", err
	}
	// Always perform bcrypt verification outside any SQLite transaction.
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		return "", "", fmt.Errorf("%w: 管理员账号或密码错误", ErrUnauthorized)
	}
	return id, name, nil
}

// ---------- User State Loading & Wallet Calculation ----------

func ComputeWallet(initial float64, epoch int, bets []BetRecord) WalletStats {
	pl, held := 0.0, 0.0
	hits, done, count := 0, 0, 0
	var settled []BetRecord
	for _, b := range bets {
		if b.Epoch != epoch || b.Status == "cancelled" {
			continue
		}
		count++
		if b.Status == "pending" {
			held += b.Stake
		} else {
			pl += b.Payout - b.Stake
			done++
			if b.Status == "won" {
				hits++
			}
			settled = append(settled, b)
		}
	}
	sort.SliceStable(settled, func(i, j int) bool { return settled[i].SettledAt < settled[j].SettledAt })
	peak, dd, eq := initial, 0.0, initial
	for _, b := range settled {
		eq += b.Payout - b.Stake
		if eq > peak {
			peak = eq
		}
		if peak > 0 {
			if cur := (peak - eq) / peak; cur > dd {
				dd = cur
			}
		}
	}
	net := initial + pl
	if net > peak {
		peak = net
	}
	curDD := 0.0
	if peak > 0 && net < peak {
		curDD = (peak - net) / peak
	}
	ret := 0.0
	if initial > 0 {
		ret = pl / initial
	}
	return WalletStats{
		Initial:   initial,
		PL:        math.Round(pl*100) / 100,
		Held:      math.Round(held*100) / 100,
		Net:       math.Round(net*100) / 100,
		Available: math.Round((net-held)*100) / 100,
		Ret:       ret,
		DD:        dd,
		CurDD:     curDD,
		Hits:      hits,
		Done:      done,
		Count:     count,
	}
}

func (e *Engine) loadUserTx(tx *sql.Tx, uid string) (*UserState, error) {
	u := &UserState{
		Unlocked:      []int{},
		UnlockedDates: []string{},
		Settled:       []int{},
		Bets:          []BetRecord{},
		Events:        [][3]any{},
		RecoveryUsed:  map[string]bool{},
		Snapshots:     []SnapshotRecord{},
		Inbox:         []InboxMsg{},
		Plans:         []PlanRecord{},
	}
	var unlockedJ, unlockedDatesJ, settledJ, profJ, recUsedJ, inboxJ string
	var evalFreeDate string
	var evalFreeUsed, dayCost int
	var recMode, trialDone, pendingRe, isDemo int
	err := tx.QueryRow(`SELECT id, name, phone, level, tier_id, pass_tier_id, points, eval_credits, eval_free_used_date, eval_free_used_count, epoch, initial_balance, low_balance, current_day, current_match_date,
		unlocked_days_json, unlocked_dates_json, settled_matches_json, profile_json, recharge_count, recovery_used_json,
		recovery_mode, trial_done, trial_grant_count, last_grant_day, last_grant_date, pending_reonboard, sub_until,
		nudged_day, breakers, inbox_json, is_demo, created_at,
		COALESCE((SELECT json_extract(value_json,'$.dayCost') FROM system_config WHERE key='main' AND json_valid(value_json)),?)
		FROM users WHERE id=? AND role='user'`, db.DefaultSystemConfig().DayCost, uid).Scan(
		&u.ID, &u.Name, &u.Phone, &u.Level, &u.BaseTierID, &u.PassTierID, &u.Points, &u.EvalCredits, &evalFreeDate, &evalFreeUsed, &u.Epoch, &u.Initial, &u.Low, &u.Day, &u.CurrentDate,
		&unlockedJ, &unlockedDatesJ, &settledJ, &profJ, &u.RechargeCount, &recUsedJ,
		&recMode, &trialDone, &u.TrialGrantCount, &u.LastGrantDay, &u.LastGrantDate, &pendingRe, &u.SubUntil,
		&u.NudgedDay, &u.Breakers, &inboxJ, &isDemo, &u.Created, &dayCost,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Phone = maskPhone(u.Phone)
	// sub_until stores the first inactive calendar date (UTC+8). Never use
	// the selected fixture date to determine current membership.
	todayCST := time.Now().In(time.FixedZone("CST", 8*3600)).Format(time.DateOnly)
	expired := u.SubUntil != "" && u.SubUntil <= todayCST
	if expired {
		u.Level = 0
	}
	// Only the timed tier determines free access. A pass grants strategy
	// permissions for individually unlocked days, including after expiry.
	u.DataSubscription = u.Level > 0 && u.SubUntil > todayCST
	u.FullSubscription = u.DataSubscription && u.BaseTierID != "tier_data"
	u.RecoveryMode = recMode != 0
	u.TrialDone = trialDone != 0
	u.PendingReonboard = pendingRe != 0
	u.IsDemo = isDemo != 0
	_ = json.Unmarshal([]byte(unlockedJ), &u.Unlocked)
	_ = json.Unmarshal([]byte(unlockedDatesJ), &u.UnlockedDates)
	_ = json.Unmarshal([]byte(settledJ), &u.Settled)
	_ = json.Unmarshal([]byte(profJ), &u.Profile)
	u.Profile = quant.ScoreProfile(u.Profile)
	_ = json.Unmarshal([]byte(recUsedJ), &u.RecoveryUsed)
	if u.RecoveryUsed == nil {
		u.RecoveryUsed = map[string]bool{}
	}
	_ = json.Unmarshal([]byte(inboxJ), &u.Inbox)

	// Reconcile real calendar dates (YYYY-MM-DD) with backward-compatible integer day indices.
	baseDays := BaseRelativeDays()
	if strings.TrimSpace(u.CurrentDate) == "" {
		if u.Day >= 0 && u.Day < len(baseDays) {
			u.CurrentDate = baseDays[u.Day].Date
		} else {
			u.CurrentDate = baseDays[1].Date
		}
	}
	// Real user cursors always follow the current China calendar day (even when demo users are enabled),
	// keeping yesterday selectable across midnight only if it still has a pre-kickoff fixture.
	isDemoAcct := strings.HasPrefix(u.ID, "u_demo_")
	if (!e.Cfg.AllowDemoUsers || !isDemoAcct) && u.CurrentDate < baseDays[1].Date {
		keepPrevious := false
		if u.CurrentDate == baseDays[0].Date {
			rows, err := tx.Query(`SELECT ko FROM matches WHERE match_date=? AND id>=? AND settled=0 AND result_calibrated=0`, u.CurrentDate, firstLiveMatchID)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			now := time.Now()
			for rows.Next() {
				m := MatchRecord{MatchDate: u.CurrentDate}
				if err := rows.Scan(&m.KO); err != nil {
					return nil, err
				}
				projectMatchSchedule(&m, baseDays)
				if kickoff, err := time.Parse(time.RFC3339, m.KOISO); err == nil && kickoff.After(now) {
					keepPrevious = true
					break
				}
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
			if err := rows.Close(); err != nil {
				return nil, err
			}
		}
		if !keepPrevious {
			u.CurrentDate = baseDays[1].Date
		}
	}
	if len(u.UnlockedDates) == 0 && len(u.Unlocked) > 0 {
		for _, d := range u.Unlocked {
			if d >= 0 && d < len(baseDays) && !containsStr(u.UnlockedDates, baseDays[d].Date) {
				u.UnlockedDates = append(u.UnlockedDates, baseDays[d].Date)
			}
		}
	}
	if u.LastGrantDate == "" && u.LastGrantDay >= 0 && u.LastGrantDay < len(baseDays) {
		u.LastGrantDate = baseDays[u.LastGrantDay].Date
	}
	sort.Strings(u.UnlockedDates)
	allDays := loadCalendarDaysTx(tx, u.CurrentDate)
	dateToIdx := make(map[string]int, len(allDays))
	for i, d := range allDays {
		dateToIdx[d.Date] = i
	}
	if idx, ok := dateToIdx[u.CurrentDate]; ok {
		u.Day = idx
	}
	derivedUnlocked := make([]int, 0, len(u.UnlockedDates))
	for _, dt := range u.UnlockedDates {
		if idx, ok := dateToIdx[dt]; ok {
			derivedUnlocked = append(derivedUnlocked, idx)
		}
	}
	u.Unlocked = derivedUnlocked

	// Bets (non-deleted)
	rows, err := tx.Query(`SELECT id, epoch, day, kind, legs_json, notes_json, passes_json, multiple, note_count,
		stake, max_prize, odds, mode, is_priority, status, payout, created_at, settled_at, pass_order_id, plan_source,
		CASE WHEN status='pending' THEN EXISTS (
			SELECT 1 FROM json_each(bets.legs_json) l JOIN matches m ON m.id=json_extract(l.value,'$.m')
			WHERE m.settled=1 AND `+voidedSQL+`) ELSE 0 END
		FROM bets WHERE user_id=? AND deleted=0 ORDER BY created_at ASC, rowid ASC`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b BetRecord
		var legsJ, notesJ, passesJ string
		var needsVoidReview bool
		var isPri int
		if err := rows.Scan(&b.ID, &b.Epoch, &b.Day, &b.Kind, &legsJ, &notesJ, &passesJ, &b.Multiple, &b.Count,
			&b.Stake, &b.MaxPrize, &b.Odds, &b.Mode, &isPri, &b.Status, &b.Payout, &b.At, &b.SettledAt, &b.passOrderID, &b.Source, &needsVoidReview); err != nil {
			return nil, err
		}
		if needsVoidReview {
			b.ReviewReason = voidReviewReason
		}
		b.IsPriority = isPri != 0
		_ = json.Unmarshal([]byte(legsJ), &b.Legs)
		_ = json.Unmarshal([]byte(notesJ), &b.Notes)
		_ = json.Unmarshal([]byte(passesJ), &b.Passes)
		u.Bets = append(u.Bets, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range u.Bets {
		if err := restoreOriginalHandicap(tx, uid, &u.Bets[i]); err != nil {
			return nil, err
		}
	}

	// Plans (non-deleted, newest first)
	prows, err := tx.Query(`SELECT id, bet_id, epoch, day, legs_json, passes_json, multiple, note_count, stake, max_prize, is_priority, created_at,
		COALESCE((SELECT plan_source FROM bets b WHERE b.id=plans.bet_id AND b.user_id=plans.user_id),'')
		FROM plans WHERE user_id=? AND deleted=0 ORDER BY created_at DESC, rowid DESC`, uid)
	if err != nil {
		return nil, err
	}
	defer prows.Close()
	for prows.Next() {
		var p PlanRecord
		var legsJ, passesJ string
		var isPri int
		if err := prows.Scan(&p.ID, &p.BetID, &p.Epoch, &p.Day, &legsJ, &passesJ, &p.Multiple, &p.Count, &p.Stake, &p.MaxPrize, &isPri, &p.At, &p.Source); err != nil {
			return nil, err
		}
		p.IsPriority = isPri != 0
		_ = json.Unmarshal([]byte(legsJ), &p.Legs)
		_ = json.Unmarshal([]byte(passesJ), &p.Passes)
		u.Plans = append(u.Plans, p)
	}

	// Point logs
	if err := u.loadPasses(tx); err != nil {
		return nil, err
	}
	erows, err := tx.Query(`SELECT created_at, label, delta, service_date, pass_order_id FROM point_logs WHERE user_id=? ORDER BY id ASC`, uid)
	if err != nil {
		return nil, err
	}
	defer erows.Close()
	for erows.Next() {
		var ts int64
		var lbl, serviceDate, owner string
		var delta int
		if err := erows.Scan(&ts, &lbl, &delta, &serviceDate, &owner); err != nil {
			return nil, err
		}
		u.applyDayDebit(serviceDate, owner, lbl, delta, ts)
		u.Events = append(u.Events, [3]any{ts, lbl, delta})
	}
	if err := erows.Err(); err != nil {
		return nil, err
	}
	u.dayCost = dayCost
	u.resolveMembership(tx, todayCST, dayCost)
	if evalFreeDate == todayCST {
		u.EvalFreeUsed = evalFreeUsed
	}
	u.EvalFreeRemaining = max(0, u.EvalDailyLimit-u.EvalFreeUsed)

	// Snapshots
	srows, err := tx.Query(`SELECT epoch, label, initial_balance, net_balance, ret, dd, bets_count, hits_count, created_at FROM snapshots WHERE user_id=? ORDER BY id ASC`, uid)
	if err != nil {
		return nil, err
	}
	defer srows.Close()
	for srows.Next() {
		var sn SnapshotRecord
		if err := srows.Scan(&sn.Epoch, &sn.Label, &sn.Initial, &sn.Net, &sn.Ret, &sn.DD, &sn.Bets, &sn.Hits, &sn.At); err != nil {
			return nil, err
		}
		u.Snapshots = append(u.Snapshots, sn)
	}

	u.Wallet = ComputeWallet(u.Initial, u.Epoch, u.Bets)
	return u, nil
}

func (u *UserState) resolveMembership(tx *sql.Tx, today string, cost int) {
	base := resolveUserTierTx(tx, "")
	// Earlier versions also wrote the last pass into the permanent tier.
	if u.SubUntil != "" && !u.DataSubscription || u.SubUntil == "" && u.Level == 1 && u.PassTierID == u.BaseTierID {
		u.BaseTierID, u.Level = base.ID, 0
	}
	tier := resolveUserTierTx(tx, u.BaseTierID)
	u.EvalDailyLimit = max(0, tier.DailyEvalQuota, base.DailyEvalQuota)
	u.PassTierID = ""
	if u.Points >= cost {
		if next := u.nextPass(cost, math.MaxInt64); next != nil {
			u.PassTierID = next.tier
		}
	}
	active := u.passDays[today]
	if active != nil {
		u.PassTierID = active.tier
	}
	if u.PassTierID != "" && (u.Level == 0 || tier.ID == "tier_data") {
		tier = resolveUserTierTx(tx, u.PassTierID)
		u.Level = max(1, u.Level)
		if active != nil {
			u.EvalDailyLimit = max(u.EvalDailyLimit, tier.DailyEvalQuota)
		}
	}
	u.TierID, u.TierName, u.TierBadgeColor = tier.ID, tier.Name, tier.BadgeColor
	u.Permissions = tier.Permissions
	// These capabilities are checked together with the requested date in
	// both the report endpoints and PlacePlan, including historical replays.
	if len(u.UnlockedDates) > 0 && (tier.ID == "tier_data" || tier.ID == "tier_trial") {
		u.Permissions.CanViewAiAnalysis, u.Permissions.CanUseAutoRecommend = true, true
		u.Permissions.CanViewGossip, u.Permissions.CanViewBias, u.Permissions.CanUseLiveIntel = true, true, true
	}
}

func (e *Engine) GetUserState(ctx context.Context, uid string) (*UserState, error) {
	var u *UserState
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		u, err = e.loadUserTx(tx, uid)
		if err == nil && len(u.Plans) > 0 {
			err = linkEvaluationsTx(tx, uid, u.Plans)
		}
		if err == nil {
			err = hydrateUserFenceTx(ctx, tx, u, e.RuntimeEpoch)
		}
		return err
	})
	return u, err
}

func (e *Engine) ListDemoUsers(ctx context.Context) ([]*UserState, error) {
	if !e.Cfg.AllowDemoUsers {
		return nil, nil
	}
	var ids []string
	rows, err := e.Store.DB.QueryContext(ctx, `SELECT id FROM users WHERE role='user' AND is_demo=1 ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	out := make([]*UserState, 0, len(ids))
	for _, id := range ids {
		if u, err := e.GetUserState(ctx, id); err == nil {
			out = append(out, u)
		}
	}
	return out, nil
}

// ---------- Matches, SP Snapshots & Plan 2 Index Bias ----------

var cnWeekdays = [7]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

func dayInfoFromISO(dateISO string) db.DayInfo {
	loc := time.FixedZone("CST", 8*3600)
	t, err := time.ParseInLocation("2006-01-02", dateISO, loc)
	if err != nil {
		t = time.Now().In(loc)
		dateISO = t.Format("2006-01-02")
	}
	return db.DayInfo{
		Date:  dateISO,
		Label: fmt.Sprintf("%d月%d日", int(t.Month()), t.Day()),
		WD:    cnWeekdays[t.Weekday()],
	}
}

// BaseRelativeDays builds the 4 baseline lottery dates relative to today (CST UTC+8):
// [yesterday, today, tomorrow, day+2] used for built-in seed fixtures without a fixed match_date.
func BaseRelativeDays() []db.DayInfo {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Now().In(loc)
	base := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	out := make([]db.DayInfo, 4)
	for d := 0; d < 4; d++ {
		t := base.AddDate(0, 0, d-1)
		out[d] = db.DayInfo{
			Date:  t.Format("2006-01-02"),
			Label: fmt.Sprintf("%d月%d日", int(t.Month()), t.Day()),
			WD:    cnWeekdays[t.Weekday()],
		}
	}
	return out
}

func mergeSortedDays(extraDates ...string) []db.DayInfo {
	seen := make(map[string]bool, 8+len(extraDates))
	var dates []string
	for _, d := range BaseRelativeDays() {
		if !seen[d.Date] {
			seen[d.Date] = true
			dates = append(dates, d.Date)
		}
	}
	for _, dt := range extraDates {
		dt = strings.TrimSpace(dt)
		if len(dt) >= 10 {
			dt = dt[:10]
		}
		if _, err := time.Parse("2006-01-02", dt); err == nil && !seen[dt] {
			seen[dt] = true
			dates = append(dates, dt)
		}
	}
	sort.Strings(dates)
	out := make([]db.DayInfo, 0, len(dates))
	for _, dt := range dates {
		out = append(out, dayInfoFromISO(dt))
	}
	return out
}

func loadCalendarDaysTx(tx *sql.Tx, includeDates ...string) []db.DayInfo {
	return loadCalendarDays(tx, includeDates...)
}

// Users, fixtures and bootstrap must index exactly the same set of dates,
// including another account's older cursor after a calendar rollover.
func loadCalendarDays(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, includeDates ...string) []db.DayInfo {
	extra := append([]string{}, includeDates...)
	if rows, err := q.Query(`SELECT match_date FROM matches WHERE match_date != ''
		UNION SELECT current_match_date FROM users WHERE role='user' AND current_match_date != ''`); err == nil {
		for rows.Next() {
			var dt string
			if err := rows.Scan(&dt); err == nil && dt != "" {
				extra = append(extra, dt)
			}
		}
		rows.Close()
	}
	return mergeSortedDays(extra...)
}

// DynamicDays returns the complete sorted list of real calendar dates (YYYY-MM-DD):
// the 4 baseline dates merged with EVERY distinct match_date ingested into SQLite (no 4-day cap!).
func (e *Engine) DynamicDays() []db.DayInfo {
	if e == nil || e.Store == nil || e.Store.DB == nil {
		return BaseRelativeDays()
	}
	return loadCalendarDays(e.Store.DB)
}

var gossipSPTrendRe = regexp.MustCompile(`主胜固定奖金自开售\s*[\d.]+\s*(?:下调|上调)至\s*[\d.]+|官方固定奖金维持在\s*[\d.]+\s*附近平稳运行`)

func formatSPTrendDesc(openSP, latestSP float64) string {
	moved := latestSP - openSP
	if moved < -0.03 {
		return fmt.Sprintf("主胜固定奖金自开售 %.2f 下调至 %.2f", openSP, latestSP)
	}
	if moved > 0.03 {
		return fmt.Sprintf("主胜固定奖金自开售 %.2f 上调至 %.2f", openSP, latestSP)
	}
	return fmt.Sprintf("官方固定奖金维持在 %.2f 附近平稳运行", latestSP)
}

func projectMatchSchedule(m *MatchRecord, days []db.DayInfo) {
	loc := time.FixedZone("CST", 8*3600)
	// Live-ingested matches persist an explicit MatchDate: preserve exact date, match number and kickoff!
	if strings.TrimSpace(m.MatchDate) != "" {
		if m.KOISO == "" {
			// A business date can end in December with a January kickoff.
			// Resolve the yearless MM-DD HH:MM against the nearest calendar year.
			day, err := time.ParseInLocation(time.DateOnly, m.MatchDate, loc)
			if err != nil {
				return
			}
			var closest time.Time
			for year := day.Year() - 1; year <= day.Year()+1; year++ {
				ko, err := time.ParseInLocation("2006-01-02 15:04", fmt.Sprintf("%04d-%s", year, strings.TrimSpace(m.KO)), loc)
				if err == nil && (closest.IsZero() || ko.Sub(day).Abs() < closest.Sub(day).Abs()) {
					closest = ko
				}
			}
			if !closest.IsZero() {
				m.KOISO = closest.Format(time.RFC3339)
			}
		}
		return
	}
	if m.Day < 0 || m.Day >= len(days) {
		return
	}
	d := days[m.Day]
	m.MatchDate = d.Date
	m.No = fmt.Sprintf("%s%03d", d.WD, m.Seq)
	hhmm := "03:45"
	if parts := strings.Fields(strings.TrimSpace(m.KO)); len(parts) >= 2 {
		hhmm = parts[1]
	}
	dayT, err := time.ParseInLocation("2006-01-02", d.Date, loc)
	if err != nil {
		return
	}
	koDate := dayT
	if hhmm < "12:00" {
		koDate = dayT.AddDate(0, 0, 1)
	}
	m.KO = fmt.Sprintf("%s %s", koDate.Format("01-02"), hhmm)
	m.KOISO = fmt.Sprintf("%sT%s:00+08:00", koDate.Format("2006-01-02"), hhmm)
}

func (e *Engine) demoFixturesEnabled() bool {
	return e.Cfg.AllowDemoUsers || e.Cfg.SeedDemo
}

func (e *Engine) ListMatches(ctx context.Context) ([]MatchRecord, error) {
	// A sync between the match and snapshot queries must not pair old prices
	// with a newer time series.
	tx, err := e.Store.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return e.listMatchesTx(ctx, tx)
}
func (e *Engine) listMatchesTx(ctx context.Context, tx *sql.Tx) ([]MatchRecord, error) {
	var err error
	baseDays := BaseRelativeDays()
	rows, err := tx.QueryContext(ctx, `SELECT id, day, seq, match_date, no, ko, home, away, home_name, away_name, league, stage, hcap,
		odds_json, meta_json, model_json, gossip_json, ft_home, ft_away, ht_home, ht_away, result_calibrated, llm_generated, settled, `+knownHalfSQL+`,`+voidedSQL+`
		FROM matches WHERE ? OR (match_date <> '' AND id >= ?) ORDER BY id ASC`, e.demoFixturesEnabled(), firstLiveMatchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MatchRecord, 0)
	var extraDates []string
	for rows.Next() {
		var m MatchRecord
		var oddsJ, metaJ, modelJ, gossipJ string
		var cal, llmGen, set int
		if err := rows.Scan(&m.ID, &m.Day, &m.Seq, &m.MatchDate, &m.No, &m.KO, &m.Home, &m.Away, &m.HomeName, &m.AwayName, &m.League, &m.Stage, &m.Hcap,
			&oddsJ, &metaJ, &modelJ, &gossipJ, &m.FT[0], &m.FT[1], &m.HT[0], &m.HT[1], &cal, &llmGen, &set, &m.HTKnown, &m.Voided); err != nil {
			return nil, err
		}
		if strings.TrimSpace(m.HomeName) == "" {
			m.HomeName = db.TeamCNName(m.Home)
		}
		if strings.TrimSpace(m.AwayName) == "" {
			m.AwayName = db.TeamCNName(m.Away)
		}
		_ = json.Unmarshal([]byte(oddsJ), &m.Odds)
		_ = json.Unmarshal([]byte(modelJ), &m.Model)
		gossipJ = strings.ReplaceAll(gossipJ, "主流媒体爆料", "外媒爆料")
		m.Meta = json.RawMessage(metaJ)
		m.Gossip = json.RawMessage(gossipJ)
		m.ResultCalibrated = cal != 0 && !m.Voided
		m.LLMGenerated = llmGen != 0
		m.Settled = set != 0
		// Original demo slots could receive a date on older installs while
		// retaining a simulated score and a completely synthetic history.
		m.IsDemo = m.ID < firstLiveMatchID || m.MatchDate == ""
		projectMatchSchedule(&m, baseDays)
		if m.MatchDate != "" {
			extraDates = append(extraDates, m.MatchDate)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Map every match's Day index strictly against the full sorted calendar days list (supports arbitrary dates).
	allDays := loadCalendarDays(tx, extraDates...)
	dateIdx := make(map[string]int, len(allDays))
	for i, d := range allDays {
		dateIdx[d.Date] = i
	}
	for i := range out {
		if idx, ok := dateIdx[out[i].MatchDate]; ok {
			out[i].Day = idx
		}
	}
	// Single batch query to attach authoritative sp_snapshots to every match (single source of truth).
	snapMap := make(map[int]map[string][]quant.SPSnapshot, len(out))
	srows, serr := tx.QueryContext(ctx, `SELECT match_id, play, stage_label, sp_home, sp_draw, sp_away, captured_at
		FROM sp_snapshots WHERE ? OR match_id >= ? ORDER BY match_id ASC, play ASC, captured_at ASC, id ASC`, e.demoFixturesEnabled(), firstLiveMatchID)
	if serr != nil {
		return nil, serr
	}
	defer srows.Close()
	for srows.Next() {
		var sn quant.SPSnapshot
		if err := srows.Scan(&sn.MatchID, &sn.Play, &sn.StageLabel, &sn.SPHome, &sn.SPDraw, &sn.SPAway, &sn.CapturedAt); err != nil {
			return nil, err
		}
		if snapMap[sn.MatchID] == nil {
			snapMap[sn.MatchID] = make(map[string][]quant.SPSnapshot)
		}
		snapMap[sn.MatchID][sn.Play] = append(snapMap[sn.MatchID][sn.Play], sn)
	}
	if err := srows.Err(); err != nil {
		return nil, err
	}
	// Batch-load latest cached external live intel for every match.
	intelMap := make(map[int]*providers.LiveIntelReport)
	if irows, ierr := tx.QueryContext(ctx, `SELECT match_id, cache_date, provider, summary, home_status, away_status, injuries_json, highlights_json, citations_json, updated_at
		FROM match_live_intel ORDER BY cache_date DESC, updated_at DESC`); ierr == nil {
		for irows.Next() {
			var rep providers.LiveIntelReport
			var injJ, hiJ, citJ string
			if err := irows.Scan(&rep.MatchID, &rep.CacheDate, &rep.Provider, &rep.Summary, &rep.HomeStatus, &rep.AwayStatus, &injJ, &hiJ, &citJ, &rep.UpdatedAt); err == nil {
				if !providers.GroundedIntelProvider(rep.Provider) {
					continue
				}
				if _, exists := intelMap[rep.MatchID]; !exists {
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
					rCopy := rep
					intelMap[rep.MatchID] = &rCopy
				}
			}
		}
		_ = irows.Close()
	}
	for i := range out {
		if li, ok := intelMap[out[i].ID]; ok {
			out[i].LiveIntel = li
		}
		sm := snapMap[out[i].ID]
		if sm == nil {
			sm = make(map[string][]quant.SPSnapshot)
		}
		if !out[i].IsDemo {
			original := len(sm["spf"])
			for play, snaps := range sm {
				sm[play] = observedSnapshots(snaps)
			}
			path := make([]float64, 0, len(sm["spf"]))
			for _, sn := range sm["spf"] {
				path = append(path, sn.SPHome)
			}
			var meta map[string]any
			if err := json.Unmarshal(out[i].Meta, &meta); err != nil || meta == nil {
				return nil, fmt.Errorf("invalid match metadata for %d", out[i].ID)
			}
			meta["path"] = path
			projectRadar(meta)
			if sp, ok := meta["sports"].(map[string]any); ok {
				for _, k := range []string{"homeInjuries", "awayInjuries"} {
					entries, _ := sp[k].([]any)
					for _, raw := range entries {
						x, _ := raw.(map[string]any)
						if status, ok := x["status"].(string); ok && x["statusCN"] == nil {
							x["statusCN"] = translateInjuryStatusCN(status)
						}
					}
				}
			}
			sportsReady, _ := meta["sportsReady"].(bool)
			if original != len(path) {
				// Older generated placeholders are not actual player or team statistics; preserve real synced sports radar.
				if !sportsReady {
					delete(meta, "radar")
				}
				if note, ok := meta["note"].(map[string]any); ok {
					if !sportsReady {
						note["h"], note["a"] = []any{}, []any{}
					}
					if !out[i].LLMGenerated {
						note["key"] = ""
						note["tac"] = []string{"", ""}
					}
				}
			}
			out[i].Meta, err = json.Marshal(meta)
			if err != nil {
				return nil, err
			}
			out[i].SPSnapshots = sm
			continue
		}
		// Only the sample fixtures need their simulated trend aligned.
		if spfSnaps := sm["spf"]; len(spfSnaps) > 0 {
			last := &spfSnaps[len(spfSnaps)-1]
			last.SPHome, last.SPDraw, last.SPAway = out[i].Odds.SPF[0], out[i].Odds.SPF[1], out[i].Odds.SPF[2]
			sm["spf"] = spfSnaps
			if !out[i].LLMGenerated && len(out[i].Gossip) > 2 {
				desc := formatSPTrendDesc(spfSnaps[0].SPHome, last.SPHome)
				cleaned := gossipSPTrendRe.ReplaceAllString(string(out[i].Gossip), desc)
				out[i].Gossip = json.RawMessage(cleaned)
			}
		}
		if rqSnaps := sm["rq"]; len(rqSnaps) > 0 {
			last := &rqSnaps[len(rqSnaps)-1]
			last.SPHome, last.SPDraw, last.SPAway = out[i].Odds.RQ[0], out[i].Odds.RQ[1], out[i].Odds.RQ[2]
			sm["rq"] = rqSnaps
		}
		out[i].SPSnapshots = sm
	}
	// Use the same priced book in the calculator, daily search and account view.
	// Apply only to open offers. Stored reports and settled tickets retain their own prices.
	model, err := validatedDailyModel(tx)
	if err != nil {
		log.Printf("[Daily] evidence unavailable: %v", err)
	}
	for i := range out {
		m := &out[i]
		if m.IsDemo || m.Settled || m.Voided || m.ResultCalibrated {
			continue
		}
		var f dailyFacts
		if json.Unmarshal(m.Meta, &f) != nil || f.SaleOpen == nil || !*f.SaleOpen {
			continue
		}
		m.dailyModel = model
		if beforeKickoff(*m, time.Now()) {
			priceQuotedExtras(m, f.QuotedPlays)
		}
	}
	if err := hydrateMatchFencesTx(ctx, tx, out, e.RuntimeEpoch); err != nil {
		return nil, err
	}
	return out, nil
}

func (e *Engine) GetMatchSnapshots(ctx context.Context, matchID int, play string) ([]quant.SPSnapshot, error) {
	if play != "rq" {
		play = "spf"
	}
	rows, err := e.Store.DB.QueryContext(ctx, `SELECT match_id, play, stage_label, sp_home, sp_draw, sp_away, captured_at
		FROM sp_snapshots WHERE match_id=? AND play=? AND (? OR match_id >= ?) ORDER BY captured_at ASC, id ASC`,
		matchID, play, e.Cfg.AllowDemoUsers, firstLiveMatchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []quant.SPSnapshot
	for rows.Next() {
		var s quant.SPSnapshot
		if err := rows.Scan(&s.MatchID, &s.Play, &s.StageLabel, &s.SPHome, &s.SPDraw, &s.SPAway, &s.CapturedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return observedSnapshots(out), rows.Err()
}

func (e *Engine) GetMatchBias(ctx context.Context, matchID int, play string) (quant.MarketBias, error) {
	if play != "rq" {
		play = "spf"
	}
	matches, err := e.ListMatches(ctx)
	if err != nil {
		return quant.MarketBias{}, err
	}
	var target *MatchRecord
	dayTotal := 0
	for i := range matches {
		if matches[i].ID == matchID {
			target = &matches[i]
		}
	}
	if target == nil {
		return quant.MarketBias{}, ErrNotFound
	}
	for _, m := range matches {
		if m.Day == target.Day {
			dayTotal++
		}
	}
	snaps := target.SPSnapshots[play]

	// Aggregate real in-platform simulated bets on this match & play.
	var vol quant.BetVolume
	rows, err := e.Store.DB.QueryContext(ctx, `SELECT legs_json, stake FROM bets WHERE deleted=0 AND status!='cancelled'`)
	if err == nil {
		for rows.Next() {
			var legsJ string
			var stake float64
			if err := rows.Scan(&legsJ, &stake); err == nil {
				var legs []quant.Leg
				_ = json.Unmarshal([]byte(legsJ), &legs)
				for _, l := range legs {
					if l.M == matchID && l.Play == play && l.Opt >= 0 && l.Opt < 3 {
						if l.Mult > 0 {
							vol.Stakes[l.Opt] += float64(2 * l.Mult)
						} else if len(legs) > 0 {
							vol.Stakes[l.Opt] += stake / float64(len(legs))
						}
						vol.Counts[l.Opt]++
					}
				}
			}
		}
		rows.Close()
	}

	latest := target.Odds.SPF
	shin := target.Model.Shin
	if play == "rq" {
		latest = target.Odds.RQ
		shin = target.Model.ShinRQ
	}
	return e.Index.ComputeBias(ctx, quant.IndexInput{
		MatchID:     target.ID,
		League:      target.League,
		Hcap:        target.Hcap,
		Play:        play,
		LatestSP:    latest,
		Shin:        shin,
		Snapshots:   snaps,
		UserVolume:  vol,
		DayRankHint: target.Seq,
		DayTotal:    dayTotal,
	})
}

// ---------- Profile, Unlock, Betting, Cancellation ----------

// SetRiskLimit handles the old client's explicit, complete current-tier form.
func (e *Engine) SetRiskLimit(ctx context.Context, uid, risk string, limit quant.RiskLimit) (*UserState, error) {
	return e.changeRiskLimit(ctx, uid, risk, limit, nil)
}

// RestoreRiskLimit only removes the restrictions the user actually reviewed.
func (e *Engine) RestoreRiskLimit(ctx context.Context, uid, risk string, previous quant.RiskLimit) (*UserState, error) {
	if !previous.Configured() || !previous.Valid() {
		return nil, fmt.Errorf("%w: 请重新核对历史风险上限", ErrBadRequest)
	}
	return e.changeRiskLimit(ctx, uid, risk, quant.RiskLimit{}, &previous)
}

func (e *Engine) changeRiskLimit(ctx context.Context, uid, risk string, limit quant.RiskLimit, previous *quant.RiskLimit) (*UserState, error) {
	risk = quant.RiskName(risk)
	if err := validateRiskLimit(risk, limit); err != nil {
		return nil, err
	}
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		u, err := e.loadUserTx(tx, uid)
		if err != nil {
			return err
		}
		if previous != nil {
			current := u.Profile.RiskLimits[risk]
			if !current.Configured() {
				return nil // Duplicate confirmation.
			}
			if !reflect.DeepEqual(current, *previous) {
				return fmt.Errorf("%w: 历史限制已变化，请重新打开档案核对", ErrBadRequest)
			}
		} else if u.Profile.Risk != risk {
			return fmt.Errorf("%w: 当前档位已变化，请重新打开档案", ErrBadRequest)
		}
		value := "null"
		if limit.Configured() {
			b, err := json.Marshal(limit)
			if err != nil {
				return err
			}
			value = string(b)
		}
		// Remove the old pair before merging so an omitted field cannot survive.
		// A null patch clears just this tier, even on legacy profiles.
		_, err = tx.Exec(`UPDATE users SET profile_json=json_patch(
			json_remove(profile_json,?,?),json_object('riskLimits',json_object(?,json(?)))),
			updated_at=? WHERE id=?`, "$.riskLimits."+risk, "$.riskLimits."+displayRisk(risk), risk, value, time.Now().UnixMilli(), uid)
		return err
	})
	if err != nil {
		return nil, err
	}
	return e.GetUserState(ctx, uid)
}

func (e *Engine) UpdateProfile(ctx context.Context, uid string, prof quant.Profile) (*UserState, error) {
	if err := ValidateOnboarding(prof); err != nil {
		return nil, err
	}
	sysCfg, err := e.GetSystemConfig(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		u, err := e.loadUserTx(tx, uid)
		if err != nil {
			return err
		}
		// A survey can echo an outdated profile. Never patch limits or overwrite
		// a confirmed preference with scores from an old browser tab.
		if prof.Preference == "" && u.Profile.Preference != "" {
			return fmt.Errorf("%w: 问卷已更新，请刷新后重新打开档案", ErrBadRequest)
		}
		if prof.Preference != "" {
			prof.Answers = nil
		}
		prof.RiskLimits = nil
		prof.Risk, prof.Cap = "", 0
		if u.Profile.Cap < quant.RiskTable[u.Profile.Risk].Cap {
			prof.Cap = u.Profile.Cap
		}
		prof.Drawdown = u.Profile.Drawdown
		if prof.Drawdown <= 0 {
			prof.Drawdown = float64(sysCfg.DefaultDrawdown)
		}
		if u.Level < 1 || prof.Cycle == "" {
			prof.Cycle = "按周管理"
		}
		initial, low := u.Initial, u.Low
		hasEpochBets := false
		for _, b := range u.Bets {
			if b.Epoch == u.Epoch && b.Status != "cancelled" {
				hasEpochBets = true
				break
			}
		}
		if hasEpochBets && prof.Budget != initial {
			return fmt.Errorf("%w: 当前账户周期已有模拟记录，初始虚拟预算已锁定", ErrBadRequest)
		}
		if !hasEpochBets {
			initial = prof.Budget
			low = prof.Budget
		}
		pj, err := json.Marshal(quant.ScoreProfile(prof))
		if err != nil {
			return err
		}
		inbox := u.Inbox
		pendingRe := 0
		if u.PendingReonboard {
			inbox = append(inbox, buildPrompt(sysCfg, u, initial, "packageWelcome", map[string]string{"pkgName": "策略会员", "points": "0", "until": u.SubUntil}, loadCalendarDaysTx(tx, u.CurrentDate)))
			if _, err := tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,?,?,?)`, uid, "风控档案重新校准完成", 0, now); err != nil {
				return err
			}
		}
		ij, _ := json.Marshal(inbox)
		// Keep limits and legacy fields, but allow optional survey text to be erased.
		_, err = tx.Exec(`UPDATE users SET profile_json=json_patch(json_remove(profile_json,'$.infoSrcVal','$.infoSrcNote'),?),
			initial_balance=?, low_balance=?, pending_reonboard=?, inbox_json=?, crm_sales=CASE WHEN ? THEN '' ELSE crm_sales END, updated_at=? WHERE id=?`,
			string(pj), initial, low, pendingRe, string(ij), prof.Family >= 2, now, uid)
		if err != nil {
			return err
		}
		_, err = VerifyAndSealRowTx(ctx, tx, "users", "id", uid, "user:"+uid, e.RuntimeEpoch, fmt.Sprintf("profile|initial=%.2f|now=%d", initial, now))
		return err
	})
	if err != nil {
		return nil, err
	}
	return e.GetUserState(ctx, uid)
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func containsStr(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func matchHasConfirmedResult(m MatchRecord) bool {
	return !m.Voided && (m.ResultCalibrated || m.Settled)
}

func computeBetPayout(b BetRecord, byID map[int]MatchRecord) (float64, string) {
	prize := quant.LegacyFixedPrize
	if len(b.Legs) > 0 && b.Legs[0].PerUnitPrize {
		prize = quant.FixedPrize
	}
	hitLeg := func(l quant.Leg) bool {
		m, ok := byID[l.M]
		if !ok {
			return false
		}
		hcap := 0
		if l.Hcap != nil {
			hcap = *l.Hcap
		}
		return quant.Outcome(l.Play, m.FT, m.HT, hcap) == l.Opt
	}
	pay := 0.0
	if len(b.Notes) > 0 {
		for _, nt := range b.Notes {
			ok := true
			prices := make([]float64, 0, len(nt))
			for _, idx := range nt {
				if idx < 0 || idx >= len(b.Legs) {
					ok = false
					break
				}
				if byID[b.Legs[idx].M].Voided {
					continue
				}
				if !hitLeg(b.Legs[idx]) {
					ok = false
					break
				}
				prices = append(prices, b.Legs[idx].SP)
			}
			if ok {
				nm := b.Multiple
				if len(nt) == 1 && b.Legs[nt[0]].Mult > 0 {
					nm = b.Legs[nt[0]].Mult
				}
				if len(prices) == 0 {
					pay += float64(2 * nm)
				} else {
					pay += prize(float64(2*nm), prices...)
				}
			}
		}
	} else {
		var prices []float64
		for _, l := range b.Legs {
			if byID[l.M].Voided {
				continue
			}
			if !hitLeg(l) {
				return 0, "lost"
			}
			prices = append(prices, l.SP)
		}
		if len(prices) == len(b.Legs) {
			pay = prize(b.Stake, b.Odds)
		} else if len(prices) > 0 {
			pay = prize(b.Stake, prices...)
		}
	}
	pay = math.Round(pay*100) / 100
	status := "lost"
	if pay > b.Stake {
		status = "won"
	} else if pay == b.Stake {
		status = "even"
	}
	return pay, status
}

func recomputeLowBalance(initial float64, epoch int, bets []BetRecord) float64 {
	var settled []BetRecord
	for _, b := range bets {
		if b.Epoch == epoch && b.Status != "pending" && b.Status != "cancelled" {
			settled = append(settled, b)
		}
	}
	sort.SliceStable(settled, func(i, j int) bool { return settled[i].SettledAt < settled[j].SettledAt })
	low, eq := initial, initial
	for _, b := range settled {
		eq += b.Payout - b.Stake
		if eq < low {
			low = eq
		}
	}
	return math.Round(low*100) / 100
}

func (e *Engine) UnlockDay(ctx context.Context, uid string) (*UserState, error) {
	return e.UnlockDate(ctx, uid, "")
}

func (e *Engine) UnlockDate(ctx context.Context, uid, targetDate string, quoted ...int) (*UserState, error) {
	cost := 0
	if len(quoted) > 0 {
		cost = quoted[0]
	}
	now := time.Now().UnixMilli()
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		return e.unlockDateTx(tx, uid, targetDate, cost, now)
	})
	if err != nil {
		return nil, err
	}
	return e.GetUserState(ctx, uid)
}

func (e *Engine) hasStrategyTx(tx *sql.Tx, u *UserState, dt string, now time.Time) (bool, error) {
	slot := -1
	if e.demoFixturesEnabled() {
		for i, d := range BaseRelativeDays() {
			if d.Date == dt {
				slot = i
			}
		}
	}
	rows, err := tx.Query(`SELECT id,match_date,ko,odds_json,meta_json,result_calibrated FROM matches
		WHERE settled=0 AND ((match_date=? AND (id>=? OR ?)) OR (match_date='' AND ? AND day=?))`,
		dt, firstLiveMatchID, e.demoFixturesEnabled(), slot >= 0, slot)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var m MatchRecord
		var odds, meta string
		if err := rows.Scan(&m.ID, &m.MatchDate, &m.KO, &odds, &meta, &m.ResultCalibrated); err != nil {
			return false, err
		}
		if containsInt(u.Settled, m.ID) || json.Unmarshal([]byte(odds), &m.Odds) != nil {
			continue
		}
		m.IsDemo = m.ID < firstLiveMatchID || m.MatchDate == ""
		m.Meta = json.RawMessage(meta)
		projectMatchSchedule(&m, nil)
		for _, play := range []string{"spf", "rq", "ttg", "hafu", "crs"} {
			if _, err := preparePlanLeg(m, quant.Leg{M: m.ID, Play: play}, nil, now); err == nil {
				return true, nil
			}
		}
	}
	return false, rows.Err()
}

func (e *Engine) unlockDateTx(tx *sql.Tx, uid, targetDate string, quoted int, now int64) error {
	u, err := e.loadUserTx(tx, uid)
	if err != nil {
		return err
	}
	dt := strings.TrimSpace(targetDate)
	if dt == "" {
		dt = u.CurrentDate
	}
	if containsStr(u.UnlockedDates, dt) {
		return nil
	}
	if dt < u.CurrentDate {
		return fmt.Errorf("%w: 历史比赛日不可再解锁，未扣除积分", ErrBadRequest)
	}
	if !u.Permissions.CanUseAutoRecommend && u.TierID != "tier_data" {
		return fmt.Errorf("%w: 当前等级未开通优先策略", ErrForbidden)
	}
	available, err := e.hasStrategyTx(tx, u, dt, time.UnixMilli(now))
	if err != nil {
		return err
	}
	if !available {
		return fmt.Errorf("%w: 该竞彩日暂无可用策略，未扣积分", ErrBadRequest)
	}
	cost := u.dayCost
	if cost <= 0 {
		cost = db.DefaultSystemConfig().DayCost
	}
	if !u.FullSubscription && quoted != 0 && quoted != cost {
		return fmt.Errorf("%w: 单日分析积分已调整为 %d 分，请重新确认", ErrQuoteChanged, cost)
	}
	if u.FullSubscription {
		cost = 0
	}
	if u.Points < cost {
		return fmt.Errorf("%w: 积分不足，当前剩余 %d 积分，需要 %d 积分", ErrBadRequest, u.Points, cost)
	}
	u.Points -= cost
	u.UnlockedDates = append(u.UnlockedDates, dt)
	sort.Strings(u.UnlockedDates)
	allDays := loadCalendarDaysTx(tx, u.CurrentDate, dt)
	u.Unlocked = make([]int, 0, len(u.UnlockedDates))
	for _, udt := range u.UnlockedDates {
		for idx, d := range allDays {
			if d.Date == udt {
				u.Unlocked = append(u.Unlocked, idx)
				break
			}
		}
	}
	lbl := fmt.Sprintf("开启 %s 全部分析", dayInfoFromISO(dt).Label)
	if u.FullSubscription {
		lbl = fmt.Sprintf("会员畅看 %s 全部分析（免扣积分）", dayInfoFromISO(dt).Label)
	}
	var owner string
	if cost > 0 {
		if pass := u.nextPass(cost, now); pass != nil {
			owner = pass.id
		}
	}
	if _, err := tx.Exec(`INSERT INTO point_logs(user_id,label,delta,created_at,service_date,pass_order_id) VALUES(?,?,?,?,?,?)`, uid, lbl, -cost, now, dt, owner); err != nil {
		return err
	}
	uj, _ := json.Marshal(u.Unlocked)
	udj, _ := json.Marshal(u.UnlockedDates)
	ij, _ := json.Marshal(u.Inbox)
	_, err = tx.Exec(`UPDATE users SET points=?, unlocked_days_json=?, unlocked_dates_json=?, nudged_day=?, inbox_json=?, updated_at=? WHERE id=?`,
		u.Points, string(uj), string(udj), u.NudgedDay, string(ij), now, uid)
	if err != nil {
		return err
	}
	_, err = VerifyAndSealRowTx(context.Background(), tx, "users", "id", uid, "user:"+uid, "", fmt.Sprintf("unlock|dt=%s|pts=%d|now=%d", dt, u.Points, now))
	return err
}

func (e *Engine) PlacePlan(ctx context.Context, uid string, reqLegs []quant.Leg, passes []string, multiple int, isPriority bool, versions ...map[int]int64) (*UserState, *BetRecord, error) {
	return e.ConfirmPlan(ctx, uid, reqLegs, passes, multiple, isPriority, "", versions...)
}

func (e *Engine) ConfirmPlan(ctx context.Context, uid string, reqLegs []quant.Leg, passes []string, multiple int, isPriority bool, requestID string, versions ...map[int]int64) (*UserState, *BetRecord, error) {
	return e.ConfirmPlanFrom(ctx, uid, reqLegs, passes, multiple, isPriority, requestID, "", versions...)
}

func (e *Engine) ConfirmPlanFrom(ctx context.Context, uid string, reqLegs []quant.Leg, passes []string, multiple int, isPriority bool, requestID, source string, versions ...map[int]int64) (*UserState, *BetRecord, error) {
	fromMatch := source == "match"
	if source != "" && !fromMatch {
		return nil, nil, fmt.Errorf("%w: 方案来源无效", ErrBadRequest)
	}
	if fromMatch && isPriority {
		return nil, nil, fmt.Errorf("%w: 本场优选和今日优选请分开提交", ErrBadRequest)
	}
	if len(requestID) > 128 {
		return nil, nil, fmt.Errorf("%w: 确认编号无效", ErrBadRequest)
	}
	if len(reqLegs) == 0 {
		return nil, nil, fmt.Errorf("%w: 请先选择投注选项", ErrBadRequest)
	}
	if multiple < 1 || multiple > quant.MaxMultiplier {
		return nil, nil, fmt.Errorf("%w: 倍数需为 1–%d 的整数", ErrBadRequest, quant.MaxMultiplier)
	}
	if len(reqLegs) > quant.MaxNotes {
		return nil, nil, fmt.Errorf("%w: 选项过多", ErrBadRequest)
	}
	if fromMatch && slices.ContainsFunc(reqLegs, func(l quant.Leg) bool { return l.M != reqLegs[0].M }) {
		return nil, nil, fmt.Errorf("%w: 本场优选只能包含同一场比赛", ErrBadRequest)
	}
	var createdBet BetRecord
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		u, err := e.loadUserTx(tx, uid)
		if err != nil {
			return err
		}
		if requestID != "" {
			var previous string
			err = tx.QueryRow("SELECT bet_id FROM plan_confirmations WHERE user_id=? AND request_id=?", uid, requestID).Scan(&previous)
			if err == nil {
				for _, b := range u.Bets {
					if b.ID == previous && b.Source == source && b.IsPriority == isPriority && matchesDaily(&quant.DailyPlan{Legs: b.Legs, Mult: b.Multiple, Passes: b.Passes}, reqLegs, passes, multiple) {
						createdBet = b
						return nil
					}
				}
				return fmt.Errorf("%w: 该确认已处理，请核对清单", ErrBadRequest)
			}
			if err != sql.ErrNoRows {
				return err
			}
		}
		// Read each fixture once, in the same transaction as reservation. This
		// prevents score corrections or price updates racing a pending entry.
		baseDays := BaseRelativeDays()
		clock := time.Now()
		byID := make(map[int]MatchRecord)
		legs := make([]quant.Leg, 0, len(reqLegs))
		for _, l := range reqLegs {
			m, ok := byID[l.M]
			if !ok {
				var odds, metaRaw string
				var model []byte
				err := tx.QueryRow(`SELECT id,day,seq,match_date,no,ko,hcap,odds_json,meta_json,result_calibrated,settled,
					CASE WHEN ? THEN model_json END, CASE WHEN ? THEN `+voidedSQL+` ELSE 0 END
					FROM matches WHERE id=? AND (? OR (match_date<>'' AND id>=?))`, fromMatch, fromMatch, l.M, e.demoFixturesEnabled(), firstLiveMatchID).
					Scan(&m.ID, &m.Day, &m.Seq, &m.MatchDate, &m.No, &m.KO, &m.Hcap, &odds, &metaRaw, &m.ResultCalibrated, &m.Settled, &model, &m.Voided)
				if errors.Is(err, sql.ErrNoRows) {
					return fmt.Errorf("%w: 赛事不存在", ErrBadRequest)
				}
				if err != nil {
					return err
				}
				if err := json.Unmarshal([]byte(odds), &m.Odds); err != nil {
					return err
				}
				if strings.TrimSpace(metaRaw) != "" {
					m.Meta = json.RawMessage(metaRaw)
				}
				m.IsDemo = m.ID < firstLiveMatchID || m.MatchDate == ""
				projectMatchSchedule(&m, baseDays)
				if m.Settled || m.MatchDate < u.CurrentDate || containsInt(u.Settled, m.ID) {
					return fmt.Errorf("%w: %s 已截止模拟", ErrBadRequest, m.No)
				}
				if fromMatch {
					if !u.Permissions.CanUseAutoRecommend || !u.FullSubscription && !containsStr(u.UnlockedDates, m.MatchDate) {
						return fmt.Errorf("%w: 请先开启 %s 的本场优选", ErrForbidden, m.MatchDate)
					}
					_ = json.Unmarshal(model, &m.Model)
				}
				byID[l.M] = m
			}
			l, err := preparePlanLeg(m, l, passes, clock)
			if err != nil {
				return err
			}
			l.PerUnitPrize = true
			legs = append(legs, l)
		}
		info := quant.ExpandPlan(legs, passes, multiple)
		if info.Overflow {
			return fmt.Errorf("%w: 每张票最高 %d 元，请减少选项或倍数", ErrBadRequest, quant.MaxTicketStake)
		}
		if info.Count == 0 || len(info.Passes) != len(passes) {
			return fmt.Errorf("%w: 请选择有效的投注选项与过关方式", ErrBadRequest)
		}
		if fromMatch {
			m := byID[legs[0].M]
			if !m.IsDemo {
				m.dailyModel, err = validatedDailyModel(tx)
				if err != nil {
					log.Printf("[Daily] evidence unavailable: %v", err)
				}
			}
			decision := DecideMatch(u, m, clock)
			if !matchesDaily(decision.Plan, reqLegs, passes, multiple) {
				return fmt.Errorf("%w: 本场优选已变化，请重新核对方案和金额", ErrBadRequest)
			}
		}
		now := time.Now().UnixMilli()
		if isPriority && !u.Permissions.CanUseAutoRecommend {
			return fmt.Errorf("%w: 当前会员等级未开通系统优先推荐权限，请升级会员等级", ErrForbidden)
		}
		if u.Wallet.Net <= 0 || info.Stake > u.Wallet.Available+0.001 {
			return fmt.Errorf("%w: 超出可用虚拟资金", ErrBadRequest)
		}
		bid := newID("b")
		pid := newID("p")
		odds := math.Round((info.MaxPrize/info.Stake)*100) / 100
		legsJ, _ := json.Marshal(legs)
		notesJ, _ := json.Marshal(info.Notes)
		passesJ, _ := json.Marshal(info.Passes)
		priInt := 0
		var passID string
		if isPriority {
			priInt = 1
			date := byID[legs[0].M].MatchDate
			if !byID[legs[0].M].IsDemo {
				ms, err := e.listMatchesTx(ctx, tx)
				if err != nil {
					return err
				}
				decision := DecideDay(u, ms, clock)
				if date != u.CurrentDate || !matchesDaily(decision.Plan, legs, info.Passes, multiple) {
					return fmt.Errorf("%w: 今日优选已更新，请核对当前方案和金额", ErrBadRequest)
				}
			}
			for _, m := range byID {
				if m.MatchDate != date {
					return fmt.Errorf("%w: 优先策略清单只包含同一竞彩日的赛事", ErrBadRequest)
				}
			}
			if !u.FullSubscription && !containsStr(u.UnlockedDates, date) {
				return fmt.Errorf("%w: 请先开启 %s 的优先策略", ErrForbidden, date)
			}
			if pass := u.passDays[date]; pass != nil {
				passID = pass.id
			}
		}
		if _, err := tx.Exec(`INSERT INTO bets(id, user_id, epoch, day, kind, legs_json, notes_json, passes_json, multiple, note_count, stake, max_prize, odds, mode, is_priority, status, payout, deleted, created_at, settled_at, pass_order_id, plan_source)
			VALUES(?,?,?,?,'plan',?,?,?,?,?,?,?,?,?,?,'pending',0,0,?,0,?,?)`,
			bid, uid, u.Epoch, u.Day, string(legsJ), string(notesJ), string(passesJ), multiple, info.Count, info.Stake, info.MaxPrize, odds, strings.Join(info.Passes, ","), priInt, now, passID, source); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO plans(id, user_id, bet_id, epoch, day, legs_json, passes_json, multiple, note_count, stake, max_prize, is_priority, deleted, created_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,0,?)`,
			pid, uid, bid, u.Epoch, u.Day, string(legsJ), string(passesJ), multiple, info.Count, info.Stake, info.MaxPrize, priInt, now); err != nil {
			return err
		}
		if requestID != "" {
			if _, err := tx.Exec("INSERT INTO plan_confirmations(user_id,request_id,bet_id) VALUES(?,?,?)", uid, requestID, bid); err != nil {
				return err
			}
		}
		if err := archiveSaved(tx, u, bid, byID, now, versions...); err != nil {
			return err
		}
		betMeta, err := VerifyAndSealRowTx(ctx, tx, "bets", "id", bid, "bet:"+bid, e.RuntimeEpoch, fmt.Sprintf("u=%s|stake=%.2f|count=%d|now=%d", uid, info.Stake, info.Count, now))
		if err != nil {
			return err
		}
		if _, err := VerifyAndSealRowTx(ctx, tx, "users", "id", uid, "user:"+uid, e.RuntimeEpoch, fmt.Sprintf("plan|bid=%s|stake=%.2f|now=%d", bid, info.Stake, now)); err != nil {
			return err
		}
		createdBet = BetRecord{
			ID: bid, Epoch: u.Epoch, Day: u.Day, Kind: "plan", Legs: legs, Notes: info.Notes, Passes: info.Passes,
			Multiple: multiple, Count: info.Count, Stake: info.Stake, MaxPrize: info.MaxPrize, Odds: odds,
			Mode: strings.Join(info.Passes, ","), IsPriority: isPriority, Source: source, Status: "pending", At: now,
			RecordFenceMeta: betMeta,
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	u, err := e.GetUserState(ctx, uid)
	return u, &createdBet, err
}

func lookupSP(o quant.OddsSet, play string, opt int) (float64, bool) {
	switch play {
	case "spf":
		if opt >= 0 && opt < len(o.SPF) {
			return o.SPF[opt], true
		}
	case "rq":
		if opt >= 0 && opt < len(o.RQ) {
			return o.RQ[opt], true
		}
	case "crs":
		if opt >= 0 && opt < len(o.CRS) {
			return o.CRS[opt], true
		}
	case "ttg":
		if opt >= 0 && opt < len(o.TTG) {
			return o.TTG[opt], true
		}
	case "hafu":
		if opt >= 0 && opt < len(o.HAFU) {
			return o.HAFU[opt], true
		}
	}
	return 0, false
}

func (e *Engine) DeletePlans(ctx context.Context, uid string, planIDs []string) (*UserState, int, float64, error) {
	if len(planIDs) == 0 {
		u, err := e.GetUserState(ctx, uid)
		return u, 0, 0, err
	}
	cfg, err := e.GetSystemConfig(ctx)
	if err != nil {
		return nil, 0, 0, err
	}
	now := time.Now().UnixMilli()
	deletedCount, refundedCount := 0, 0
	refunded := 0.0
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		u, err := e.loadUserTx(tx, uid)
		if err != nil {
			return err
		}
		bets := make(map[string]*BetRecord)
		for i := range u.Bets {
			bets[u.Bets[i].ID] = &u.Bets[i]
		}
		clock := time.Now()
		for _, pid := range planIDs {
			var betID string
			err := tx.QueryRow(`UPDATE plans SET deleted=1 WHERE id=? AND user_id=? AND deleted=0 RETURNING bet_id`, pid, uid).Scan(&betID)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			deletedCount++
			b := bets[betID]
			// Hiding a plan never cancels exposure to a match already in play.
			if b == nil || b.Status != "pending" {
				continue
			}
			canCancel, err := canCancelBet(tx, *b, u.Settled, clock)
			if err != nil {
				return err
			}
			if !canCancel {
				continue
			}
			if _, err := tx.Exec(`UPDATE bets SET status='cancelled', deleted=1 WHERE id=? AND user_id=?`, b.ID, uid); err != nil {
				return err
			}
			b.Status = "cancelled"
			refunded += b.Stake
			refundedCount++
		}
		if refunded > 0 {
			lbl := fmt.Sprintf("撤销 %d 笔进行中模拟单（退回资金）", refundedCount)
			if _, err := tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,?,0,?)`, uid, lbl, now); err != nil {
				return err
			}
			// Cancelling the last pending entry may make an already-settled
			// loss eligible for a grant without another score update.
			if u.Wallet.Done > 0 {
				if err := finishSettlement(tx, u, cfg, loadCalendarDaysTx(tx, u.CurrentDate), -1, now); err != nil {
					return err
				}
			}
		}
		if deletedCount > 0 || refundedCount > 0 {
			if _, err := VerifyAndSealRowTx(ctx, tx, "users", "id", uid, "user:"+uid, e.RuntimeEpoch, fmt.Sprintf("delete_plans|del=%d|ref=%.2f|now=%d", deletedCount, refunded, now)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, 0, 0, err
	}
	u, err := e.GetUserState(ctx, uid)
	return u, deletedCount, refunded, err
}

func (e *Engine) LogBreaker(ctx context.Context, uid string) error {
	now := time.Now().UnixMilli()
	return e.Store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE users SET breakers=breakers+1, updated_at=? WHERE id=?`, now, uid); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,'冷静提示',0,?)`, uid, now)
		return err
	})
}

func (e *Engine) PopInbox(ctx context.Context, uid string) (*UserState, error) {
	now := time.Now().UnixMilli()
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		u, err := e.loadUserTx(tx, uid)
		if err != nil {
			return err
		}
		if len(u.Inbox) == 0 {
			return nil
		}
		u.Inbox = u.Inbox[1:]
		ij, _ := json.Marshal(u.Inbox)
		_, err = tx.Exec(`UPDATE users SET inbox_json=?, updated_at=? WHERE id=?`, string(ij), now, uid)
		return err
	})
	if err != nil {
		return nil, err
	}
	return e.GetUserState(ctx, uid)
}

// ---------- Settlement & Conversion State Machine ----------

// Read scores inside the settlement write transaction. In particular, two
// concurrent corrections of different legs must see one another's results.
func (e *Engine) ledgerMatchesTx(tx *sql.Tx) (map[int]MatchRecord, error) {
	rows, err := tx.Query(`SELECT id,day,seq,match_date,no,ft_home,ft_away,ht_home,ht_away,result_calibrated,settled,`+knownHalfSQL+`,`+voidedSQL+`
		FROM matches WHERE ? OR (match_date<>'' AND id>=?)`, e.demoFixturesEnabled(), firstLiveMatchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	base := BaseRelativeDays()
	byID := make(map[int]MatchRecord)
	for rows.Next() {
		var m MatchRecord
		if err := rows.Scan(&m.ID, &m.Day, &m.Seq, &m.MatchDate, &m.No, &m.FT[0], &m.FT[1], &m.HT[0], &m.HT[1], &m.ResultCalibrated, &m.Settled, &m.HTKnown, &m.Voided); err != nil {
			return nil, err
		}
		if m.MatchDate == "" {
			projectMatchSchedule(&m, base)
		}
		byID[m.ID] = m
	}
	return byID, rows.Err()
}

// The UI pops a notification before the user confirms it. Base qualification
// on settled ledger entries, never on whether the notification still exists.
func eligibleTrialLoss(u *UserState, c db.SystemConfig) bool {
	if !c.RecoveryEnabled || u.Level != 0 || u.SubUntil != "" || len(u.passRounds) > 0 || u.TrialGrantCount >= c.RecoveryLimit ||
		u.LastGrantDate == u.CurrentDate || u.Wallet.Net >= u.Initial || u.Wallet.Done == 0 {
		return false
	}
	newLoss := false
	for _, b := range u.Bets {
		if b.Epoch != u.Epoch || b.Status == "cancelled" {
			continue
		}
		if b.Status == "pending" {
			return false
		}
		if b.Payout < b.Stake && !u.RecoveryUsed["loss:"+b.ID] {
			newLoss = true
		}
	}
	return newLoss
}

func (e *Engine) SettleUserMatches(ctx context.Context, uid string, matchIDs []int, advance bool) (*UserState, error) {
	sysCfg, err := e.GetSystemConfig(ctx)
	if err != nil {
		return nil, err
	}
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		u, err := e.loadUserTx(tx, uid)
		if err != nil {
			return err
		}
		byID, err := e.ledgerMatchesTx(tx)
		if err != nil {
			return err
		}
		allDays := loadCalendarDaysTx(tx, u.CurrentDate)
		now := time.Now().UnixMilli()
		targetIDs := matchIDs
		if len(targetIDs) == 0 {
			for _, m := range byID {
				if m.MatchDate == u.CurrentDate {
					targetIDs = append(targetIDs, m.ID)
				}
			}
			sort.Ints(targetIDs)
		}
		// Strictly skip matches without a confirmed/calibrated score — NEVER settle unconfirmed fixtures as 0:0!
		for _, mid := range targetIDs {
			m, ok := byID[mid]
			if !ok || !matchHasConfirmedResult(m) {
				continue
			}
			if !containsInt(u.Settled, mid) {
				u.Settled = append(u.Settled, mid)
			}
		}
		// Settle pending bets whose legs ALL have confirmed results and are in u.Settled.
		for i := range u.Bets {
			b := &u.Bets[i]
			if b.Status != "pending" || b.Epoch != u.Epoch {
				continue
			}
			allDone := true
			for _, l := range b.Legs {
				m, ok := byID[l.M]
				if !ok || !legReady(l, m) || (!m.Voided && !containsInt(u.Settled, l.M)) {
					allDone = false
					break
				}
			}
			if !allDone {
				continue
			}
			pay, status := computeBetPayout(*b, byID)
			b.Status = status
			b.Payout = pay
			b.SettledAt = now + int64(i)
			if _, err := tx.Exec(`UPDATE bets SET status=?, payout=?, settled_at=? WHERE id=?`, status, pay, b.SettledAt, b.ID); err != nil {
				return err
			}
		}

		nextDay := -1
		if advance {
			hasMatches := make(map[string]bool)
			for _, m := range byID {
				hasMatches[m.MatchDate] = true
			}
			for i, d := range allDays {
				if d.Date > u.CurrentDate && hasMatches[d.Date] {
					nextDay = i
					break
				}
			}
		}
		return finishSettlement(tx, u, sysCfg, allDays, nextDay, now)
	})
	if err != nil {
		return nil, err
	}
	return e.GetUserState(ctx, uid)
}

func finishSettlement(tx *sql.Tx, u *UserState, sysCfg db.SystemConfig, allDays []db.DayInfo, nextDay int, now int64) error {
	uid := u.ID
	u.Wallet = ComputeWallet(u.Initial, u.Epoch, u.Bets)
	u.Low = recomputeLowBalance(u.Initial, u.Epoch, u.Bets)
	if err := settlePassRounds(tx, u, sysCfg.DayCost, now); err != nil {
		return err
	}
	hasPending := false
	for _, b := range u.Bets {
		if b.Epoch == u.Epoch && b.Status == "pending" {
			hasPending = true
			break
		}
	}
	var newTags []string
	// A score revision may reverse an unclaimed loss or a pending win.
	eligible := eligibleTrialLoss(u, sysCfg)
	kept := u.Inbox[:0]
	for _, msg := range u.Inbox {
		if msg.Key == "trialLossGrant" && !eligible {
			continue
		}
		if (msg.Key == "trialWin" || msg.Key == "recoveryWin") && u.Wallet.Net <= u.Initial {
			if msg.Key == "trialWin" {
				u.TrialDone = false
			}
			if msg.Key == "recoveryWin" {
				u.RecoveryMode = true
			}
			continue
		}
		kept = append(kept, msg)
	}
	u.Inbox = kept
	if u.Level == 0 && u.SubUntil == "" && u.RecoveryMode && u.Wallet.Net > u.Initial && !hasPending {
		u.RecoveryMode = false
		u.Inbox = append(u.Inbox, buildPrompt(sysCfg, u, u.Initial, "recoveryWin", nil, allDays))
		newTags = append(newTags, "扭亏成功")
	}
	limit := sysCfg.RecoveryLimit
	if limit < 0 {
		limit = 0
	}
	hasGrantInInbox := false
	for _, msg := range u.Inbox {
		if msg.Key == "trialLossGrant" {
			hasGrantInInbox = true
			break
		}
	}
	if eligible && !hasGrantInInbox {
		rem := limit - u.TrialGrantCount
		u.Inbox = append(u.Inbox, buildPrompt(sysCfg, u, u.Initial, "trialLossGrant", map[string]string{
			"points": strconv.Itoa(sysCfg.RecoveryPoints),
			"remain": strconv.Itoa(rem),
		}, allDays))
	}
	if u.Level == 0 && u.SubUntil == "" && !u.TrialDone && u.Points < sysCfg.DayCost && !hasPending && len(u.UnlockedDates) > 0 {
		if u.Wallet.Net > u.Initial {
			u.TrialDone = true
			u.Inbox = append(u.Inbox, buildPrompt(sysCfg, u, u.Initial, "trialWin", nil, allDays))
			newTags = append(newTags, "试用盈利")
		} else if !sysCfg.RecoveryEnabled || u.TrialGrantCount >= limit {
			u.TrialDone = true
			u.Inbox = append(u.Inbox, buildPrompt(sysCfg, u, u.Initial, "trialEnd", nil, allDays))
		}
	}
	if nextDay >= 0 {
		u.CurrentDate = allDays[nextDay].Date
		u.Day = nextDay
	}

	// Merge CRM tags (skip sensitive users).
	if len(newTags) > 0 && !u.Profile.Sensitive {
		var tagsJ string
		_ = tx.QueryRow(`SELECT crm_tags_json FROM users WHERE id=?`, uid).Scan(&tagsJ)
		var tags []string
		_ = json.Unmarshal([]byte(tagsJ), &tags)
		for _, nt := range newTags {
			exists := false
			for _, t := range tags {
				if t == nt {
					exists = true
					break
				}
			}
			if !exists {
				tags = append(tags, nt)
			}
		}
		tj, _ := json.Marshal(tags)
		_, _ = tx.Exec(`UPDATE users SET crm_tags_json=? WHERE id=?`, string(tj), uid)
	}

	sj, _ := json.Marshal(u.Settled)
	ij, _ := json.Marshal(u.Inbox)
	recModeInt := 0
	if u.RecoveryMode {
		recModeInt = 1
	}
	trialDoneInt := 0
	if u.TrialDone {
		trialDoneInt = 1
	}
	_, err := tx.Exec(`UPDATE users SET current_day=?, current_match_date=?, settled_matches_json=?, low_balance=?, recovery_mode=?, trial_done=?, inbox_json=?, points=?, updated_at=? WHERE id=?`,
		u.Day, u.CurrentDate, string(sj), u.Low, recModeInt, trialDoneInt, string(ij), u.Points, now, uid)
	return err
}

func (e *Engine) ClaimTrialGrant(ctx context.Context, uid string) (*UserState, int, int, int, error) {
	sysCfg, err := e.GetSystemConfig(ctx)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	if !sysCfg.RecoveryEnabled {
		return nil, 0, 0, 0, fmt.Errorf("%w: 管理员已关闭试用期自动赠分", ErrBadRequest)
	}
	limit := sysCfg.RecoveryLimit
	var count int
	now := time.Now().UnixMilli()
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		u, err := e.loadUserTx(tx, uid)
		if err != nil {
			return err
		}
		if u.Level != 0 || u.SubUntil != "" {
			return fmt.Errorf("%w: 仅试用期账户可领取", ErrBadRequest)
		}
		if u.TrialGrantCount >= limit {
			return fmt.Errorf("%w: 已达试用期赠分上限（%d 次）", ErrBadRequest, limit)
		}
		if !eligibleTrialLoss(u, sysCfg) {
			return fmt.Errorf("%w: 当前暂无符合领取条件的新结算亏损", ErrBadRequest)
		}
		for _, b := range u.Bets {
			if b.Epoch == u.Epoch && b.Status == "lost" && b.Payout < b.Stake {
				u.RecoveryUsed["loss:"+b.ID] = true
			}
		}
		used, _ := json.Marshal(u.RecoveryUsed)
		u.TrialGrantCount++
		count = u.TrialGrantCount
		u.LastGrantDay = u.Day
		u.LastGrantDate = u.CurrentDate
		u.RecoveryMode = true
		if u.Wallet.Net < u.Low {
			u.Low = u.Wallet.Net
		}
		u.Points += sysCfg.RecoveryPoints
		// Remove any remaining trialLossGrant prompts from inbox.
		kept := []InboxMsg{}
		for _, m := range u.Inbox {
			if m.Key != "trialLossGrant" {
				kept = append(kept, m)
			}
		}
		ij, _ := json.Marshal(kept)
		if _, err := tx.Exec(`UPDATE users SET points=?, trial_grant_count=?, last_grant_day=?, last_grant_date=?, recovery_mode=1, recovery_used_json=?, low_balance=?, inbox_json=?, updated_at=? WHERE id=?`,
			u.Points, u.TrialGrantCount, u.LastGrantDay, u.LastGrantDate, string(used), u.Low, string(ij), now, uid); err != nil {
			return err
		}
		lbl := fmt.Sprintf("试用期负增长赠分（第 %d/%d 次）", u.TrialGrantCount, limit)
		_, err = tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,?,?,?)`, uid, lbl, sysCfg.RecoveryPoints, now)
		return err
	})
	if err != nil {
		return nil, 0, 0, limit, err
	}
	u, err := e.GetUserState(ctx, uid)
	return u, sysCfg.RecoveryPoints, count, limit, err
}

// ---------- Orders & Idempotent Payment Settlement (Dynamic Packages, zero ¥998 barrier) ----------

func (e *Engine) resolveOrderPackage(ctx context.Context, packageID, legacyType string) (db.Package, error) {
	if id := strings.TrimSpace(packageID); id != "" {
		pkg, err := e.GetPackage(ctx, id)
		if err != nil {
			return pkg, fmt.Errorf("%w: 所选套餐不存在", ErrBadRequest)
		}
		if !pkg.Enabled {
			return pkg, fmt.Errorf("%w: 所选套餐已下架", ErrBadRequest)
		}
		return pkg, nil
	}
	pkgs, err := e.ListPackages(ctx, true)
	if err != nil || len(pkgs) == 0 {
		return db.Package{}, fmt.Errorf("%w: 当前暂无可用套餐", ErrBadRequest)
	}
	want := strings.ToLower(strings.TrimSpace(legacyType))
	if want == "sub" {
		want = "month"
	}
	for _, p := range pkgs {
		if strings.ToLower(p.CycleType) == want || p.ID == want {
			return p, nil
		}
	}
	return db.Package{}, fmt.Errorf("%w: 请选择有效套餐", ErrBadRequest)
}

// OrderQuote is the complete set of checkout terms shown before confirmation.
type OrderQuote struct {
	DayCost     int     `json:"dayCost,omitempty"`
	UnlockDate  string  `json:"unlockDate,omitempty"`
	Name        string  `json:"name"`
	CycleType   string  `json:"cycleType"`
	Price       float64 `json:"price"`
	ValidDays   int     `json:"validDays"`
	Points      int     `json:"points"`
	TierID      string  `json:"tierId"`
	EvalCredits int     `json:"evalCredits"`
}

func (e *Engine) CreateOrder(ctx context.Context, uid, packageID, legacyType, channel string, quotes ...*OrderQuote) (OrderRecord, providers.CheckoutInfo, error) {
	if channel == "" {
		channel = "wx"
	}
	if err := providers.ValidateCheckout(e.Cfg, channel); err != nil {
		return OrderRecord{}, providers.CheckoutInfo{}, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	sysCfg, err := e.GetSystemConfig(ctx)
	if err != nil {
		return OrderRecord{}, providers.CheckoutInfo{}, err
	}
	u, err := e.GetUserState(ctx, uid)
	if err != nil {
		return OrderRecord{}, providers.CheckoutInfo{}, err
	}
	var pkg db.Package
	isSingleEval := strings.TrimSpace(packageID) == "" && strings.ToLower(strings.TrimSpace(legacyType)) == "eval_single"
	if isSingleEval {
		price := sysCfg.SingleEvalPrice
		if price <= 0 {
			price = db.DefaultSystemConfig().SingleEvalPrice
		}
		pkg = db.Package{
			ID:          "eval_single",
			Name:        "单次 AI 方案可行性评估",
			CycleType:   "eval_single",
			Price:       price,
			ValidDays:   0,
			Points:      0,
			EvalCredits: 1,
			Enabled:     true,
		}
	} else {
		pkg, err = e.resolveOrderPackage(ctx, packageID, legacyType)
		if err != nil {
			if len(quotes) > 0 && quotes[0] != nil && errors.Is(err, ErrBadRequest) {
				err = ErrQuoteChanged
			}
			return OrderRecord{}, providers.CheckoutInfo{}, err
		}
	}
	var unlockDate string
	if len(quotes) > 0 && quotes[0] != nil {
		unlockDate = quotes[0].UnlockDate
		if unlockDate != "" {
			if _, err := time.Parse(time.DateOnly, unlockDate); err != nil {
				return OrderRecord{}, providers.CheckoutInfo{}, fmt.Errorf("%w: 请选择有效的竞彩日", ErrBadRequest)
			}
		}
	}
	quotedCost := 0
	if len(quotes) > 0 && quotes[0] != nil && quotes[0].DayCost != 0 {
		quotedCost = sysCfg.DayCost
	}
	actual := OrderQuote{quotedCost, unlockDate, pkg.Name, pkg.CycleType, pkg.Price, pkg.ValidDays, pkg.Points, pkg.TierID, pkg.EvalCredits}
	if len(quotes) > 0 && quotes[0] != nil && *quotes[0] != actual {
		return OrderRecord{}, providers.CheckoutInfo{}, ErrQuoteChanged
	}
	if !providers.ValidPaymentAmount(pkg.Price) {
		return OrderRecord{}, providers.CheckoutInfo{}, fmt.Errorf("%w: 套餐金额无效，请联系管理员", ErrBadRequest)
	}
	isPromoOneTime := pkg.CycleType == "promo_pass" || pkg.ID == "pkg_promo_1"

	oid := fmt.Sprintf("WY%s%04d", time.Now().Format("060102150405"), idSeq.Add(1)%10000)
	now := time.Now().UnixMilli()
	seq := u.RechargeCount + 1
	ord := OrderRecord{
		ID: oid, UID: u.ID, Name: u.Name, Type: pkg.CycleType,
		PackageID: pkg.ID, PackageName: pkg.Name, ValidDays: pkg.ValidDays,
		TierID: pkg.TierID, EvalCredits: pkg.EvalCredits,
		Provider: e.Pay.Name(), Channel: channel, Amount: pkg.Price, Points: pkg.Points,
		Seq: seq, Status: "pending", At: now, Live: true, UnlockDate: unlockDate,
	}
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		if isPromoOneTime {
			var status string
			err := tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE user_id=? AND (package_id='pkg_promo_1' OR order_type='promo_pass') AND status IN ('pending','review','paid') ORDER BY status='paid' DESC, status='review' DESC LIMIT 1`, uid).Scan(&status)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			switch status {
			case "pending":
				return fmt.Errorf("%w: 体验卡每账号限享一次，请在订单记录中继续支付", ErrBadRequest)
			case "review":
				return fmt.Errorf("%w: 体验卡正在核实收款，可在订单记录中查看进度", ErrBadRequest)
			case "paid":
				return fmt.Errorf("%w: 体验卡每账号限享一次，该账号已享用", ErrBadRequest)
			}
		}
		if isSingleEval {
			// The price can change after the first config read; confirm it
			// again in the same transaction that writes the immutable order.
			var latest sql.NullFloat64
			if err := tx.QueryRowContext(ctx, `SELECT CASE WHEN json_valid(value_json) THEN json_extract(value_json,'$.singleEvalPrice') END FROM system_config WHERE key='main'`).Scan(&latest); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			cents := latest.Float64
			if !latest.Valid || cents <= 0 {
				cents = db.DefaultSystemConfig().SingleEvalPrice
			}
			if cents != ord.Amount {
				return ErrQuoteChanged
			}
			_, err := tx.Exec(`INSERT INTO orders(id, user_id, user_name, order_type, package_id, package_name, valid_days, tier_id, eval_credits, provider, channel, amount, points, seq, status, created_at, unlock_date)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,'pending',?,?)`,
				ord.ID, ord.UID, ord.Name, ord.Type, ord.PackageID, ord.PackageName, 0, "", 1, ord.Provider, ord.Channel, ord.Amount, 0, ord.Seq, now, ord.UnlockDate)
			if err != nil {
				return err
			}
			ordMeta, err := VerifyAndSealRowTx(ctx, tx, "orders", "id", ord.ID, "order:"+ord.ID, e.RuntimeEpoch, fmt.Sprintf("u=%s|amt=%.2f|type=%s|now=%d", ord.UID, ord.Amount, ord.Type, now))
			if err != nil {
				return err
			}
			ord.RecordFenceMeta = ordMeta
			return nil
		}
		res, err := tx.Exec(`INSERT INTO orders(id, user_id, user_name, order_type, package_id, package_name, valid_days, tier_id, eval_credits, provider, channel, amount, points, seq, status, created_at, unlock_date,unlock_cost)
			SELECT ?,?,?,cycle_type,id,name,valid_days,tier_id,eval_credits,?,?,price,points,?,'pending',?,?,? FROM packages
			WHERE id=? AND enabled=1 AND name=? AND cycle_type=? AND valid_days=? AND price=? AND points=? AND tier_id=? AND eval_credits=?`,
			ord.ID, ord.UID, ord.Name, ord.Provider, ord.Channel, ord.Seq, now, ord.UnlockDate, sysCfg.DayCost,
			ord.PackageID, ord.PackageName, ord.Type, ord.ValidDays, ord.Amount, ord.Points, ord.TierID, ord.EvalCredits)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return ErrQuoteChanged
		}
		ordMeta, err := VerifyAndSealRowTx(ctx, tx, "orders", "id", ord.ID, "order:"+ord.ID, e.RuntimeEpoch, fmt.Sprintf("u=%s|pkg=%s|amt=%.2f|now=%d", ord.UID, ord.PackageID, ord.Amount, now))
		if err != nil {
			return err
		}
		ord.RecordFenceMeta = ordMeta
		return nil
	})
	if err != nil {
		return OrderRecord{}, providers.CheckoutInfo{}, err
	}
	title := fmt.Sprintf("%s · %s", sysCfg.SiteName, pkg.Name)
	checkout := e.Pay.CreateCheckout(oid, channel, title, pkg.Price)
	return ord, checkout, nil
}

// CompleteOrderIdempotent atomically marks a pending order paid and applies its package benefits ONCE.
// Repeated calls with the same orderID are strictly idempotent (no duplicate points/days).
func (e *Engine) CompleteOrderIdempotent(ctx context.Context, orderID, rawCallback string) (alreadyProcessed bool, uid string, err error) {
	return e.completeOrder(ctx, orderID, rawCallback, nil)
}

// CompletePaymentCallback is for verified provider notifications. Bind the
// signed data to the immutable checkout snapshot in the settlement transaction.
func (e *Engine) CompletePaymentCallback(ctx context.Context, payload providers.CallbackPayload) (bool, string, error) {
	return e.completeOrder(ctx, payload.OrderID, payload.Raw, &payload)
}

func (e *Engine) completeOrder(ctx context.Context, orderID, rawCallback string, payment *providers.CallbackPayload) (alreadyProcessed bool, uid string, err error) {
	sysCfg, err := e.GetSystemConfig(ctx)
	if err != nil {
		return false, "", err
	}
	now := time.Now().UnixMilli()
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		var order OrderRecord
		err := order.scan(tx.QueryRow(orderSelect+`WHERE id=?`, orderID))
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		uid = order.UID
		if payment != nil && (order.Provider != e.Pay.Name() || payment.Channel != order.Channel ||
			!providers.ValidPaymentAmount(payment.Amount) || payment.Amount != order.Amount) {
			return fmt.Errorf("%w: 支付金额或通道与订单不符", ErrBadRequest)
		}
		if order.ProcessedAt > 0 || order.Status == "paid" {
			alreadyProcessed = true
			return nil
		}
		if order.Status != "pending" && order.Status != "review" {
			return fmt.Errorf("%w: 订单已关闭，无法入账", ErrBadRequest)
		}
		if order.Type == "promo_pass" || order.PackageID == "pkg_promo_1" {
			var used bool
			if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM orders WHERE user_id=? AND status='paid'
				AND (package_id='pkg_promo_1' OR order_type='promo_pass'))`, uid).Scan(&used); err != nil {
				return err
			}
			if used {
				return fmt.Errorf("%w: 体验卡每账号限享一次，该账号已享用", ErrBadRequest)
			}
		}
		u, err := e.loadUserTx(tx, uid)
		if err != nil {
			return err
		}
		res, err := tx.Exec(`UPDATE orders SET status='paid', callback_raw=?, paid_at=?, processed_at=? WHERE id=? AND status IN ('pending','review') AND processed_at=0`,
			rawCallback, now, now, orderID)
		if err != nil {
			return err
		}
		aff, _ := res.RowsAffected()
		if aff == 0 {
			alreadyProcessed = true
			return nil
		}

		oType, pkgName, tierID := order.Type, order.PackageName, order.TierID
		pts, validDays, evalCredits := order.Points, order.ValidDays, order.EvalCredits
		if pkgName == "" {
			pkgName = oType
		}

		// Use the same unlock operation for a late payment as for a direct purchase.
		// If the date is no longer available the purchased balance remains intact.
		unlockPurchasedDay := func() error {
			if order.UnlockDate == "" {
				return nil
			}
			var cost int
			if err := tx.QueryRow("SELECT unlock_cost FROM orders WHERE id=?", order.ID).Scan(&cost); err != nil {
				return err
			}
			err := e.unlockDateTx(tx, uid, order.UnlockDate, cost, now)
			if errors.Is(err, ErrBadRequest) || errors.Is(err, ErrForbidden) || errors.Is(err, ErrQuoteChanged) {
				return nil
			}
			return err
		}
		isPointsPass := oType == "pass" || oType == "promo_pass" || (validDays == 0 && pts > 0)
		if pts <= 0 && (isPointsPass || (order.PackageID == "" && oType == "day")) {
			pts = sysCfg.DayCost
		}
		if pts > math.MaxInt-u.Points {
			return fmt.Errorf("%w: 积分超出可用范围", ErrBadRequest)
		}
		// Evaluation packs may include bonus points, but never replace a membership.
		if oType == "eval_pack" || oType == "eval_single" {
			if evalCredits <= 0 {
				evalCredits = 1
			}
			u.EvalCredits += evalCredits
			u.RechargeCount++
			if _, err := tx.Exec(`UPDATE orders SET seq=?, eval_credits=? WHERE id=?`, u.RechargeCount, evalCredits, orderID); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,?,?,?)`,
				uid, fmt.Sprintf("购买「%s」（+%d 次 AI 方案评估额度）", pkgName, evalCredits), pts, now); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE users SET points=points+?, eval_credits=?, recharge_count=?, updated_at=? WHERE id=?`,
				pts, u.EvalCredits, u.RechargeCount, now, uid); err != nil {
				return err
			}
			return nil
		}

		// Keep the base tier separate from the pass, even on the first purchase.
		if isPointsPass {
			if u.RechargeCount == 0 && u.SubUntil == "" && u.Level == 0 {
				w := u.Wallet
				if _, err := tx.Exec(`INSERT INTO snapshots(user_id, epoch, label, initial_balance, net_balance, ret, dd, bets_count, hits_count, created_at)
					VALUES(?,?,?,?,?,?,?,?,?,?)`, uid, u.Epoch, "首次购卡前 · 已结算试用记录", u.Initial, w.Net, w.Ret, w.DD, w.Done, w.Hits, now); err != nil {
					return err
				}
			}
			u.RechargeCount++
			u.Points += pts
			u.EvalCredits += evalCredits
			if strings.TrimSpace(tierID) == "" {
				tierID = "tier_vip"
			}
			if !u.DataSubscription && u.SubUntil != "" {
				u.SubUntil = ""
			}
			if u.BaseTierID == resolveUserTierTx(tx, "").ID {
				u.Level = 0
			}
			if _, err := tx.Exec(`UPDATE orders SET seq=?, points=?, tier_id=?, eval_credits=? WHERE id=?`, u.RechargeCount, pts, tierID, evalCredits, orderID); err != nil {
				return err
			}
			logLabel := fmt.Sprintf("购买「%s」（+%d积分，永不过期）", pkgName, pts)
			if evalCredits > 0 {
				logLabel = fmt.Sprintf("购买「%s」（+%d积分 / +%d次评估，永不过期）", pkgName, pts, evalCredits)
			}
			if _, err := tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,?,?,?)`, uid, logLabel, pts, now); err != nil {
				return err
			}
			u.Inbox = slices.DeleteFunc(u.Inbox, func(item InboxMsg) bool { return item.Key == "trialLossGrant" })
			u.Inbox = append(u.Inbox, InboxMsg{
				Key:   "packageWelcome",
				Title: "尊享次卡已到账",
				Body:  fmt.Sprintf("「%s」已到账 %d 积分，长期有效。每个竞彩日首次开启扣 %d 积分，同日重复查看免费。", pkgName, pts, sysCfg.DayCost),
			})
			ij, _ := json.Marshal(u.Inbox)
			if _, err := tx.Exec(`UPDATE users SET level=?, tier_id=?, pass_tier_id=?, sub_until=?, points=?, eval_credits=?, recharge_count=?, inbox_json=?, trial_done=1, updated_at=? WHERE id=?`,
				u.Level, u.BaseTierID, tierID, u.SubUntil, u.Points, u.EvalCredits, u.RechargeCount, string(ij), now, uid); err != nil {
				return err
			}
			return unlockPurchasedDay()
		}

		if validDays <= 0 {
			switch oType {
			case "week":
				validDays = 7
			case "month", "sub":
				validDays = 30
			case "year":
				validDays = 365
			default:
				validDays = 1
			}
		}

		loc := time.FixedZone("CST", 8*3600)
		base := time.UnixMilli(now).In(loc)
		baseDate := time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, loc)
		if u.SubUntil != "" {
			if curT, err := time.ParseInLocation("2006-01-02", u.SubUntil, loc); err == nil && curT.After(baseDate) {
				baseDate = curT
			}
		}
		until := baseDate.AddDate(0, 0, validDays).Format("2006-01-02")

		if u.RechargeCount == 0 && u.SubUntil == "" && u.Level == 0 {
			w := u.Wallet
			if _, err := tx.Exec(`INSERT INTO snapshots(user_id, epoch, label, initial_balance, net_balance, ret, dd, bets_count, hits_count, created_at)
				VALUES(?,?,?,?,?,?,?,?,?,?)`, uid, u.Epoch, "首次购卡前 · 已结算试用记录", u.Initial, w.Net, w.Ret, w.DD, w.Done, w.Hits, now); err != nil {
				return err
			}
		}
		u.RechargeCount++
		u.Points += pts
		u.EvalCredits += evalCredits
		u.SubUntil = until
		if validDays >= 28 || oType == "month" || oType == "sub" {
			u.Level = 2
		} else if u.Level < 1 {
			u.Level = 1
		}
		// Apply package's bound membership tier (or infer sensible tier if unset).
		if strings.TrimSpace(tierID) == "" {
			if u.Level >= 2 {
				tierID = "tier_vip"
			} else if validDays >= 7 {
				tierID = "tier_pro"
			} else {
				tierID = "tier_data"
			}
		}
		u.TierID = tierID

		if _, err := tx.Exec(`UPDATE orders SET seq=?, points=?, tier_id=?, eval_credits=? WHERE id=?`, u.RechargeCount, pts, tierID, evalCredits, orderID); err != nil {
			return err
		}
		logLabel := fmt.Sprintf("购买「%s」（+%d天）", pkgName, validDays)
		if evalCredits > 0 {
			logLabel = fmt.Sprintf("购买「%s」（+%d天 / +%d次评估）", pkgName, validDays, evalCredits)
		}
		if _, err := tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,?,?,?)`,
			uid, logLabel, pts, now); err != nil {
			return err
		}
		u.Inbox = slices.DeleteFunc(u.Inbox, func(item InboxMsg) bool { return item.Key == "trialLossGrant" })
		welcome := buildPrompt(sysCfg, u, u.Initial, "packageWelcome", map[string]string{
			"pkgName": pkgName,
			"points":  strconv.Itoa(pts),
			"until":   until,
		}, loadCalendarDaysTx(tx, u.CurrentDate))
		if pts == 0 && tierID == "tier_data" {
			welcome.Body = fmt.Sprintf("「%s」已开通，进阶数据和 AI 专栏可查至北京时间 %s 零时。已有策略积分继续有效。", pkgName, until)
			if evalCredits > 0 {
				welcome.Body += fmt.Sprintf("另赠 %d 次自选评估。", evalCredits)
			}
		}
		u.Inbox = append(u.Inbox, welcome)
		ij, _ := json.Marshal(u.Inbox)
		if _, err := tx.Exec(`UPDATE users SET level=?, tier_id=?, points=?, eval_credits=?, recharge_count=?, sub_until=?, inbox_json=?, trial_done=1, updated_at=? WHERE id=?`,
			u.Level, u.TierID, u.Points, u.EvalCredits, u.RechargeCount, u.SubUntil, string(ij), now, uid); err != nil {
			return err
		}
		return nil
	})
	return alreadyProcessed, uid, err
}

func (e *Engine) RejectOrder(ctx context.Context, orderID string) error {
	return e.Store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE orders SET status='rejected' WHERE id=? AND status IN ('pending','review')`, orderID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("%w: 订单不存在或非待审核状态", ErrBadRequest)
		}
		return nil
	})
}

// ---------- Notifications & Admin Operations ----------

func (e *Engine) ListNotifications(ctx context.Context, uid string) ([]NotificationRecord, error) {
	rows, err := e.Store.DB.QueryContext(ctx, `SELECT n.id,tag,title,body,match_id,n.created_at,
      (r.notification_id IS NOT NULL OR (n.user_id<>'' AND n.is_read)),coalesce(l.version,0),coalesce(l.source,''),coalesce(l.plans_json,'[]')
      FROM notifications n LEFT JOIN notification_links l ON l.notification_id=n.id
      LEFT JOIN notification_reads r ON r.notification_id=n.id AND r.user_id=?1
      WHERE `+visibleNotices+` ORDER BY n.id DESC`, uid, e.demoFixturesEnabled(), firstLiveMatchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NotificationRecord
	for rows.Next() {
		var n NotificationRecord
		var plans string
		if err := rows.Scan(&n.ID, &n.Tag, &n.Title, &n.Body, &n.MatchID, &n.At, &n.Read, &n.Version, &n.Source, &plans); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(plans), &n.PlanIDs); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

type AdminUserRow struct {
	UserState
	CRM CRMData `json:"crm"`
}

type CRMData struct {
	Tags  []string  `json:"tags"`
	Notes []CRMNote `json:"notes"`
	Sales string    `json:"sales"`
}

func (e *Engine) AdminListUsers(ctx context.Context) ([]AdminUserRow, error) {
	rows, err := e.Store.DB.QueryContext(ctx, `SELECT id, crm_tags_json, crm_notes_json, crm_sales FROM users WHERE role='user' AND (is_demo=0 OR ?) ORDER BY created_at DESC`, e.Cfg.AllowDemoUsers)
	if err != nil {
		return nil, err
	}
	type meta struct {
		id    string
		tagsJ string
		noteJ string
		sales string
	}
	var ms []meta
	for rows.Next() {
		var m meta
		if err := rows.Scan(&m.id, &m.tagsJ, &m.noteJ, &m.sales); err == nil {
			ms = append(ms, m)
		}
	}
	rows.Close()
	out := make([]AdminUserRow, 0, len(ms))
	for _, m := range ms {
		u, err := e.GetUserState(ctx, m.id)
		if err != nil {
			continue
		}
		var crm CRMData
		if !u.Profile.Sensitive {
			crm.Sales = m.sales
		}
		_ = json.Unmarshal([]byte(m.tagsJ), &crm.Tags)
		_ = json.Unmarshal([]byte(m.noteJ), &crm.Notes)
		if crm.Tags == nil {
			crm.Tags = []string{}
		}
		if crm.Notes == nil {
			crm.Notes = []CRMNote{}
		}
		out = append(out, AdminUserRow{UserState: *u, CRM: crm})
	}
	return out, nil
}

const orderSelect = `SELECT id, user_id, user_name, order_type, package_id, package_name, valid_days, tier_id, eval_credits, provider, channel, amount, points, seq, status, created_at, paid_at, processed_at, unlock_date FROM orders `

func (o *OrderRecord) scan(row interface{ Scan(...any) error }) error {
	o.Live = true
	return row.Scan(&o.ID, &o.UID, &o.Name, &o.Type, &o.PackageID, &o.PackageName, &o.ValidDays, &o.TierID, &o.EvalCredits,
		&o.Provider, &o.Channel, &o.Amount, &o.Points, &o.Seq, &o.Status, &o.At, &o.PaidAt, &o.ProcessedAt, &o.UnlockDate)
}

func (e *Engine) AdminListOrders(ctx context.Context) ([]OrderRecord, error) {
	return e.listOrders(ctx, `? OR EXISTS (SELECT 1 FROM users WHERE users.id=orders.user_id AND users.is_demo=0)`, e.Cfg.AllowDemoUsers)
}

func (e *Engine) listOrders(ctx context.Context, where string, arg any) ([]OrderRecord, error) {
	rows, err := e.Store.DB.QueryContext(ctx, orderSelect+"WHERE "+where+" ORDER BY created_at DESC, rowid DESC", arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OrderRecord{}
	for rows.Next() {
		var o OrderRecord
		if err := o.scan(rows); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (e *Engine) AdminGrantPoints(ctx context.Context, uid string, delta int, note string) (*UserState, error) {
	if delta == 0 {
		return nil, fmt.Errorf("%w: 调整积分不能为 0", ErrBadRequest)
	}
	if strings.TrimSpace(note) == "" {
		note = "人工调整"
	}
	now := time.Now().UnixMilli()
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		var pts int
		if err := tx.QueryRow(`SELECT points FROM users WHERE id=? AND role='user'`, uid).Scan(&pts); err != nil {
			return ErrNotFound
		}
		if delta < -pts || delta > math.MaxInt-pts {
			return fmt.Errorf("%w: 积分变动超出可用范围，当前积分 %d", ErrBadRequest, pts)
		}
		next := pts + delta
		if _, err := tx.Exec(`UPDATE users SET points=?, updated_at=? WHERE id=?`, next, now, uid); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,?,?,?)`, uid, note, delta, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return e.GetUserState(ctx, uid)
}

func (e *Engine) AdminUpdateCRM(ctx context.Context, uid, sales string, addNote *CRMNote) error {
	now := time.Now().UnixMilli()
	return e.Store.Tx(ctx, func(tx *sql.Tx) error {
		var notesJ string
		var curSales, profile string
		if err := tx.QueryRow(`SELECT crm_sales, crm_notes_json, profile_json FROM users WHERE id=? AND role='user'`, uid).Scan(&curSales, &notesJ, &profile); err != nil {
			return ErrNotFound
		}
		var p quant.Profile
		if err := json.Unmarshal([]byte(profile), &p); err != nil {
			return err
		}
		if (p.Sensitive || p.Family >= 2) && ((sales != "__keep__" && sales != "") || addNote != nil) {
			return fmt.Errorf("%w: 守护模式账户不能分配销售或添加营销跟进", ErrBadRequest)
		}
		if sales != "__keep__" {
			curSales = sales
		}
		var notes []CRMNote
		_ = json.Unmarshal([]byte(notesJ), &notes)
		if addNote != nil && strings.TrimSpace(addNote.Text) != "" {
			if addNote.At == 0 {
				addNote.At = now
			}
			notes = append(notes, *addNote)
		}
		nj, _ := json.Marshal(notes)
		_, err := tx.Exec(`UPDATE users SET crm_sales=?, crm_notes_json=?, updated_at=? WHERE id=?`, curSales, string(nj), now, uid)
		return err
	})
}

// CalibrateMatchResult is the explicit correction path, including a known 0:0 half.
func (e *Engine) CalibrateMatchResult(ctx context.Context, matchID int, ft, ht [2]int) error {
	_, err := e.applyMatchResult(ctx, matchID, ft, &ht, false, nil)
	return err
}

func (e *Engine) applyMatchResult(ctx context.Context, matchID int, ft [2]int, ht *[2]int, automatic bool, expected *MatchRecord) (bool, error) {
	for i := range ft {
		if ft[i] < 0 || ft[i] > 99 {
			return false, fmt.Errorf("%w: 全场比分无效", ErrBadRequest)
		}
		if ht != nil && (ht[i] < 0 || ht[i] > ft[i]) {
			if !automatic {
				return false, fmt.Errorf("%w: 半场进球应介于零和全场进球之间", ErrBadRequest)
			}
			ht = nil
		}
	}
	return e.recordMatchDecision(ctx, matchID, func(tx *sql.Tx, now int64) (bool, error) {
		// Compare the fetched fixture with the current schedule while the settlement transaction owns the write.
		if m := expected; m != nil {
			var current bool
			err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM matches
      WHERE id=? AND ko=? AND match_date=? AND league=? AND home=? AND away=?
      AND COALESCE(json_extract(meta_json,'$.liveStatus'),'') NOT IN ('延期','已取消'))`, matchID, m.KO, m.MatchDate, m.League, m.Home, m.Away).Scan(&current)
			if err != nil || !current {
				return false, err
			}
		}
		return archiveMatchResult(tx, matchID, ft, ht, automatic, now)
	})
}

func (e *Engine) recordMatchDecision(ctx context.Context, matchID int, write func(*sql.Tx, int64) (bool, error)) (bool, error) {
	cfg, err := e.GetSystemConfig(ctx)
	if err != nil {
		return false, err
	}
	var written bool
	err = e.Store.Tx(ctx, func(tx *sql.Tx) error {
		now := time.Now().UnixMilli()
		written, err = write(tx, now)
		if err != nil || !written {
			return err
		}
		if err := recordColumnReview(tx, matchID); err != nil {
			return err
		}
		if err := scoreTrial(tx, matchID, now); err != nil {
			return err
		}
		byID, err := e.ledgerMatchesTx(tx)
		if err != nil {
			return err
		}
		if _, ok := byID[matchID]; !ok {
			return ErrNotFound
		}
		allDays := loadCalendarDaysTx(tx)

		// Find all users who hold non-deleted, non-cancelled bets referencing matchID.
		affectedUsers := make(map[string]bool)
		rows, err := tx.Query(`SELECT user_id, legs_json FROM bets WHERE deleted=0 AND status != 'cancelled'`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var uid, legsJ string
			if err := rows.Scan(&uid, &legsJ); err != nil {
				return err
			}
			var legs []quant.Leg
			if err := json.Unmarshal([]byte(legsJ), &legs); err != nil {
				return err
			}
			for _, l := range legs {
				if l.M == matchID {
					affectedUsers[uid] = true
					break
				}
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}

		for uid := range affectedUsers {
			u, err := e.loadUserTx(tx, uid)
			if err != nil {
				return err
			}
			changed := false
			if byID[matchID].Voided {
				u.Settled = slices.DeleteFunc(u.Settled, func(id int) bool { return id == matchID })
				changed = true
			} else if !containsInt(u.Settled, matchID) {
				u.Settled = append(u.Settled, matchID)
				changed = true
			}
			for i := range u.Bets {
				b := &u.Bets[i]
				if b.Status == "cancelled" {
					continue
				}
				usesMatch := false
				allConfirmed := true
				for _, l := range b.Legs {
					if l.M == matchID {
						usesMatch = true
					}
					if m, ok := byID[l.M]; !ok || !legReady(l, m) {
						allConfirmed = false
					}
				}
				if !usesMatch {
					continue
				}
				if byID[matchID].Voided {
					if err := applyVoidToBet(tx, uid, b, byID, matchID, allConfirmed, now); err != nil {
						return err
					}
					continue
				}
				if !allConfirmed {
					continue
				}
				newPay, newStatus := computeBetPayout(*b, byID)
				if b.Status == "pending" {
					b.Status = newStatus
					b.Payout = newPay
					b.SettledAt = now + int64(i)
					if _, err := tx.Exec(`UPDATE bets SET status=?, payout=?, settled_at=? WHERE id=?`, newStatus, newPay, b.SettledAt, b.ID); err != nil {
						return err
					}
					changed = true
				} else if math.Abs(newPay-b.Payout) > 0.001 || newStatus != b.Status {
					oldPay := b.Payout
					b.Status = newStatus
					b.Payout = newPay
					if _, err := tx.Exec(`UPDATE bets SET status=?, payout=? WHERE id=?`, newStatus, newPay, b.ID); err != nil {
						return err
					}
					lbl := fmt.Sprintf("赛果校准重算（%s 回款 ¥%.2f → ¥%.2f）", byID[matchID].No, oldPay, newPay)
					if _, err := tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,?,0,?)`, uid, lbl, now); err != nil {
						return err
					}
					changed = true
				}
			}
			if changed {
				if err := finishSettlement(tx, u, cfg, allDays, -1, now); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return written && err == nil, err
}

func (e *Engine) ListUserOrders(ctx context.Context, uid string) ([]OrderRecord, error) {
	return e.listOrders(ctx, "user_id=?", uid)
}

// A reported transfer awaits confirmation. Never issue a second checkout
// for a transfer under review or an order already credited.
func (e *Engine) ResumeOrder(ctx context.Context, uid, id string, reportPayment bool) (OrderRecord, *providers.CheckoutInfo, error) {
	var o OrderRecord
	err := e.Store.Tx(ctx, func(tx *sql.Tx) error {
		if reportPayment {
			if _, err := tx.Exec(`UPDATE orders SET status='review' WHERE id=? AND user_id=? AND status='pending'`, id, uid); err != nil {
				return err
			}
		}
		return o.scan(tx.QueryRow(orderSelect+`WHERE id=? AND user_id=?`, id, uid))
	})
	if errors.Is(err, sql.ErrNoRows) {
		return o, nil, ErrNotFound
	}
	if err != nil || o.Status != "pending" {
		return o, nil, err
	}
	if o.Provider != e.Pay.Name() {
		return o, nil, fmt.Errorf("%w: 原支付通道已变更，请联系客服核实订单", ErrBadRequest)
	}
	if err := providers.ValidateCheckout(e.Cfg, o.Channel); err != nil {
		return o, nil, fmt.Errorf("%w: %v", ErrBadRequest, err)
	}
	cfg, err := e.GetSystemConfig(ctx)
	if err != nil {
		return o, nil, err
	}
	ck := e.Pay.CreateCheckout(o.ID, o.Channel, cfg.SiteName+" · "+o.PackageName, o.Amount)
	return o, &ck, nil
}

// ---------- helpers ----------

func (e *Engine) dayLabel(d int) string {
	days := e.DynamicDays()
	if d >= 0 && d < len(days) {
		return days[d].Label
	}
	return "当日"
}

func (e *Engine) dayDate(d int) string {
	days := e.DynamicDays()
	if d >= 0 && d < len(days) {
		return days[d].Date
	}
	return time.Now().Format("2006-01-02")
}

func daysInMonth(dateISO string) int {
	t, err := time.Parse("2006-01-02", dateISO)
	if err != nil {
		t = time.Now()
	}
	return time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func buildPrompt(c db.SystemConfig, u *UserState, initial float64, key string, extra map[string]string, days []db.DayInfo) InboxMsg {
	pair := c.Copy[key]
	defaultPair := db.DefaultSystemConfig().Copy[key]
	if pair[0] == "" || pair == defaultPair {
		pair = defaultPair
		switch key {
		case "trialWin", "trialEnd":
			pair = [2]string{"试用期已完成", "虚拟账户收益率 {ret}，最大回撤 {dd}。可在账本核对各笔模拟记录和结算结果。"}
		case "recoveryWin":
			pair = [2]string{"虚拟账户复盘", "当前净收益 {net}，收益率 {ret}，最大回撤 {dd}。可在账本核对本轮收支。"}
		}
	}
	dateStr := strings.TrimSpace(u.CurrentDate)
	if dateStr == "" {
		dateStr = time.Now().Format("2006-01-02")
		if u.Day >= 0 && u.Day < len(days) {
			dateStr = days[u.Day].Date
		}
	}
	dim := daysInMonth(dateStr)
	signPct := func(v float64) string {
		s := fmt.Sprintf("%.1f%%", v*100)
		if v > 0 {
			return "+" + s
		}
		return s
	}
	yuan := func(v float64) string { return fmt.Sprintf("¥%.2f", v) }
	vars := map[string]string{
		"name":      u.Name,
		"ret":       signPct(u.Wallet.Ret),
		"dd":        fmt.Sprintf("%.1f%%", u.Wallet.DD*100),
		"net":       yuan(u.Wallet.Net),
		"low":       yuan(u.Low),
		"initial":   yuan(initial),
		"dayCost":   strconv.Itoa(c.DayCost),
		"subFee":    strconv.Itoa(c.SubFee),
		"subPoints": strconv.Itoa(dim * c.DayCost),
		"perDay":    fmt.Sprintf("%.1f", float64(c.SubFee)/float64(dim)),
		"ai":        c.AIName,
		"count":     strconv.Itoa(u.RechargeCount),
	}
	for k, v := range extra {
		vars[k] = v
	}
	fill := func(s string) string {
		for k, v := range vars {
			s = strings.ReplaceAll(s, "{"+k+"}", v)
		}
		return s
	}
	return InboxMsg{Key: key, Title: fill(pair[0]), Body: fill(pair[1]), At: time.Now().UnixMilli()}
}
