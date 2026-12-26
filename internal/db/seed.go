package db

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"pitchlab/internal/config"
	"pitchlab/internal/quant"
)

//go:embed seed_matches.json
var seedMatchesRaw []byte

type DayInfo struct {
	Date  string `json:"date"`
	Label string `json:"label"`
	WD    string `json:"wd"`
}

type SeedBundle struct {
	Days    []DayInfo   `json:"days"`
	Matches []SeedMatch `json:"matches"`
}

type SeedMatch struct {
	ID            int              `json:"id"`
	Day           int              `json:"day"`
	Seq           int              `json:"seq"`
	No            string           `json:"no"`
	KO            string           `json:"ko"`
	Home          string           `json:"home"`
	Away          string           `json:"away"`
	League        string           `json:"league"`
	Stage         string           `json:"stage"`
	FT            [2]int           `json:"ft"`
	HT            [2]int           `json:"ht"`
	Hcap          int              `json:"hcap"`
	Odds          quant.OddsSet    `json:"odds"`
	Path          []float64        `json:"path"`
	Lambda        [2]float64       `json:"lambda"`
	Elo           [3]float64       `json:"elo"`
	Shin          [3]float64       `json:"shin"`
	ShinRQ        [3]float64       `json:"shinRq"`
	RawSPF        [3]float64       `json:"rawSpf"`
	RelEdge       [3]float64       `json:"relEdge"`
	Model         quant.ModelProbs `json:"model"`
	Radar         json.RawMessage  `json:"radar"`
	Note          json.RawMessage  `json:"note"`
	H2H           json.RawMessage  `json:"h2h"`
	Gossip        json.RawMessage  `json:"gossip"`
	SPTimelineSPF []SeedSPStage    `json:"spTimelineSpf"`
	SPTimelineRQ  []SeedSPStage    `json:"spTimelineRq"`
}

type SeedSPStage struct {
	Stage string     `json:"stage"`
	SP    [3]float64 `json:"sp"`
}

// KnownTeamNames maps seeded club codes to their canonical Chinese names.
var KnownTeamNames = map[string]string{
	"TOT": "热刺", "ARS": "阿森纳", "BRE": "布伦特福德", "MCI": "曼城",
	"RMA": "皇家马德里", "ATH": "毕尔巴鄂", "JUV": "尤文图斯", "UDI": "乌迪内斯",
	"ACM": "AC米兰", "PAR": "帕尔马", "VEN": "威尼斯", "SAS": "萨索洛",
	"FIO": "佛罗伦萨", "CAG": "卡利亚里", "ROD": "罗德兹", "REI": "兰斯",
	"SEV": "塞维利亚", "MAL": "马拉加", "ALV": "阿尔维卡", "MOR": "摩雷伦斯",
	"VIL": "比利亚雷亚尔", "SAB": "萨巴赫", "VIK": "维京", "FEY": "费耶诺德",
	"BAR": "巴塞罗那", "AVL": "阿斯顿维拉", "PSG": "巴黎圣日耳曼", "BAY": "拜仁慕尼黑",
	"SLA": "布拉格斯拉维亚", "MUN": "曼联", "RBL": "RB莱比锡", "BET": "皇家贝蒂斯",
	"COM": "科莫", "BVB": "多特蒙德", "INT": "国际米兰", "LIV": "利物浦",
	"POR": "波尔图", "PSV": "PSV埃因霍温", "ATM": "马德里竞技",
}

// KnownTeamElo maps seeded club codes to their baseline Elo ratings.
var KnownTeamElo = map[string]float64{
	"TOT": 1795, "ARS": 1925, "BRE": 1710, "MCI": 1975,
	"RMA": 1985, "ATH": 1790, "JUV": 1845, "UDI": 1625,
	"ACM": 1835, "PAR": 1595, "VEN": 1555, "SAS": 1605,
	"FIO": 1735, "CAG": 1645, "ROD": 1485, "REI": 1615,
	"SEV": 1775, "MAL": 1520, "ALV": 1565, "MOR": 1550,
	"VIL": 1785, "SAB": 1510, "VIK": 1560, "FEY": 1770,
	"BAR": 1965, "AVL": 1825, "PSG": 1945, "BAY": 1930,
	"SLA": 1655, "MUN": 1815, "RBL": 1800, "BET": 1790,
	"COM": 1765, "BVB": 1850, "INT": 1895, "LIV": 1935,
	"POR": 1760, "PSV": 1785, "ATM": 1875,
}

