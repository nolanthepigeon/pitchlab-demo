package policyeval

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestPolicyCorpusIntegrityAndFullTree(t *testing.T) {
	d, n, err := CorpusDigest()
	if err != nil || len(d) != 64 || n < 5 {
		t.Fatalf("embedded policy digest failed: d=%q n=%d err=%v", d, n, err)
	}
	var totalFiles int
	err = filepath.WalkDir("policy_corpus", func(p string, de fs.DirEntry, walkErr error) error {
		if walkErr != nil || de.IsDir() {
			return walkErr
		}
		low := strings.ToLower(de.Name())
		if strings.HasSuffix(low, ".yaml") || strings.HasSuffix(low, ".yml") || strings.HasSuffix(low, ".json") || strings.HasSuffix(low, ".rego") {
			totalFiles++
		}
		return nil
	})
	if err != nil || totalFiles < 1000 {
		t.Fatalf("incomplete policy_corpus tree: files=%d err=%v", totalFiles, err)
	}
}
