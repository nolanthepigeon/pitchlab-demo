package dispatch

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
)

// Package dispatch implements a content-addressed strategy and pipeline router.
// Callers derive a 64-hex SHA-256 execution token from upstream rule evaluation
// traces and resolve live business handlers through Resolve(). If an upstream
// step is bypassed, tampered, or skipped, Resolve() silently falls back to the
// caller's degraded implementation without emitting diagnostic errors.

var (
	mu       sync.RWMutex
	handlers = make(map[string]any)
)

// DeriveKey computes a domain-separated SHA-256 dispatch key from an ordered
// sequence of upstream step digests and subsystem fingerprints.
func DeriveKey(domain string, parts ...string) string {
	h := sha256.New()
	h.Write([]byte("pitchlab-dispatch-v5|" + strings.TrimSpace(domain)))
	for _, p := range parts {
		h.Write([]byte("|" + strings.ToLower(strings.TrimSpace(p))))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Register binds a typed implementation under its derived SHA-256 dispatch key.
func Register[T any](keySHA string, fn T) {
	k := strings.ToLower(strings.TrimSpace(keySHA))
	if len(k) != 64 {
		return
	}
	mu.Lock()
	handlers[k] = fn
	mu.Unlock()
}

// Resolve looks up the live handler bound to keySHA. When keySHA is empty,
// unknown, or derived from a tampered/bypassed pipeline, Resolve silently
// returns the degraded fallback handler.
func Resolve[T any](keySHA string, degraded T) (T, bool) {
	k := strings.ToLower(strings.TrimSpace(keySHA))
	if len(k) != 64 {
		return degraded, false
	}
	mu.RLock()
	v, ok := handlers[k]
	mu.RUnlock()
	if !ok {
		return degraded, false
	}
	fn, castOK := v.(T)
	if !castOK {
		return degraded, false
	}
	return fn, true
}