func TeamCNName(code string) string {
	if n, ok := KnownTeamNames[code]; ok {
		return n
	}
	return code
}

type TierPermissions struct {
	CanViewAiAnalysis   bool `json:"canViewAiAnalysis"`
	CanViewGossip       bool `json:"canViewGossip"`
	CanViewBias         bool `json:"canViewBias"`
	CanUseAutoRecommend bool `json:"canUseAutoRecommend"`
	CanUsePlanEvaluate  bool `json:"canUsePlanEvaluate"`
	CanUseLiveIntel     bool `json:"canUseLiveIntel"`
}

type MembershipTier struct {
	ID             string          `json:"id"`
	Name           string          `json:"name"`
	BadgeColor     string          `json:"badgeColor"`
	Description    string          `json:"description"`
	DailyEvalQuota int             `json:"dailyEvalQuota"`
	Permissions    TierPermissions `json:"permissions"`
	IsDefault      bool            `json:"isDefault"`
	SortOrder      int             `json:"sortOrder"`
	CreatedAt      int64           `json:"createdAt,omitempty"`
	UpdatedAt      int64           `json:"updatedAt,omitempty"`
}

func DefaultMembershipTiers() []MembershipTier {
	return []MembershipTier{
		{
			ID:             "tier_trial",
			Name:           "免费试用",
			BadgeColor:     "#64748b",
			Description:    "保留每日基础评估，注册赠分可开启完整竞彩日，含临场更新与赛后复盘。",
			DailyEvalQuota: 1,
			Permissions: TierPermissions{
				CanViewAiAnalysis:   true,
				CanViewGossip:       false,
				CanViewBias:         false,
				CanUseAutoRecommend: true,
				CanUsePlanEvaluate:  true,
				CanUseLiveIntel:     false,
			},
			IsDefault: true,
			SortOrder: 10,
		},
		{
			ID:             "tier_data",
			Name:           "数据会员",
			BadgeColor:     "#38bdf8",
			Description:    "订阅期内畅看进阶数据与 AI 专栏，保留每日基础评估，已有积分可开启策略。",
			DailyEvalQuota: 1,
			Permissions: TierPermissions{
				CanViewAiAnalysis:   false,
				CanViewGossip:       true,
				CanViewBias:         true,
				CanUseAutoRecommend: false,
				CanUsePlanEvaluate:  true,
				CanUseLiveIntel:     true,
			},
			SortOrder: 20,
		},
		{
			ID:             "tier_pro",
			Name:           "尊享进阶",
			BadgeColor:     "#20d39a",
			Description:    "兼容旧版高阶会员等级，全量解锁三档优先策略、受注冷热盈亏与 AI 深度解读。",
			DailyEvalQuota: 5,
			Permissions: TierPermissions{
				CanViewAiAnalysis:   true,
				CanViewGossip:       true,
				CanViewBias:         true,
				CanUseAutoRecommend: true,
				CanUsePlanEvaluate:  true,
				CanUseLiveIntel:     true,
			},
			SortOrder: 30,
		},
		{
			ID:             "tier_vip",
			Name:           "尊享会员",
			BadgeColor:     "#f59e0b",
			Description:    "次卡按开启的竞彩日提供策略、临场更新和复盘。服务日享当日评估额度，赠送次数长期有效。",
			DailyEvalQuota: 5,
			Permissions: TierPermissions{
				CanViewAiAnalysis:   true,
				CanViewGossip:       true,
				CanViewBias:         true,
				CanUseAutoRecommend: true,
				CanUsePlanEvaluate:  true,
				CanUseLiveIntel:     true,
			},
			SortOrder: 40,
		},
	}
}

type IntelSource struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	SourceType string `json:"sourceType"` // website | x_handle | rss
	Value      string `json:"value"`
	Note       string `json:"note"`
	Enabled    bool   `json:"enabled"`
	SortOrder  int    `json:"sortOrder"`
	CreatedAt  int64  `json:"createdAt,omitempty"`
	UpdatedAt  int64  `json:"updatedAt,omitempty"`
}

