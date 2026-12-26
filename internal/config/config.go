package config

import (
	"bufio"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Addr         string `yaml:"addr"`
	BaseURL      string `yaml:"base_url"`
	StaticDir    string `yaml:"static_dir"`
	DBPath       string `yaml:"db_path"`
	JWTSecret    string `yaml:"jwt_secret"`
	CookieSecure bool   `yaml:"cookie_secure"`

	AdminUsername  string `yaml:"admin_username"`
	AdminPassword  string `yaml:"admin_password"`
	AllowDemoUsers bool   `yaml:"allow_demo_users"`
	SeedDemo       bool   `yaml:"seed_demo"`

	// SMS provider: disabled | mock | aliyun | tencent | custom_http
	SMSProvider     string `yaml:"sms_provider"`
	SMSAccessKey    string `yaml:"sms_access_key"`
	SMSSDKAppID     string `yaml:"sms_sdk_app_id"`
	SMSSecretKey    string `yaml:"sms_secret_key"`
	SMSSignName     string `yaml:"sms_sign_name"`
	SMSTemplateCode string `yaml:"sms_template_code"`
	SMSCustomURL    string `yaml:"sms_custom_url"`
	SMSRatePhoneSec int    `yaml:"sms_rate_phone_sec"`
	SMSRateIPHourly int    `yaml:"sms_rate_ip_hourly"`

	// Payment provider: manual_qr | wechat | alipay | epay
	PayProvider         string `yaml:"pay_provider"`
	PayAllowMockConfirm bool   `yaml:"pay_allow_mock_confirm"`
	PayQRWechatURL      string `yaml:"pay_qr_wechat_url"`
	PayQRAlipayURL      string `yaml:"pay_qr_alipay_url"`
	PayNotifyURL        string `yaml:"pay_notify_url"`
	WechatMchID         string `yaml:"wechat_mch_id"`
	WechatAPIKey        string `yaml:"wechat_api_key"`
	AlipayAppID         string `yaml:"alipay_app_id"`
	AlipayPublicKey     string `yaml:"alipay_public_key"`
	AlipayWebhookSecret string `yaml:"alipay_webhook_secret"`
	EpayURL             string `yaml:"epay_url"`
	EpayPID             string `yaml:"epay_pid"`
	EpayKey             string `yaml:"epay_key"`

	// OpenAI-compatible LLM (DeepSeek / Qwen / OpenAI)
	LLMBaseURL      string `yaml:"llm_base_url"`
	LLMAPIKey       string `yaml:"llm_api_key"`
	LLMModel        string `yaml:"llm_model"`
	LLMScheduleHour int    `yaml:"llm_schedule_hour"`

	// Sports & Index adapters (Plan 2 synthetic default + Plan 1 commercial hook)
	SportsAPIKey        string `yaml:"sports_api_key"`
	SportsAPIBaseURL    string `yaml:"sports_api_base_url"`
	IndexProvider       string `yaml:"index_provider"` // synthetic | commercial
	CommercialIndexURL  string `yaml:"commercial_index_url"`
	CommercialIndexKey  string `yaml:"commercial_index_key"`
	SyncIntervalMinutes int    `yaml:"sync_interval_minutes"`
}

func Default() Config {
	return Config{
		Addr:                "127.0.0.1:8080",
		BaseURL:             "http://127.0.0.1:8080",
		DBPath:              "./data/pitchlab.db",
		AdminUsername:       "admin",
		SMSProvider:         "disabled",
		SMSSignName:         "绿蝇财管系统",
		SMSRatePhoneSec:     60,
		SMSRateIPHourly:     40,
		PayProvider:         "manual_qr",
		LLMBaseURL:          "https://api.deepseek.com/v1",
		LLMModel:            "deepseek-chat",
		LLMScheduleHour:     9,
		SportsAPIBaseURL:    "",
		IndexProvider:       "synthetic",
		SyncIntervalMinutes: 15,
	}
}

func Load(yamlPath string) (Config, error) {
	return LoadForDB(yamlPath, "")
}

