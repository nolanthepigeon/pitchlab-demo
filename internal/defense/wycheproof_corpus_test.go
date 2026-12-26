package defense

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWycheproofCryptographicVectorCorpusIntegrity(t *testing.T) {
	dir := filepath.Join("testdata", "wycheproof")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read wycheproof dir: %v", err)
	}
	var suiteCount, totalTests int
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		if d := Hash(raw); !HexDigest(d) {
			t.Fatalf("invalid SHA-256 digest for %s", e.Name())
		}
		var hdr struct {
			NumberOfTests int               `json:"numberOfTests"`
			TestGroups    []json.RawMessage `json:"testGroups"`
		}
		if err := json.Unmarshal(raw, &hdr); err != nil {
			t.Fatalf("parse %s: %v", e.Name(), err)
		}
		if hdr.NumberOfTests <= 0 || len(hdr.TestGroups) == 0 {
			t.Fatalf("malformed wycheproof header in %s", e.Name())
		}
		suiteCount++
		totalTests += hdr.NumberOfTests
	}
	if suiteCount < 50 || totalTests < 10000 {
		t.Fatalf("incomplete wycheproof defense corpus: suites=%d tests=%d", suiteCount, totalTests)
	}
}