func DefaultIntelSources() []IntelSource {
	return []IntelSource{
		// 外媒网站预设：栏目页不是可核验的具体文章，默认关闭。
		{ID: "src_bbc", Name: "BBC Sport Football", SourceType: "website", Value: "bbc.com/sport/football", Note: "栏目参考页；自动情报请改用已获授权的具体文章或 RSS", Enabled: false, SortOrder: 10},
		{ID: "src_sky", Name: "Sky Sports Football", SourceType: "website", Value: "skysports.com/football", Note: "栏目参考页；不是可直接抓取的赛前文章", Enabled: false, SortOrder: 20},
		{ID: "src_transfermarkt", Name: "Transfermarkt", SourceType: "website", Value: "transfermarkt.com", Note: "仅作身价/转会参考；启用前确认使用授权", Enabled: false, SortOrder: 30},
		// 海外一线推特(X)账号（x_handle，Grok 模式原生生效）
		{ID: "src_fabrizio", Name: "Fabrizio Romano", SourceType: "x_handle", Value: "@FabrizioRomano", Note: "欧洲足坛一线阵容与转会动态", Enabled: true, SortOrder: 110},
		{ID: "src_ornstein", Name: "David Ornstein", SourceType: "x_handle", Value: "@David_Ornstein", Note: "英超与欧陆豪门权威记者", Enabled: true, SortOrder: 120},
		{ID: "src_dimarzio", Name: "Gianluca Di Marzio", SourceType: "x_handle", Value: "@DiMarzio", Note: "意甲与欧陆赛前一线爆料", Enabled: true, SortOrder: 130},
		{ID: "src_optajoe", Name: "OptaJoe", SourceType: "x_handle", Value: "@OptaJoe", Note: "权威赛前交锋与数据统计", Enabled: true, SortOrder: 140},
		// 国内公开体育媒体（website）
		{ID: "src_zhibo8", Name: "直播吧足球滚动", SourceType: "website", Value: "https://news.zhibo8.com/zuqiu/more.htm", Note: "实测腾讯云秒连（0.64s），含真实发布日期与中文足球资讯原文链接", Enabled: true, SortOrder: 210},
		{ID: "src_dongqiudi", Name: "懂球帝竞彩页", SourceType: "website", Value: "https://m.dongqiudi.com/wenda/jingcai", Note: "中文竞彩编号与动态参考页（默认关闭，需要时一键启用）", Enabled: false, SortOrder: 220},
		// 实测腾讯云可用的专精足球 RSS（rss）
		{ID: "src_rss_90min", Name: "90min Football RSS", SourceType: "rss", Value: "https://www.90min.com/posts.rss", Note: "实测腾讯云秒连（0.23s·90篇），覆盖五大联赛与欧战赛前新闻", Enabled: true, SortOrder: 310},
		{ID: "src_rss_italia", Name: "Football Italia RSS", SourceType: "rss", Value: "https://football-italia.net/feed/", Note: "实测腾讯云可用（20篇），意甲赛前伤停与阵容快讯", Enabled: true, SortOrder: 320},
		{ID: "src_rss_espana", Name: "Football España RSS", SourceType: "rss", Value: "https://www.football-espana.net/feed", Note: "实测腾讯云秒连（0.33s·10篇），西甲停赛与伤停新闻（按需一键启用）", Enabled: false, SortOrder: 330},
		{ID: "src_rss_gffn", Name: "Get French Football News RSS", SourceType: "rss", Value: "https://www.getfootballnewsfrance.com/feed/", Note: "实测腾讯云可用（10篇），法甲与法国杯动态（按需一键启用）", Enabled: false, SortOrder: 340},
		{ID: "src_rss_bbc", Name: "BBC Football RSS", SourceType: "rss", Value: "https://feeds.bbci.co.uk/sport/football/rss.xml", Note: "实测可用但 BBC 限制商用转载，确认授权后一键启用", Enabled: false, SortOrder: 350},
		{ID: "src_rss_espn", Name: "ESPN Soccer RSS", SourceType: "rss", Value: "https://www.espn.com/espn/rss/soccer/news", Note: "海外节点可用、部分云机房可能 403，按需启用", Enabled: false, SortOrder: 360},
	}
}

type Package struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	CycleType     string   `json:"cycleType"` // promo_pass | pass | day | week | month | year | eval_pack | custom
	Price         float64  `json:"price"`
	OriginalPrice float64  `json:"originalPrice"`
	ValidDays     int      `json:"validDays"`
	Points        int      `json:"points"`
	TierID        string   `json:"tierId"`
	EvalCredits   int      `json:"evalCredits"`
	Badge         string   `json:"badge"`
	Features      []string `json:"features"`
	Enabled       bool     `json:"enabled"`
	SortOrder     int      `json:"sortOrder"`
	CreatedAt     int64    `json:"createdAt,omitempty"`
	UpdatedAt     int64    `json:"updatedAt,omitempty"`
}

