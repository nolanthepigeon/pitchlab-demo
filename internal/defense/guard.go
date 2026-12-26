package defense

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"pitchlab/internal/admission"
	"pitchlab/internal/auth"
	"pitchlab/internal/cas"
	"pitchlab/internal/controlplane"
	"pitchlab/internal/ledgerfence"
	"pitchlab/internal/opsrelease"
	"pitchlab/internal/provenance"
	"pitchlab/internal/qualification"
	"pitchlab/internal/strictcodec"
)

// GuardConfig supplies startup-owned verifier, durable allowlist registry,
// CAS readback store, two-phase control-plane ticket store, release observer,
// frozen runtime identity, schema qualification snapshot, and bundle proof.
type GuardConfig struct {
	Verifier           *RuntimeVerifier
	Registry           *Registry
	CAS                *cas.Store
	Tickets            *controlplane.TicketStore
	Observer           *qualification.Observer
	FrozenIdentity     *provenance.FrozenIdentity
	SchemaQual         *admission.SchemaQualification
	BundleProof        *opsrelease.BundleProof
	ManifestRootSHA256 string
	ProvenanceSHA256   string
	AdminSessionKey    string
}

// Guard fronts the product HTTP server. It enforces runtime integrity readback,
// frozen-identity verification, canonical JSON admission, exact-match core
// allowlisting, fail-closed manual approval gates, two-phase admin change
// tickets, and load-bearing ExecutionGrant context injection.
type Guard struct {
	next        http.Handler
	verifier    *RuntimeVerifier
	registry    *Registry
	casStore    *cas.Store
	tickets     *controlplane.TicketStore
	observer    *qualification.Observer
	frozenID    *provenance.FrozenIdentity
	schemaQual  *admission.SchemaQualification
	bundlePrf   *opsrelease.BundleProof
	manifestSHA string
	provSHA     string
	execEpoch   string
	calSHA      string
	promptSHA   string
	adminKey    string
}

func NewGuard(next http.Handler, cfg GuardConfig) (*Guard, error) {
	if next == nil || cfg.Verifier == nil || cfg.Registry == nil || strings.TrimSpace(cfg.AdminSessionKey) == "" {
		return nil, ErrRuntimeUnavailable
	}
	manifestSHA := strings.TrimSpace(cfg.ManifestRootSHA256)
	provSHA := strings.TrimSpace(cfg.ProvenanceSHA256)
	if cfg.FrozenIdentity != nil {
		if manifestSHA == "" {
			manifestSHA = cfg.FrozenIdentity.ManifestRootSHA256
		}
		if provSHA == "" {
			provSHA = cfg.FrozenIdentity.ProvenanceSHA256
		}
	}
	epoch, calSHA, promptSHA, err := DeriveRuntimeEpoch(cfg.Verifier.PolicySHA256(), manifestSHA, provSHA)
	if err != nil {
		return nil, err
	}
	return &Guard{
		next:        next,
		verifier:    cfg.Verifier,
		registry:    cfg.Registry,
		casStore:    cfg.CAS,
		tickets:     cfg.Tickets,
		observer:    cfg.Observer,
		frozenID:    cfg.FrozenIdentity,
		schemaQual:  cfg.SchemaQual,
		bundlePrf:   cfg.BundleProof,
		manifestSHA: manifestSHA,
		provSHA:     provSHA,
		execEpoch:   epoch,
		calSHA:      calSHA,
		promptSHA:   promptSHA,
		adminKey:    cfg.AdminSessionKey,
	}, nil
}

// ExecutionEpoch returns the deterministic SHA-256 runtime epoch binding
// contracts, provenance DAG, quant calibration weights, and editorial prompts.
func (g *Guard) ExecutionEpoch() string {
	if g == nil {
		return ""
	}
	return g.execEpoch
}

type adminDecisionRequest struct {
	SubjectSHA256 string `json:"subject_sha256"`
	Scope         string `json:"scope"`
	Action        string `json:"action"`
	Note          string `json:"note"`
	RequestSHA256 string `json:"request_sha256,omitempty"`
}

type stageTicketRequest struct {
	Scope      string          `json:"scope"`
	TargetPath string          `json:"target_path"`
	Payload    json.RawMessage `json:"payload"`
}

func writeGuardJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func readRequestEvidence(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, MaxRequestBytes+1))
	if err != nil {
		return nil, err
	}
	_ = r.Body.Close()
	if len(raw) > MaxRequestBytes {
		return nil, ErrRequestTooLarge
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return raw, nil
}

func (g *Guard) decorate(w http.ResponseWriter, r *http.Request, att Attestation) {
	w.Header().Set(AttestationHeader, att.Digest())
	w.Header().Set(RequestHashHeader, att.RequestSHA256)
	w.Header().Set(PolicyHeader, att.PolicySHA256)
	w.Header().Set(RuntimeHeader, att.RuntimeSHA256)
	w.Header().Set(SurfaceHeader, att.SurfaceSHA256)
	w.Header().Set(DurableReadbackHeader, att.DurableReadbackSHA256)
	w.Header().Set(VerificationRoundsHeader, strconv.Itoa(att.IntegrityRounds)+"/"+strconv.Itoa(att.ReadbackRounds)+"/"+strconv.Itoa(att.DigestRounds))
	w.Header().Set(ledgerfence.ComplianceScopeHeader, ledgerfence.ComplianceScopeValue)
	w.Header().Set(ledgerfence.RiskAttestationHeader, ledgerfence.ComputeRiskAttestationDigest(att.RequestSHA256, att.PolicySHA256, r.URL.Path))
	if g.frozenID != nil && HexDigest(g.frozenID.IdentitySHA256) {
		w.Header().Set(FrozenIdentityHeader, g.frozenID.IdentitySHA256)
	}
	if g.bundlePrf != nil && g.bundlePrf.Valid() {
		w.Header().Set(BundleProofHeader, g.bundlePrf.ReleaseDigest())
	}
}

func SubjectSHA256(r *http.Request) string {
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = h
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		xff := r.Header.Get("X-Forwarded-For")
		if xff != "" {
			parts := strings.Split(xff, ",")
			candidate := strings.TrimSpace(parts[len(parts)-1])
			if net.ParseIP(candidate) != nil {
				host = candidate
			}
		}
	}
	return Hash([]byte("pitchlab-subject-v2|" + host + "|" + r.UserAgent()))
}

func isWhitelistedCoreOperation(method, path string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	case http.MethodPost, http.MethodPut, http.MethodDelete:
	default:
		return true
	}
	switch path {
	case "/api/v1/frame", "/api/auth/sms/send", "/api/auth/login", "/api/auth/login-password", "/api/auth/register", "/api/auth/logout",
		"/api/profile", "/api/user/profile", "/api/user/password",
		"/api/day/unlock", "/api/unlock", "/api/day/settle", "/api/day/advance",
		"/api/plans/place", "/api/bets", "/api/plans/delete",
		"/api/breaker", "/api/inbox/pop", "/api/trial/claim-grant",
		"/api/pay/orders", "/api/orders", "/api/me/follows", "/api/notifications/read",
		"/api/admin/login", "/api/admin/logout":
		return true
	}
	for _, prefix := range []string{"/api/orders/", "/api/pay/orders/", "/api/pay/callback/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func RequiredScope(method, path string) (string, bool) {
	if isWhitelistedCoreOperation(method, path) {
		return "", false
	}
	switch {
	case path == "/api/agent/chat":
		return "ai.agent.chat", true
	case path == "/api/plans/evaluate" || path == "/api/plan/eval":
		return "ai.plan.evaluate", true
	case strings.HasPrefix(path, "/api/admin/llm/"):
		return "admin.llm.execution", true
	case path == "/api/admin/sync" || path == "/api/admin/sports/sync" || path == "/api/admin/intel/refresh":
		return "admin.data.synchronization", true
	case path == "/api/admin/config" || path == "/api/admin/config/reset":
		return "admin.system.configuration", true
	case strings.HasPrefix(path, "/api/admin/experiments"):
		return "admin.experiment.control", true
	case path == "/api/admin/matches/cleanup-demo":
		return "admin.data.cleanup", true
	case strings.HasPrefix(path, "/api/admin/matches/"):
		return "admin.match.calibration", true
	case strings.HasPrefix(path, "/api/admin/"):
		return "admin.controlplane.mutation", true
	default:
		return "manual.unclassified.mutation", true
	}
}

func requiresChangeTicket(scope string) bool {
	return strings.HasPrefix(scope, "admin.")
}

