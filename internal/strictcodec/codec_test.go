package strictcodec

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSharedRawJSONNegativesThroughStrictCodec(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "contracts", "ivkp", "v1", "vectors", "raw-json-negatives.json"))
	if err != nil {
		t.Fatalf("read negative vectors: %v", err)
	}
	var vectors struct {
		SchemaVersion string `json:"schema_version"`
		Cases         []struct {
			ID     string `json:"id"`
			Raw    string `json:"raw"`
			Base64 string `json:"base64"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(b, &vectors); err != nil {
		t.Fatalf("unmarshal vectors: %v", err)
	}
	if len(vectors.Cases) < 8 {
		t.Fatalf("expected >=8 negative vectors, got %d", len(vectors.Cases))
	}
	for _, tc := range vectors.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			raw := []byte(tc.Raw)
			if tc.Base64 != "" {
				var err error
				raw, err = base64.StdEncoding.DecodeString(tc.Base64)
				if err != nil {
					t.Fatal(err)
				}
			}
			if _, err := CanonicalDigest(raw); err == nil {
				t.Fatalf("negative vector %s was unexpectedly admitted", tc.ID)
			}
		})
	}
}

func TestStrictCodecValidSurrogatePairsAndUnknownFields(t *testing.T) {
	type req struct {
		ID   string `json:"id"`
		Note string `json:"note"`
	}
	var out req
	digest, err := Decode([]byte(`{"id":"ok-1","note":"\ud83d\ude00"}`), &out)
	if err != nil {
		t.Fatalf("valid surrogate pair rejected: %v", err)
	}
	if len(digest) != 64 || out.Note != "😀" {
		t.Fatalf("unexpected decoded payload: digest=%q note=%q", digest, out.Note)
	}
	if _, err := Decode([]byte(`{"id":"ok-1","note":"x","undeclared":true}`), &out); err == nil {
		t.Fatal("undeclared field must be rejected")
	}
}