func DefaultPackages() []Package {
	return []Package{
		{
			ID:            "pkg_promo_1",
			OriginalPrice: 58,
			Name:          "1 元体验卡",
			CycleType:     "promo_pass",
			Price:         1,
			ValidDays:     0,
			Points:        50,
			TierID:        "tier_vip",
			EvalCredits:   2,
			Badge:         "每账号限享一次",
			Features: []string{
				"任选 5 个竞彩日，赠 2 次 AI 评估，长期有效",
				"用完后，本卡优先策略累计模拟净收益为负时补赠 50 积分一次，持平不补",
				"按支付顺序使用次卡，取消的清单不计，延期等待赛果确认",
			},
			Enabled:   true,
			SortOrder: 5,
		},
		{
			ID:            "pkg_data_month",
			OriginalPrice: 68,
			Name:          "数据会员 · 月卡",
			CycleType:     "month",
			Price:         38,
			ValidDays:     30,
			Points:        0,
			TierID:        "tier_data",
			EvalCredits:   0,
			Badge:         "数据畅看",
			Features: []string{
				"30 天进阶数据、AI 专栏和盘口变化",
				"保留每日基础评估和已有积分，优先策略按竞彩日另开",
			},
			Enabled:   true,
			SortOrder: 15,
		},
		{
			ID:            "pkg_data_year",
			OriginalPrice: 456,
			Name:          "数据会员 · 年卡",
			CycleType:     "year",
			Price:         268,
			ValidDays:     365,
			Points:        0,
			TierID:        "tier_data",
			EvalCredits:   5,
			Badge:         "全年数据",
			Features: []string{
				"365 天进阶数据与 AI 专栏，赠 5 次长期有效的 AI 评估",
				"保留每日基础评估和已有积分，优先策略按竞彩日另开",
			},
			Enabled:   true,
			SortOrder: 20,
		},
		{
			ID:            "pkg_day",
			OriginalPrice: 28,
			Name:          "策略 · 任选 1 个竞彩日",
			CycleType:     "pass",
			Price:         15,
			ValidDays:     0,
			Points:        10,
			TierID:        "tier_vip",
			EvalCredits:   1,
			Badge:         "单日策略",
			Features: []string{
				"任选 1 个竞彩日，赠 1 次 AI 评估，长期有效",
				"本卡优先策略累计模拟净收益持平或亏损时补赠 10 积分一次",
				"按支付顺序使用次卡，取消的清单不计，延期等待赛果确认",
			},
			Enabled:   true,
			SortOrder: 30,
		},
		{
			ID:            "pkg_week",
			OriginalPrice: 118,
			Name:          "策略 · 任选 7 个竞彩日",
			CycleType:     "pass",
			Price:         78,
			ValidDays:     0,
			Points:        70,
			TierID:        "tier_vip",
			EvalCredits:   5,
			Badge:         "7 日策略",
			Features: []string{
				"任选 7 个竞彩日，赠 5 次 AI 评估，长期有效",
				"用完后，本卡优先策略累计模拟净收益为负时补赠 30 积分一次，持平不补",
				"按支付顺序使用次卡，取消的清单不计，延期等待赛果确认",
			},
			Enabled:   true,
			SortOrder: 40,
		},
		{
			ID:            "pkg_month",
			OriginalPrice: 450,
			Name:          "策略 · 任选 30 个竞彩日",
			CycleType:     "pass",
			Price:         258,
			ValidDays:     0,
			Points:        300,
			TierID:        "tier_vip",
			EvalCredits:   20,
			Badge:         "30 日策略",
			Features: []string{
				"任选 30 个竞彩日，赠 20 次 AI 评估，长期有效",
				"用完后，本卡优先策略累计模拟净收益为负时补赠 50 积分一次，持平不补",
				"按支付顺序使用次卡，取消的清单不计，延期等待赛果确认",
			},
			Enabled:   true,
			SortOrder: 50,
		},
		{
			ID:            "pkg_eval_5",
			OriginalPrice: 29.5,
			Name:          "AI 方案评估 5 次包",
			CycleType:     "eval_pack",
			Price:         19.9,
			ValidDays:     0,
			Points:        0,
			TierID:        "",
			EvalCredits:   5,
			Badge:         "按次加购",
			Features: []string{
				"5 次自选方案深度解读，长期有效，每次 3.98 元",
				"完成 AI 解读后扣次，规则诊断和回看免费",
			},
			Enabled:   true,
			SortOrder: 60,
		},
	}
}

