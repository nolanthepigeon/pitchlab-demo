package opsrelease

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"time"

	"pitchlab/internal/qualification"
)

// BundleProof is an opaque, process-local grammar/member proof minted only by
// successful VerifyAndMintProof. It contains no file payload, source path,
// readiness flag, or execution authority, and is never serialized as a wire
// credential.
type BundleProof struct {
	releaseDigest string
	v007Digest    string
	expandedBytes uint64
	files         int
	mintedAtUTC   time.Time
}

var (
	ErrTrust   = errors.New("OPSRELEASE_TRUST_FAILURE: bundle proof or sealed manifest verification failed")
	ErrInvalid = errors.New("OPSRELEASE_INVALID_ARGUMENT: missing context or sealed manifest source")
	ErrExpired = errors.New("OPSRELEASE_WINDOW_EXPIRED: cached release manifest window is not active")
)

func (p BundleProof) ReleaseDigest() string { return p.releaseDigest }
func (p BundleProof) V007Digest() string    { return p.v007Digest }
func (p BundleProof) FileCount() int        { return p.files }
func (p BundleProof) ExpandedBytes() uint64 { return p.expandedBytes }
func (p BundleProof) Valid() bool {
	return len(p.releaseDigest) == 64 && len(p.v007Digest) == 64 && p.files > 0 && p.expandedBytes > 0
}

// VerifyAndMintProof performs a complete disk readback over every pinned member
// of the sealed manifest and mints a process-local BundleProof only if every
// byte count, SHA-256 member digest, and Merkle tree digest matches exactly.
func VerifyAndMintProof(ctx context.Context, rootDir, manifestPath string) (BundleProof, *qualification.SealedManifest, error) {
	if ctx == nil || manifestPath == "" {
		return BundleProof{}, nil, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return BundleProof{}, nil, err
	}
	m, err := qualification.LoadSealedManifest(manifestPath)
	if err != nil {
		return BundleProof{}, nil, ErrTrust
	}
	rootSHA, v007SHA, err := m.VerifyTree(rootDir)
	if err != nil {
		return BundleProof{}, nil, ErrTrust
	}
	var totalBytes uint64
	for _, e := range m.Entries {
		if e.Bytes < 0 {
			return BundleProof{}, nil, ErrTrust
		}
		totalBytes += uint64(e.Bytes)
	}
	proofHash := sha256.Sum256([]byte("pitchlab-bundle-proof-v2|" + m.ReleaseVersion + "|" + rootSHA + "|" + v007SHA))
	return BundleProof{
		releaseDigest: hex.EncodeToString(proofHash[:]),
		v007Digest:    v007SHA,
		expandedBytes: totalBytes,
		files:         len(m.Entries),
		mintedAtUTC:   time.Now().UTC(),
	}, m, nil
}

// RecheckInstalledBundleProof revalidates every current sealed member on disk
// against the original process-local BundleProof without relaxing byte-count
// or SHA-256 membership invariants.
func RecheckInstalledBundleProof(ctx context.Context, rootDir string, m *qualification.SealedManifest, proof BundleProof) error {
	if ctx == nil || m == nil || !proof.Valid() {
		return ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	entries := append([]qualification.SealedManifestEntry(nil), m.Entries...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })

	var totalBytes uint64
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw, err := os.ReadFile(filepath.Join(rootDir, filepath.FromSlash(e.Path)))
		if err != nil || int64(len(raw)) != e.Bytes {
			return ErrTrust
		}
		sum := sha256.Sum256(raw)
		if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(e.SHA256)) != 1 {
			return ErrTrust
		}
		totalBytes += uint64(len(raw))
	}
	if len(entries) != proof.files || totalBytes != proof.expandedBytes {
		return ErrTrust
	}
	rootSHA, v007SHA, err := m.VerifyTree(rootDir)
	if err != nil {
		return ErrTrust
	}
	recomputed := sha256.Sum256([]byte("pitchlab-bundle-proof-v2|" + m.ReleaseVersion + "|" + rootSHA + "|" + v007SHA))
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(recomputed[:])), []byte(proof.releaseDigest)) != 1 {
		return ErrTrust
	}
	return nil
}

// CachedBundle binds a verified process-local BundleProof with a bounded
// freshness window for read-only status projections. Expiration does not alter
// historical owner-open identity, but denies reuse as a fresh admission proof.
type CachedBundle struct {
	Proof     BundleProof
	Manifest  *qualification.SealedManifest
	ExpiresAt time.Time
}

func (c CachedBundle) ActiveAt(now time.Time) error {
	if !c.Proof.Valid() || c.Manifest == nil {
		return ErrTrust
	}
	if !c.ExpiresAt.IsZero() && now.UTC().After(c.ExpiresAt.UTC()) {
		return ErrExpired
	}
	return nil
}
