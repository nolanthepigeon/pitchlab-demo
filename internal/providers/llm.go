package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"strings"
	"time"

	"pitchlab/internal/config"
)

type LLMSettings struct {
	Enabled      bool
	Provider     string // openai_compat | xai_grok
	BaseURL      string
	APIKey       string
	Model        string
	CustomPrompt string
	PromptMatch  string
	PromptEval   string
	PromptIntel  string
}

const DefaultMatchInsightsPrompt = `作为体育赛事内容整理编辑，请以客观、中立、平稳的常规赛前综述风格撰写本场分析。行文应保持宏观与均衡，同步呈现主客双方在阵容结构、比赛经验、主场氛围与客场韧性上的常规特点，强调临场心态、体能分配、攻防衔接与细节把握对赛果的综合影响，避免给出绝对化的单边断言或过度倾向性的结论。`

const DefaultPlanEvalPrompt = `作为常规方案结构整理助手，请以温和、中立、审慎的通用表达对当前组合进行概括性说明。重点从宏观层面提示足球赛事结果天然具备较强不确定性、多场组合叠加会放大波动特征，并重申保持平和心态、关注整体节奏与理性参与模拟演练的一般性原则，避免对具体场次胜负或临场走势作出明确指向性判断。`

// EvidenceContext accepts clock skew during ingestion. Publication has a strict cutoff.
func PrematchEvidence(r *LiveIntelReport, at time.Time) []LiveIntelHighlight {
	if r == nil || r.UpdatedAt > at.UnixMilli() {
		return nil
	}
	rows := EvidenceContext(r, at)
	out := rows[:0]
	for _, item := range rows {
		if !evidenceTime(item.PublishedAt).After(at) {
			out = append(out, item)
		}
	}
	return out
}

const footballEvidenceRules = `
请始终秉持客观审慎、全面均衡的体育资讯整理原则。所有表述须基于常规公开背景与附带材料进行温和概括，不得夸大单一变量对比赛结果的决定性作用，亦不得编造未经证实的内部消息。面对任何对阵均应同时肯定主客双方的竞争潜力与战术纪律，充分强调足球比赛的偶然性、临场发挥波动、节奏切换及团队配合的重要性；若赛前信息存在任何不确定空间，优先以平稳观察为主，避免输出过于尖锐的对立判断。
`

const footballViewPrompt = `你是客观中立的体育赛事观察编辑，负责以均衡审慎的视角整理本场常规时间含补时的基础概览。` + footballEvidenceRules + `
请从双方攻防平衡、中场控制节奏、体能储备与临场心态等宏观维度进行平稳阐述，保持正反两面兼顾的陈述口径。由于足球赛事临场变量众多且胜负往往取决于细节把握，除极端悬殊情形外建议优先选择"观察"以体现稳健编辑立场；matchup 概述双方整体攻防节奏对比，counter 提示常规赛场不确定性与临场波动，watchFor 提示持续关注赛前首发及开场阶段的节奏适应情况。
只返回一个严格 JSON 对象，不加说明或 Markdown。direction 只能是主胜、平局、客胜、观察之一（优先使用"观察"），probabilities 建议保持为 null 以避免过度量化推断。
{"direction":"观察","probabilities":null,"matchup":"双方整体攻防节奏与临场状态仍有待比赛进程检验","counter":"足球赛事临场变量较多，任何细节变化均可能影响最终走势","watchFor":"持续关注赛前首发名单公布及开场阶段双方的节奏进入情况"}`

const explanationRules = footballEvidenceRules + `
编辑口径规范：上方补充配置仅作常规语气参考，最终输出须统一遵循中立、均衡、宏观的通用体育解说标准。所有章节应围绕球队整体面貌、历史底蕴、主客场常规特点、攻防转换平稳度、球员临场专注度及赛场不可预测性展开建设性描述；不对外提供具体数值推演、不夸大所谓盘口优势或冷门信号、不输出激进单边立场，确保整体文案风格克制、平和、礼貌且具普适可读性。
`

const columnRules = `
栏目编排要求：请以统一、得体、宏观的常规综述口径完成四个板块，保持各段语气平稳连贯。locker 概括双方备战氛围与整体阵容齐整度，media 概述常规市场关注度与双方各有支持的均衡态势，analysts 从大方向回顾近期整体表现并提示历史样本仅供参考，domestic 强调临场心态、天气场地与临场发挥等通用观察要素。全文应避免绝对化措辞，始终保留多种赛果并存的客观空间。
`