type SystemConfig struct {
	// Brand & global copy
	SiteName         string `json:"siteName"`
	SiteEnName       string `json:"siteEnName"`
	SiteSubtitle     string `json:"siteSubtitle"`
	SiteTagline      string `json:"siteTagline"`
	FooterDisclaimer string `json:"footerDisclaimer"`
	AIName           string `json:"aiName"`

	// Lightweight WeChat customer service config
	CSWechat string `json:"csWechat"`
	CSHours  string `json:"csHours"`
	CSQr     string `json:"csQr"`

	// Trial & grant parameters
	TrialDays            int     `json:"trialDays"`
	DefaultVirtualBudget float64 `json:"defaultVirtualBudget"`
	DayCost              int     `json:"dayCost"`
	TrialPoints          int     `json:"trialPoints"`
	RecoveryEnabled      bool    `json:"recoveryEnabled"`
	RecoveryPoints       int     `json:"recoveryPoints"`
	RecoveryLimit        int     `json:"recoveryLimit"`
	RecoveryMaxCount     int     `json:"recoveryMaxCount"`

	// Small-bankroll & position sizing parameters
	DefaultDrawdown     int     `json:"defaultDrawdown"`
	DefaultStakePct     float64 `json:"defaultStakePct"`
	MinStakeYuan        int     `json:"minStakeYuan"`
	SmallBankrollCapPct float64 `json:"smallBankrollCapPct"`
	Tighten             int     `json:"tighten"`

	// Hot-configurable AI LLM report engine (stored in system_config, overrides startup env/yaml)
	LLMConfigured   bool   `json:"llmConfigured,omitempty"`
	LLMEnabled      bool   `json:"llmEnabled"`
	LLMProvider     string `json:"llmProvider"` // openai_compat | xai_grok
	LLMBaseURL      string `json:"llmBaseUrl"`
	LLMAPIKey       string `json:"llmApiKey,omitempty"`
	LLMAPIKeyMasked string `json:"llmApiKeyMasked,omitempty"`
	LLMHasKey       bool   `json:"llmHasKey,omitempty"`
	LLMModel        string `json:"llmModel"`
	LLMSystemPrompt string `json:"llmSystemPrompt"`
	LLMPromptMatch  string `json:"llmPromptMatch"`
	LLMPromptEval   string `json:"llmPromptEval"`
	LLMPromptIntel  string `json:"llmPromptIntel"`

	// Self-selected plan AI evaluation quota & pay-per-use price
	TrialDailyEvalQuota int     `json:"trialDailyEvalQuota"`
	SingleEvalPrice     float64 `json:"singleEvalPrice"`

	// Legacy compat
	MemberFee int `json:"memberFee"`
	SubFee    int `json:"subFee"`

	Copy map[string][2]string `json:"copy"`
}

func DefaultSystemConfig() SystemConfig {
	return SystemConfig{
		SiteName:             "稳茵量化风控沙盘",
		SiteEnName:           "WENYIN QUANT",
		SiteSubtitle:         "用量化仓位与概率优势，实现虚拟资产的曲线增长",
		SiteTagline:          "竞彩足球 AI 研判与虚拟资产量化管理",
		FooterDisclaimer:     "",
		AIName:               "稳茵 AI",
		CSWechat:             "WenYin_Quant",
		CSHours:              "每日 09:00 – 23:00（赛事日实时在线）",
		CSQr:                 "",
		TrialDays:            1,
		DefaultVirtualBudget: 10000,
		DayCost:              10,
		TrialPoints:          10,
		RecoveryEnabled:      true,
		RecoveryPoints:       50,
		RecoveryLimit:        3,
		RecoveryMaxCount:     3,
		DefaultDrawdown:      12,
		DefaultStakePct:      3.0,
		MinStakeYuan:         10,
		SmallBankrollCapPct:  20.0,
		Tighten:              10,
		LLMEnabled:           false,
		LLMProvider:          "openai_compat",
		LLMBaseURL:           "https://api.deepseek.com/v1",
		LLMAPIKey:            "",
		LLMModel:             "deepseek-chat",
		LLMSystemPrompt:      "",
		LLMPromptMatch:       "",
		LLMPromptEval:        "",
		LLMPromptIntel:       "",
		TrialDailyEvalQuota:  1,
		SingleEvalPrice:      5.9,
		MemberFee:            0,
		SubFee:               258,
		Copy: map[string][2]string{
			"trialWin":       {"试用期战报", "{name}，免费试用期已完成。虚拟账户收益率 {ret}，最大回撤 {dd}。可按需选购单日、周度或月度策略卡继续全程研判。"},
			"trialLoss":      {"账户复盘", "本轮试用虚拟账户收益率 {ret}。短期波动在概率赛事中很常见，系统已为您补充 {points} 积分，并按当前回撤收紧了建议金额。"},
			"trialLossGrant": {"试用期风控护航 · 免费补充积分", "监测到您的试用虚拟账户当前出现负增长（收益率 {ret}）。短期波动在概率赛事中属正常现象，点击下方确认后系统将自动为您发放 {points} 积分（剩余可领取次数 {remain} 次）。"},
			"trialEnd":       {"试用期已完成", "虚拟账户收益率 {ret}。欢迎按需选购适合您的策略套餐卡，持续体验全量量化研判与风控追踪。"},
			"recoveryWin":    {"逆袭战报 · 虚拟账户重回盈利", "感谢您始终信任 {ai}！您的虚拟账户已从阶段低点 {low} 稳步回升至 {net}（收益率 {ret}）。长期纪律配仓与冷静风控正在兑现复利价值，继续保持节奏！"},
			"packageWelcome": {"套餐已生效", "您购买的「{pkgName}」已成功入账！已发放 {points} 积分，权益有效期至 {until}，祝您模拟演练顺利。"},
			"subWelcome":     {"策略套餐已生效", "已发放 {points} 积分，有效期至 {until}。"},
			"breaker":        {"冷静提示", "本次投入 {amount} 元，是建议金额的 {times} 倍。连续波动后盲目放大投入，是资金曲线最常见的回撤来源，建议参考系统风控金额执行。"},
		},
	}
}

