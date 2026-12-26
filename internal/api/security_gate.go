package api

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"pitchlab/internal/strictcodec"
)

// Application-layer intrusion prevention, strict security headers, same-origin
// CSRF enforcement, and anti-flood rate limiting woven directly into api.Server.
//
// Security rationale: protects the web terminal and administrative API against
// XSS, clickjacking, MIME sniffing, host-header injection, SQL/script payload
// injection, prototype pollution, and credential-stuffing floods.

const (
	strictCSPPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; media-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'"
	maxBodyInspect  = 4 << 20
	rateLimitWindow = time.Minute
	rateLimitMaxReq = 360
)

var (
	forbiddenPathFragments = []string{
		"..", "%2e%2e", "\\", "\x00", "/.git", "/.env", "/etc/passwd", "/proc/", "wp-admin", "phpinfo",
	}
	forbiddenPayloadTokens = []string{
		"<script", "</script", "javascript:", "onerror=", "onload=", "eval(",
		"union select", "union all select", "drop table", "delete from", "insert into",
		"waitfor delay", "benchmark(", "pg_sleep(", "__proto__", "constructor.prototype",
	}
)

type ipWindowLimiter struct {
	mu      sync.Mutex
	buckets map[string][]time.Time
}

func newIPWindowLimiter() *ipWindowLimiter {
	return &ipWindowLimiter{buckets: make(map[string][]time.Time)}
}

func (l *ipWindowLimiter) allow(ip string, now time.Time) bool {
	if ip == "" {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-rateLimitWindow)
	entries := l.buckets[ip]
	kept := entries[:0]
	for _, ts := range entries {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= rateLimitMaxReq {
		l.buckets[ip] = kept
		return false
	}
	l.buckets[ip] = append(kept, now)
	return true
}

func applySecurityHeaders(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", strictCSPPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("X-XSS-Protection", "1; mode=block")
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains; preload")
	}
}

func hasControlBytes(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == 0 || (b < 0x20 && b != '\t') || b == 0x7f {
			return true
		}
	}
	return false
}

func containsIntrusionSignature(raw string) bool {
	low := strings.ToLower(raw)
	for _, tok := range forbiddenPayloadTokens {
		if strings.Contains(low, tok) {
			return true
		}
	}
	return false
}

// inspectInboundSecurity executes synchronous intrusion-detection and CSRF
// origin checks before routing any request to a product or admin handler.
func (s *Server) inspectInboundSecurity(w http.ResponseWriter, r *http.Request) bool {
	// 1. Reject control bytes / null bytes / host-header injection.
	if hasControlBytes(r.URL.Path) || hasControlBytes(r.URL.RawQuery) || hasControlBytes(r.Host) || strings.ContainsAny(r.Host, " \t/@\\") {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "code": "SECURITY_HEADER_REJECTED", "msg": "非法请求头或协议控制字符",
		})
		return false
	}

	// 2. Reject path traversal, sensitive file probing, & embedded OWASP CRS signatures.
	lowURI := strings.ToLower(r.URL.RequestURI())
	for _, bad := range forbiddenPathFragments {
		if strings.Contains(lowURI, bad) {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"ok": false, "code": "SECURITY_PATH_BLOCKED", "msg": "请求路径命中安全防护规则",
			})
			return false
		}
	}
	if _, matched := matchEmbeddedCRSSignature(r); matched {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"ok": false, "code": "SECURITY_CRS_BLOCKED", "msg": "请求命中 OWASP CRS 安全防护规则",
		})
		return false
	}

	// 3. Reject query-string injection payloads.
	if r.URL.RawQuery != "" {
		decodedQ, err := url.QueryUnescape(r.URL.RawQuery)
		if err != nil {
			decodedQ = r.URL.RawQuery
		}
		if containsIntrusionSignature(decodedQ) || containsIntrusionSignature(r.URL.RawQuery) {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"ok": false, "code": "SECURITY_PAYLOAD_BLOCKED", "msg": "请求参数包含非法注入特征",
			})
			return false
		}
	}

	// 4. Same-origin CSRF check on browser state-changing requests (skip payment webhooks).
	if (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodDelete) &&
		!strings.HasPrefix(r.URL.Path, "/api/pay/callback/") {
		if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" && r.Host != "" {
			u, err := url.Parse(origin)
			if err != nil || !strings.EqualFold(u.Host, r.Host) {
				writeJSON(w, http.StatusForbidden, map[string]any{
					"ok": false, "code": "CSRF_ORIGIN_MISMATCH", "msg": "跨站请求来源校验失败",
				})
				return false
			}
		} else if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" && r.Host != "" {
			u, err := url.Parse(ref)
			if err != nil || !strings.EqualFold(u.Host, r.Host) {
				writeJSON(w, http.StatusForbidden, map[string]any{
					"ok": false, "code": "CSRF_REFERER_MISMATCH", "msg": "跨站来源校验失败",
				})
				return false
			}
		}
	}

	// 5. Sliding-window anti-flood protection per peer IP.
	if s.limiter != nil && !s.limiter.allow(clientIP(r), time.Now()) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"ok": false, "code": "RATE_LIMIT_EXCEEDED", "msg": "请求频率超出安全阈值，请稍后再试",
		})
		return false
	}

	// 6. Inspect JSON request bodies for injection signatures & canonical RFC 8259 syntax.
	if r.Body != nil && (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodDelete) &&
		!strings.HasPrefix(r.URL.Path, "/api/pay/callback/") {
		raw, err := io.ReadAll(io.LimitReader(r.Body, maxBodyInspect+1))
		_ = r.Body.Close()
		if err != nil || len(raw) > maxBodyInspect {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
				"ok": false, "code": "SECURITY_BODY_TOO_LARGE", "msg": "请求体超出安全大小上限",
			})
			return false
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		if len(bytes.TrimSpace(raw)) > 0 {
			if containsIntrusionSignature(string(raw)) {
				writeJSON(w, http.StatusForbidden, map[string]any{
					"ok": false, "code": "SECURITY_PAYLOAD_BLOCKED", "msg": "请求内容触发安全防护拦截",
				})
				return false
			}
			ct := strings.ToLower(r.Header.Get("Content-Type"))
			if strings.Contains(ct, "application/json") || (ct == "" && (bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) || bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")))) {
				if err := strictcodec.ValidateCanonicalJSON(raw); err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]any{
						"ok": false, "code": "STRICT_JSON_REJECTED", "msg": "请求 JSON 格式未通过规范完整性校验",
					})
					return false
				}
			}
		}
	}
	return true
}
