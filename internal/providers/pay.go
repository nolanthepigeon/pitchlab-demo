package providers

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"pitchlab/internal/config"
)

type CheckoutInfo struct {
	OrderID          string  `json:"orderId"`
	Provider         string  `json:"provider"`
	Channel          string  `json:"channel"` // wx | ali
	Amount           float64 `json:"amount"`
	QRImageURL       string  `json:"qrImageUrl,omitempty"`
	PayURL           string  `json:"payUrl,omitempty"`
	AllowMockConfirm bool    `json:"allowMockConfirm"`
	ManualAudit      bool    `json:"manualAudit"`
	Message          string  `json:"message"`
}

type CallbackPayload struct {
	OrderID string
	Channel string
	Amount  float64
	Raw     string
}

// Prices are kept as REAL for compatibility, but orders and callbacks must
// each represent a positive, exact whole number of fen before comparison.
func ValidPaymentAmount(amount float64) bool {
	return amount > 0 && amount < 1e13 && math.Round(amount*100)/100 == amount
}

var moneyPattern = regexp.MustCompile(`^[0-9]{1,13}(\.[0-9]{1,2})?$`)

func callbackPayload(orderID, channel, amount, raw string) (CallbackPayload, error) {
	value, err := strconv.ParseFloat(amount, 64)
	if strings.TrimSpace(orderID) == "" || err != nil || !moneyPattern.MatchString(amount) || !ValidPaymentAmount(value) {
		return CallbackPayload{}, fmt.Errorf("invalid payment order or amount")
	}
	return CallbackPayload{OrderID: orderID, Channel: channel, Amount: value, Raw: raw}, nil
}

// Check the selected method before creating an order. A static QR checkout
// without an image cannot be completed outside explicit demo mode.
func ValidateCheckout(cfg config.Config, channel string) error {
	if channel != "wx" && channel != "ali" {
		return fmt.Errorf("不支持该支付方式")
	}
	switch strings.ToLower(cfg.PayProvider) {
	case "epay":
		for _, raw := range []string{cfg.EpayURL, cfg.PayNotifyURL, cfg.BaseURL} {
			u, err := url.Parse(raw)
			if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.RawQuery != "" || u.Fragment != "" {
				return fmt.Errorf("聚合收银台地址未正确配置")
			}
		}
		if strings.TrimSpace(cfg.EpayPID) == "" || strings.TrimSpace(cfg.EpayKey) == "" {
			return fmt.Errorf("聚合收银台商户未配置")
		}
		return nil
	case "wechat":
		if channel != "wx" || strings.TrimSpace(cfg.WechatAPIKey) == "" {
			return fmt.Errorf("当前微信支付通道不可用，请确认支付方式或联系客服")
		}
	case "alipay":
		if channel != "ali" || strings.TrimSpace(cfg.AlipayWebhookSecret) == "" {
			return fmt.Errorf("当前支付宝通道不可用，请确认支付方式或联系客服")
		}
	case "manual_qr":
	default:
		return fmt.Errorf("支付服务未正确配置")
	}
	qr := cfg.PayQRWechatURL
	if channel == "ali" {
		qr = cfg.PayQRAlipayURL
	}
	if !cfg.PayAllowMockConfirm && strings.TrimSpace(qr) == "" {
		return fmt.Errorf("该支付方式尚未配置收款码，请更换方式或联系客服")
	}
	return nil
}

type PayProvider interface {
	Name() string
	CreateCheckout(orderID, channel, title string, amount float64) CheckoutInfo
	VerifyCallback(r *http.Request) (CallbackPayload, error)
}

func NewPayProvider(cfg config.Config) PayProvider {
	switch strings.ToLower(cfg.PayProvider) {
	case "wechat":
		return &WechatPay{cfg: cfg}
	case "alipay":
		return &AlipayPay{cfg: cfg}
	case "epay":
		return &EpayPay{cfg: cfg}
	default:
		return &ManualQRPay{cfg: cfg}
	}
}