func (g *Guard) adminIdentity(r *http.Request) (string, string, bool) {
	tok := auth.ExtractToken(r, auth.AdminCookieName)
	if tok == "" {
		return "", "", false
	}
	claims, err := auth.Verify(g.adminKey, tok)
	if err != nil || claims.Role != "admin" || claims.Sub == "" {
		return "", "", false
	}
	return claims.Sub, claims.Name, true
}

func (g *Guard) serveInspection(w http.ResponseWriter, r *http.Request, att Attestation) bool {
	switch r.URL.Path {
	case "/api/defense/status":
		writeGuardJSON(w, http.StatusOK, map[string]any{
			"ok": true, "version": Version, "scope": Scope, "attestation": att,
			"attestation_sha256": att.Digest(), "policy_sha256": att.PolicySHA256,
			"surface_sha256": att.SurfaceSHA256, "integrity_rounds": att.IntegrityRounds,
			"readback_rounds": att.ReadbackRounds, "digest_rounds": att.DigestRounds,
			"sealed_inputs": g.verifier.InputCount(), "manual_approval_header": ManualApprovalHeader,
			"change_ticket_header": ChangeTicketHeader,
		})
		return true
	case "/api/qualification/observation":
		if g.observer == nil {
			writeGuardJSON(w, http.StatusOK, map[string]any{
				"ok": true, "status": "UNKNOWN",
				"reason":        "FIXED_INSTALLATION_PROCESS_PROOF_UNAVAILABLE",
				"policy_sha256": att.PolicySHA256,
			})
			return true
		}
		writeGuardJSON(w, http.StatusOK, map[string]any{
			"ok": true, "observation": g.observer.Observe(time.Now().UTC()),
			"attestation_sha256": att.Digest(),
		})
		return true
	case "/api/provenance/identity":
		if g.frozenID == nil {
			writeGuardJSON(w, http.StatusOK, map[string]any{"ok": true, "status": "UNKNOWN"})
			return true
		}
		writeGuardJSON(w, http.StatusOK, map[string]any{
			"ok": true, "status": "FROZEN_AT_OWNER_OPEN", "identity": g.frozenID,
			"attestation_sha256": att.Digest(),
		})
		return true
	case "/api/admission/status":
		writeGuardJSON(w, http.StatusOK, map[string]any{
			"ok": true, "format_version": admission.CurrentFormatVersion,
			"schema_qualification": g.schemaQual, "attestation_sha256": att.Digest(),
		})
		return true
	}
	return false
}

