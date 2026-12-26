package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pitchlab/internal/config"
	"pitchlab/internal/db"
	"pitchlab/internal/service"
)

func TestPaymentCallbackMatchesStoredOrder(t *testing.T) {
	ctx := context.Background()
	cfg := config.Default()
	cfg.AllowDemoUsers = true
	cfg.AdminPassword = "integration-test-only"
	cfg.PayProvider, cfg.PayAllowMockConfirm = "alipay", false
	cfg.AlipayWebhookSecret, cfg.AlipayPublicKey = "test-webhook-secret", "public-data"
	cfg.PayQRAlipayURL = "/ali.png"
	store, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.SeedIfEmpty(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	eng, err := service.NewEngine(store, cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(eng, nil)
	const uid = "u_demo_1"
	if _, _, err := eng.CreateOrder(ctx, uid, "pkg_day", "", "wx"); err == nil {
		t.Fatal("accepted unsupported payment method")
	}
	o, _, err := eng.CreateOrder(ctx, uid, "pkg_day", "", "ali")
	if err != nil {
		t.Fatal(err)
	}
	callback := func(key, amount string) int {
		body := fmt.Sprintf(`{"out_trade_no":%q,"total_amount":%s,"trade_status":"TRADE_SUCCESS"}`, o.ID, amount)
		req := httptest.NewRequest(http.MethodPost, "/api/pay/callback/alipay", strings.NewReader(body))
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(body))
		req.Header.Set("X-Alipay-Signature", hex.EncodeToString(mac.Sum(nil)))
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w.Code
	}
	if callback(cfg.AlipayPublicKey, "15") != http.StatusBadRequest {
		t.Fatal("accepted public key as a proxy secret")
	}
	for _, amount := range []string{"0", "14.99", "15.01", "15.001"} {
		if callback(cfg.AlipayWebhookSecret, amount) != http.StatusBadRequest {
			t.Fatalf("unexpected acceptance of amount %s", amount)
		}
	}
	for _, pair := range [][2]string{{"manual_qr", "ali"}, {"alipay", "wx"}, {"alipay", "ali"}} {
		if _, err := store.DB.Exec("UPDATE orders SET provider=?, channel=? WHERE id=?", pair[0], pair[1], o.ID); err != nil {
			t.Fatal(err)
		}
		if pair[0] != "alipay" || pair[1] != "ali" {
			if callback(cfg.AlipayWebhookSecret, "15") != http.StatusBadRequest {
				t.Fatalf("unexpected acceptance of stored method %v", pair)
			}
		}
	}
	before, err := eng.GetUserState(ctx, uid)
	if err != nil || before.RechargeCount != 0 || before.SubUntil != "" {
		t.Fatalf("failed callbacks changed membership: %+v %v", before, err)
	}
	for i := 0; i < 2; i++ {
		if status := callback(cfg.AlipayWebhookSecret, "15.00"); status != http.StatusOK {
			t.Fatalf("valid callback status=%d", status)
		}
	}
	after, err := eng.GetUserState(ctx, uid)
	if err != nil || after.Points != before.Points+o.Points || after.RechargeCount != 1 {
		t.Fatalf("unexpected benefits after replay: %+v %v", after, err)
	}
}
