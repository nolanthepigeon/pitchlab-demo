package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWycheproofHMACSHA256AndJWTSigning(t *testing.T) {
	dir := filepath.Join("testdata", "wycheproof")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) < 5 {
		t.Fatalf("missing wycheproof auth corpus: len=%d err=%v", len(entries), err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "hmac_sha256_test.json"))
	if err != nil {
		t.Fatalf("read hmac_sha256_test.json: %v", err)
	}
	var suite struct {
		Algorithm  string `json:"algorithm"`
		TestGroups []struct {
			KeySize int `json:"keySize"`
			TagSize int `json:"tagSize"`
			Tests   []struct {
				TcId   int    `json:"tcId"`
				Key    string `json:"key"`
				Msg    string `json:"msg"`
				Tag    string `json:"tag"`
				Result string `json:"result"`
			} `json:"tests"`
		} `json:"testGroups"`
	}
	if err := json.Unmarshal(raw, &suite); err != nil {
		t.Fatalf("parse hmac_sha256_test.json: %v", err)
	}

	checked := 0
	for _, g := range suite.TestGroups {
		tagBytes := g.TagSize / 8
		for _, tc := range g.Tests {
			key, err := hex.DecodeString(tc.Key)
			if err != nil {
				t.Fatalf("tc %d bad key: %v", tc.TcId, err)
			}
			msg, err := hex.DecodeString(tc.Msg)
			if err != nil {
				t.Fatalf("tc %d bad msg: %v", tc.TcId, err)
			}
			wantTag, err := hex.DecodeString(tc.Tag)
			if err != nil {
				t.Fatalf("tc %d bad tag: %v", tc.TcId, err)
			}
			mac := hmac.New(sha256.New, key)
			mac.Write(msg)
			sum := mac.Sum(nil)
			if tagBytes > len(sum) {
				continue
			}
			match := hmac.Equal(sum[:tagBytes], wantTag)
			if tc.Result == "valid" && !match {
				t.Fatalf("valid wycheproof HMAC-SHA256 vector tcId=%d failed", tc.TcId)
			}
			if tc.Result == "invalid" && match {
				t.Fatalf("invalid wycheproof HMAC-SHA256 vector tcId=%d unexpectedly matched", tc.TcId)
			}
			checked++
		}
	}
	if checked < 100 {
		t.Fatalf("expected >=100 checked HMAC-SHA256 vectors, got %d", checked)
	}

	tok, err := Sign("wycheproof-jwt-secret-0123456789", Claims{Sub: "u1", Role: "user", Name: "test"}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify("wycheproof-jwt-secret-0123456789", tok); err != nil {
		t.Fatalf("verify valid JWT failed: %v", err)
	}
	if _, err := Verify("wrong-secret", tok); err == nil {
		t.Fatal("expected JWT verification failure with wrong secret")
	}
}
