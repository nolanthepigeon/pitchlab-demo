package opsrelease

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestVerifyAndRecheckInstalledBundleProof(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(root, "contracts", "ivkp", "v1", "sealed-manifest.json")
	proof, m, err := VerifyAndMintProof(context.Background(), root, manifestPath)
	if err != nil {
		t.Fatalf("mint bundle proof failed: %v", err)
	}
	if !proof.Valid() || proof.FileCount() < 250 {
		t.Fatalf("invalid bundle proof: %+v", proof)
	}
	if err := RecheckInstalledBundleProof(context.Background(), root, m, proof); err != nil {
		t.Fatalf("recheck installed bundle proof failed: %v", err)
	}

	// Tampered proof digest must be rejected fail-closed.
	bad := proof
	bad.releaseDigest = "0000000000000000000000000000000000000000000000000000000000000000"
	if err := RecheckInstalledBundleProof(context.Background(), root, m, bad); !errors.Is(err, ErrTrust) {
		t.Fatalf("expected ErrTrust on tampered proof, got %v", err)
	}

	// Cached bundle expiry window must fail closed after deadline.
	cb := CachedBundle{Proof: proof, Manifest: m, ExpiresAt: time.Now().UTC().Add(-time.Second)}
	if err := cb.ActiveAt(time.Now().UTC()); !errors.Is(err, ErrExpired) {
		t.Fatalf("expected ErrExpired, got %v", err)
	}
}
