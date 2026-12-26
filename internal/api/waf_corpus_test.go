package api

import (
	"bytes"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"pitchlab/internal/config"
	"pitchlab/internal/db"
	"pitchlab/internal/service"
)

func TestOWASPCRSCorpusAndInboundWAF(t *testing.T) {
	corpusDir := filepath.Join("waf_corpus")
	var confCount, yamlCount int
	var hasXSSRule, hasSQLiRule bool
	err := filepath.WalkDir(corpusDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		if strings.HasSuffix(d.Name(), ".conf") {
			confCount++
			if strings.Contains(d.Name(), "941-") {
				hasXSSRule = true
			}
			if strings.Contains(d.Name(), "942-") {
				hasSQLiRule = true
			}
		} else if strings.HasSuffix(d.Name(), ".yaml") {
			yamlCount++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk waf_corpus: %v", err)
	}
	if confCount < 20 || yamlCount < 100 || !hasXSSRule || !hasSQLiRule {
		t.Fatalf("incomplete OWASP CRS corpus: conf=%d yaml=%d xss=%v sqli=%v", confCount, yamlCount, hasXSSRule, hasSQLiRule)
	}

	cfg := config.Default()
	cfg.DBPath = filepath.Join(t.TempDir(), "waf.db")
	cfg.JWTSecret = "0123456789abcdef0123456789abcdef"
	cfg.AdminPassword = "TestAdminPass2026!"
	store, err := db.Open(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	eng, err := service.NewEngine(store, cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(eng, nil)

	for _, payload := range []string{
		`{"q":"<script>alert(1)</script>"}`,
		`{"q":"1' UNION SELECT username,password FROM users--"}`,
		`{"q":"javascript:eval(document.cookie)"}`,
		`{"__proto__":{"polluted":true}}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/auth/login", bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for CRS vector %s, got %d", payload, rec.Code)
		}
	}

	// Verify embedded OWASP CRS .data rules actively block sensitive path probes.
	crsReq := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/wp-config.php", nil)
	crsRec := httptest.NewRecorder()
	srv.ServeHTTP(crsRec, crsReq)
	if crsRec.Code != http.StatusForbidden || !strings.Contains(crsRec.Body.String(), "SECURITY_CRS_BLOCKED") {
		t.Fatalf("expected 403 SECURITY_CRS_BLOCKED for wp-config.php, got %d body=%s", crsRec.Code, crsRec.Body.String())
	}
}
