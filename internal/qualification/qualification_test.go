package qualification

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPreflightQualificationFailClosedContract(t *testing.T) {
	base := PreflightObservation{
		Surface:               SurfaceGoAndV007Overlay,
		HasSealedManifest:     true,
		HasOpaqueCommitments:  true,
		ManifestVerified:      true,
		V007OverlayVerified:   true,
		OpaqueInvariantsValid: true,
		ProviderPolicySealed:  true,
	}
	v := EvaluatePreflight(base)
	if !v.Admitted || v.Decision != DecisionQualified || v.Action != ActionCreateExactOwned || v.ReasonCode != ReasonSurfaceQualified {
		t.Fatalf("expected qualified verdict, got %+v", v)
	}

	reuse := base
	reuse.PriorOwnedSurface = true
	vReuse := EvaluatePreflight(reuse)
	if !vReuse.Admitted || vReuse.Action != ActionReuseExactOwned || vReuse.ReasonCode != ReasonExactOwnedSurfaceReusable {
		t.Fatalf("expected exact owned reuse, got %+v", vReuse)
	}

	negCases := []struct {
		name   string
		mutate func(*PreflightObservation)
		want   ReasonCode
	}{
		{"unknown-surface", func(o *PreflightObservation) { o.Surface = SurfaceUnknown }, ReasonUnknownTargetSurfaceBlocked},
		{"active-writer", func(o *PreflightObservation) { o.ActiveWriterConflict = true }, ReasonActiveWriterConflict},
		{"foreign-asset", func(o *PreflightObservation) { o.ForeignAssetDetected = true }, ReasonForeignSurfaceBlocked},
		{"ambiguous-manifest", func(o *PreflightObservation) { o.AmbiguousManifest = true }, ReasonAmbiguousManifestBlocked},
		{"missing-manifest", func(o *PreflightObservation) { o.HasSealedManifest = false }, ReasonMissingPinnedManifest},
		{"missing-invariants", func(o *PreflightObservation) { o.HasOpaqueCommitments = false }, ReasonMissingOpaqueCommitments},
		{"manifest-drift", func(o *PreflightObservation) { o.ManifestVerified = false }, ReasonManifestDigestMismatch},
		{"v007-drift", func(o *PreflightObservation) { o.V007OverlayVerified = false }, ReasonV007SurfaceDriftBlocked},
		{"opaque-drift", func(o *PreflightObservation) { o.OpaqueInvariantsValid = false }, ReasonOpaqueInvariantBlocked},
		{"unsealed-provider", func(o *PreflightObservation) { o.ProviderPolicySealed = false }, ReasonProviderAllowlistUnsealed},
	}
	for _, tc := range negCases {
		t.Run(tc.name, func(t *testing.T) {
			obs := base
			tc.mutate(&obs)
			res := EvaluatePreflight(obs)
			if res.Admitted || res.Action != ActionNoAdmissibleAction || res.ReasonCode != tc.want {
				t.Fatalf("expected rejection %s, got %+v", tc.want, res)
			}
		})
	}
}

func TestReleaseObservationPreservesUnknownAndHistoricalSemantics(t *testing.T) {
	obs := NewObserver()
	env := obs.Observe(time.Now().UTC())
	raw, _ := json.Marshal(env)
	if !strings.Contains(string(raw), `"status":"UNKNOWN"`) || !strings.Contains(string(raw), "FIXED_INSTALLATION_PROCESS_PROOF_UNAVAILABLE") {
		t.Fatalf("expected UNKNOWN before owner open, got %s", raw)
	}

	at := time.Now().UTC()
	obs.Set(ReleaseObservation{
		ReleaseID:         "isolated-fixture",
		ReleaseVersion:    "2026.12.26-qualified.v1",
		ManifestSHA256:    strings.Repeat("a", 64),
		V007SurfaceSHA256: strings.Repeat("b", 64),
		InvariantsSHA256:  strings.Repeat("c", 64),
		PolicySHA256:      strings.Repeat("d", 64),
		ImageSHA256:       strings.Repeat("e", 64),
		ImageBytes:        1024,
		Platform:          "linux/amd64",
		VerifiedAt:        at.Add(-time.Minute),
		ManifestExpiresAt: at.Add(-time.Second),
	})
	envNow := obs.Observe(at)
	if envNow.Status != "VERIFIED_AT_OWNER_OPEN" {
		t.Fatalf("expected VERIFIED_AT_OWNER_OPEN, got %+v", envNow)
	}
	envPast := obs.Observe(at.Add(-2 * time.Minute))
	if envPast.Status != "HISTORICAL_VERIFICATION" {
		t.Fatalf("future verification timestamp must report HISTORICAL_VERIFICATION, got %+v", envPast)
	}
}

func TestOpaqueCommitmentRoundTripAndTamperRejection(t *testing.T) {
	commit := OpaqueCommitment{
		ID:             "inv.sample.01",
		Scope:          "surface.test",
		DomainSalt:     "salt-9f2a4c1e",
		ExpectedSHA256: ComputeOpaqueCommitment("surface.test", "salt-9f2a4c1e", "canonical-fact-v1"),
	}
	tbl := &OpaqueCommitmentTable{
		SchemaVersion: OpaqueContractVersion,
		TableDigest:   ComputeTableDigest([]OpaqueCommitment{commit}),
		Commitments:   []OpaqueCommitment{commit},
	}
	if err := tbl.VerifyObserved(map[string]string{"inv.sample.01": "canonical-fact-v1"}); err != nil {
		t.Fatalf("valid commitment rejected: %v", err)
	}
	if err := tbl.VerifyObserved(map[string]string{"inv.sample.01": "tampered-fact"}); err == nil {
		t.Fatal("tampered commitment must fail closed")
	}
	if err := tbl.VerifyObserved(map[string]string{}); err == nil {
		t.Fatal("missing commitment must fail closed")
	}
}
