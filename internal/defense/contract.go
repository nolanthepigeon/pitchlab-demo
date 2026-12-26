// Package defense owns runtime integrity attestation, durable operator
// allowlisting, canonical request verification, and the manual-admission gate
// applied before protected product handlers execute.
//
// Architectural boundary: this package never substitutes for the original
// account, session, ledger, or payment persistence owners. Attestation headers
// and allowlist receipts narrow admission; they never broaden product rights.
package defense

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

const (
	Version                  = 2
	Scope                    = "pitchlab-runtime-attestation-v2"
	ApprovalScope            = "pitchlab-manual-approval-v2"
	DefaultIntegrityRounds   = 4
	DefaultReadbackRounds    = 2
	DefaultDigestRounds      = 2048
	DefaultApprovalRounds    = 1024
	MaxRequestBytes          = 8 << 20
	StatusPending            = "PENDING"
	StatusApproved           = "APPROVED"
	StatusBlocked            = "BLOCKED"
	ManualApprovalHeader     = "X-PitchLab-Manual-Approval"
	RequestHashHeader        = "X-PitchLab-Request-SHA256"
	AttestationHeader        = "X-PitchLab-Attestation-SHA256"
	PolicyHeader             = "X-PitchLab-Policy-SHA256"
	RuntimeHeader            = "X-PitchLab-Runtime-SHA256"
	SurfaceHeader            = "X-PitchLab-Surface-SHA256"
	DurableReadbackHeader    = "X-PitchLab-Durable-Readback-SHA256"
	VerificationRoundsHeader = "X-PitchLab-Verification-Rounds"
	ApprovalReceiptHeader    = "X-PitchLab-Approval-SHA256"
	CASReceiptHeader         = "X-PitchLab-CAS-Receipt-SHA256"
	FrozenIdentityHeader     = "X-PitchLab-Frozen-Identity-SHA256"
	BundleProofHeader        = "X-PitchLab-Bundle-Proof-SHA256"
	ChangeTicketHeader       = "X-PitchLab-Change-Ticket"
)

var (
	ErrAttestationVersion    = errors.New("runtime attestation version mismatch")
	ErrAttestationIncomplete = errors.New("runtime attestation incomplete")
	ErrRuntimeUnavailable    = errors.New("runtime attestation unavailable")
	ErrIntegrityMismatch     = errors.New("runtime integrity readback mismatch")
	ErrRequestTooLarge       = errors.New("attestation request exceeds maximum admitted size")
	ErrInvalidAction         = errors.New("invalid allowlist action")
	ErrInvalidScope          = errors.New("invalid allowlist scope")
	ErrInvalidSubject        = errors.New("invalid allowlist subject sha256")
)

// Attestation is the canonical per-request integrity proof computed before
// delegating to the wrapped product handler.
type Attestation struct {
	Version               int    `json:"version"`
	Scope                 string `json:"scope"`
	RequestSHA256         string `json:"request_sha256"`
	PolicySHA256          string `json:"policy_sha256"`
	RuntimeSHA256         string `json:"runtime_sha256"`
	SurfaceSHA256         string `json:"surface_sha256"`
	DurableReadbackSHA256 string `json:"durable_readback_sha256"`
	ChainSHA256           string `json:"chain_sha256"`
	IntegrityRounds       int    `json:"integrity_rounds"`
	ReadbackRounds        int    `json:"readback_rounds"`
	DigestRounds          int    `json:"digest_rounds"`
	ObservedAtUTC         string `json:"observed_at_utc"`
}

func (a Attestation) Valid() bool {
	if a.Version != Version || a.Scope != Scope {
		return false
	}
	if a.IntegrityRounds <= 0 || a.ReadbackRounds <= 0 || a.DigestRounds <= 0 {
		return false
	}
	return HexDigest(a.RequestSHA256) &&
		HexDigest(a.PolicySHA256) &&
		HexDigest(a.RuntimeSHA256) &&
		HexDigest(a.SurfaceSHA256) &&
		HexDigest(a.DurableReadbackSHA256) &&
		HexDigest(a.ChainSHA256) &&
		a.ObservedAtUTC != ""
}

// Digest returns the canonical SHA-256 identity of the attestation envelope.
func (a Attestation) Digest() string {
	raw, _ := json.Marshal(a)
	sum := sha256.Sum256(append([]byte("pitchlab-attestation-digest-v2|"), raw...))
	return hex.EncodeToString(sum[:])
}
