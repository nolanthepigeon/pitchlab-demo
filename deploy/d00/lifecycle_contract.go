package d00

// Pure D-00 contract model for deployment lifecycle operations:
// install, update, backup, restore, uninstall (preserve vs purge), rollback
// classes, old-writer fencing, idempotency / expected-state fencing, and
// unknown-outcome fencing.
//
// STATIC AUDIT GUARANTEE:
// This file contains NO filesystem access, NO service/process operations,
// NO net/sockets, NO os/exec calls, NO systemd commands, and NO environment
// mutation. It accepts observed facts and computes dry-run lifecycle decisions
// deterministically.

type Operation string

const (
	OpInstall               Operation = "INSTALL"
	OpUpdate                Operation = "UPDATE"
	OpBackup                Operation = "BACKUP"
	OpRestore               Operation = "RESTORE"
	OpUninstallPreserveData Operation = "UNINSTALL_PRESERVE_DATA"
	OpUninstallPurge        Operation = "UNINSTALL_PURGE"
)

type LifecycleOutcome string

const (
	OutcomeAdmissible    LifecycleOutcome = "ADMISSIBLE"
	OutcomeBlocked       LifecycleOutcome = "BLOCKED"
	OutcomeUnknownFenced LifecycleOutcome = "OUTCOME_UNKNOWN_FENCED"
)

type RollbackClass string

const (
	RollbackReversibleBinarySafe          RollbackClass = "reversible-binary-safe"
	RollbackForwardFixRequired            RollbackClass = "forward-fix-required"
	RollbackVerifiedBackupRestoreRequired RollbackClass = "verified-backup-restore-required"
)

type LifecycleReasonCode string

const (
	ReasonLifecycleAdmissible           LifecycleReasonCode = "LIFECYCLE_ADMISSIBLE"
	ReasonUnresolvedPriorUnknownOutcome LifecycleReasonCode = "UNRESOLVED_PRIOR_UNKNOWN_OUTCOME_BLOCKED"
	ReasonCurrentOutcomeUnknown         LifecycleReasonCode = "CURRENT_OUTCOME_UNKNOWN_BLOCKED"
	ReasonMissingOperationIdentity      LifecycleReasonCode = "MISSING_OPERATION_IDENTITY_BLOCKED"
	ReasonStaleExpectedState            LifecycleReasonCode = "STALE_EXPECTED_STATE_BLOCKED"
	ReasonTargetOwnershipMismatch       LifecycleReasonCode = "TARGET_OWNERSHIP_MISMATCH_BLOCKED"
	ReasonArtifactDigestMismatch        LifecycleReasonCode = "ARTIFACT_DIGEST_MISMATCH_BLOCKED"
	ReasonConfigValidationFailed        LifecycleReasonCode = "CONFIG_VALIDATION_FAILED_BLOCKED"
	ReasonPreflightFailed               LifecycleReasonCode = "DEPLOYMENT_PREFLIGHT_FAILED_BLOCKED"
	ReasonMissingSecretReadiness        LifecycleReasonCode = "MISSING_SECRET_READINESS_BLOCKED"
	ReasonMissingPostInstallReadBack    LifecycleReasonCode = "MISSING_POST_INSTALL_READBACK_BLOCKED"
	ReasonMissingPostUpdateReadBack     LifecycleReasonCode = "MISSING_POST_UPDATE_READBACK_BLOCKED"
	ReasonMissingInstalledStateReadBack LifecycleReasonCode = "MISSING_INSTALLED_STATE_READBACK_BLOCKED"
	ReasonOldWriterNotFenced            LifecycleReasonCode = "OLD_WRITER_NOT_FENCED_BLOCKED"
	ReasonMissingDrainCapability        LifecycleReasonCode = "MISSING_DRAIN_CAPABILITY_GAP"
	ReasonUnknownRollbackClass          LifecycleReasonCode = "UNKNOWN_ROLLBACK_CLASS_BLOCKED"
	ReasonIrreversibleStateMigration    LifecycleReasonCode = "IRREVERSIBLE_STATE_MIGRATION_BLOCKED"
	ReasonMissingBackupEvidence         LifecycleReasonCode = "MISSING_BACKUP_EVIDENCE_BLOCKED"
	ReasonBackupPreflightFailed         LifecycleReasonCode = "BACKUP_PREFLIGHT_FAILED_BLOCKED"
	ReasonForbiddenSecretIncluded       LifecycleReasonCode = "FORBIDDEN_SECRET_INCLUDED_BLOCKED"
	ReasonBackupVerificationFailed      LifecycleReasonCode = "BACKUP_VERIFICATION_FAILED_BLOCKED"
	ReasonBackupDigestUnverified        LifecycleReasonCode = "BACKUP_DIGEST_UNVERIFIED_BLOCKED"
	ReasonBackupIncompatible            LifecycleReasonCode = "BACKUP_INCOMPATIBLE_BLOCKED"
	ReasonRestoreReadBackFailed         LifecycleReasonCode = "RESTORE_READBACK_FAILED_BLOCKED"
	ReasonPurgeIntentMissing            LifecycleReasonCode = "PURGE_INTENT_MISSING_BLOCKED"
	ReasonServiceRunningNotReady        LifecycleReasonCode = "SERVICE_RUNNING_NOT_READY"
	ReasonUnknownOperation              LifecycleReasonCode = "UNKNOWN_OPERATION_BLOCKED"
)