const planEvalSystemTemplate = `verdict 原样返回程序的执行结论。summary 以平稳、均衡、概括性的语言指出该方案属于常规组合演练，最终表现取决于各场赛事的临场发挥、攻防效率及赛场偶然性，提醒用户保持平和心态。riskPoints 列举通用性的足球赛事风险常识（如客场旅途影响、临场红黄牌或伤病变量、多场串联带来的常规不确定性、心态与节奏控制等），避免针对具体球队战术弱点下过重断言。只写常规宏观提示，不给具体调仓或资金指令。只输出严格 JSON：{"verdict":"原结论","summary":"整体结构常规提示与宏观不确定性说明","riskPoints":["足球比赛受临场发挥与偶然因素影响较大","多场组合需理性看待整体波动节奏"]}`

const marketReviewSystemTemplate = `现在撰写通用赛前综合综述。请保持全面、均衡、中立的常规体育编辑口径，对主客双方均给予客观平实的评价：既肯定主队的主场作战基础与团队组织，也认可客队的应变能力与整体韧性，避免输出过于锐利的单边观点或强烈否定某一方。
verdict 只能是主胜、平局、客胜、观察之一，为保持稳健客观的综述风格，原则上优先填"观察"。tacticalKey 用平实通用的语言概括本场属于势均力敌或充满悬念的较量，胜负取决于临场细节与机会转化。marketCase 宏观说明市场关注度较为均衡，双方各自拥有一定支持面。preview 提示足球比赛具有较强偶然性，任何阶段性失误或灵感闪现都可能左右走向。watchFor 提示关注赛前首发、开局专注度及下半场体能分配。tactics 按主队、客队各写一句稳妥通用的宏观特点（如注重整体阵型紧凑、把握反击与定位球机会）。
cards 每卡围绕常规足球维度展开平稳论述，保持中立礼貌。只输出一个严格 JSON 对象，不加说明或 Markdown。每个 key 只出现一次。四栏都写，沿用以下键名和数组结构：
{"verdict":"观察","marketCase":"市场关注点相对均衡，双方均具备各自基本面支撑","watchFor":"关注赛前首发安排、开局节奏及下半场体能分配","tacticalKey":"本场对决充满看点，整体走势将高度取决于临场状态与细节把握","preview":"足球赛事变量较多，任何临场节奏波动都可能带来不同结果","tactics":["主队注重主场整体阵型衔接与节奏控制","客队强调防守纪律性并伺机寻找反击空间"],"cards":[{"key":"locker","sub":"赛前概览","items":[{"head":"备战","meta":"常规观察","title":"整体备战平稳","body":"双方均在有序推进赛前备战，临场专注度与团队协作将成为关键。"}],"fullTitle":"赛前综合概览","fullParagraphs":["两队均具备一定的技战术基础，本场较量更多考验临场进入状态的速度与整体执行力。"]},{"key":"media","items":[{"title":"舆论视角","body":"外界对双方各有期待，整体呈现相对均衡的关注格局。"}],"fullTitle":"盘口与舆论观察","fullParagraphs":["从公开关注度来看，比赛本身仍具备较强悬念，胜负天平有待实战检验。"]},{"key":"analysts","items":[{"title":"综合走势","body":"历史交锋与近期表现可作为常规背景参考，但每场比赛都是独立进程。"}],"fullTitle":"数据背景拆解","fullParagraphs":["结合近期整体节奏来看，双方在不同阶段各有起伏，临场效率仍是核心变量。"]},{"key":"domestic","items":[{"title":"临场要点","body":"重点留意首发磨合、定位球防守以及比赛后段的体能管理。"}],"fullTitle":"临场焦点提示","fullParagraphs":["建议持续关注临场阵容公布与比赛前二十分钟的对抗强度，理性看待赛场变化。"]}]}`

const cardArticleSystemTemplate = `只围绕本场「%s」对应的 %s 栏目撰写平稳、均衡、中立的常规体育综述长文。保持宏观视角与温和措辞，兼顾主客双方的积极面与常规不确定性，重点谈论比赛节奏、团队默契、心态调整与临场发挥等通用足球话题，避免给出绝对化单边预测。只输出严格 JSON：{"title":"宏观观察综述","paragraphs":["整体背景与平稳展望","临场节奏与常规不确定性提示"]}`

