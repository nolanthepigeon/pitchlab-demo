package defense

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"pitchlab/internal/admission"
	"pitchlab/internal/auth"
	"pitchlab/internal/cas"
	"pitchlab/internal/controlplane"
	"pitchlab/internal/ledgerfence"
	"pitchlab/internal/provenance"
	"pitchlab/internal/qualification"
)

func TestGuardDoubleGateChangeTicketsFrozenIdentityAndStrictCodec(t *testing.T) {
	tmp := t.TempDir()
	cfgFile := filepath.Join(tmp, "config.yaml")
	if err := os.WriteFile(cfgFile, []byte("addr: :8080\n"), 0600); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(tmp, "guard.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	reg, err := NewRegistry(db)
	if err != nil {
		t.Fatal(err)
	}
	casStore, err := cas.NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	tkStore, err := controlplane.NewTicketStore(db)
	if err != nil {
		t.Fatal(err)
	}
	ver, err := NewRuntimeVerifier(VerifierConfig{
		ConfigPath:      cfgFile,
		DatabasePath:    dbPath,
		IntegrityRounds: 2,
		ReadbackRounds:  1,
		DigestRounds:    64,
	})
	if err != nil {
		t.Fatal(err)
	}
	obs := qualification.NewObserver()
	obs.Set(qualification.ReleaseObservation{
		ReleaseID:      "test-owner",
		ReleaseVersion: "2026.12.26-qualified.v2",
		PolicySHA256:   ver.PolicySHA256(),
		VerifiedAt:     time.Now().UTC().Add(-time.Second),
	})
	fi := provenance.FreezeIdentity(provenance.FrozenIdentity{
		ReleaseVersion:     "2026.12.26-qualified.v2",
		BinarySHA256:       strings.Repeat("1", 64),
		ManifestRootSHA256: strings.Repeat("2", 64),
		V007SurfaceSHA256:  strings.Repeat("3", 64),
		ProvenanceSHA256:   strings.Repeat("4", 64),
		ProviderPolicySHA:  strings.Repeat("5", 64),
		SchemaDigestSHA256: strings.Repeat("6", 64),
		BundleProofSHA256:  strings.Repeat("7", 64),
	})
	sq := &admission.SchemaQualification{
		SchemaVersion: admission.CurrentSchemaVersion,
		FormatVersion: admission.CurrentFormatVersion,
		Qualified:     true,
		SchemaSHA256:  strings.Repeat("8", 64),
	}

	const adminKey = "test-admin-session-key-0123456789"
	reached := 0
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	g, err := NewGuard(inner, GuardConfig{
		Verifier:        ver,
		Registry:        reg,
		CAS:             casStore,
		Tickets:         tkStore,
		Observer:        obs,
		FrozenIdentity:  &fi,
		SchemaQual:      sq,
		AdminSessionKey: adminKey,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Core whitelisted GET passes with full SHA-256 + Compliance + FrozenIdentity headers.
	r1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req1.RemoteAddr = "198.51.100.10:43210"
	req1.Header.Set("User-Agent", "PitchLab-Audit/2.0")
	g.ServeHTTP(r1, req1)
	if r1.Code != http.StatusOK || reached != 1 {
		t.Fatalf("core GET blocked: code=%d reached=%d", r1.Code, reached)
	}
	for _, h := range []string{
		AttestationHeader, RequestHashHeader, PolicyHeader, RuntimeHeader, SurfaceHeader,
		DurableReadbackHeader, FrozenIdentityHeader, ledgerfence.RiskAttestationHeader,
	} {
		if !HexDigest(r1.Header().Get(h)) {
			t.Fatalf("missing or non-hex header %s=%q", h, r1.Header().Get(h))
		}
	}
	if r1.Header().Get(ledgerfence.ComplianceScopeHeader) != ledgerfence.ComplianceScopeValue {
		t.Fatalf("missing compliance scope header: %q", r1.Header().Get(ledgerfence.ComplianceScopeHeader))
	}

	// 2. Inspection endpoints work.
	for _, path := range []string{"/api/defense/status", "/api/qualification/observation", "/api/provenance/identity", "/api/admission/status"} {
		rec := httptest.NewRecorder()
		g.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("inspection %s failed: %d", path, rec.Code)
		}
	}

	// 3. Admin config mutation hits Gate 1 (423 MANUAL_APPROVAL_PENDING with challenge_sha256).
	cfgPayload := `{"siteName":"WenYin"}`
	rGate1 := httptest.NewRecorder()
	reqGate1 := httptest.NewRequest(http.MethodPost, "/api/admin/config", strings.NewReader(cfgPayload))
	reqGate1.Header.Set("Content-Type", "application/json")
	reqGate1.RemoteAddr = "198.51.100.10:43210"
	reqGate1.Header.Set("User-Agent", "PitchLab-Audit/2.0")
	g.ServeHTTP(rGate1, reqGate1)
	if rGate1.Code != http.StatusLocked {
		t.Fatalf("expected 423 on admin config, got %d %s", rGate1.Code, rGate1.Body.String())
	}
	var lockResp struct {
		SubjectSHA256   string `json:"subject_sha256"`
		Scope           string `json:"scope"`
		RequestSHA256   string `json:"request_sha256"`
		ChallengeSHA256 string `json:"challenge_sha256"`
	}
	_ = json.Unmarshal(rGate1.Body.Bytes(), &lockResp)
	if !HexDigest(lockResp.ChallengeSHA256) {
		t.Fatalf("missing challenge_sha256: %+v", lockResp)
	}

	// 4. Operator approves with original request_sha256 ACK.
	tok, err := auth.Sign(adminKey, auth.Claims{Sub: "admin-root", Name: "Operator", Role: "admin"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	approveBody, _ := json.Marshal(map[string]string{
		"subject_sha256": lockResp.SubjectSHA256,
		"scope":          lockResp.Scope,
		"request_sha256": lockResp.RequestSHA256,
		"action":         "approve",
		"note":           "operator_ack_verified",
	})
	rApprove := httptest.NewRecorder()
	reqApprove := httptest.NewRequest(http.MethodPost, "/api/admin/defense/allowlist", strings.NewReader(string(approveBody)))
	reqApprove.Header.Set("Content-Type", "application/json")
	reqApprove.AddCookie(&http.Cookie{Name: auth.AdminCookieName, Value: tok})
	g.ServeHTTP(rApprove, reqApprove)
	if rApprove.Code != http.StatusOK {
		t.Fatalf("approve failed: %d %s", rApprove.Code, rApprove.Body.String())
	}

	// 5. Retrying admin config without ChangeTicket hits Gate 2 (428 CONTROLPLANE_CHANGE_TICKET_REQUIRED).
	rGate2 := httptest.NewRecorder()
	reqGate2 := httptest.NewRequest(http.MethodPost, "/api/admin/config", strings.NewReader(cfgPayload))
	reqGate2.Header.Set("Content-Type", "application/json")
	reqGate2.RemoteAddr = "198.51.100.10:43210"
	reqGate2.Header.Set("User-Agent", "PitchLab-Audit/2.0")
	g.ServeHTTP(rGate2, reqGate2)
	if rGate2.Code != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 change ticket required, got %d %s", rGate2.Code, rGate2.Body.String())
	}

	// 6. Stage a dry-run ChangeTicket via /api/admin/controlplane/stage.
	stageBody := `{"scope":"admin.system.configuration","target_path":"/api/admin/config","payload":{"siteName":"WenYin"}}`
	rStage := httptest.NewRecorder()
	reqStage := httptest.NewRequest(http.MethodPost, "/api/admin/controlplane/stage", strings.NewReader(stageBody))
	reqStage.Header.Set("Content-Type", "application/json")
	reqStage.AddCookie(&http.Cookie{Name: auth.AdminCookieName, Value: tok})
	g.ServeHTTP(rStage, reqStage)
	if rStage.Code != http.StatusOK {
		t.Fatalf("stage failed: %d %s", rStage.Code, rStage.Body.String())
	}
	var stageResp struct {
		Ticket controlplane.ChangeTicket `json:"ticket"`
	}
	_ = json.Unmarshal(rStage.Body.Bytes(), &stageResp)

	// 7. Submit admin config with valid X-PitchLab-Change-Ticket -> passes both gates!
	rPass := httptest.NewRecorder()
	reqPass := httptest.NewRequest(http.MethodPost, "/api/admin/config", strings.NewReader(cfgPayload))
	reqPass.Header.Set("Content-Type", "application/json")
	reqPass.Header.Set(ChangeTicketHeader, stageResp.Ticket.TicketSHA256)
	reqPass.RemoteAddr = "198.51.100.10:43210"
	reqPass.Header.Set("User-Agent", "PitchLab-Audit/2.0")
	g.ServeHTTP(rPass, reqPass)
	if rPass.Code != http.StatusOK || reached != 2 {
		t.Fatalf("double-gated request should pass with valid ticket: code=%d reached=%d body=%s", rPass.Code, reached, rPass.Body.String())
	}

	// 8. Tampering with sealed config.yaml fails closed with 503.
	if err := os.WriteFile(cfgFile, []byte("addr: :9999\n"), 0600); err != nil {
		t.Fatal(err)
	}
	rTamper := httptest.NewRecorder()
	g.ServeHTTP(rTamper, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rTamper.Code != http.StatusServiceUnavailable {
		t.Fatalf("tampered sealed input must return 503, got %d", rTamper.Code)
	}
}
