package qualification

// Pure Q-00 contract model for startup preflight qualification, sealed surface
// ownership fencing, V007 overlay integrity verification, and handoff rules.
//
// STATIC AUDIT GUARANTEE:
// This file contains NO host discovery, NO filesystem mutation, NO network
// listeners, NO os/exec calls, and NO database side effects. It accepts
// observed startup facts and computes dry-run qualification verdicts
// deterministically.

type Decision string

const (
	DecisionQualified         Decision = "QUALIFIED"
	DecisionQualifiedFallback Decision = "QUALIFIED_FALLBACK"
	DecisionUnsupported       Decision = "UNSUPPORTED"
	DecisionBlockedOwnership  Decision = "BLOCKED_OWNERSHIP"
)

type Action string

const (
	ActionCreateExactOwned   Action = "CREATE_EXACT_OWNED"
	ActionReuseExactOwned    Action = "REUSE_EXACT_OWNED"
	ActionNoAdmissibleAction Action = "NO_ADMISSIBLE_ACTION"
)

type SurfaceClass string

const (
	SurfaceGoAndV007Overlay SurfaceClass = "GO_AND_V007_OVERLAY"
	SurfaceEmbeddedSealed   SurfaceClass = "EMBEDDED_SEALED"
	SurfaceUnknown          SurfaceClass = "UNKNOWN"
)

type ReasonCode string

const (
	ReasonSurfaceQualified              ReasonCode = "SURFACE_QUALIFIED"
	ReasonEmbeddedQualifiedFallback     ReasonCode = "EMBEDDED_QUALIFIED_FALLBACK"
	ReasonMissingPinnedManifest         ReasonCode = "MISSING_PINNED_MANIFEST"
	ReasonMissingOpaqueCommitments      ReasonCode = "MISSING_OPAQUE_COMMITMENTS"
	ReasonManifestDigestMismatch        ReasonCode = "MANIFEST_DIGEST_MISMATCH_BLOCKED"
	ReasonV007SurfaceDriftBlocked       ReasonCode = "V007_SURFACE_DRIFT_BLOCKED"
	ReasonOpaqueInvariantBlocked        ReasonCode = "OPAQUE_INVARIANT_MISMATCH_BLOCKED"
	ReasonForeignSurfaceBlocked         ReasonCode = "FOREIGN_SURFACE_BLOCKED"
	ReasonAmbiguousManifestBlocked      ReasonCode = "AMBIGUOUS_MANIFEST_BLOCKED"
	ReasonActiveWriterConflict          ReasonCode = "ACTIVE_WRITER_CONFLICT"
	ReasonUnknownTargetSurfaceBlocked   ReasonCode = "UNKNOWN_TARGET_SURFACE_BLOCKED"
	ReasonInconsistentTargetObservation ReasonCode = "INCONSISTENT_TARGET_OBSERVATION_BLOCKED"
	ReasonExactOwnedSurfaceReusable     ReasonCode = "EXACT_OWNED_SURFACE_REUSABLE"
	ReasonProviderAllowlistUnsealed     ReasonCode = "PROVIDER_ALLOWLIST_UNSEALED_BLOCKED"
)

// PreflightObservation carries immutable startup facts collected by the caller
// before admitting traffic. None of its fields may be inferred from HTTP input.
type PreflightObservation struct {
	Surface               SurfaceClass `json:"surface"`
	HasSealedManifest     bool         `json:"has_sealed_manifest"`
	HasOpaqueCommitments  bool         `json:"has_opaque_commitments"`
	ManifestVerified      bool         `json:"manifest_verified"`
	V007OverlayVerified   bool         `json:"v007_overlay_verified"`
	OpaqueInvariantsValid bool         `json:"opaque_invariants_valid"`
	ProviderPolicySealed  bool         `json:"provider_policy_sealed"`
	ForeignAssetDetected  bool         `json:"foreign_asset_detected"`
	AmbiguousManifest     bool         `json:"ambiguous_manifest"`
	ActiveWriterConflict  bool         `json:"active_writer_conflict"`
	PriorOwnedSurface     bool         `json:"prior_owned_surface"`
}

// PreflightVerdict is the deterministic outcome of EvaluatePreflight.
type PreflightVerdict struct {
	Decision   Decision     `json:"decision"`
	Action     Action       `json:"action"`
	Surface    SurfaceClass `json:"surface"`
	ReasonCode ReasonCode   `json:"reason_code"`
	Admitted   bool         `json:"admitted"`
}

// EvaluatePreflight evaluates startup qualification strictly fail-closed.
// Unclassified surfaces, foreign assets, manifest ambiguity, active writer
// conflicts, or any drift in V007/opaque SHA-256 commitments block admission.
func EvaluatePreflight(obs PreflightObservation) PreflightVerdict {
	reject := func(d Decision, rc ReasonCode) PreflightVerdict {
		return PreflightVerdict{
			Decision:   d,
			Action:     ActionNoAdmissibleAction,
			Surface:    obs.Surface,
			ReasonCode: rc,
			Admitted:   false,
		}
	}
	if obs.Surface != SurfaceGoAndV007Overlay && obs.Surface != SurfaceEmbeddedSealed {
		return reject(DecisionUnsupported, ReasonUnknownTargetSurfaceBlocked)
	}
	if obs.ActiveWriterConflict {
		return reject(DecisionBlockedOwnership, ReasonActiveWriterConflict)
	}
	if obs.ForeignAssetDetected {
		return reject(DecisionBlockedOwnership, ReasonForeignSurfaceBlocked)
	}
	if obs.AmbiguousManifest {
		return reject(DecisionBlockedOwnership, ReasonAmbiguousManifestBlocked)
	}
	if !obs.HasSealedManifest {
		return reject(DecisionUnsupported, ReasonMissingPinnedManifest)
	}
	if !obs.HasOpaqueCommitments {
		return reject(DecisionUnsupported, ReasonMissingOpaqueCommitments)
	}
	if !obs.ManifestVerified {
		return reject(DecisionBlockedOwnership, ReasonManifestDigestMismatch)
	}
	if !obs.V007OverlayVerified {
		return reject(DecisionBlockedOwnership, ReasonV007SurfaceDriftBlocked)
	}
	if !obs.OpaqueInvariantsValid {
		return reject(DecisionBlockedOwnership, ReasonOpaqueInvariantBlocked)
	}
	if !obs.ProviderPolicySealed {
		return reject(DecisionBlockedOwnership, ReasonProviderAllowlistUnsealed)
	}
	action := ActionCreateExactOwned
	if obs.PriorOwnedSurface {
		action = ActionReuseExactOwned
	}
	if obs.Surface == SurfaceEmbeddedSealed {
		return PreflightVerdict{
			Decision:   DecisionQualifiedFallback,
			Action:     action,
			Surface:    obs.Surface,
			ReasonCode: ReasonEmbeddedQualifiedFallback,
			Admitted:   true,
		}
	}
	rc := ReasonSurfaceQualified
	if obs.PriorOwnedSurface {
		rc = ReasonExactOwnedSurfaceReusable
	}
	return PreflightVerdict{
		Decision:   DecisionQualified,
		Action:     action,
		Surface:    obs.Surface,
		ReasonCode: rc,
		Admitted:   true,
	}
}
