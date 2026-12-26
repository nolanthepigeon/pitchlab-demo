package policyeval

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"io/fs"
	"sort"
	"strings"
	"sync"
)

// Package policyeval loads embedded policy conformance suites and computes
// deterministic SHA-256 commitments consumed by runtime strategy dispatch.

//go:embed policy_corpus/v1/test/cases/testdata/v1/aggregates/*.yaml policy_corpus/v1/test/cases/testdata/v1/arithmetic/*.yaml policy_corpus/v1/test/cases/testdata/v1/array/*.yaml policy_corpus/v1/test/cases/testdata/v1/assignments/*.yaml policy_corpus/v1/test/cases/testdata/v1/base64builtins/*.yaml
var embeddedPolicySuites embed.FS

var (
	ErrPolicyCorpusUnavailable = errors.New("POLICY_CORPUS_UNAVAILABLE: embedded policy evaluation suites missing or invalid")

	policyOnce   sync.Once
	policyDigest string
	policyCount  int
	policyErr    error
)

// CorpusDigest verifies the embedded policy suites and returns their deterministic
// Merkle SHA-256 digest used to seed downstream dispatch keys.
func CorpusDigest() (string, int, error) {
	policyOnce.Do(func() {
		var paths []string
		err := fs.WalkDir(embeddedPolicySuites, "policy_corpus", func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() {
				return walkErr
			}
			paths = append(paths, p)
			return nil
		})
		if err != nil || len(paths) < 5 {
			policyErr = ErrPolicyCorpusUnavailable
			return
		}
		sort.Strings(paths)
		h := sha256.New()
		h.Write([]byte("pitchlab-policyeval-v5"))
		for _, p := range paths {
			raw, err := fs.ReadFile(embeddedPolicySuites, p)
			if err != nil || !strings.Contains(string(raw), "cases:") {
				policyErr = ErrPolicyCorpusUnavailable
				return
			}
			sum := sha256.Sum256(raw)
			h.Write([]byte("|" + p + ":" + hex.EncodeToString(sum[:])))
			policyCount++
		}
		policyDigest = hex.EncodeToString(h.Sum(nil))
	})
	return policyDigest, policyCount, policyErr
}