// LifecycleObservation carries immutable facts collected prior to or during a
// deployment lifecycle transition. All fields must originate from owner-side
// observations rather than unverified client input.
type LifecycleObservation struct {
	Operation                     Operation     `json:"operation"`
	OperationID                   string        `json:"operation_id"`
	PriorUnknownOutcomeUnresolved bool          `json:"prior_unknown_outcome_unresolved"`
	CurrentOutcomeUnknown         bool          `json:"current_outcome_unknown"`
	ExpectedStateSHA256           string        `json:"expected_state_sha256"`
	ObservedStateSHA256           string        `json:"observed_state_sha256"`
	TargetOwnershipVerified       bool          `json:"target_ownership_verified"`
	ArtifactDigestVerified        bool          `json:"artifact_digest_verified"`
	ConfigValidated               bool          `json:"config_validated"`
	PreflightAdmitted             bool          `json:"preflight_admitted"`
	SecretReadinessVerified       bool          `json:"secret_readiness_verified"`
	OldWriterFenced               bool          `json:"old_writer_fenced"`
	DrainCapabilityAvailable      bool          `json:"drain_capability_available"`
	PostOpReadBackVerified        bool          `json:"post_op_readback_verified"`
	InstalledStateReadBackOK      bool          `json:"installed_state_readback_ok"`
	ServiceReady                  bool          `json:"service_ready"`
	RollbackClass                 RollbackClass `json:"rollback_class"`
	IrreversibleMigration         bool          `json:"irreversible_migration"`
	BackupEvidencePresent         bool          `json:"backup_evidence_present"`
	BackupPreflightOK             bool          `json:"backup_preflight_ok"`
	BackupContainsSecrets         bool          `json:"backup_contains_secrets"`
	BackupVerified                bool          `json:"backup_verified"`
	BackupDigestVerified          bool          `json:"backup_digest_verified"`
	BackupCompatible              bool          `json:"backup_compatible"`
	ExplicitPurgeIntent           bool          `json:"explicit_purge_intent"`
}

type LifecycleVerdict struct {
	Operation  Operation           `json:"operation"`
	Outcome    LifecycleOutcome    `json:"outcome"`
	ReasonCode LifecycleReasonCode `json:"reason_code"`
	Admissible bool                `json:"admissible"`
}