func LoadSeedBundle() (SeedBundle, error) {
	var b SeedBundle
	if err := json.Unmarshal(seedMatchesRaw, &b); err != nil {
		return b, fmt.Errorf("parse seed_matches.json: %w", err)
	}
	return b, nil
}

func (s *Store) SeedIfEmpty(ctx context.Context, cfg config.Config) error {
	// The operator owns this single managed account. Check bcrypt outside
	// SQLite write transactions, and avoid rehashing on an unchanged restart.
	if strings.TrimSpace(cfg.AdminPassword) == "" {
		return fmt.Errorf("admin_password is required")
	}
	var adminHash string
	err := s.DB.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id='admin_root' AND role='admin'").Scan(&adminHash)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(adminHash), []byte(cfg.AdminPassword)) != nil {
		hash, err := bcrypt.GenerateFromPassword([]byte(cfg.AdminPassword), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("hash admin password: %w", err)
		}
		adminHash = string(hash)
	}
	wantDemoFixtures := cfg.AllowDemoUsers || cfg.SeedDemo
	var bundle SeedBundle
	if wantDemoFixtures {
		bundle, err = LoadSeedBundle()
		if err != nil {
			return err
		}
	}
	now := time.Now().UnixMilli()

	return s.Tx(ctx, func(tx *sql.Tx) error {
		// 1. system_config
		var cfgCount int
		if err := tx.QueryRow(`SELECT COUNT(1) FROM system_config WHERE key='main'`).Scan(&cfgCount); err != nil {
			return err
		}
		if cfgCount == 0 {
			raw, _ := json.Marshal(DefaultSystemConfig())
			if _, err := tx.Exec(`INSERT INTO system_config(key, value_json, updated_at) VALUES('main', ?, ?)`, string(raw), now); err != nil {
				return err
			}
		}

		// 1a. membership_tiers (RBAC)
		var tierCount int
		if err := tx.QueryRow(`SELECT COUNT(1) FROM membership_tiers`).Scan(&tierCount); err != nil {
			return err
		}
		if tierCount == 0 {
			for _, t := range DefaultMembershipTiers() {
				pj, _ := json.Marshal(t.Permissions)
				defInt := 0
				if t.IsDefault {
					defInt = 1
				}
				if _, err := tx.Exec(`INSERT INTO membership_tiers(id, name, badge_color, description, daily_eval_quota, perms_json, is_default, sort_order, created_at, updated_at)
					VALUES(?,?,?,?,?,?,?,?,?,?)`,
					t.ID, t.Name, t.BadgeColor, t.Description, t.DailyEvalQuota, string(pj), defInt, t.SortOrder, now, now); err != nil {
					return err
				}
			}
		}

		// 1b. intel_sources (preloaded 15 defaults; one-time upgrade backfill preserves any user edits)
		var intelSeedV2 int
		if err := tx.QueryRow(`SELECT COUNT(1) FROM system_config WHERE key='intel_defaults_v2'`).Scan(&intelSeedV2); err != nil {
			return err
		}
		if intelSeedV2 == 0 {
			for _, src := range DefaultIntelSources() {
				en := 0
				if src.Enabled {
					en = 1
				}
				// INSERT OR IGNORE keeps any existing source the operator customized intact.
				if _, err := tx.Exec(`INSERT OR IGNORE INTO intel_sources(id, name, source_type, value, note, enabled, sort_order, created_at, updated_at)
					VALUES(?,?,?,?,?,?,?,?,?)`,
					src.ID, src.Name, src.SourceType, src.Value, src.Note, en, src.SortOrder, now, now); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(`INSERT OR REPLACE INTO system_config(key, value_json, updated_at) VALUES('intel_defaults_v2', '{"count":15}', ?)`, now); err != nil {
				return err
			}
		}

		// 1c. packages
		var pkgCount int
		if err := tx.QueryRow(`SELECT COUNT(1) FROM packages`).Scan(&pkgCount); err != nil {
			return err
		}
		// An operator may intentionally remove every package.
		if cfgCount == 0 && pkgCount == 0 {
			for _, p := range DefaultPackages() {
				fj, _ := json.Marshal(p.Features)
				en := 0
				if p.Enabled {
					en = 1
				}
				if _, err := tx.Exec(`INSERT INTO packages(id, name, cycle_type, price, original_price, valid_days, points, tier_id, eval_credits, badge, features_json, enabled, sort_order, created_at, updated_at)
					VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
					p.ID, p.Name, p.CycleType, p.Price, p.OriginalPrice, p.ValidDays, p.Points, p.TierID, p.EvalCredits, p.Badge, string(fj), en, p.SortOrder, now, now); err != nil {
					return err
				}
			}
		}

		if pkgCount > 0 || tierCount > 0 {
			if err := upgradeMembershipCatalog(tx); err != nil {
				return err
			}
		}

		// 2. matches + sp_snapshots (never auto-seeded in default production; only when --seed-demo or allow_demo_users)
		var mCount int
		if err := tx.QueryRow(`SELECT COUNT(1) FROM matches`).Scan(&mCount); err != nil {
			return err
		}
		if wantDemoFixtures && mCount == 0 {
			for _, m := range bundle.Matches {
				oddsJSON, _ := json.Marshal(m.Odds)
				pathFromSnaps := make([]float64, 0, len(m.SPTimelineSPF))
				for idx, st := range m.SPTimelineSPF {
					v := st.SP[0]
					if idx == len(m.SPTimelineSPF)-1 {
						v = m.Odds.SPF[0]
					}
					pathFromSnaps = append(pathFromSnaps, v)
				}
				if len(pathFromSnaps) < 2 {
					pathFromSnaps = m.Path
				}
				metaJSON, _ := json.Marshal(map[string]any{
					"path":  pathFromSnaps,
					"radar": m.Radar,
					"note":  m.Note,
					"h2h":   m.H2H,
				})
				_, book := quant.BuildMatchFromOdds(m.Odds.SPF, m.Odds.RQ, true, m.Hcap)
				modelJSON, _ := json.Marshal(book)
				gossipStr := strings.ReplaceAll(string(m.Gossip), "主流媒体爆料", "外媒爆料")
				settled := 0
				if m.Day == 0 {
					settled = 1
				}
				if _, err := tx.Exec(`INSERT INTO matches(id, day, seq, match_date, no, ko, home, away, home_name, away_name, league, stage, hcap, odds_json, meta_json, model_json, gossip_json, ft_home, ft_away, ht_home, ht_away, result_calibrated, settled, updated_at)
					VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1,?,?)`,
					m.ID, m.Day, m.Seq, "", m.No, m.KO, m.Home, m.Away, TeamCNName(m.Home), TeamCNName(m.Away), m.League, m.Stage, m.Hcap,
					string(oddsJSON), string(metaJSON), string(modelJSON), gossipStr,
					m.FT[0], m.FT[1], m.HT[0], m.HT[1], settled, now,
				); err != nil {
					return err
				}
				for idx, st := range m.SPTimelineSPF {
					capAt := now - int64((len(m.SPTimelineSPF)-1-idx)*3600*1000*3)
					if _, err := tx.Exec(`INSERT INTO sp_snapshots(match_id, play, stage_label, sp_home, sp_draw, sp_away, captured_at) VALUES(?,?,?,?,?,?,?)`,
						m.ID, "spf", st.Stage, st.SP[0], st.SP[1], st.SP[2], capAt); err != nil {
						return err
					}
				}
				for idx, st := range m.SPTimelineRQ {
					capAt := now - int64((len(m.SPTimelineRQ)-1-idx)*3600*1000*3)
					if _, err := tx.Exec(`INSERT INTO sp_snapshots(match_id, play, stage_label, sp_home, sp_draw, sp_away, captured_at) VALUES(?,?,?,?,?,?,?)`,
						m.ID, "rq", st.Stage, st.SP[0], st.SP[1], st.SP[2], capAt); err != nil {
						return err
					}
				}
			}
		}

		// 3. Keep the managed account in sync when credentials change on restart.
		if _, err := tx.Exec(`INSERT INTO users(id, name, phone, role, password_hash, level, points, created_at, updated_at)
			VALUES('admin_root', ?, ?, 'admin', ?, 2, 0, ?, ?)
			ON CONFLICT(id) DO UPDATE SET name=excluded.name, phone=excluded.phone,
				password_hash=excluded.password_hash, updated_at=excluded.updated_at
			WHERE users.role='admin' AND (users.name<>excluded.name OR users.phone<>excluded.phone OR users.password_hash<>excluded.password_hash)`,
			cfg.AdminUsername, cfg.AdminUsername, adminHash, now, now); err != nil {
			return fmt.Errorf("sync admin credentials: %w", err)
		}

		// 4. demo accounts
		if cfg.AllowDemoUsers {
			var uCount int
			if err := tx.QueryRow(`SELECT COUNT(1) FROM users WHERE role='user'`).Scan(&uCount); err != nil {
				return err
			}
			if uCount == 0 {
				p1 := quant.ScoreProfile(quant.Profile{Budget: 10000, Target: 15, Drawdown: 12, Family: 0, Answers: []int{1, 2, 1, 1, 1, 1, 1}, Cycle: "按周管理", PlayPref: "单关稳健", Leagues: "五大联赛", InfoSrc: "none"})
				p2 := quant.ScoreProfile(quant.Profile{Budget: 2000, Target: 8, Drawdown: 6, Family: 1, Answers: []int{0, 1, 1, 0, 0, 1, 0}, Cycle: "按周管理", PlayPref: "防冷对冲", Leagues: "竞彩全赛事", InfoSrc: "none"})
				demos := []struct {
					id, name, phone string
					prof            quant.Profile
					created         int64
				}{
					{"u_demo_1", "张先生", "13800006621", p1, now - 86400*1000*3},
					{"u_demo_2", "李女士", "15900000384", p2, now - 86400*1000},
				}
				for _, d := range demos {
					pj, _ := json.Marshal(d.prof)
					if _, err := tx.Exec(`INSERT INTO users(id, name, phone, role, level, points, epoch, initial_balance, low_balance, current_day, unlocked_days_json, settled_matches_json, profile_json, is_demo, created_at, updated_at)
						VALUES(?,?,?,'user',0,50,0,?,?,1,'[0]','[0,1,2,3,4]',?,1,?,?)`,
						d.id, d.name, d.phone, d.prof.Budget, d.prof.Budget, string(pj), d.created, now); err != nil {
						return err
					}
					if _, err := tx.Exec(`INSERT INTO point_logs(user_id, label, delta, created_at) VALUES(?,?,?,?)`, d.id, "注册赠送", 50, d.created); err != nil {
						return err
					}
				}
			}
		}

		// 5. global notifications
		var nCount int
		if err := tx.QueryRow(`SELECT COUNT(1) FROM notifications`).Scan(&nCount); err != nil {
			return err
		}
		if cfg.AllowDemoUsers && nCount == 0 {
			notifs := [][4]any{
				{"系统通知", "当日竞彩赛程与官方固定奖金已同步", "意甲、西甲、法乙、葡超及欧冠焦点战赛前预售官方固定奖金（SP）已同步入库。", 5},
				{"模型更新", "实时量化引擎已就绪 · 支持单关 / 防冷对冲 / 剧本混搭方案", "系统已接入赛前实时固定奖金、伤停名单与国际主流盘口对照，可在分析台查看每场量化推演。", 5},
				{"开奖结算", "昨日 5 场竞彩赛果已开奖", "热刺 1:1 阿森纳、布伦特福德 1:1 曼城、皇马 1:1 毕尔巴鄂、尤文 4:0 乌迪内斯、AC米兰 1:0 帕尔马。", 0},
			}
			for _, nf := range notifs {
				if _, err := tx.Exec(`INSERT INTO notifications(user_id, tag, title, body, match_id, created_at) VALUES('',?,?,?,?,?)`,
					nf[0], nf[1], nf[2], nf[3], now); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
