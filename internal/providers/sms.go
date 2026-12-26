package providers

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"pitchlab/internal/config"
)

type SMSResult struct {
	Provider string `json:"provider"`
	MockCode string `json:"mockCode,omitempty"` // populated ONLY when provider == "mock"
}

type SMSProvider interface {
	Name() string
	SendCode(ctx context.Context, phone, code string) (SMSResult, error)
}

func NewSMSProvider(cfg config.Config) SMSProvider {
	switch strings.ToLower(strings.TrimSpace(cfg.SMSProvider)) {
	case "aliyun":
		return &AliyunSMS{cfg: cfg, cli: &http.Client{Timeout: 8 * time.Second}}
	case "tencent":
		return &TencentSMS{cfg: cfg, cli: &http.Client{Timeout: 8 * time.Second}}
	case "custom_http":
		return &CustomHTTPSMS{cfg: cfg, cli: &http.Client{Timeout: 8 * time.Second}}
	case "mock":
		if cfg.AllowDemoUsers {
			return &MockSMS{}
		}
	}
	return disabledSMS{}
}

type disabledSMS struct{}

func (disabledSMS) Name() string { return "disabled" }
func (disabledSMS) SendCode(context.Context, string, string) (SMSResult, error) {
	return SMSResult{}, fmt.Errorf("SMS provider not enabled")
}

type MockSMS struct{}

func (MockSMS) Name() string { return "mock" }
func (MockSMS) SendCode(_ context.Context, phone, code string) (SMSResult, error) {
	return SMSResult{Provider: "mock", MockCode: code}, nil
}

type CustomHTTPSMS struct {
	cfg config.Config
	cli *http.Client
}

func (s *CustomHTTPSMS) Name() string { return "custom_http" }
func (s *CustomHTTPSMS) SendCode(ctx context.Context, phone, code string) (SMSResult, error) {
	if s.cfg.SMSCustomURL == "" {
		return SMSResult{}, fmt.Errorf("SMS_CUSTOM_URL not configured")
	}
	payload, _ := json.Marshal(map[string]string{
		"phone":        phone,
		"code":         code,
		"signName":     s.cfg.SMSSignName,
		"templateCode": s.cfg.SMSTemplateCode,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.SMSCustomURL, bytes.NewReader(payload))
	if err != nil {
		return SMSResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.cfg.SMSSecretKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.cfg.SMSSecretKey)
	}
	resp, err := s.cli.Do(req)
	if err != nil {
		return SMSResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SMSResult{}, fmt.Errorf("custom sms status %d", resp.StatusCode)
	}
	// HTTP-only gateways may send no body. Respect explicit JSON rejections.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if err != nil {
		return SMSResult{}, err
	}
	if bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")) {
		var result struct {
			OK      *bool `json:"ok"`
			Success *bool `json:"success"`
		}
		if err := json.Unmarshal(body, &result); err != nil || (result.OK != nil && !*result.OK) || (result.Success != nil && !*result.Success) {
			return SMSResult{}, fmt.Errorf("custom sms gateway did not accept the request")
		}
	}
	return SMSResult{Provider: "custom_http"}, nil
}

// AliyunSMS implements Aliyun Dysmsapi RPC SendSms (HMAC-SHA1).
type AliyunSMS struct {
	cfg config.Config
	cli *http.Client
}