// ManualQRPay displays a configured merchant QR code. The user transfers with
// an order remark and the admin reconciles the payment in #admin/orders.
// When PayAllowMockConfirm is true (dev/demo), frontend also allows instant simulated confirmation.
type ManualQRPay struct{ cfg config.Config }

func (p *ManualQRPay) Name() string { return "manual_qr" }
func (p *ManualQRPay) CreateCheckout(orderID, channel, _ string, amount float64) CheckoutInfo {
	qr := p.cfg.PayQRWechatURL
	msg := "请使用微信扫码付款并备注订单号，付款后请联系客服或等待后台审核到账"
	if channel == "ali" {
		qr = p.cfg.PayQRAlipayURL
		msg = "请使用支付宝扫码付款并备注订单号，付款后请联系客服或等待后台审核到账"
	}
	if p.cfg.PayAllowMockConfirm {
		msg = "演示/测试模式已开启：可点击下方「模拟扫码确认」即时入账，或由管理员在后台审核到账"
	}
	return CheckoutInfo{
		OrderID:          orderID,
		Provider:         "manual_qr",
		Channel:          channel,
		Amount:           amount,
		QRImageURL:       qr,
		AllowMockConfirm: p.cfg.PayAllowMockConfirm,
		ManualAudit:      true,
		Message:          msg,
	}
}
func (p *ManualQRPay) VerifyCallback(_ *http.Request) (CallbackPayload, error) {
	return CallbackPayload{}, fmt.Errorf("manual_qr does not accept public webhook callbacks; approve orders via admin console")
}

// EpayPay implements standard Chinese Epay / YiPay aggregated payment checkout & MD5 signature callback.
type EpayPay struct{ cfg config.Config }

func (p *EpayPay) Name() string { return "epay" }
func (p *EpayPay) CreateCheckout(orderID, channel, title string, amount float64) CheckoutInfo {
	payType := "wxpay"
	if channel == "ali" {
		payType = "alipay"
	}
	params := map[string]string{
		"money":        fmt.Sprintf("%.2f", amount),
		"name":         title,
		"notify_url":   strings.TrimRight(p.cfg.PayNotifyURL, "/") + "/api/pay/callback/epay",
		"out_trade_no": orderID,
		"pid":          p.cfg.EpayPID,
		"return_url":   strings.TrimRight(p.cfg.BaseURL, "/") + "/#app",
		"type":         payType,
	}
	sign := epaySign(params, p.cfg.EpayKey)
	q := url.Values{}
	for k, v := range params {
		q.Set(k, v)
	}
	q.Set("sign", sign)
	q.Set("sign_type", "MD5")
	payURL := ""
	if p.cfg.EpayURL != "" {
		payURL = strings.TrimRight(p.cfg.EpayURL, "/") + "/submit.php?" + q.Encode()
	}
	return CheckoutInfo{
		OrderID:          orderID,
		Provider:         "epay",
		Channel:          channel,
		Amount:           amount,
		PayURL:           payURL,
		AllowMockConfirm: p.cfg.PayAllowMockConfirm,
		Message:          "已创建订单，请前往聚合收银台完成支付",
	}
}
func (p *EpayPay) VerifyCallback(r *http.Request) (CallbackPayload, error) {
	if strings.TrimSpace(p.cfg.EpayKey) == "" || strings.TrimSpace(p.cfg.EpayPID) == "" {
		return CallbackPayload{}, fmt.Errorf("epay merchant not configured")
	}
	if err := r.ParseForm(); err != nil {
		return CallbackPayload{}, fmt.Errorf("invalid epay form")
	}
	params := make(map[string]string)
	for k, vs := range r.Form {
		if len(vs) != 1 {
			return CallbackPayload{}, fmt.Errorf("duplicate epay form parameter")
		}
		if k != "sign" && k != "sign_type" && vs[0] != "" {
			params[k] = vs[0]
		}
	}
	gotSign := strings.ToLower(r.Form.Get("sign"))
	if !hmac.Equal([]byte(gotSign), []byte(epaySign(params, p.cfg.EpayKey))) {
		return CallbackPayload{}, fmt.Errorf("invalid epay signature")
	}
	if params["trade_status"] != "TRADE_SUCCESS" {
		return CallbackPayload{}, fmt.Errorf("epay trade not succeeded")
	}
	if params["pid"] != p.cfg.EpayPID {
		return CallbackPayload{}, fmt.Errorf("invalid epay merchant")
	}
	channel := map[string]string{"wxpay": "wx", "alipay": "ali"}[params["type"]]
	if channel == "" {
		return CallbackPayload{}, fmt.Errorf("invalid epay channel")
	}
	return callbackPayload(params["out_trade_no"], channel, params["money"], r.Form.Encode())
}

