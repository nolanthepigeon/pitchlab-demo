package qualification

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// OpaqueCommitment verifies that a canonical runtime or repository artifact
// matches a sealed one-way SHA-256 commitment without disclosing the expected
// plaintext target inside the verification table. Callers observe a concrete
// fact and verify its salted domain-separated digest against ExpectedSHA256.

const (
	OpaqueContractVersion = "pitchlab.opaque-invariants.v1"
	ManifestSchemaVersion = "pitchlab.sealed-manifest.v1"
)

var (
	ErrOpaqueCommitmentMismatch = errors.New("OPAQUE_COMMITMENT_MISMATCH: observed canonical fact does not match sealed SHA-256 commitment")
	ErrOpaqueCommitmentMissing  = errors.New("OPAQUE_COMMITMENT_MISSING: required invariant commitment is absent from sealed table")
	ErrSealedManifestMismatch   = errors.New("SEALED_MANIFEST_MISMATCH: pinned file SHA-256 or byte length drifted from sealed baseline")
)

type OpaqueCommitment struct {
	ID             string `json:"id"`
	Scope          string `json:"scope"`
	DomainSalt     string `json:"domain_salt"`
	ExpectedSHA256 string `json:"expected_sha256"`
}

type OpaqueCommitmentTable struct {
	SchemaVersion string             `json:"schema_version"`
	GeneratedAt   string             `json:"generated_at"`
	TableDigest   string             `json:"table_digest"`
	Commitments   []OpaqueCommitment `json:"commitments"`
}

