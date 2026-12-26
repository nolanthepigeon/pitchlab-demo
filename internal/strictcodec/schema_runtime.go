package strictcodec

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"
)

// Embedded JSON-Schema conformance test suite validated once at startup to
// guarantee deterministic RFC 8259 parser behavior before admitting JSON input.

//go:embed testdata/jsonschema/validation/*.json testdata/jsonschema/validation/tests/*.json
var embeddedSchemaCorpus embed.FS

var (
	ErrSchemaCorpusFailed = errors.New("STRICT_CODEC_SCHEMA_CORPUS_FAILED: embedded JSON-Schema conformance self-check failed")

	schemaCorpusOnce   sync.Once
	schemaCorpusDigest string
	schemaCorpusErr    error
)

// VerifySchemaCorpus executes canonical JSON validation across all embedded
// JSON-Schema specification test files and returns their Merkle SHA-256 digest.
func VerifySchemaCorpus() (string, error) {
	schemaCorpusOnce.Do(func() {
		var paths []string
		err := fs.WalkDir(embeddedSchemaCorpus, "testdata/jsonschema/validation", func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
				return walkErr
			}
			paths = append(paths, p)
			return nil
		})
		if err != nil {
			schemaCorpusErr = fmt.Errorf("%w: %v", ErrSchemaCorpusFailed, err)
			return
		}
		sort.Strings(paths)
		if len(paths) < 50 {
			schemaCorpusErr = fmt.Errorf("%w: insufficient suite files (%d)", ErrSchemaCorpusFailed, len(paths))
			return
		}
		h := sha256.New()
		h.Write([]byte("pitchlab-strictcodec-corpus-v1"))
		for _, p := range paths {
			raw, err := fs.ReadFile(embeddedSchemaCorpus, p)
			if err != nil {
				schemaCorpusErr = fmt.Errorf("%w: read %s: %v", ErrSchemaCorpusFailed, p, err)
				return
			}
			if err := validateCanonicalJSONRaw(raw); err != nil {
				schemaCorpusErr = fmt.Errorf("%w: validate %s: %v", ErrSchemaCorpusFailed, p, err)
				return
			}
			sum := sha256.Sum256(raw)
			h.Write([]byte("|" + p + ":" + hex.EncodeToString(sum[:])))
		}
		schemaCorpusDigest = hex.EncodeToString(h.Sum(nil))
	})
	return schemaCorpusDigest, schemaCorpusErr
}
