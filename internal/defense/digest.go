package defense

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"strings"
)

// Hash is the canonical SHA-256 helper shared across runtime readback,
// allowlist records, and operator audit evidence.
func Hash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// HexDigest accepts only a canonical 64-character lowercase SHA-256 hex digest.
func HexDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func ConstantTimeDigestEqual(a, b string) bool {
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// RequestDigest hashes the canonical HTTP request envelope without modifying
// any header or body bytes.
func RequestDigest(method, target, remote, agent string, body []byte) string {
	h := sha256.New()
	h.Write([]byte("pitchlab-request-v2|"))
	h.Write([]byte(strings.ToUpper(strings.TrimSpace(method))))
	h.Write([]byte("|"))
	h.Write([]byte(target))
	h.Write([]byte("|"))
	h.Write([]byte(remote))
	h.Write([]byte("|"))
	h.Write([]byte(agent))
	h.Write([]byte("|"))
	h.Write([]byte(Hash(body)))
	return hex.EncodeToString(h.Sum(nil))
}

// DigestChain executes an iterative domain-separated SHA-256 hash chain over
// the request policy seed and runtime readback material.
func DigestChain(seed string, material []byte, rounds int) string {
	if rounds <= 0 {
		rounds = 1
	}
	cur := sha256.Sum256(append([]byte("pitchlab-chain-v2|"+seed+"|"), material...))
	var ctr [4]byte
	for i := 1; i < rounds; i++ {
		binary.BigEndian.PutUint32(ctr[:], uint32(i))
		h := sha256.New()
		h.Write(cur[:])
		h.Write(ctr[:])
		h.Write(material)
		copy(cur[:], h.Sum(nil))
	}
	return hex.EncodeToString(cur[:])
}
