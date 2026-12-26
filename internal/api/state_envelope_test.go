package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"pitchlab/internal/auth"
	"pitchlab/internal/config"
	"pitchlab/internal/db"
	"pitchlab/internal/quant"
	"pitchlab/internal/service"
)

func TestUserStateEnvelopeAndSecurityGate(t *testing.T) {
	cfg := config.Default()
	cfg.DBPath = filepath.Join(t.TempDir(), "env.db")
	cfg.JWTSecret = "0123456789abcdef0123456789abcdef"
	cfg.AdminPassword = "TestAdminPass2026!"
	store, err := db.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	eng, err := service.NewEngine(store, cfg)
	if err != nil {
		t.Fatalf("new engine: %v", err)
	}
	srv := NewServer(eng, nil)

	u, err := eng.RegisterUser(context.Background(), "信封验证", "13933334444", quant.Profile{
		Budget: 10000, Target: 10, Drawdown: 12, Family: 0, InfoSrc: "none", Answers: []int{1, 1, 1, 1, 1, 1, 1},
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	uState, err := eng.GetUserState(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("get user state: %v", err)
	}
	tok, err := auth.Sign(cfg.JWTSecret, auth.Claims{Sub: u.ID, Role: "user", Name: u.Name}, 0)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	epoch := eng.RuntimeEpoch
	routeTok := srv.computeRouteToken(epoch)

	// 1. Browser PUT missing envelope -> 403 CLIENT_ENVELOPE_REQUIRED.
	body := []byte(`{"profile":{"budget":11000,"target":10,"drawdown":12,"family":0,"infoSrc":"none","answers":[1,1,1,1,1,1,1]}}`)
	req := httptest.NewRequest(http.MethodPut, "http://127.0.0.1:8080/api/profile", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://127.0.0.1:8080")
	req.AddCookie(&http.Cookie{Name: auth.UserCookieName, Value: tok})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for browser mutation without envelope, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 2. Stale expected state -> 409 STALE_EXPECTED_STATE_BLOCKED.
	stale := "0000000000000000000000000000000000000000000000000000000000000000"
	req2 := httptest.NewRequest(http.MethodPut, "http://127.0.0.1:8080/api/profile", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Origin", "http://127.0.0.1:8080")
	req2.Header.Set(HeaderExpectedState, stale)
	req2.Header.Set(HeaderExecutionEpoch, epoch)
	req2.Header.Set(HeaderRouteToken, routeTok)
	req2.Header.Set(HeaderClientEnvelope, ComputeClientEnvelopeDigest(http.MethodPut, "/api/profile", stale, epoch, routeTok, body))
	req2.AddCookie(&http.Cookie{Name: auth.UserCookieName, Value: tok})
	rec2 := httptest.NewRecorder()
	srv.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusConflict {
		t.Fatalf("expected 409 for stale state digest, got %d body=%s", rec2.Code, rec2.Body.String())
	}

	// 3. Stale execution epoch -> 409 EXECUTION_EPOCH_MISMATCH.
	reqEpoch := httptest.NewRequest(http.MethodPut, "http://127.0.0.1:8080/api/profile", bytes.NewReader(body))
	reqEpoch.Header.Set("Content-Type", "application/json")
	reqEpoch.Header.Set("Origin", "http://127.0.0.1:8080")
	reqEpoch.Header.Set(HeaderExpectedState, uState.StateDigest)
	reqEpoch.Header.Set(HeaderExecutionEpoch, stale)
	reqEpoch.Header.Set(HeaderRouteToken, routeTok)
	reqEpoch.Header.Set(HeaderClientEnvelope, ComputeClientEnvelopeDigest(http.MethodPut, "/api/profile", uState.StateDigest, stale, routeTok, body))
	reqEpoch.AddCookie(&http.Cookie{Name: auth.UserCookieName, Value: tok})
	recEpoch := httptest.NewRecorder()
	srv.ServeHTTP(recEpoch, reqEpoch)
	if recEpoch.Code != http.StatusConflict {
		t.Fatalf("expected 409 for stale execution epoch, got %d body=%s", recEpoch.Code, recEpoch.Body.String())
	}

	// 4. Valid state digest + valid epoch + valid route token + valid client envelope -> 200 OK.
	req3 := httptest.NewRequest(http.MethodPut, "http://127.0.0.1:8080/api/profile", bytes.NewReader(body))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("Origin", "http://127.0.0.1:8080")
	req3.Header.Set(HeaderExpectedState, uState.StateDigest)
	req3.Header.Set(HeaderExecutionEpoch, epoch)
	req3.Header.Set(HeaderRouteToken, routeTok)
	req3.Header.Set(HeaderClientEnvelope, ComputeClientEnvelopeDigest(http.MethodPut, "/api/profile", uState.StateDigest, epoch, routeTok, body))
	req3.AddCookie(&http.Cookie{Name: auth.UserCookieName, Value: tok})
	rec3 := httptest.NewRecorder()
	srv.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid envelope, got %d body=%s", rec3.Code, rec3.Body.String())
	}

	// 5. Production Guard grant enforcement: if RequireGuardGrant=true and request bypassed defense.Guard -> 503.
	srv.RequireGuardGrant = true
	reqBypass := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/bootstrap", nil)
	recBypass := httptest.NewRecorder()
	srv.ServeHTTP(recBypass, reqBypass)
	if recBypass.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when bypassing defense.Guard with RequireGuardGrant=true, got %d body=%s", recBypass.Code, recBypass.Body.String())
	}
	srv.RequireGuardGrant = false

	// 6. XSS payload rejected by silent WAF -> 403.
	xssReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/auth/login", bytes.NewReader([]byte(`{"phone":"<script>alert(1)</script>"}`)))
	xssReq.Header.Set("Content-Type", "application/json")
	xssRec := httptest.NewRecorder()
	srv.ServeHTTP(xssRec, xssReq)
	if xssRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for XSS payload, got %d", xssRec.Code)
	}
}
