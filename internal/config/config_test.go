package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestProductionTemplateAndDemoIsolation(t *testing.T) {
	c := Default()
	if c.AllowDemoUsers || c.PayAllowMockConfirm || c.SMSProvider != "disabled" || c.AdminPassword != "" || c.Addr != "127.0.0.1:8080" {
		t.Fatal("unsafe startup defaults")
	}
	raw, err := os.ReadFile("../../deploy/config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dec := yaml.NewDecoder(strings.NewReader(string(raw)))
	dec.KnownFields(true)
	if err = dec.Decode(&c); err != nil {
		t.Fatal(err)
	}
	c.JWTSecret = strings.Repeat("x", 32)
	c.BaseURL = "https://service.example.org"
	for _, invalid := range []string{"", "short", "GreenFly@2026", "ChangeMe@2026!", strings.Repeat("y", 73)} {
		c.AdminPassword = invalid
		if c.Validate() == nil {
			t.Fatal("unsafe admin password accepted")
		}
	}
	c.AdminPassword = "fixture-password"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := c.ValidateManaged(); err != nil {
		t.Fatal(err)
	}
	old := c.AdminSessionKey()
	c.AdminPassword = "rotated-password"
	if c.AdminSessionKey() == old || c.AdminSessionKey() == c.JWTSecret {
		t.Fatal("admin session key did not rotate")
	}
	c.SMSProvider = "mock"
	if c.Validate() == nil {
		t.Fatal("production mock SMS")
	}
	c.SMSProvider = "disabled"
	c.PayAllowMockConfirm = true
	if c.Validate() == nil {
		t.Fatal("production mock payment")
	}
	c.SMSProvider = "mock"
	c.AllowDemoUsers = true
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.ValidateManaged() == nil {
		t.Fatal("installer exposed demo settings")
	}
	c.Addr = ":8080"
	if c.Validate() == nil {
		t.Fatal("public demo listener accepted")
	}
}

func TestLoadForDBPersistsSecretsAndReadsGatewayOptions(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("CONFIG_PATH", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("SMS_SDK_APP_ID", "000123")
	t.Setenv("ALIPAY_WEBHOOK_SECRET", "gateway-fixture")
	dbFile := filepath.Join(dir, "testdata", "test.db")
	first, err := LoadForDB("", dbFile)
	if err != nil {
		t.Fatal(err)
	}
	if first.SMSSDKAppID != "000123" || first.AlipayWebhookSecret != "gateway-fixture" {
		t.Fatal("gateway config lost")
	}
	next, err := LoadForDB("", dbFile)
	if err != nil || first.JWTSecret != next.JWTSecret || len(first.JWTSecret) < 32 {
		t.Fatal("signing secret did not persist")
	}
	secret := filepath.Join(dir, "testdata", ".jwt_secret")
	if err = os.WriteFile(secret, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = LoadForDB("", dbFile); err == nil {
		t.Fatal("corrupt session key silently replaced")
	}
}