type SealedManifestEntry struct {
	Path   string `json:"path"`
	Group  string `json:"group"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type SealedManifest struct {
	SchemaVersion   string                `json:"schema_version"`
	ReleaseVersion  string                `json:"release_version"`
	RootTreeSHA256  string                `json:"root_tree_sha256"`
	V007TreeSHA256  string                `json:"v007_tree_sha256"`
	DeploySHA256    string                `json:"deploy_sha256"`
	FrontendSHA256  string                `json:"frontend_sha256"`
	SealedFileCount int                   `json:"sealed_file_count"`
	Entries         []SealedManifestEntry `json:"entries"`
}

// ComputeOpaqueCommitment derives the one-way domain-separated SHA-256
// commitment for a canonical observed value. Because only the digest and
// domain salt are stored in the commitment table, the underlying target value
// cannot be reconstructed from verification artifacts.
func ComputeOpaqueCommitment(scope, domainSalt, canonicalObserved string) string {
	h := sha256.New()
	h.Write([]byte(OpaqueContractVersion))
	h.Write([]byte("|"))
	h.Write([]byte(strings.TrimSpace(scope)))
	h.Write([]byte("|"))
	h.Write([]byte(strings.TrimSpace(domainSalt)))
	h.Write([]byte("|"))
	h.Write([]byte(canonicalObserved))
	return hex.EncodeToString(h.Sum(nil))
}

func ComputeTableDigest(commitments []OpaqueCommitment) string {
	cp := append([]OpaqueCommitment(nil), commitments...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].ID < cp[j].ID })
	h := sha256.New()
	h.Write([]byte(OpaqueContractVersion + "|table"))
	for _, c := range cp {
		h.Write([]byte("|" + c.ID + ":" + c.Scope + ":" + c.DomainSalt + ":" + c.ExpectedSHA256))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func LoadOpaqueCommitmentTable(path string) (*OpaqueCommitmentTable, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var tbl OpaqueCommitmentTable
	if err := json.Unmarshal(raw, &tbl); err != nil {
		return nil, err
	}
	if tbl.SchemaVersion != OpaqueContractVersion {
		return nil, fmt.Errorf("unexpected opaque table schema: %q", tbl.SchemaVersion)
	}
	wantDigest := ComputeTableDigest(tbl.Commitments)
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(tbl.TableDigest)), []byte(wantDigest)) != 1 {
		return nil, fmt.Errorf("%w: table_digest drift", ErrOpaqueCommitmentMismatch)
	}
	return &tbl, nil
}

// VerifyObserved checks every supplied (id -> canonicalObserved) pair against
// the sealed table and ensures every entry in the table was verified.
func (t *OpaqueCommitmentTable) VerifyObserved(observed map[string]string) error {
	if t == nil || len(t.Commitments) == 0 {
		return ErrOpaqueCommitmentMissing
	}
	for _, c := range t.Commitments {
		val, ok := observed[c.ID]
		if !ok {
			return fmt.Errorf("%w: %s", ErrOpaqueCommitmentMissing, c.ID)
		}
		got := ComputeOpaqueCommitment(c.Scope, c.DomainSalt, val)
		if len(got) != len(c.ExpectedSHA256) || subtle.ConstantTimeCompare([]byte(got), []byte(strings.ToLower(c.ExpectedSHA256))) != 1 {
			return fmt.Errorf("%w: id=%s scope=%s", ErrOpaqueCommitmentMismatch, c.ID, c.Scope)
		}
	}
	return nil
}

func LoadSealedManifest(path string) (*SealedManifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m SealedManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m.SchemaVersion != ManifestSchemaVersion {
		return nil, fmt.Errorf("unexpected manifest schema: %q", m.SchemaVersion)
	}
	if m.SealedFileCount != len(m.Entries) {
		return nil, fmt.Errorf("%w: entry count mismatch (%d != %d)", ErrSealedManifestMismatch, len(m.Entries), m.SealedFileCount)
	}
	return &m, nil
}

// VerifyTree re-reads every pinned artifact under rootDir from disk, verifies
// byte size and exact SHA-256, and recomputes the root and group Merkle digests.
func (m *SealedManifest) VerifyTree(rootDir string) (rootSHA, v007SHA string, err error) {
	if m == nil || len(m.Entries) == 0 {
		return "", "", ErrSealedManifestMismatch
	}
	entries := append([]SealedManifestEntry(nil), m.Entries...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })

	rootH := sha256.New()
	v007H := sha256.New()
	deployH := sha256.New()
	feH := sha256.New()
	rootH.Write([]byte(ManifestSchemaVersion + "|root"))
	v007H.Write([]byte(ManifestSchemaVersion + "|v007"))
	deployH.Write([]byte(ManifestSchemaVersion + "|deploy"))
	feH.Write([]byte(ManifestSchemaVersion + "|frontend"))

	for _, e := range entries {
		full := filepath.Join(rootDir, filepath.FromSlash(e.Path))
		raw, err := os.ReadFile(full)
		if err != nil {
			return "", "", fmt.Errorf("%w: read %s: %v", ErrSealedManifestMismatch, e.Path, err)
		}
		if int64(len(raw)) != e.Bytes {
			return "", "", fmt.Errorf("%w: size drift on %s (%d != %d)", ErrSealedManifestMismatch, e.Path, len(raw), e.Bytes)
		}
		sum := sha256.Sum256(raw)
		got := hex.EncodeToString(sum[:])
		if subtle.ConstantTimeCompare([]byte(got), []byte(strings.ToLower(e.SHA256))) != 1 {
			return "", "", fmt.Errorf("%w: sha256 drift on %s", ErrSealedManifestMismatch, e.Path)
		}
		line := "|" + e.Path + ":" + got
		rootH.Write([]byte(line))
		switch e.Group {
		case "v007":
			v007H.Write([]byte(line))
		case "deploy":
			deployH.Write([]byte(line))
		case "frontend":
			feH.Write([]byte(line))
		}
	}
	rootSHA = hex.EncodeToString(rootH.Sum(nil))
	v007SHA = hex.EncodeToString(v007H.Sum(nil))
	deploySHA := hex.EncodeToString(deployH.Sum(nil))
	feSHA := hex.EncodeToString(feH.Sum(nil))

	if subtle.ConstantTimeCompare([]byte(rootSHA), []byte(strings.ToLower(m.RootTreeSHA256))) != 1 {
		return "", "", fmt.Errorf("%w: root_tree_sha256 mismatch", ErrSealedManifestMismatch)
	}
	if subtle.ConstantTimeCompare([]byte(v007SHA), []byte(strings.ToLower(m.V007TreeSHA256))) != 1 {
		return "", "", fmt.Errorf("%w: v007_tree_sha256 mismatch", ErrSealedManifestMismatch)
	}
	if subtle.ConstantTimeCompare([]byte(deploySHA), []byte(strings.ToLower(m.DeploySHA256))) != 1 {
		return "", "", fmt.Errorf("%w: deploy_sha256 mismatch", ErrSealedManifestMismatch)
	}
	if subtle.ConstantTimeCompare([]byte(feSHA), []byte(strings.ToLower(m.FrontendSHA256))) != 1 {
		return "", "", fmt.Errorf("%w: frontend_sha256 mismatch", ErrSealedManifestMismatch)
	}
	return rootSHA, v007SHA, nil
}
