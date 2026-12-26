package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"pitchlab/internal/config"
	"pitchlab/internal/db"
	"pitchlab/internal/service"
)

func decodeFrameForTest(t *testing.T, b64, frameSeal, epoch, routeTok, surfaceSig, op string) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}
	out := make([]byte, len(raw))
	for off := 0; off < len(raw); off += 32 {
		blk := sha256.Sum256([]byte("pitchlab-frame-stream-v1|" + frameSeal + "|" + epoch + "|" + routeTok + "|" + surfaceSig + "|" + op + "|" + strconv.Itoa(off/32)))
		end := off + 32
		if end > len(raw) {
			end = len(raw)
		}
		for i := off; i < end; i++ {
			out[i] = raw[i] ^ blk[i-off]
		}
	}
	return out
}

func TestUnifiedFrameGatewayBlocksBrowserPlaintextAndEncodesPayload(t *testing.T) {
	cfg := config.Default()
	cfg.DBPath = filepath.Join(t.TempDir(), "frame.db")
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

	// 1. Direct browser GET /api/packages must be blocked with 403 FRAME_GATEWAY_REQUIRED.
	reqPlain := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/packages", nil)
	reqPlain.Header.Set("Origin", "http://127.0.0.1:8080")
	recPlain := httptest.NewRecorder()
	srv.ServeHTTP(recPlain, reqPlain)
	if recPlain.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for direct browser GET /api/packages, got %d body=%s", recPlain.Code, recPlain.Body.String())
	}

	// 2. Unified frame POST /api/v1/frame returns keyed frameData with zero plaintext packages.
	surfSig := "v007/portrait.css|PitchLab|function|1800"
	reqFrame := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/v1/frame", bytes.NewBufferString(`{"op":"packages"}`))
	reqFrame.Header.Set("Content-Type", "application/json")
	reqFrame.Header.Set("Origin", "http://127.0.0.1:8080")
	reqFrame.Header.Set(HeaderSurfaceSig, surfSig)
	recFrame := httptest.NewRecorder()
	srv.ServeHTTP(recFrame, reqFrame)
	if recFrame.Code != http.StatusOK {
		t.Fatalf("expected 200 from /api/v1/frame, got %d body=%s", recFrame.Code, recFrame.Body.String())
	}
	if strings.Contains(recFrame.Body.String(), `"dayCost"`) || strings.Contains(recFrame.Body.String(), `"packages":[`) {
		t.Fatalf("frame response must not leak plaintext packages JSON")
	}

	var env struct {
		OK         bool   `json:"ok"`
		FrameCodec string `json:"frameCodec"`
		Op         string `json:"op"`
		FrameSeal  string `json:"frameSeal"`
		FrameData  string `json:"frameData"`
	}
	if err := json.Unmarshal(recFrame.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal frame envelope: %v", err)
	}
	if !env.OK || env.FrameCodec != "v1" || len(env.FrameSeal) != 64 {
		t.Fatalf("unexpected frame envelope: %+v", env)
	}

	epoch := recFrame.Header().Get(HeaderExecutionEpoch)
	routeTok := recFrame.Header().Get(HeaderRouteToken)
	decoded := decodeFrameForTest(t, env.FrameData, env.FrameSeal, epoch, routeTok, surfSig, "packages")
	var inner map[string]any
	if err := json.Unmarshal(decoded, &inner); err != nil {
		t.Fatalf("decode frame payload with matching surfaceSig failed: %v", err)
	}
	if _, ok := inner["packages"]; !ok {
		t.Fatalf("decoded frame missing packages field: %v", inner)
	}

	// 3. Mismatched surface context must not decode into a valid JSON payload.
	bad := decodeFrameForTest(t, env.FrameData, env.FrameSeal, epoch, routeTok, surfSig+"!", "packages")
	var badInner map[string]any
	if err := json.Unmarshal(bad, &badInner); err == nil {
		t.Fatalf("expected mismatched surfaceSig decode to fail JSON unmarshal, got %v", badInner)
	}
}