func (s *AliyunSMS) Name() string { return "aliyun" }
func (s *AliyunSMS) SendCode(ctx context.Context, phone, code string) (SMSResult, error) {
	if s.cfg.SMSAccessKey == "" || s.cfg.SMSSecretKey == "" || s.cfg.SMSSignName == "" || s.cfg.SMSTemplateCode == "" {
		return SMSResult{}, fmt.Errorf("Aliyun SMS credentials, signature or template not configured")
	}
	params := map[string]string{
		"AccessKeyId":      s.cfg.SMSAccessKey,
		"Action":           "SendSms",
		"Format":           "JSON",
		"PhoneNumbers":     phone,
		"RegionId":         "cn-hangzhou",
		"SignName":         s.cfg.SMSSignName,
		"SignatureMethod":  "HMAC-SHA1",
		"SignatureNonce":   strconv.FormatInt(time.Now().UnixNano(), 10),
		"SignatureVersion": "1.0",
		"TemplateCode":     s.cfg.SMSTemplateCode,
		"TemplateParam":    fmt.Sprintf(`{"code":"%s"}`, code),
		"Timestamp":        time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"Version":          "2017-05-25",
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, aliyunEnc(k)+"="+aliyunEnc(params[k]))
	}
	canonical := strings.Join(parts, "&")
	stringToSign := "GET&%2F&" + aliyunEnc(canonical)
	mac := hmac.New(sha1.New, []byte(s.cfg.SMSSecretKey+"&"))
	mac.Write([]byte(stringToSign))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	endpoint := "https://dysmsapi.aliyuncs.com/?Signature=" + aliyunEnc(sig) + "&" + canonical
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return SMSResult{}, err
	}
	resp, err := s.cli.Do(req)
	if err != nil {
		// The request URL includes the code and signed parameters.
		return SMSResult{}, fmt.Errorf("aliyun sms transport error")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SMSResult{}, fmt.Errorf("aliyun sms status %d", resp.StatusCode)
	}
	var body struct {
		Code string `json:"Code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return SMSResult{}, err
	}
	if body.Code != "OK" {
		return SMSResult{}, fmt.Errorf("aliyun sms error: %s", body.Code)
	}
	return SMSResult{Provider: "aliyun"}, nil
}

func aliyunEnc(s string) string {
	e := url.QueryEscape(s)
	e = strings.ReplaceAll(e, "+", "%20")
	e = strings.ReplaceAll(e, "*", "%2A")
	e = strings.ReplaceAll(e, "%7E", "~")
	return e
}

// TencentSMS implements Tencent Cloud SMS v20210111 TC3-HMAC-SHA256 SendSms.
type TencentSMS struct {
	cfg config.Config
	cli *http.Client
}

func (s *TencentSMS) Name() string { return "tencent" }
func (s *TencentSMS) SendCode(ctx context.Context, phone, code string) (SMSResult, error) {
	if s.cfg.SMSAccessKey == "" || s.cfg.SMSSecretKey == "" || s.cfg.SMSSDKAppID == "" || s.cfg.SMSSignName == "" || s.cfg.SMSTemplateCode == "" {
		return SMSResult{}, fmt.Errorf("Tencent SMS credentials, SDK app ID, signature or template not configured")
	}
	host := "sms.tencentcloudapi.com"
	service := "sms"
	now := time.Now().UTC()
	ts := strconv.FormatInt(now.Unix(), 10)
	date := now.Format("2006-01-02")

	payload, _ := json.Marshal(map[string]any{
		"PhoneNumberSet":   []string{"+86" + phone},
		"SmsSdkAppId":      s.cfg.SMSSDKAppID,
		"SignName":         s.cfg.SMSSignName,
		"TemplateId":       s.cfg.SMSTemplateCode,
		"TemplateParamSet": []string{code, "5"},
	})
	h := sha256.Sum256(payload)
	canonical := fmt.Sprintf("POST\n/\n\ncontent-type:application/json; charset=utf-8\nhost:%s\n\ncontent-type;host\n%s", host, hex.EncodeToString(h[:]))
	ch := sha256.Sum256([]byte(canonical))
	scope := date + "/" + service + "/tc3_request"
	strToSign := "TC3-HMAC-SHA256\n" + ts + "\n" + scope + "\n" + hex.EncodeToString(ch[:])
	hmacSha := func(key []byte, msg string) []byte {
		m := hmac.New(sha256.New, key)
		m.Write([]byte(msg))
		return m.Sum(nil)
	}
	secretDate := hmacSha([]byte("TC3"+s.cfg.SMSSecretKey), date)
	secretService := hmacSha(secretDate, service)
	secretSigning := hmacSha(secretService, "tc3_request")
	sig := hex.EncodeToString(hmacSha(secretSigning, strToSign))
	authz := fmt.Sprintf("TC3-HMAC-SHA256 Credential=%s/%s, SignedHeaders=content-type;host, Signature=%s", s.cfg.SMSAccessKey, scope, sig)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+host, bytes.NewReader(payload))
	if err != nil {
		return SMSResult{}, err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Host", host)
	req.Header.Set("X-TC-Action", "SendSms")
	req.Header.Set("X-TC-Version", "2021-01-11")
	req.Header.Set("X-TC-Region", "ap-guangzhou")
	req.Header.Set("X-TC-Timestamp", ts)
	req.Header.Set("Authorization", authz)
	resp, err := s.cli.Do(req)
	if err != nil {
		return SMSResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SMSResult{}, fmt.Errorf("tencent sms status %d", resp.StatusCode)
	}
	var body struct {
		Response struct {
			Error         *struct{ Code string }
			SendStatusSet []struct{ Code, PhoneNumber string }
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&body); err != nil {
		return SMSResult{}, err
	}
	if problem := body.Response.Error; problem != nil {
		return SMSResult{}, fmt.Errorf("tencent sms error: %s", problem.Code)
	}
	status := body.Response.SendStatusSet
	if len(status) != 1 || status[0].PhoneNumber != "+86"+phone || status[0].Code != "Ok" {
		return SMSResult{}, fmt.Errorf("tencent sms gateway did not accept the request")
	}
	return SMSResult{Provider: "tencent"}, nil
}
