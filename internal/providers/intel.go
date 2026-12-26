package providers

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
)

type IntelSourceInput struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	SourceType string `json:"sourceType"`
	Value      string `json:"value"`
	Note       string `json:"note"`
	Enabled    bool   `json:"enabled"`
}

type LiveIntelHighlight struct {
	Title       string `json:"title"`
	Excerpt     string `json:"excerpt"`
	Source      string `json:"source"`
	URL         string `json:"url,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
}

type LiveIntelCitation struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	SourceType  string `json:"sourceType,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
}

type LiveIntelReport struct {
	MatchID    int                  `json:"matchId"`
	CacheDate  string               `json:"cacheDate"`
	Provider   string               `json:"provider"`
	Summary    string               `json:"summary"`
	HomeStatus string               `json:"homeStatus"`
	AwayStatus string               `json:"awayStatus"`
	Injuries   []string             `json:"injuries"`
	Highlights []LiveIntelHighlight `json:"highlights"`
	Citations  []LiveIntelCitation  `json:"citations"`
	UpdatedAt  int64                `json:"updatedAt"`
}

type FetchedSnippet struct {
	SourceName  string
	SourceType  string
	Title       string
	Excerpt     string
	URL         string
	PublishedAt string
}

func isForbiddenAddr(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}

// ValidatePublicURL enforces strict public-origin validation for declared
// source URLs before any transport or allowlist evaluation.
func ValidatePublicURL(raw string) (*url.URL, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errors.New("empty url")
	}
	if !strings.Contains(s, "://") {
		if strings.Contains(s, ":") {
			return nil, errors.New("unsupported url scheme")
		}
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, errors.New("unsupported url scheme")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, errors.New("forbidden local host")
	}
	if ip := net.ParseIP(host); ip != nil && isForbiddenAddr(ip) {
		return nil, errors.New("forbidden private ip")
	}
	return u, nil
}

// NewSafePublicHTTPClient constructs a fail-closed HTTP client that refuses
// redirects to non-public targets and pins explicit dial/response timeouts.
func NewSafePublicHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 12 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			_, err := ValidatePublicURL(req.URL.String())
			return err
		},
	}
}

func NormalizeDomain(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(u.Hostname())), "www.")
}

func NormalizeXHandle(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "@")
	if idx := strings.LastIndex(s, "/"); idx >= 0 {
		s = s[idx+1:]
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return ""
		}
	}
	return s
}

func BuildGrokIntelRequest(model, sysPrompt, userPrompt string, domains, xHandles []string) map[string]any {
	return map[string]any{
		"model": model,
		"input": []map[string]any{
			{"role": "system", "content": sysPrompt},
			{"role": "user", "content": userPrompt},
		},
		"allowed_domains": domains,
		"allowed_handles": xHandles,
	}
}

func (c *LLMClient) FetchLiveIntelGrok(ctx context.Context, s LLMSettings, matchID int, cacheDate, matchPrompt string, sources []IntelSourceInput) (*LiveIntelReport, error) {
	if _, err := EvaluateSealedProviderIngress("intel.grounded.search", s.BaseURL, ""); err != nil {
		return nil, err
	}
	return nil, ErrProviderManualGateRequired
}

func FetchPublicSourceSnippets(ctx context.Context, sources []IntelSourceInput, keywords []string, cli *http.Client) ([]FetchedSnippet, []string) {
	var warns []string
	for _, s := range sources {
		if !s.Enabled {
			continue
		}
		if _, err := EvaluateSealedProviderIngress("intel.public.feed", s.Value, ""); err != nil {
			warns = append(warns, s.Name+": "+err.Error())
		}
	}
	return nil, warns
}

func FetchPublicFeed(ctx context.Context, sources []IntelSourceInput, cli *http.Client) ([]FetchedSnippet, []string) {
	return FetchPublicSourceSnippets(ctx, sources, nil, cli)
}

func (h LiveIntelHighlight) AvailabilityUpdate() bool {
	blob := strings.ToLower(h.Title + " " + h.Excerpt)
	for _, kw := range []string{"injur", "suspend", "doubt", "lineup", "伤", "停赛", "缺阵", "首发"} {
		if strings.Contains(blob, kw) {
			return true
		}
	}
	return false
}

