package providers

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"pitchlab/internal/config"
)

func TestPaymentEpayMerchantAndCurrency(t *testing.T) {
	cfg := config.Default()
	cfg.PayProvider, cfg.EpayPID, cfg.EpayKey = "epay", "1001", "test-merchant-secret"
	provider := NewPayProvider(cfg)
	for _, tc := range []struct {
		pid, money, channel string
		wantOK              bool
	}{
		{"1001", "19.99", "wxpay", true},
		{"1001", "68", "alipay", true},
		{"1002", "68", "alipay", false},
		{"1001", "19.995", "wxpay", false},
		{"1001", "NaN", "wxpay", false},
		{"1001", "0", "wxpay", false},
		{"1001", "68", "", false},
	} {
		params := map[string]string{
			"pid": tc.pid, "money": tc.money, "type": tc.channel,
			"out_trade_no": "order1", "trade_status": "TRADE_SUCCESS",
		}
		q := url.Values{}
		for k, v := range params {
			if v == "" {
				delete(params, k)
				continue
			}
			q.Set(k, v)
		}
		q.Set("sign", epaySign(params, cfg.EpayKey))
		req := httptest.NewRequest(http.MethodGet, "/?"+q.Encode(), nil)
		if _, err := provider.VerifyCallback(req); (err == nil) != tc.wantOK {
			t.Errorf("epay %+v: %v", tc, err)
		}
	}
}

func TestPaymentCheckoutReadiness(t *testing.T) {
	cfg := config.Default()
	cfg.PayProvider, cfg.PayAllowMockConfirm = "manual_qr", false
	cfg.PayQRWechatURL = "/wx.png"
	if err := ValidateCheckout(cfg, "wx"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateCheckout(cfg, "ali"); err == nil {
		t.Fatal("missing QR accepted")
	}
	cfg.PayProvider = "epay"
	if err := ValidateCheckout(cfg, "wx"); err == nil {
		t.Fatal("unconfigured gateway accepted")
	}
	cfg.EpayURL, cfg.PayNotifyURL = "https://pay.example.test", "https://store.example.test"
	cfg.EpayPID, cfg.EpayKey = "1001", "test-merchant-secret"
	if err := ValidateCheckout(cfg, "ali"); err != nil {
		t.Fatal(err)
	}
}
