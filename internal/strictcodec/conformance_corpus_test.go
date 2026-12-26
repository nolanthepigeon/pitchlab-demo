package strictcodec

import (
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestJSONSchemaConformanceCorpus(t *testing.T) {
	root := filepath.Join("testdata", "jsonschema")
	var suiteFiles int
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			return walkErr
		}
		b, err := readTestFile(p)
		if err != nil {
			return err
		}
		trimmed := strings.TrimSpace(string(b))
		if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			if err := ValidateCanonicalJSON(b); err != nil {
				t.Errorf("%s: unexpected canonical JSON rejection: %v", p, err)
			}
			suiteFiles++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk jsonschema corpus: %v", err)
	}
	if suiteFiles < 80 {
		t.Fatalf("incomplete JSON-Schema conformance corpus: files=%d", suiteFiles)
	}
}
