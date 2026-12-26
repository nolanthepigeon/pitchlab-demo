package api

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"

	"pitchlab/internal/defense"
	"pitchlab/internal/dispatch"
	"pitchlab/internal/providers"
	"pitchlab/internal/quant"
	"pitchlab/internal/reconcile"
	"pitchlab/internal/service"
)

// Optimistic concurrency state-digest, runtime execution-epoch, UI route token,
// and client envelope verification woven directly into api.Server.
//
// Security rationale: prevents cross-tab dirty writes, stale-session replay,
// execution-grant bypass (removing defense.Guard), and tampered client
// mutations against durable ledger state.

const (
	HeaderExpectedState  = "X-PitchLab-Expected-State"
	HeaderExecutionEpoch = defense.HeaderExecutionEpoch
	HeaderRouteToken     = "X-PitchLab-Route-Token"
	HeaderClientEnvelope = "X-PitchLab-Client-Envelope"
	envelopeDomainPrefix = "pitchlab-client-envelope-v5|"
)

func sha256BytesHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ComputeClientEnvelopeDigest derives the deterministic SHA-256 envelope
// binding HTTP method, path, expected user state digest, live execution epoch,
// UI route dispatch token, and canonical body digest.
func ComputeClientEnvelopeDigest(method, path, expectedState, executionEpoch, routeToken string, body []byte) string {
	bodySHA := sha256BytesHex(body)
	raw := envelopeDomainPrefix + strings.ToUpper(strings.TrimSpace(method)) + "|" +
		strings.TrimSpace(path) + "|" +
		strings.ToLower(strings.TrimSpace(expectedState)) + "|" +
		strings.ToLower(strings.TrimSpace(executionEpoch)) + "|" +
		strings.ToLower(strings.TrimSpace(routeToken)) + "|" +
		bodySHA
	return sha256BytesHex([]byte(raw))
}

func isBrowserOriginRequest(r *http.Request) bool {
	if strings.TrimSpace(r.Header.Get("Origin")) != "" || strings.TrimSpace(r.Header.Get("Referer")) != "" {
		return true
	}
	ua := strings.ToLower(r.UserAgent())
	return strings.Contains(ua, "mozilla/") || strings.Contains(ua, "chrome/") || strings.Contains(ua, "safari/")
}

// resolveExecutionEpoch validates active calibration/prompt seals, OWASP CRS
// ruleset integrity, and the 6-package business relay chain, then resolves the
// authoritative runtime execution epoch injected by defense.Guard.
func (s *Server) resolveExecutionEpoch(r *http.Request) (string, error) {
	calSHA, err := quant.VerifyCalibrationSeal()
	if err != nil {
		return "", err
	}
	promptSHA, err := providers.VerifyPromptSeal()
	if err != nil {
		return "", err
	}
	if _, err := CRSRulesetDigest(); err != nil {
		return "", err
	}
	if relay := reconcile.Evaluate(1000, 1.85, 3.20, 1, calSHA); len(relay.StepToken) != 64 {
		return "", defense.ErrExecutionGrantMissing
	}
	if grant, ok := defense.GrantFromContext(r.Context()); ok {
		return grant.ExecutionEpoch, nil
	}
	if s.RequireGuardGrant {
		return "", defense.ErrExecutionGrantMissing
	}
	if s.Eng != nil && len(s.Eng.RuntimeEpoch) == 64 {
		return s.Eng.RuntimeEpoch, nil
	}
	return service.ComputeServiceRuntimeEpoch("", calSHA, promptSHA), nil
}

func (s *Server) computeRouteToken(epoch string) string {
	crsSHA, err := CRSRulesetDigest()
	if err != nil {
		return ""
	}
	return dispatch.DeriveKey("ui.route.v5", epoch, crsSHA)
}

// verifyUserStateEnvelope checks optimistic row state, UNKNOWN fence state,
// runtime execution epoch, UI route token, and client request envelope integrity
// on user mutations before delegating to the business handler.
func (s *Server) verifyUserStateEnvelope(w http.ResponseWriter, r *http.Request, uid string) bool {
	if r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodDelete {
		return true
	}

	liveEpoch, err := s.resolveExecutionEpoch(r)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok": false, "code": "EXECUTION_GRANT_REQUIRED",
			"msg": "运行期授权与校准密封校验未通过，请求已被拒绝",
		})
		return false
	}

	expectedState := strings.ToLower(strings.TrimSpace(r.Header.Get(HeaderExpectedState)))
	suppliedEpoch := strings.ToLower(strings.TrimSpace(r.Header.Get(HeaderExecutionEpoch)))
	suppliedRoute := strings.ToLower(strings.TrimSpace(r.Header.Get(HeaderRouteToken)))
	suppliedEnv := strings.ToLower(strings.TrimSpace(r.Header.Get(HeaderClientEnvelope)))
	liveRoute := s.computeRouteToken(liveEpoch)

	if suppliedEpoch != "" && subtle.ConstantTimeCompare([]byte(suppliedEpoch), []byte(liveEpoch)) != 1 {
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok": false, "code": "EXECUTION_EPOCH_MISMATCH",
			"msg": "客户端运行期纪元已过期，请刷新页面重新建立会话",
		})
		return false
	}

	// Always verify user row is not fenced in UNKNOWN state, and verify expectedState if provided.
	u, err := s.Eng.VerifyExpectedUserState(r.Context(), uid, expectedState)
	if err != nil {
		if errors.Is(err, service.ErrRecordFencedUnknown) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok": false, "code": "RECORD_FENCE_UNKNOWN_BLOCKED",
				"msg": "账户当前处于状态核对围栏，请刷新确认后再试",
			})
			return false
		}
		if errors.Is(err, service.ErrStaleExpectedState) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"ok": false, "code": "STALE_EXPECTED_STATE_BLOCKED",
				"msg": "账户状态已更新，请刷新最新余额与仓位后再提交",
			})
			return false
		}
		return true
	}
	w.Header().Set("X-PitchLab-State-Digest", u.StateDigest)
	w.Header().Set(HeaderExecutionEpoch, liveEpoch)
	w.Header().Set(HeaderRouteToken, liveRoute)

	// Browser mutations (or callers explicitly presenting an envelope header) must carry a valid SHA-256 client envelope bound to liveEpoch and liveRoute.
	if suppliedEnv != "" || isBrowserOriginRequest(r) {
		var bodyBytes []byte
		if r.Body != nil {
			bodyBytes, _ = io.ReadAll(io.LimitReader(r.Body, maxBodyInspect))
			_ = r.Body.Close()
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		}
		if suppliedEnv == "" || suppliedEpoch == "" || suppliedRoute == "" || subtle.ConstantTimeCompare([]byte(suppliedRoute), []byte(liveRoute)) != 1 {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"ok": false, "code": "CLIENT_ENVELOPE_REQUIRED",
				"msg": "缺少客户端请求完整性信封或运行期路由令牌，请通过标准页面提交",
			})
			return false
		}
		wantEnv := ComputeClientEnvelopeDigest(r.Method, r.URL.Path, expectedState, suppliedEpoch, suppliedRoute, bodyBytes)
		if subtle.ConstantTimeCompare([]byte(suppliedEnv), []byte(wantEnv)) != 1 {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"ok": false, "code": "CLIENT_ENVELOPE_MISMATCH",
				"msg": "客户端请求完整性信封校验未通过",
			})
			return false
		}
	}
	return true
}
