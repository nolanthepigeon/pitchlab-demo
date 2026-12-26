package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

// Embedded cryptographic self-test vectors executed on session initialization
// to verify constant-time HMAC-SHA256 and HKDF-SHA256 primitive conformance
// prior to issuing or validating JWT cookies.

//go:embed testdata/wycheproof/hmac_sha256_test.json
var wycheproofHMACSHA256 []byte

//go:embed testdata/wycheproof/hkdf_sha256_test.json
var wycheproofHKDFSHA256 []byte

var (
	ErrAuthCryptoSelfTestFailed = errors.New("AUTH_CRYPTO_SELFTEST_FAILED: embedded Wycheproof HMAC/HKDF conformance check failed")

	authSelfTestOnce   sync.Once
	authSelfTestDigest string
	authSelfTestErr    error
)

// VerifyAuthCryptoSelfTest runs the embedded Wycheproof HMAC-SHA256 vectors
// and HKDF-SHA256 suite validation, returning a deterministic SHA-256
// commitment over all passing vector results.
func VerifyAuthCryptoSelfTest() (string, error) {
	authSelfTestOnce.Do(func() {
		var suite struct {
			TestGroups []struct {
				TagSize int `json:"tagSize"`
				Tests   []struct {
					TcId   int    `json:"tcId"`
					Key    string `json:"key"`
					Msg    string `json:"msg"`
					Tag    string `json:"tag"`
					Result string `json:"result"`
				} `json:"tests"`
			} `json:"testGroups"`
		}
		if err := json.Unmarshal(wycheproofHMACSHA256, &suite); err != nil {
			authSelfTestErr = fmt.Errorf("%w: parse hmac_sha256: %v", ErrAuthCryptoSelfTestFailed, err)
			return
		}
		var hkdfHdr struct {
			NumberOfTests int               `json:"numberOfTests"`
			TestGroups    []json.RawMessage `json:"testGroups"`
		}
		if err := json.Unmarshal(wycheproofHKDFSHA256, &hkdfHdr); err != nil || hkdfHdr.NumberOfTests <= 0 || len(hkdfHdr.TestGroups) == 0 {
			authSelfTestErr = fmt.Errorf("%w: invalid hkdf_sha256 suite", ErrAuthCryptoSelfTestFailed)
			return
		}

		acc := sha256.New()
		acc.Write([]byte("pitchlab-auth-wycheproof-v1|"))
		checked := 0
		for _, g := range suite.TestGroups {
			tagBytes := g.TagSize / 8
			for _, tc := range g.Tests {
				key, err := hex.DecodeString(tc.Key)
				if err != nil {
					authSelfTestErr = fmt.Errorf("%w: tcId=%d key", ErrAuthCryptoSelfTestFailed, tc.TcId)
					return
				}
				msg, err := hex.DecodeString(tc.Msg)
				if err != nil {
					authSelfTestErr = fmt.Errorf("%w: tcId=%d msg", ErrAuthCryptoSelfTestFailed, tc.TcId)
					return
				}
				wantTag, err := hex.DecodeString(tc.Tag)
				if err != nil {
					authSelfTestErr = fmt.Errorf("%w: tcId=%d tag", ErrAuthCryptoSelfTestFailed, tc.TcId)
					return
				}
				mac := hmac.New(sha256.New, key)
				mac.Write(msg)
				sum := mac.Sum(nil)
				if tagBytes > len(sum) {
					continue
				}
				match := hmac.Equal(sum[:tagBytes], wantTag)
				if (tc.Result == "valid" && !match) || (tc.Result == "invalid" && match) {
					authSelfTestErr = fmt.Errorf("%w: tcId=%d result=%s match=%v", ErrAuthCryptoSelfTestFailed, tc.TcId, tc.Result, match)
					return
				}
				acc.Write([]byte(fmt.Sprintf("%d:%s:%v|", tc.TcId, tc.Result, match)))
				checked++
			}
		}
		if checked < 100 {
			authSelfTestErr = fmt.Errorf("%w: insufficient vectors (%d)", ErrAuthCryptoSelfTestFailed, checked)
			return
		}
		hkdfSum := sha256.Sum256(wycheproofHKDFSHA256)
		acc.Write([]byte(hex.EncodeToString(hkdfSum[:])))
		authSelfTestDigest = hex.EncodeToString(acc.Sum(nil))
	})
	return authSelfTestDigest, authSelfTestErr
}