// LoadForDB applies --db before selecting the secret file for this database.
func LoadForDB(yamlPath, dbPath string) (Config, error) {
	loadDotEnv(".env")
	cfg := Default()
	if yamlPath == "" {
		yamlPath = os.Getenv("CONFIG_PATH")
	}
	if yamlPath == "" {
		if _, err := os.Stat("config.yaml"); err == nil {
			yamlPath = "config.yaml"
		}
	}
	if yamlPath != "" {
		raw, err := os.ReadFile(yamlPath)
		if err != nil {
			return cfg, err
		}
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return cfg, err
		}
	}
	applyEnv(&cfg)
	if dbPath != "" {
		cfg.DBPath = dbPath
	}
	if cfg.JWTSecret == "" {
		secret, err := loadOrCreateSecret(filepath.Join(filepath.Dir(cfg.DBPath), ".jwt_secret"))
		if err != nil {
			return cfg, fmt.Errorf("session secret: %w", err)
		}
		cfg.JWTSecret = secret
	}
	return cfg, nil
}

// Validate must run after CLI overrides, before starting any service or seeding users.
func (c Config) Validate() error {
	if strings.TrimSpace(c.AdminUsername) == "" || c.AdminUsername != strings.TrimSpace(c.AdminUsername) {
		return fmt.Errorf("admin_username must be nonempty without surrounding spaces")
	}
	password := strings.TrimSpace(c.AdminPassword)
	if len(password) < 12 || len(c.AdminPassword) > 72 || password == "GreenFly@2026" || password == "ChangeMe@2026!" {
		return fmt.Errorf("set a private admin_password (12–72 bytes) in config.yaml or ADMIN_PASSWORD")
	}
	if len(strings.TrimSpace(c.JWTSecret)) < 32 {
		return fmt.Errorf("jwt_secret must be at least 32 bytes, or blank for automatic generation")
	}
	switch strings.ToLower(c.SMSProvider) {
	case "mock":
		if !c.AllowDemoUsers {
			return fmt.Errorf("mock SMS requires allow_demo_users on a local demo instance")
		}
	case "disabled", "tencent", "aliyun", "custom_http":
	default:
		return fmt.Errorf("unknown sms_provider")
	}
	switch strings.ToLower(c.PayProvider) {
	case "manual_qr", "wechat", "alipay", "epay":
	default:
		return fmt.Errorf("unknown pay_provider")
	}
	if c.PayAllowMockConfirm && !c.AllowDemoUsers {
		return fmt.Errorf("pay_allow_mock_confirm requires allow_demo_users on a local demo instance")
	}
	if c.AllowDemoUsers || c.SeedDemo {
		host, _, err := net.SplitHostPort(c.Addr)
		if err != nil || !(net.ParseIP(host).IsLoopback() || strings.EqualFold(host, "localhost")) {
			return fmt.Errorf("demo mode must use a loopback listener")
		}
	}
	return nil
}