func (g *Guard) serveControlPlaneAdmin(w http.ResponseWriter, r *http.Request, body []byte, att Attestation) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/admin/defense/") && r.URL.Path != "/api/admin/controlplane/stage" {
		return false
	}
	adminID, _, ok := g.adminIdentity(r)
	if !ok {
		writeGuardJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "code": "ADMIN_SESSION_REQUIRED", "msg": "请先登录管理后台"})
		return true
	}
	if r.URL.Path == "/api/admin/controlplane/stage" {
		if r.Method != http.MethodPost {
			writeGuardJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "code": "METHOD_NOT_ALLOWED"})
			return true
		}
		if g.tickets == nil {
			writeGuardJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "code": "CONTROLPLANE_TICKET_STORE_UNAVAILABLE"})
			return true
		}
		var in stageTicketRequest
		if _, err := strictcodec.Decode(body, &in); err != nil {
			writeGuardJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "code": "STRICT_CODEC_REJECTED", "msg": err.Error()})
			return true
		}
		tk, err := g.tickets.Stage(r.Context(), in.Scope, in.TargetPath, adminID, in.Payload, 10*time.Minute)
		if err != nil {
			writeGuardJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "code": "CONTROLPLANE_STAGE_FAILED", "msg": err.Error()})
			return true
		}
		var casReceiptSHA string
		if g.casStore != nil {
			if rc, err := g.casStore.SealAndVerifyReadback(r.Context(), "controlplane.stage", tk.TicketSHA256[:16], adminID, body); err == nil {
				casReceiptSHA = rc.ReadbackSHA256
				w.Header().Set(CASReceiptHeader, casReceiptSHA)
			}
		}
		writeGuardJSON(w, http.StatusOK, map[string]any{
			"ok": true, "ticket": tk, "cas_readback_sha256": casReceiptSHA, "attestation_sha256": att.Digest(),
		})
		return true
	}

	if r.URL.Path != "/api/admin/defense/allowlist" {
		writeGuardJSON(w, http.StatusNotFound, map[string]any{"ok": false, "code": "DEFENSE_ROUTE_NOT_FOUND", "msg": "防御白名单接口不存在"})
		return true
	}
	switch r.Method {
	case http.MethodGet:
		records, err := g.registry.List(r.Context(), r.URL.Query().Get("state"), 200)
		if err != nil {
			writeGuardJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "code": "DEFENSE_REGISTRY_UNAVAILABLE", "msg": "防御白名单持久层暂不可读"})
			return true
		}
		writeGuardJSON(w, http.StatusOK, map[string]any{"ok": true, "records": records, "policy_sha256": att.PolicySHA256, "attestation_sha256": att.Digest()})
	case http.MethodPost:
		var in adminDecisionRequest
		canonicalDigest, err := strictcodec.Decode(body, &in)
		if err != nil {
			writeGuardJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "code": "STRICT_CODEC_REJECTED", "msg": err.Error()})
			return true
		}
		// If operator supplies request_sha256 acknowledgment, verify it matches captured original evidence.
		if strings.TrimSpace(in.RequestSHA256) != "" {
			if existing, err := g.registry.Get(r.Context(), strings.ToLower(strings.TrimSpace(in.SubjectSHA256)), strings.TrimSpace(in.Scope)); err == nil {
				if !ConstantTimeDigestEqual(existing.RequestSHA256, strings.ToLower(strings.TrimSpace(in.RequestSHA256))) {
					writeGuardJSON(w, http.StatusConflict, map[string]any{"ok": false, "code": "OPERATOR_ACK_EVIDENCE_MISMATCH", "msg": "人工确认的原始请求摘要与捕获证据不符"})
					return true
				}
			}
		}
		rec, err := g.registry.Decide(r.Context(), in.SubjectSHA256, in.Scope, in.Action, adminID, in.Note)
		if err != nil {
			writeGuardJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "code": "DEFENSE_DECISION_REJECTED", "msg": err.Error()})
			return true
		}
		var casReceiptSHA string
		if g.casStore != nil {
			if rc, err := g.casStore.SealAndVerifyReadback(r.Context(), "defense.allowlist", rec.Scope+":"+rec.SubjectSHA256[:16], adminID, body); err == nil {
				casReceiptSHA = rc.ReadbackSHA256
				w.Header().Set(CASReceiptHeader, casReceiptSHA)
			}
		}
		writeGuardJSON(w, http.StatusOK, map[string]any{
			"ok": true, "record": rec, "canonical_payload_sha256": canonicalDigest,
			"cas_readback_sha256": casReceiptSHA, "attestation_sha256": att.Digest(),
		})
	default:
		writeGuardJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "code": "METHOD_NOT_ALLOWED"})
	}
	return true
}

