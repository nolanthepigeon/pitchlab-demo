package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"pitchlab/internal/config"
)

type smsTransport func(*http.Request) (*http.Response, error)

func (fn smsTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestSMSProviderSelection(t *testing.T) {
	for _, provider := range []string{"mock", "", "unconfigured"} {
		cfg := config.Config{SMSProvider: provider}
		sms := NewSMSProvider(cfg)
		if _, err := sms.SendCode(context.Background(), "", ""); err == nil || sms.Name() != "disabled" {
			t.Fatalf("unexpected fallback for %q", provider)
		}
	}
}

func TestSMSGatewayResponse(t *testing.T) {
	cfg := config.Config{SMSAccessKey: "test", SMSSecretKey: "test", SMSSignName: "test", SMSSDKAppID: "1234", SMSTemplateCode: "123", SMSCustomURL: "https://gateway.invalid/"}
	for _, tc := range []struct {
		gateway, body string
		accepted      bool
	}{
		{"tencent", `{"Response":{"SendStatusSet":[{"PhoneNumber":"+8613900001000","Code":"Ok"}]}}`, true},
		{"tencent", `{"Response":{"SendStatusSet":[{"PhoneNumber":"+8613900001000","Code":"FailedOperation"}]}}`, false},
		{"tencent", `{"Response":{"Error":{"Code":"UnauthorizedOperation"}}}`, false},
		{"tencent", `{}`, false},
		{"custom_http", `{"success":false}`, false},
		{"custom_http", `{"ok":false}`, false},
		{"custom_http", `{"ok":true}`, true},
		{"custom_http", "", true},
		{"aliyun", `{"Code":"OK"}`, true},
		{"aliyun", `{"Code":"FAILED"}`, false},
	} {
		cli := &http.Client{Transport: smsTransport(func(r *http.Request) (*http.Response, error) {
			if tc.gateway == "tencent" {
				var data struct{ SmsSdkAppId string }
				if err := json.NewDecoder(r.Body).Decode(&data); err != nil || data.SmsSdkAppId != "1234" {
					t.Fatal("SDK app id missing")
				}
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}
		var sms SMSProvider
		switch tc.gateway {
		case "tencent":
			sms = &TencentSMS{cfg: cfg, cli: cli}
		case "custom_http":
			sms = &CustomHTTPSMS{cfg: cfg, cli: cli}
		case "aliyun":
			sms = &AliyunSMS{cfg: cfg, cli: cli}
		}
		got, err := sms.SendCode(t.Context(), "13900001000", "123456")
		if (err == nil) != tc.accepted || got.MockCode != "" {
			t.Fatalf("%s: response %q, got %v", tc.gateway, tc.body, err)
		}
	}
}