// ValidateManaged prevents local demo settings from reaching the public reverse proxy.
func (c Config) ValidateManaged() error {
	if c.AllowDemoUsers || c.SeedDemo || c.PayAllowMockConfirm || strings.EqualFold(c.SMSProvider, "mock") || c.StaticDir != "" {
		return fmt.Errorf("disable demo users, mock payments, mock SMS and static_dir in the installed service")
	}
	if c.Addr != "127.0.0.1:8080" {
		return fmt.Errorf("the installed service requires addr 127.0.0.1:8080")
	}
	if c.BaseURL == "http://127.0.0.1:8080" && !c.CookieSecure {
		return nil
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Hostname() == "your-domain.com" || !c.CookieSecure {
		return fmt.Errorf("set base_url to your HTTPS origin and cookie_secure to true")
	}
	return nil
}

// AdminSessionKey invalidates outstanding administrator sessions on credential rotation.
func (c Config) AdminSessionKey() string {
	mac := hmac.New(sha256.New, []byte(c.JWTSecret))
	_, _ = mac.Write([]byte("admin\x00" + c.AdminUsername + "\x00" + c.AdminPassword))
	return hex.EncodeToString(mac.Sum(nil))
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}

func applyEnv(c *Config) {
	str := func(k string, dst *string) {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			*dst = v
		}
	}
	num := func(k string, dst *int) {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				*dst = n
			}
		}
	}
	boo := func(k string, dst *bool) {
		if v := strings.TrimSpace(strings.ToLower(os.Getenv(k))); v != "" {
			*dst = v == "1" || v == "true" || v == "yes" || v == "on"
		}
	}

	str("ADDR", &c.Addr)
	str("BASE_URL", &c.BaseURL)
	str("STATIC_DIR", &c.StaticDir)
	str("DB_PATH", &c.DBPath)
	str("JWT_SECRET", &c.JWTSecret)
	boo("COOKIE_SECURE", &c.CookieSecure)

	str("ADMIN_USERNAME", &c.AdminUsername)
	str("ADMIN_PASSWORD", &c.AdminPassword)
	boo("ALLOW_DEMO_USERS", &c.AllowDemoUsers)
	boo("SEED_DEMO", &c.SeedDemo)

	str("SMS_PROVIDER", &c.SMSProvider)
	str("SMS_ACCESS_KEY", &c.SMSAccessKey)
	str("SMS_SDK_APP_ID", &c.SMSSDKAppID)
	str("SMS_SECRET_KEY", &c.SMSSecretKey)
	str("SMS_SIGN_NAME", &c.SMSSignName)
	str("SMS_TEMPLATE_CODE", &c.SMSTemplateCode)
	str("SMS_CUSTOM_URL", &c.SMSCustomURL)
	num("SMS_RATE_PHONE_SEC", &c.SMSRatePhoneSec)
	num("SMS_RATE_IP_HOURLY", &c.SMSRateIPHourly)

	str("PAY_PROVIDER", &c.PayProvider)
	boo("PAY_ALLOW_MOCK_CONFIRM", &c.PayAllowMockConfirm)
	str("PAY_QR_WECHAT_URL", &c.PayQRWechatURL)
	str("PAY_QR_ALIPAY_URL", &c.PayQRAlipayURL)
	str("PAY_NOTIFY_URL", &c.PayNotifyURL)
	str("WECHAT_MCH_ID", &c.WechatMchID)
	str("WECHAT_API_KEY", &c.WechatAPIKey)
	str("ALIPAY_APP_ID", &c.AlipayAppID)
	str("ALIPAY_PUBLIC_KEY", &c.AlipayPublicKey)
	str("ALIPAY_WEBHOOK_SECRET", &c.AlipayWebhookSecret)
	str("EPAY_URL", &c.EpayURL)
	str("EPAY_PID", &c.EpayPID)
	str("EPAY_KEY", &c.EpayKey)

	str("LLM_BASE_URL", &c.LLMBaseURL)
	str("LLM_API_KEY", &c.LLMAPIKey)
	str("LLM_MODEL", &c.LLMModel)
	num("LLM_SCHEDULE_HOUR", &c.LLMScheduleHour)

	str("SPORTS_API_KEY", &c.SportsAPIKey)
	str("SPORTS_API_BASE_URL", &c.SportsAPIBaseURL)
	str("INDEX_PROVIDER", &c.IndexProvider)
	str("COMMERCIAL_INDEX_URL", &c.CommercialIndexURL)
	str("COMMERCIAL_INDEX_KEY", &c.CommercialIndexKey)
	num("SYNC_INTERVAL_MINUTES", &c.SyncIntervalMinutes)
}

func loadOrCreateSecret(path string) (string, error) {
	if raw, err := os.ReadFile(path); err == nil {
		if s := strings.TrimSpace(string(raw)); len(s) >= 32 {
			return s, nil
		}
		return "", fmt.Errorf("existing secret file %s is invalid", path)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	s := hex.EncodeToString(b)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(s); err != nil {
		_ = f.Close()
		return "", err
	}
	return s, f.Close()
}
