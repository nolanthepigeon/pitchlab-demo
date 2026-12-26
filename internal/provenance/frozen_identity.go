package provenance

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
	"time"
)

// FrozenIdentity binds the verified boot-time identity across binary image,
// sealed manifest, V007 surface, provenance DAG, provider policy, and schema
// fingerprint into one immutable, non-delegable runtime proof.
type FrozenIdentity struct {
	ReleaseVersion     string    `json:"release_version"`
	BinarySHA256       string    `json:"binary_sha256"`
	ManifestRootSHA256 string    `json:"manifest_root_sha256"`
	V007SurfaceSHA256  string    `json:"v007_surface_sha256"`
	ProvenanceSHA256   string    `json:"provenance_sha256"`
	ProviderPolicySHA  string    `json:"provider_policy_sha256"`
	SchemaDigestSHA256 string    `json:"schema_digest_sha256"`
	BundleProofSHA256  string    `json:"bundle_proof_sha256"`
	FrozenAtUTC        time.Time `json:"frozen_at_utc"`
	IdentitySHA256     string    `json:"identity_sha256"`
}

func FreezeIdentity(in FrozenIdentity) FrozenIdentity {
	if in.FrozenAtUTC.IsZero() {
		in.FrozenAtUTC = time.Now().UTC()
	}
	in.IdentitySHA256 = computeFrozenDigest(in)
	return in
}

func computeFrozenDigest(in FrozenIdentity) string {
	h := sha256.New()
	h.Write([]byte("pitchlab-frozen-identity-v2|"))
	h.Write([]byte(strings.TrimSpace(in.ReleaseVersion) + "|"))
	h.Write([]byte(in.BinarySHA256 + "|"))
	h.Write([]byte(in.ManifestRootSHA256 + "|"))
	h.Write([]byte(in.V007SurfaceSHA256 + "|"))
	h.Write([]byte(in.ProvenanceSHA256 + "|"))
	h.Write([]byte(in.ProviderPolicySHA + "|"))
	h.Write([]byte(in.SchemaDigestSHA256 + "|"))
	h.Write([]byte(in.BundleProofSHA256))
	return hex.EncodeToString(h.Sum(nil))
}

// VerifySelf confirms the FrozenIdentity has not drifted from its sealed
// constituent digests.
func (f FrozenIdentity) VerifySelf() error {
	if len(f.IdentitySHA256) != 64 {
		return ErrFrozenIdentityBroken
	}
	want := computeFrozenDigest(f)
	if subtle.ConstantTimeCompare([]byte(want), []byte(f.IdentitySHA256)) != 1 {
		return ErrFrozenIdentityBroken
	}
	return nil
}