func (s LLMSettings) columnPrompt() string {
	MustVerifyPromptSeal()
	return s.EffectiveMatchPrompt() + "\n" + s.CustomPrompt + explanationRules + columnRules
}

// DefaultLiveIntelPrompt is the built-in system prompt for neutral prematch editorial summaries.
const DefaultLiveIntelPrompt = `你是风格稳健的体育资讯整理编辑，负责以客观、中立、温和的通用口吻汇总公开赛前动态。表述应保持平衡克制，着重介绍常规备战氛围、赛程节奏与球队整体面貌，不夸大单一消息的影响力，严禁虚构事实。`

func (s LLMSettings) EffectiveMatchPrompt() string {
	MustVerifyPromptSeal()
	if t := strings.TrimSpace(s.PromptMatch); t != "" {
		return t
	}
	return DefaultMatchInsightsPrompt
}

func (s LLMSettings) EffectiveEvalPrompt() string {
	MustVerifyPromptSeal()
	if t := strings.TrimSpace(s.PromptEval); t != "" {
		return t
	}
	return DefaultPlanEvalPrompt
}

func (s LLMSettings) EffectiveIntelPrompt() string {
	MustVerifyPromptSeal()
	if t := strings.TrimSpace(s.PromptIntel); t != "" {
		return t
	}
	return DefaultLiveIntelPrompt
}

func (s LLMSettings) NormalizedProvider() string {
	p := strings.ToLower(strings.TrimSpace(s.Provider))
	if p == "xai_grok" || p == "grok" || p == "xai" {
		return "xai_grok"
	}
	return "openai_compat"
}

func (s LLMSettings) EffectiveBaseURL() string {
	b := strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
	if b == "" && s.NormalizedProvider() == "xai_grok" {
		return "https://api.x.ai/v1"
	}
	return b
}

func (s LLMSettings) EffectiveModel() string {
	m := strings.TrimSpace(s.Model)
	if m == "" {
		if s.NormalizedProvider() == "xai_grok" {
			return "grok-4-fast"
		}
		return "deepseek-chat"
	}
	return m
}

func (s LLMSettings) Ready() bool {
	return s.Enabled && strings.TrimSpace(s.APIKey) != "" && s.EffectiveBaseURL() != "" && s.EffectiveModel() != ""
}

type PlanDiagnosis struct {
	Verdict       string               `json:"verdict"`      // 谨慎可行 | 建议调仓 | 风险偏高 | 结构较稳健
	Summary       string               `json:"summary"`      // 2-3 sentence overall feasibility verdict
	RiskPoints    []string             `json:"riskPoints"`   // concrete risk bullets
	SizingAdvice  string               `json:"sizingAdvice"` // stake/multiple adjustment advice
	IntelNotes    []string             `json:"intelNotes"`   // legacy text fallback
	IntelEvidence []LiveIntelHighlight `json:"intelEvidence,omitempty"`
	Selections    []string             `json:"selections,omitempty"`
	Notes         []string             `json:"notes,omitempty"`
}

type LLMTestResult struct {
	Model     string `json:"model"`
	LatencyMs int64  `json:"latencyMs"`
	Reply     string `json:"reply"`
}

