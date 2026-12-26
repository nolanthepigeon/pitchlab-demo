package qualification

import (
	"sync/atomic"
	"time"
)

// ReleaseObservation holds scalar public identity from the original fixed
// installation's verified current process. It is neither a future installation
// proof nor an authorization grant.
type ReleaseObservation struct {
	ReleaseID         string    `json:"release_id"`
	ReleaseVersion    string    `json:"release_version"`
	ManifestSHA256    string    `json:"manifest_sha256"`
	V007SurfaceSHA256 string    `json:"v007_surface_sha256"`
	InvariantsSHA256  string    `json:"invariants_sha256"`
	PolicySHA256      string    `json:"policy_sha256"`
	ImageSHA256       string    `json:"image_sha256"`
	ImageBytes        uint64    `json:"image_bytes,string"`
	Platform          string    `json:"platform"`
	VerifiedAt        time.Time `json:"verified_at"`
	ManifestExpiresAt time.Time `json:"manifest_expires_at"`
}

// ObservationEnvelope projects the verified release identity for read-only
// inspection endpoints while preserving UNKNOWN semantics when unavailable.
type ObservationEnvelope struct {
	Status string `json:"status"`
	Source string `json:"source"`
	Reason string `json:"reason,omitempty"`
	*ReleaseObservation
}

// Observer stores the immutable boot-time release observation for lock-free
// readback on inspection endpoints.
type Observer struct {
	current atomic.Pointer[ReleaseObservation]
}

func NewObserver() *Observer { return &Observer{} }

func (o *Observer) Set(v ReleaseObservation) {
	cp := v
	o.current.Store(&cp)
}

func (o *Observer) Observe(now time.Time) ObservationEnvelope {
	v := o.current.Load()
	if v == nil {
		return ObservationEnvelope{
			Status: "UNKNOWN",
			Source: "ORIGINAL_FIXED_OWNER_SIGNED_MANIFEST_AND_RUNNING_IMAGE",
			Reason: "FIXED_INSTALLATION_PROCESS_PROOF_UNAVAILABLE",
		}
	}
	status := "VERIFIED_AT_OWNER_OPEN"
	if now.UTC().Before(v.VerifiedAt.UTC()) {
		status = "HISTORICAL_VERIFICATION"
	}
	cp := *v
	return ObservationEnvelope{
		Status:             status,
		Source:             "ORIGINAL_FIXED_OWNER_SIGNED_MANIFEST_AND_RUNNING_IMAGE",
		ReleaseObservation: &cp,
	}
}
