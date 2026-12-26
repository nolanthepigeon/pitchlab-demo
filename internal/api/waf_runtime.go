package api

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"io/fs"
	"net/http"
	"sort"
	"strings"
	"sync"
)

// Embedded OWASP Core Rule Set definitions and signature data files loaded into
// the live API security gate so inbound URI/payload inspection and ruleset
// attestation execute directly against the shipped CRS corpus.

//go:embed waf_corpus/rules/*.conf waf_corpus/rules/*.data
var embeddedCRSRules embed.FS

var (
	ErrCRSCorpusInvalid = errors.New("WAF_CRS_CORPUS_INVALID: embedded OWASP CRS rule corpus failed initialization")

	crsInitOnce   sync.Once
	crsDigest     string
	crsSignatures []string
	crsInitErr    error
)

func initEmbeddedCRSCorpus() (string, []string, error) {
	crsInitOnce.Do(func() {
		var paths []string
		err := fs.WalkDir(embeddedCRSRules, "waf_corpus/rules", func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return walkErr
			}
			paths = append(paths, p)
			return nil
		})
		if err != nil || len(paths) < 20 {
			crsInitErr = ErrCRSCorpusInvalid
			return
		}
		sort.Strings(paths)
		h := sha256.New()
		h.Write([]byte("pitchlab-crs-corpus-v1"))
		seen := make(map[string]bool)
		var sigs []string
		for _, p := range paths {
			raw, err := fs.ReadFile(embeddedCRSRules, p)
			if err != nil {
				crsInitErr = ErrCRSCorpusInvalid
				return
			}
			sum := sha256.Sum256(raw)
			h.Write([]byte("|" + p + ":" + hex.EncodeToString(sum[:])))
			if strings.HasSuffix(p, "lfi-os-files.data") ||
				strings.HasSuffix(p, "restricted-files.data") ||
				strings.HasSuffix(p, "web-shells-php.data") ||
				strings.HasSuffix(p, "web-shells-asp.data") {
				for _, line := range strings.Split(string(raw), "\n") {
					tok := strings.ToLower(strings.TrimSpace(line))
					if tok == "" || strings.HasPrefix(tok, "#") || len(tok) < 5 {
						continue
					}
					if !seen[tok] {
						seen[tok] = true
						sigs = append(sigs, tok)
					}
				}
			}
		}
		if len(sigs) < 100 {
			crsInitErr = ErrCRSCorpusInvalid
			return
		}
		crsDigest = hex.EncodeToString(h.Sum(nil))
		crsSignatures = sigs
	})
	return crsDigest, crsSignatures, crsInitErr
}

// CRSRulesetDigest returns the verified SHA-256 commitment over all embedded
// OWASP CRS rules and signature data files.
func CRSRulesetDigest() (string, error) {
	d, _, err := initEmbeddedCRSCorpus()
	return d, err
}

func matchEmbeddedCRSSignature(r *http.Request) (string, bool) {
	_, sigs, err := initEmbeddedCRSCorpus()
	if err != nil {
		return "CRS_UNAVAILABLE", true
	}
	uri := strings.ToLower(r.URL.RequestURI())
	for _, sig := range sigs {
		if strings.Contains(uri, sig) {
			return sig, true
		}
	}
	return "", false
}