func epaySign(params map[string]string, key string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(params[k])
	}
	b.WriteString(key)
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// WechatPay accepts a signed JSON message from a trusted adapter, not native WeChat Pay callbacks.
type WechatPay struct{ cfg config.Config }

func (p *WechatPay) Name() string { return "wechat" }
func (p *WechatPay) CreateCheckout(orderID, channel, _ string, amount float64) CheckoutInfo {
	return CheckoutInfo{
		OrderID:          orderID,
		Provider:         "wechat",
		Channel:          "wx",
		Amount:           amount,
		QRImageURL:       p.cfg.PayQRWechatURL,
		AllowMockConfirm: p.cfg.PayAllowMockConfirm,
		Message:          "请使用微信扫码付款并备注订单号，等待支付确认",
	}
}
func (p *WechatPay) VerifyCallback(r *http.Request) (CallbackPayload, error) {
	raw, err := verifyProxyMessage(r, "X-Wechat-Signature", p.cfg.WechatAPIKey)
	if err != nil {
		return CallbackPayload{}, err
	}
	var body struct {
		OutTradeNo string      `json:"out_trade_no"`
		Amount     json.Number `json:"amount"`
		TradeState string      `json:"trade_state"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return CallbackPayload{}, err
	}
	if body.TradeState != "SUCCESS" {
		return CallbackPayload{}, fmt.Errorf("wechat trade state %s", body.TradeState)
	}
	return callbackPayload(body.OutTradeNo, "wx", body.Amount.String(), string(raw))
}

// AlipayPay also uses the custom adapter contract. The public key for native
// Alipay signatures must never act as a shared HMAC secret.
type AlipayPay struct{ cfg config.Config }

func (p *AlipayPay) Name() string { return "alipay" }
func (p *AlipayPay) CreateCheckout(orderID, channel, _ string, amount float64) CheckoutInfo {
	return CheckoutInfo{
		OrderID:          orderID,
		Provider:         "alipay",
		Channel:          "ali",
		Amount:           amount,
		QRImageURL:       p.cfg.PayQRAlipayURL,
		AllowMockConfirm: p.cfg.PayAllowMockConfirm,
		Message:          "请使用支付宝扫码付款并备注订单号，等待支付确认",
	}
}
func (p *AlipayPay) VerifyCallback(r *http.Request) (CallbackPayload, error) {
	raw, err := verifyProxyMessage(r, "X-Alipay-Signature", p.cfg.AlipayWebhookSecret)
	if err != nil {
		return CallbackPayload{}, err
	}
	var body struct {
		OutTradeNo  string      `json:"out_trade_no"`
		TotalAmount json.Number `json:"total_amount"`
		TradeStatus string      `json:"trade_status"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return CallbackPayload{}, err
	}
	if body.TradeStatus != "TRADE_SUCCESS" && body.TradeStatus != "TRADE_FINISHED" {
		return CallbackPayload{}, fmt.Errorf("alipay status %s", body.TradeStatus)
	}
	return callbackPayload(body.OutTradeNo, "ali", body.TotalAmount.String(), string(raw))
}

func verifyProxyMessage(r *http.Request, header, secret string) ([]byte, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, fmt.Errorf("payment proxy secret not configured")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(raw)
	sig, err := hex.DecodeString(r.Header.Get(header))
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return nil, fmt.Errorf("invalid payment proxy signature")
	}
	return raw, nil
}