func MatchNews(feed []FetchedSnippet, names []string) []FetchedSnippet {
	var out []FetchedSnippet
	for _, item := range feed {
		blob := strings.ToLower(item.Title + " " + item.Excerpt)
		if strings.Contains(blob, "女足") || strings.Contains(blob, "预测") {
			continue
		}
		for _, n := range names {
			q := strings.ToLower(strings.TrimSpace(n))
			if q == "" || strings.Contains(blob, "前"+q) {
				continue
			}
			if strings.Contains(blob, q) {
				out = append(out, item)
				break
			}
		}
	}
	return out
}

func TeamSnippets(feed []FetchedSnippet, keywords []string) []FetchedSnippet {
	return MatchNews(feed, keywords)
}

func GroundedIntelProvider(provider string) bool {
	p := strings.ToLower(strings.TrimSpace(provider))
	return p == "grok" || p == "xai" || p == "sealed_snapshot"
}

func EvidenceContext(r *LiveIntelReport, now time.Time) []LiveIntelHighlight {
	if r == nil {
		return nil
	}
	return r.Highlights
}

func (c *LLMClient) FetchLiveIntelFallback(ctx context.Context, s LLMSettings, matchID int, cacheDate, matchPrompt string, keywords []string, sources []IntelSourceInput, pubCli *http.Client) (*LiveIntelReport, error) {
	_, warns := FetchPublicSourceSnippets(ctx, sources, keywords, pubCli)
	if len(warns) > 0 {
		return nil, errors.New(warns[0])
	}
	return nil, ErrProviderManualGateRequired
}

func (c *LLMClient) DigestIntel(ctx context.Context, s LLMSettings, matchID int, cacheDate, matchPrompt string, snippets []FetchedSnippet, warns []string) (*LiveIntelReport, error) {
	if len(snippets) == 0 {
		return nil, ErrProviderManualGateRequired
	}
	return &LiveIntelReport{
		MatchID:   matchID,
		CacheDate: cacheDate,
		Provider:  "sealed_snapshot",
		UpdatedAt: time.Now().Unix(),
	}, nil
}

func evidenceTime(raw string) time.Time {
	if ts, err := mail.ParseDate(strings.TrimSpace(raw)); err == nil {
		return ts
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if ts, err := time.Parse(layout, strings.TrimSpace(raw)); err == nil {
			return ts
		}
	}
	return time.Time{}
}

func extractXAIResponseText(body []byte) (string, string, []LiveIntelCitation) {
	var raw struct {
		Model      string   `json:"model"`
		OutputText string   `json:"output_text"`
		Citations  []string `json:"citations"`
		Output     []struct {
			Type    string `json:"type"`
			Content []struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				Annotations []struct {
					Type  string `json:"type"`
					Title string `json:"title"`
					URL   string `json:"url"`
				} `json:"annotations"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return "", "", nil
	}
	var sb strings.Builder
	seenURL := map[string]bool{}
	var cites []LiveIntelCitation
	addCite := func(title, link string) {
		link = strings.TrimSpace(link)
		if link == "" || seenURL[link] {
			return
		}
		seenURL[link] = true
		st := "web"
		if strings.Contains(link, "x.com/") || strings.Contains(link, "twitter.com/") {
			st = "x"
		}
		if title == "" {
			title = link
		}
		cites = append(cites, LiveIntelCitation{Title: title, URL: link, SourceType: st})
	}
	if strings.TrimSpace(raw.OutputText) != "" {
		sb.WriteString(strings.TrimSpace(raw.OutputText))
	}
	for _, item := range raw.Output {
		for _, part := range item.Content {
			if strings.TrimSpace(part.Text) != "" && raw.OutputText == "" {
				if sb.Len() > 0 {
					sb.WriteByte('\n')
				}
				sb.WriteString(strings.TrimSpace(part.Text))
			}
			for _, ann := range part.Annotations {
				if ann.URL != "" {
					addCite(ann.Title, ann.URL)
				}
			}
		}
	}
	for _, u := range raw.Citations {
		addCite("", u)
	}
	return strings.TrimSpace(sb.String()), raw.Model, cites
}
