package auth

import (
	"fmt"
	"sync"
	"time"
)

// SMSLimiter enforces lightweight per-phone cooldown and per-IP hourly caps.
type SMSLimiter struct {
	mu           sync.Mutex
	phoneSec     time.Duration
	ipHourlyMax  int
	phoneLast    map[string]time.Time
	ipTimestamps map[string][]time.Time
}

func NewSMSLimiter(phoneSec int, ipHourlyMax int) *SMSLimiter {
	if phoneSec <= 0 {
		phoneSec = 60
	}
	if ipHourlyMax <= 0 {
		ipHourlyMax = 40
	}
	return &SMSLimiter{
		phoneSec:     time.Duration(phoneSec) * time.Second,
		ipHourlyMax:  ipHourlyMax,
		phoneLast:    make(map[string]time.Time),
		ipTimestamps: make(map[string][]time.Time),
	}
}

func (l *SMSLimiter) Allow(phone, ip string, now time.Time) (bool, string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if last, ok := l.phoneLast[phone]; ok {
		rem := l.phoneSec - now.Sub(last)
		if rem > 0 {
			return false, fmt.Sprintf("请求过于频繁，请 %d 秒后重试", int(rem.Seconds())+1)
		}
	}

	cutoff := now.Add(-time.Hour)
	list := l.ipTimestamps[ip]
	kept := list[:0]
	for _, ts := range list {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= l.ipHourlyMax {
		l.ipTimestamps[ip] = kept
		return false, "当前网络发送验证码次数已达上限，请稍后再试"
	}

	l.phoneLast[phone] = now
	l.ipTimestamps[ip] = append(kept, now)
	return true, ""
}