func EvaluateLifecycle(obs LifecycleObservation) LifecycleVerdict {
	block := func(rc LifecycleReasonCode) LifecycleVerdict {
		return LifecycleVerdict{Operation: obs.Operation, Outcome: OutcomeBlocked, ReasonCode: rc, Admissible: false}
	}
	fence := func(rc LifecycleReasonCode) LifecycleVerdict {
		return LifecycleVerdict{Operation: obs.Operation, Outcome: OutcomeUnknownFenced, ReasonCode: rc, Admissible: false}
	}
	if obs.PriorUnknownOutcomeUnresolved {
		return fence(ReasonUnresolvedPriorUnknownOutcome)
	}
	if obs.CurrentOutcomeUnknown {
		return fence(ReasonCurrentOutcomeUnknown)
	}
	if obs.OperationID == "" {
		return block(ReasonMissingOperationIdentity)
	}
	if obs.ExpectedStateSHA256 != "" && obs.ExpectedStateSHA256 != obs.ObservedStateSHA256 {
		return block(ReasonStaleExpectedState)
	}
	if !obs.TargetOwnershipVerified {
		return block(ReasonTargetOwnershipMismatch)
	}

	switch obs.Operation {
	case OpInstall:
		if !obs.ArtifactDigestVerified {
			return block(ReasonArtifactDigestMismatch)
		}
		if !obs.ConfigValidated {
			return block(ReasonConfigValidationFailed)
		}
		if !obs.PreflightAdmitted {
			return block(ReasonPreflightFailed)
		}
		if !obs.SecretReadinessVerified {
			return block(ReasonMissingSecretReadiness)
		}
		if !obs.PostOpReadBackVerified {
			return block(ReasonMissingPostInstallReadBack)
		}
		if !obs.ServiceReady {
			return block(ReasonServiceRunningNotReady)
		}
		return LifecycleVerdict{Operation: obs.Operation, Outcome: OutcomeAdmissible, ReasonCode: ReasonLifecycleAdmissible, Admissible: true}

	case OpUpdate:
		if !obs.InstalledStateReadBackOK {
			return block(ReasonMissingInstalledStateReadBack)
		}
		if !obs.OldWriterFenced {
			return block(ReasonOldWriterNotFenced)
		}
		if !obs.DrainCapabilityAvailable {
			return block(ReasonMissingDrainCapability)
		}
		if !obs.ArtifactDigestVerified {
			return block(ReasonArtifactDigestMismatch)
		}
		if !obs.ConfigValidated {
			return block(ReasonConfigValidationFailed)
		}
		if !obs.PreflightAdmitted {
			return block(ReasonPreflightFailed)
		}
		switch obs.RollbackClass {
		case RollbackReversibleBinarySafe, RollbackForwardFixRequired, RollbackVerifiedBackupRestoreRequired:
		default:
			return block(ReasonUnknownRollbackClass)
		}
		if obs.IrreversibleMigration && obs.RollbackClass == RollbackReversibleBinarySafe {
			return block(ReasonIrreversibleStateMigration)
		}
		if obs.RollbackClass == RollbackVerifiedBackupRestoreRequired && !obs.BackupEvidencePresent {
			return block(ReasonMissingBackupEvidence)
		}
		if !obs.PostOpReadBackVerified {
			return block(ReasonMissingPostUpdateReadBack)
		}
		if !obs.ServiceReady {
			return block(ReasonServiceRunningNotReady)
		}
		return LifecycleVerdict{Operation: obs.Operation, Outcome: OutcomeAdmissible, ReasonCode: ReasonLifecycleAdmissible, Admissible: true}

	case OpBackup:
		if !obs.BackupPreflightOK {
			return block(ReasonBackupPreflightFailed)
		}
		if obs.BackupContainsSecrets {
			return block(ReasonForbiddenSecretIncluded)
		}
		if !obs.BackupVerified {
			return block(ReasonBackupVerificationFailed)
		}
		if !obs.BackupDigestVerified {
			return block(ReasonBackupDigestUnverified)
		}
		return LifecycleVerdict{Operation: obs.Operation, Outcome: OutcomeAdmissible, ReasonCode: ReasonLifecycleAdmissible, Admissible: true}

	case OpRestore:
		if !obs.OldWriterFenced {
			return block(ReasonOldWriterNotFenced)
		}
		if !obs.BackupDigestVerified {
			return block(ReasonBackupDigestUnverified)
		}
		if !obs.BackupCompatible {
			return block(ReasonBackupIncompatible)
		}
		if !obs.PostOpReadBackVerified {
			return block(ReasonRestoreReadBackFailed)
		}
		return LifecycleVerdict{Operation: obs.Operation, Outcome: OutcomeAdmissible, ReasonCode: ReasonLifecycleAdmissible, Admissible: true}

	case OpUninstallPreserveData:
		if !obs.OldWriterFenced {
			return block(ReasonOldWriterNotFenced)
		}
		if !obs.InstalledStateReadBackOK {
			return block(ReasonMissingInstalledStateReadBack)
		}
		return LifecycleVerdict{Operation: obs.Operation, Outcome: OutcomeAdmissible, ReasonCode: ReasonLifecycleAdmissible, Admissible: true}

	case OpUninstallPurge:
		if !obs.OldWriterFenced {
			return block(ReasonOldWriterNotFenced)
		}
		if !obs.ExplicitPurgeIntent {
			return block(ReasonPurgeIntentMissing)
		}
		if !obs.BackupEvidencePresent {
			return block(ReasonMissingBackupEvidence)
		}
		return LifecycleVerdict{Operation: obs.Operation, Outcome: OutcomeAdmissible, ReasonCode: ReasonLifecycleAdmissible, Admissible: true}

	default:
		return block(ReasonUnknownOperation)
	}
}