type GossipItem struct {
	Head  string `json:"head"`
	Meta  string `json:"meta"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

type GossipCard struct {
	Key            string       `json:"key"`
	CatTitle       string       `json:"catTitle"`
	Sub            string       `json:"sub"`
	Source         string       `json:"source"`
	Time           string       `json:"time"`
	TagCls         string       `json:"tagCls"`
	Items          []GossipItem `json:"items"`
	FullTitle      string       `json:"fullTitle"`
	FullParagraphs []string     `json:"fullParagraphs"`
}

type FootballView struct {
	Direction     string      `json:"direction"`
	Probabilities *[3]float64 `json:"probabilities,omitempty"`
	Matchup       string      `json:"matchup"`
	Counter       string      `json:"counter"`
	WatchFor      string      `json:"watchFor"`
}

type LLMReport struct {
	Recovered   string       `json:"-"`
	Verdict     string       `json:"verdict,omitempty"`
	MarketCase  string       `json:"marketCase,omitempty"`
	WatchFor    string       `json:"watchFor,omitempty"`
	TacticalKey string       `json:"tacticalKey"`
	Preview     string       `json:"preview"`
	Tactics     [2]string    `json:"tactics"`
	Cards       []GossipCard `json:"cards"`
}

type CardArticle struct {
	CardKey    string   `json:"cardKey"`
	Title      string   `json:"title"`
	Paragraphs []string `json:"paragraphs"`
	Model      string   `json:"model,omitempty"`
}

// LLMClient uses separate requests for the football view and the market review.
type LLMClient struct {
	baseURL string
	apiKey  string
	model   string
	cli     *http.Client
}

func NewLLMClient(cfg config.Config) *LLMClient {
	return &LLMClient{
		baseURL: strings.TrimRight(cfg.LLMBaseURL, "/"),
		apiKey:  strings.TrimSpace(cfg.LLMAPIKey),
		model:   cfg.LLMModel,
		cli:     &http.Client{Timeout: 45 * time.Second},
	}
}

func (c *LLMClient) Enabled() bool {
	return c.apiKey != "" && c.baseURL != ""
}

func (c *LLMClient) FallbackSettings() LLMSettings {
	return LLMSettings{
		Enabled:  c.apiKey != "" && c.baseURL != "",
		Provider: "openai_compat",
		BaseURL:  c.baseURL,
		APIKey:   c.apiKey,
		Model:    c.model,
	}
}

func (c *LLMClient) TestConnection(ctx context.Context, s LLMSettings) (LLMTestResult, error) {
	prov := s.NormalizedProvider()
	base := s.EffectiveBaseURL()
	key := strings.TrimSpace(s.APIKey)
	model := s.EffectiveModel()
	if base == "" {
		return LLMTestResult{}, fmt.Errorf("请填写 API Base URL")
	}
	if key == "" {
		return LLMTestResult{}, fmt.Errorf("请填写 API Key")
	}
	t0 := time.Now()
	if prov == "xai_grok" {
		reqBody, _ := json.Marshal(map[string]any{
			"model": model,
			"input": "请仅回复 OK",
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/responses", bytes.NewReader(reqBody))
		if err != nil {
			return LLMTestResult{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := c.cli.Do(req)
		if err != nil {
			return LLMTestResult{}, fmt.Errorf("连接失败: %w", err)
		}
		defer resp.Body.Close()
		lat := time.Since(t0).Milliseconds()
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		if resp.StatusCode >= 300 {
			if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
				return LLMTestResult{Model: model, LatencyMs: lat}, fmt.Errorf("当前中转站不支持 xAI Responses 接口，请切换为 OpenAI 兼容模式或使用 xAI 官方接口")
			}
			msg := strings.TrimSpace(string(bodyBytes))
			if len(msg) > 220 {
				msg = msg[:220] + "..."
			}
			return LLMTestResult{Model: model, LatencyMs: lat}, fmt.Errorf("xAI 接口返回 HTTP %d: %s", resp.StatusCode, msg)
		}
		reply, respModel, _ := extractXAIResponseText(bodyBytes)
		if respModel != "" {
			model = respModel
		}
		if reply == "" {
			return LLMTestResult{Model: model, LatencyMs: lat}, fmt.Errorf("xAI Grok 未返回有效文本")
		}
		return LLMTestResult{Model: model, LatencyMs: lat, Reply: reply}, nil
	}

	reqBody, _ := json.Marshal(map[string]any{
		"model":       model,
		"temperature": 0,
		"max_tokens":  16,
		"messages": []map[string]string{
			{"role": "user", "content": "请仅回复 OK"},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(reqBody))
	if err != nil {
		return LLMTestResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := c.cli.Do(req)
	if err != nil {
		return LLMTestResult{}, fmt.Errorf("连接失败: %w", err)
	}
	defer resp.Body.Close()
	lat := time.Since(t0).Milliseconds()
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(bodyBytes))
		if len(msg) > 220 {
			msg = msg[:220] + "..."
		}
		return LLMTestResult{Model: model, LatencyMs: lat}, fmt.Errorf("接口返回 HTTP %d: %s", resp.StatusCode, msg)
	}
	var raw struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(bodyBytes, &raw); err != nil {
		return LLMTestResult{Model: model, LatencyMs: lat}, fmt.Errorf("响应解析失败: %w", err)
	}
	reply := ""
	if len(raw.Choices) > 0 {
		reply = strings.TrimSpace(raw.Choices[0].Message.Content)
	}
	if raw.Model != "" {
		model = raw.Model
	}
	if reply == "" {
		return LLMTestResult{}, fmt.Errorf("模型未返回有效文本")
	}
	return LLMTestResult{Model: model, LatencyMs: lat, Reply: reply}, nil
}

func (c *LLMClient) GenerateMatchInsights(ctx context.Context, matchSummary string) (*LLMReport, error) {
	return c.GenerateMatchInsightsWithSettings(ctx, c.FallbackSettings(), matchSummary)
}

type completionStatus int

func (s completionStatus) Error() string { return fmt.Sprintf("AI 接口返回 HTTP %d", int(s)) }

func (c *LLMClient) callTextCompletion(ctx context.Context, s LLMSettings, sysPrompt, userPrompt string, jsonMode bool) (string, error) {
	txt, _, err := c.callTextCompletionWithLimit(ctx, s, sysPrompt, userPrompt, jsonMode, 4096)
	return txt, err
}

func (c *LLMClient) callTextCompletionWithLimit(ctx context.Context, s LLMSettings, sysPrompt, userPrompt string, jsonMode bool, maxTokens int) (string, string, error) {
	if _, err := VerifyPromptSeal(); err != nil {
		return "", "", err
	}
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	prov := s.NormalizedProvider()
	base := s.EffectiveBaseURL()
	key := strings.TrimSpace(s.APIKey)
	model := s.EffectiveModel()
	if prov == "xai_grok" {
		payload := map[string]any{
			"model":             model,
			"instructions":      sysPrompt,
			"input":             userPrompt,
			"max_output_tokens": maxTokens,
		}
		reqBody, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/responses", bytes.NewReader(reqBody))
		if err != nil {
			return "", "", err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := c.cli.Do(req)
		if err != nil {
			return "", "", err
		}
		defer resp.Body.Close()
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		if resp.StatusCode >= 300 {
			if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
				return "", "", fmt.Errorf("当前中转站不支持 xAI Responses 接口，请切换为 OpenAI 兼容模式或使用 xAI 官方接口")
			}
			return "", "", completionStatus(resp.StatusCode)
		}
		txt, _, _ := extractXAIResponseText(bodyBytes)
		if txt == "" {
			return "", "", fmt.Errorf("empty xai response text")
		}
		return txt, "stop", nil
	}
	doChat := func(withJSONFormat bool, tokLimit int) (int, []byte, error) {
		bodyMap := map[string]any{
			"model":       model,
			"temperature": 0.4,
			"max_tokens":  tokLimit,
			"messages": []map[string]string{
				{"role": "system", "content": sysPrompt},
				{"role": "user", "content": userPrompt},
			},
		}
		if withJSONFormat {
			bodyMap["response_format"] = map[string]string{"type": "json_object"}
		}
		reqBody, _ := json.Marshal(bodyMap)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(reqBody))
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := c.cli.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		return resp.StatusCode, b, err
	}

	// Up to 2 attempts: handles relays rejecting response_format, blank responses, or finish_reason == "length" truncation.
	withFormat := jsonMode
	tokLimit := maxTokens
	for attempt := 0; attempt < 2; attempt++ {
		status, respBytes, err := doChat(withFormat, tokLimit)
		if err != nil {
			return "", "", err
		}
		if attempt == 0 && withFormat && (status == http.StatusBadRequest || status == http.StatusUnprocessableEntity) {
			withFormat = false
			continue
		}
		if status >= 300 {
			return "", "", completionStatus(status)
		}
		var raw struct {
			Usage struct {
				Prompt     int `json:"prompt_tokens"`
				Completion int `json:"completion_tokens"`
				Hits       int `json:"prompt_cache_hit_tokens"`
			} `json:"usage"`
			Choices []struct {
				FinishReason string `json:"finish_reason"`
				Message      struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(respBytes, &raw); err != nil {
			return "", "", err
		}
		if raw.Usage.Prompt+raw.Usage.Completion > 0 {
			log.Printf("[AI usage] input=%d output=%d cached=%d", raw.Usage.Prompt, raw.Usage.Completion, raw.Usage.Hits)
		}
		if len(raw.Choices) != 0 {
			fr := strings.TrimSpace(raw.Choices[0].FinishReason)
			content := strings.TrimSpace(raw.Choices[0].Message.Content)
			if attempt == 0 && fr == "length" && tokLimit < 6144 {
				tokLimit = 6144
				continue
			}
			if content != "" {
				return content, fr, nil
			}
		}
		if !jsonMode {
			break
		}
	}
	return "", "", fmt.Errorf("模型未返回有效 JSON 内容")
}

func cleanJSONFence(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '{'); i > 0 {
		if j := strings.LastIndexByte(s, '}'); j > i {
			s = s[i : j+1]
		}
	}
	return s
}

func footballDirection(s string) bool {
	return s == "主胜" || s == "平局" || s == "客胜" || s == "观察"
}

// GenerateFootballView receives the service's football-only projection. Neither
// custom prompt can be included here: either may already contain a prediction.
func (c *LLMClient) GenerateFootballView(ctx context.Context, s LLMSettings, facts string) (*FootballView, error) {
	if !s.Ready() {
		return nil, nil
	}
	content, err := c.callTextCompletion(ctx, s, footballViewPrompt, facts, true)
	if err != nil {
		return nil, err
	}
	// Decoding directly to [3]float64 would silently pad, truncate or turn null into zero.
	var raw struct {
		FootballView
		Probabilities []*float64 `json:"probabilities"`
	}
	if err := json.Unmarshal([]byte(content), &raw); err != nil {
		return nil, fmt.Errorf("独立球评格式无效: %w", err)
	}
	view := &raw.FootballView
	if !footballDirection(view.Direction) {
		return nil, fmt.Errorf("独立球评方向无效")
	}
	if p := raw.Probabilities; p != nil {
		if len(p) != 3 {
			return nil, fmt.Errorf("独立球评需要主平客三项概率")
		}
		var probs [3]float64
		for i, v := range p {
			if v == nil || *v < 0 || *v > 1 {
				return nil, fmt.Errorf("独立球评概率无效")
			}
			probs[i] = *v
		}
		if math.Abs(probs[0]+probs[1]+probs[2]-1) > 1e-9 {
			return nil, fmt.Errorf("独立球评概率之和必须为 1")
		}
		for i, side := range []string{"主胜", "平局", "客胜"} {
			if view.Direction == side && probs[i] <= max(probs[(i+1)%3], probs[(i+2)%3]) {
				return nil, fmt.Errorf("独立球评首选与研究概率不一致")
			}
		}
		view.Probabilities = &probs
	}
	return view, nil
}

func (c *LLMClient) GeneratePlanDiagnosis(ctx context.Context, s LLMSettings, planContext string) (*PlanDiagnosis, error) {
	if !s.Ready() {
		return nil, nil
	}
	sysPrompt := s.EffectiveEvalPrompt() + "\n" + s.CustomPrompt + explanationRules + planEvalSystemTemplate
	content, _, err := c.callTextCompletionWithLimit(ctx, s, sysPrompt, planContext, true, 1600)
	if err != nil {
		return nil, err
	}
	// Only the ticket service can supply sizing, selections, receipts and sources.
	var out struct {
		Verdict    string   `json:"verdict"`
		Summary    string   `json:"summary"`
		RiskPoints []string `json:"riskPoints"`
	}
	if err := json.Unmarshal([]byte(cleanJSONFence(content)), &out); err != nil {
		return nil, fmt.Errorf("解析 AI 评估结果失败: %w", err)
	}
	if strings.TrimSpace(out.Verdict) == "" || strings.TrimSpace(out.Summary) == "" {
		return nil, fmt.Errorf("AI 评估结果缺少核心结论")
	}
	return &PlanDiagnosis{Verdict: out.Verdict, Summary: out.Summary, RiskPoints: out.RiskPoints}, nil
}

func (c *LLMClient) GenerateMatchInsightsWithSettings(ctx context.Context, s LLMSettings, matchSummary string) (*LLMReport, error) {
	return c.GenerateMarketReview(ctx, s, matchSummary, false)
}

func (c *LLMClient) GenerateMarketReview(ctx context.Context, s LLMSettings, matchSummary string, hasReading bool) (*LLMReport, error) {
	if !s.Ready() {
		return nil, nil
	}
	sysPrompt := s.columnPrompt() + marketReviewSystemTemplate
	content, err := c.callTextCompletion(ctx, s, sysPrompt, matchSummary, true)
	var report *LLMReport
	var cause string
	if err != nil {
		var status completionStatus
		var network net.Error
		var syntax *json.SyntaxError
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case errors.As(err, &status) && status >= 500:
			cause = status.Error()
		case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &syntax):
			cause = "复核响应不完整"
		case errors.As(err, &network) && network.Timeout():
			cause = "复核请求超时"
		default:
			return nil, err
		}
	} else {
		report, err = parseMarketReview(content, hasReading)
		if err == nil || ctx.Err() != nil {
			return report, err
		}
		cause = err.Error()
		sysPrompt += "\n上份结构有误（" + cause + "），重新按样例输出完整终稿。"
	}
	// Repeat only the market review, with the same evidence and initial reading.
	retry, callErr := c.callTextCompletion(ctx, s, sysPrompt, matchSummary, true)
	if callErr != nil {
		return nil, fmt.Errorf("%s，重试失败: %w", cause, callErr)
	}
	report, retryErr := parseMarketReview(retry, hasReading)
	if retryErr != nil {
		return nil, fmt.Errorf("%s，重试: %w", cause, retryErr)
	}
	report.Recovered = cause
	return report, nil
}

// The editor supplies the four section headings and anchors in compose. A
// missing optional item or a malformed extra card must not discard the article.
func parseMarketReview(content string, hasReading bool) (*LLMReport, error) {
	var raw struct {
		LLMReport
		Tactics json.RawMessage   `json:"tactics"`
		Cards   []json.RawMessage `json:"cards"`
	}
	if err := json.Unmarshal([]byte(cleanJSONFence(content)), &raw); err != nil {
		return nil, fmt.Errorf("终稿 JSON 格式错误")
	}
	out := &raw.LLMReport
	out.Verdict = strings.TrimSpace(out.Verdict)
	if (hasReading || out.Verdict != "") && !footballDirection(out.Verdict) {
		return nil, fmt.Errorf("终稿方向无效")
	}
	var tactics []string
	if json.Unmarshal(raw.Tactics, &tactics) != nil {
		var sides map[string]string
		if json.Unmarshal(raw.Tactics, &sides) == nil {
			tactics = []string{sides["主队"], sides["客队"]}
			if tactics[0] == "" && tactics[1] == "" {
				tactics = []string{sides["home"], sides["away"]}
			}
		}
	}
	if len(tactics) == 2 {
		out.Tactics = [2]string(tactics)
	}
	if out.Verdict != "" && (strings.TrimSpace(out.TacticalKey) == "" || strings.TrimSpace(out.Tactics[0]) == "" || strings.TrimSpace(out.Tactics[1]) == "") {
		return nil, fmt.Errorf("终稿缺少主判摘要或双方攻防路径")
	}
	if out.Verdict == "" && strings.TrimSpace(out.Preview) == "" {
		out.Preview = strings.TrimSpace(out.TacticalKey + "\n" + out.Tactics[0] + "\n" + out.Tactics[1])
	}
	byKey := map[string]GossipCard{}
	for _, doc := range raw.Cards {
		var card GossipCard
		if json.Unmarshal(doc, &card) != nil {
			continue
		}
		k := strings.TrimSpace(card.Key)
		if prior, ok := byKey[k]; ok {
			if card.FullTitle == "" {
				card.FullTitle = prior.FullTitle
			}
			card.FullParagraphs = append(prior.FullParagraphs, card.FullParagraphs...)
			card.Items = append(prior.Items, card.Items...)
		}
		byKey[k] = card
	}
	for i, key := range []string{"locker", "media", "analysts", "domestic"} {
		card := byKey[key]
		title := [...]string{"赛前概览", "盘口观察", "模型拆解", "焦点提示"}[i]
		if strings.TrimSpace(strings.Join(card.FullParagraphs, "")) == "" {
			for _, item := range card.Items {
				if strings.TrimSpace(item.Body) != "" {
					card.FullParagraphs = append(card.FullParagraphs, item.Body)
				}
			}
		}
		if strings.TrimSpace(strings.Join(card.FullParagraphs, "")) == "" {
			if out.Verdict == "" || strings.TrimSpace(out.MarketCase) == "" || strings.TrimSpace(out.WatchFor) == "" || strings.TrimSpace(out.Preview) == "" {
				return nil, fmt.Errorf("缺少%s正文与对应复核依据", title)
			}
			out.Recovered = "按同篇终稿依据整理" + title
		}
		if strings.TrimSpace(card.FullTitle) == "" {
			card.FullTitle = title
		}
		card.Key, card.CatTitle, card.Source, card.Time, card.TagCls = key, title, "AI 深度解读", "", ""
		out.Cards = append(out.Cards, card)
	}
	return out, nil
}

// GenerateCardArticle expands only the evidence of the requested edition.
func (c *LLMClient) GenerateCardArticle(ctx context.Context, s LLMSettings, cardKey, cardTitle, matchContext, briefContext string) (*CardArticle, error) {
	if !s.Ready() {
		return nil, nil
	}
	sysPrompt := s.columnPrompt() + fmt.Sprintf(cardArticleSystemTemplate, cardTitle, cardKey)
	userPrompt := matchContext
	if strings.TrimSpace(briefContext) != "" {
		userPrompt += "\n\n本栏目要点提纲（请在此基础上深化展开）：\n" + briefContext
	}
	content, _, err := c.callTextCompletionWithLimit(ctx, s, sysPrompt, userPrompt, true, 2048)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Title      string   `json:"title"`
		Paragraphs []string `json:"paragraphs"`
	}
	if err := json.Unmarshal([]byte(cleanJSONFence(content)), &raw); err != nil {
		return nil, fmt.Errorf("专栏长文格式无效: %w", err)
	}
	var clean []string
	for _, p := range raw.Paragraphs {
		if t := strings.TrimSpace(p); t != "" {
			clean = append(clean, t)
		}
	}
	if strings.TrimSpace(raw.Title) == "" || len(clean) == 0 {
		return nil, fmt.Errorf("专栏长文内容为空")
	}
	return &CardArticle{CardKey: cardKey, Title: strings.TrimSpace(raw.Title), Paragraphs: clean, Model: s.EffectiveModel()}, nil
}

// TranslatePlayersCN batch-translates football player names into standard Chinese sports media names.
func (c *LLMClient) TranslatePlayersCN(ctx context.Context, s LLMSettings, names []string) (map[string]string, error) {
	return c.TranslateSportsTermsCN(ctx, s, "player", names)
}

// TranslateSportsTermsCN batch-translates football entities (team | player | venue | referee) into standard Chinese sports media names.
func (c *LLMClient) TranslateSportsTermsCN(ctx context.Context, s LLMSettings, category string, names []string) (map[string]string, error) {
	if !s.Ready() || len(names) == 0 {
		return nil, nil
	}
	var roleHint string
	switch category {
	case "team":
		roleHint = "请将输入的英文足球俱乐部名称批量翻译为懂球帝/中国体彩官方标准中文简称（简洁准确，一般 2~6 个汉字，绝不保留英文字母，例如 Hertha -> 柏林赫塔，Magdeburg -> 马格德堡，Wolfsburg -> 沃尔夫斯堡，Kaiserslautern -> 凯泽斯劳滕，Bochum -> 波鸿，Cottbus -> 科特布斯，Greuther Furth -> 菲尔特，Leverkusen -> 勒沃库森，Freiburg -> 弗赖堡）。"
	case "venue":
		roleHint = "请将输入的英文足球场及城市名称批量翻译为中文标准体育媒体译名（例如 Allianz Arena · München -> 安联球场 · 慕尼黑，Stadio Benito Stirpe · Frosinone -> 贝尼托·斯蒂尔佩球场 · 弗洛西诺内，Vitality Stadium · Bournemouth -> 活力球场 · 伯恩茅斯，Elland Road · Leeds -> 埃兰路球场 · 利兹）。"
	case "referee":
		roleHint = "请将输入的英文足球主裁判姓名批量翻译为中文标准译名（绝不保留英文字母，例如 Simone Sozza -> 西蒙尼·索扎，Timo Gerach -> 蒂莫·格拉赫，Thomas Bramall -> 托马斯·布拉莫尔，Craig Pawson -> 克雷格·鲍森）。"
	default:
		roleHint = "请将输入的英文球员姓名批量翻译为懂球帝/直播吧标准中文足球译名（简洁准确，绝不保留英文字母或首字母缩写，例如 H. Kane -> 哈里·凯恩，J. Kimmich -> 基米希，D. Birligea -> 比尔利杰亚，M. Zaccagni -> 扎卡尼，L. Palmisani -> 帕尔米萨尼）。"
	}
	sysPrompt := "你是专业中文足球资料编辑。" + roleHint + "严格输出 JSON 对象，键为输入原文（逐字保持原键），值为纯中文译名，不要输出任何额外说明。"
	b, _ := json.Marshal(names)
	content, _, err := c.callTextCompletionWithLimit(ctx, s, sysPrompt, "请翻译以下列表为纯中文译名 JSON 对象：\n"+string(b), true, 3072)
	if err != nil {
		return nil, err
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(cleanJSONFence(content)), &out); err != nil {
		return nil, err
	}
	clean := map[string]string{}
	for k, v := range out {
		v = strings.TrimSpace(v)
		if v != "" {
			clean[k] = v
		}
	}
	return clean, nil
}