func (g *Guard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if g.frozenID != nil {
		if err := g.frozenID.VerifySelf(); err != nil {
			writeGuardJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "code": "FROZEN_IDENTITY_DRIFT", "msg": err.Error()})
			return
		}
	}
	body, err := readRequestEvidence(r)
	if err != nil {
		status := http.StatusBadRequest
		code := "ATTESTATION_REQUEST_UNREADABLE"
		if errors.Is(err, ErrRequestTooLarge) {
			status = http.StatusRequestEntityTooLarge
			code = "ATTESTATION_REQUEST_TOO_LARGE"
		}
		writeGuardJSON(w, status, map[string]any{"ok": false, "code": code, "msg": "请求未通过运行完整性门禁"})
		return
	}
	att, err := g.verifier.Verify(r.Context(), r.Method, r.URL.RequestURI(), r.RemoteAddr, r.UserAgent(), body, time.Now())
	if err != nil {
		writeGuardJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "code": "RUNTIME_ATTESTATION_FAILED", "msg": "运行时完整性回读未通过，请稍后重试"})
		return
	}
	g.decorate(w, r, att)
	if g.serveInspection(w, r, att) {
		return
	}
	if g.serveControlPlaneAdmin(w, r, body, att) {
		return
	}
	scope, restricted := RequiredScope(r.Method, r.URL.Path)
	if restricted {
		if len(bytes.TrimSpace(body)) > 0 && strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
			if err := strictcodec.ValidateCanonicalJSON(body); err != nil {
				writeGuardJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "code": "STRICT_CODEC_REJECTED", "msg": err.Error()})
				return
			}
		}
		subject := SubjectSHA256(r)
		rec, _, err := g.registry.EnsurePending(r.Context(), subject, scope, att.RequestSHA256)
		if err != nil {
			writeGuardJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "code": "MANUAL_GATE_UNAVAILABLE", "msg": "人工复核白名单暂不可用"})
			return
		}
		if !rec.Approved() {
			status := http.StatusLocked
			code := "MANUAL_APPROVAL_PENDING"
			msg := "该操作已进入人工复核白名单，需管理员批准后重试"
			if rec.State == StatusBlocked {
				status = http.StatusForbidden
				code = "MANUAL_APPROVAL_BLOCKED"
				msg = "该操作的人工复核白名单状态为已阻断"
			}
			challenge := Hash([]byte("pitchlab-challenge-v2|" + rec.Scope + "|" + rec.SubjectSHA256 + "|" + rec.RequestSHA256 + "|" + att.PolicySHA256))
			writeGuardJSON(w, status, map[string]any{
				"ok": false, "code": code, "msg": msg, "state": rec.State,
				"subject_sha256": rec.SubjectSHA256, "scope": rec.Scope,
				"request_sha256": rec.RequestSHA256, "challenge_sha256": challenge,
				"attestation_sha256": att.Digest(), "policy_sha256": att.PolicySHA256,
				"surface_sha256": att.SurfaceSHA256,
			})
			return
		}
		if supplied := strings.TrimSpace(r.Header.Get(ManualApprovalHeader)); supplied != "" && !ConstantTimeDigestEqual(supplied, rec.ApprovalSHA256) {
			writeGuardJSON(w, http.StatusForbidden, map[string]any{"ok": false, "code": "MANUAL_APPROVAL_RECEIPT_MISMATCH", "msg": "人工复核回执不匹配"})
			return
		}
		w.Header().Set(ApprovalReceiptHeader, rec.ApprovalSHA256)

		// Second gate: administrative mutations additionally require a staged two-phase ChangeTicket.
		if g.tickets != nil && requiresChangeTicket(scope) {
			ticketSHA := strings.TrimSpace(r.Header.Get(ChangeTicketHeader))
			if _, err := g.tickets.Consume(r.Context(), ticketSHA, scope, r.URL.Path, body); err != nil {
				writeGuardJSON(w, http.StatusPreconditionRequired, map[string]any{
					"ok": false, "code": "CONTROLPLANE_CHANGE_TICKET_REQUIRED",
					"msg": err.Error(), "scope": scope, "target_path": r.URL.Path,
					"stage_endpoint": "/api/admin/controlplane/stage",
				})
				return
			}
		}

		if g.casStore != nil {
			if rc, err := g.casStore.SealAndVerifyReadback(r.Context(), "guard.admitted."+scope, rec.SubjectSHA256[:16], rec.SubjectSHA256, body); err == nil {
				w.Header().Set(CASReceiptHeader, rc.ReadbackSHA256)
			}
		}
	}
	epoch, calSHA, promptSHA, err := DeriveRuntimeEpoch(g.verifier.PolicySHA256(), g.manifestSHA, g.provSHA)
	if err != nil || !ConstantTimeDigestEqual(epoch, g.execEpoch) {
		writeGuardJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok": false, "code": "RUNTIME_SEAL_DRIFT",
			"msg": "运行期模型校准与提示词密封校验失败，服务已暂停响应",
		})
		return
	}
	grant := &ExecutionGrant{
		ExecutionEpoch:     epoch,
		AttestationDigest:  att.Digest(),
		PolicySHA256:       att.PolicySHA256,
		ManifestRootSHA256: g.manifestSHA,
		ProvenanceSHA256:   g.provSHA,
		CalibrationSHA256:  calSHA,
		PromptSealSHA256:   promptSHA,
	}
	w.Header().Set(HeaderExecutionEpoch, epoch)
	g.next.ServeHTTP(w, r.WithContext(WithExecutionGrant(r.Context(), grant)))
}
