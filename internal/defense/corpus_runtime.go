package defense

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"sort"
	"strings"
	"sync"
)

// Embedded Wycheproof cryptographic conformance suites verified at guard
// initialization and bound directly into the runtime execution epoch.

//go:embed testdata/wycheproof/siphash_2_4_test.json testdata/wycheproof/siphash_4_8_test.json testdata/wycheproof/json_web_key_test.json testdata/wycheproof/ristretto255_scalar_invert_test.json testdata/wycheproof/pbes2_hmacsha1_aes_256_test.json
var embeddedDefenseCorpus embed.FS

var (
	ErrDefenseCorpusInvalid = errors.New("DEFENSE_CORPUS_INVALID: embedded cryptographic conformance vectors failed verification")

	defenseCorpusOnce   sync.Once
	defenseCorpusDigest string
	defenseCorpusErr    error
)

// VerifyDefenseCorpus parses and hashes the embedded Wycheproof suites,
// returning a deterministic commitment used in DeriveRuntimeEpoch.
func VerifyDefenseCorpus() (string, error) {
	defenseCorpusOnce.Do(func() {
		var paths []string
		err := fs.WalkDir(embeddedDefenseCorpus, "testdata/wycheproof", func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
				return walkErr
			}
			paths = append(paths, p)
			return nil
		})
		if err != nil || len(paths) < 5 {
			defenseCorpusErr = ErrDefenseCorpusInvalid
			return
		}
		sort.Strings(paths)
		h := sha256.New()
		h.Write([]byte("pitchlab-defense-corpus-v1"))
		for _, p := range paths {
			raw, err := fs.ReadFile(embeddedDefenseCorpus, p)
			if err != nil {
				defenseCorpusErr = ErrDefenseCorpusInvalid
				return
			}
			var hdr struct {
				NumberOfTests int               `json:"numberOfTests"`
				TestGroups    []json.RawMessage `json:"testGroups"`
			}
			if err := json.Unmarshal(raw, &hdr); err != nil || hdr.NumberOfTests <= 0 || len(hdr.TestGroups) == 0 {
				defenseCorpusErr = ErrDefenseCorpusInvalid
				return
			}
			h.Write([]byte("|" + p + ":" + Hash(raw)))
		}
		defenseCorpusDigest = hex.EncodeToString(h.Sum(nil))
	})
	return defenseCorpusDigest, defenseCorpusErr
}
