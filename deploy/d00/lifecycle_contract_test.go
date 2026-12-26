package d00

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestD00LifecycleContractFailClosedMatrix(t *testing.T) {
	baseUpdate := LifecycleObservation{
		Operation:                OpUpdate,
		OperationID:              "op-20261226-001",
		ExpectedStateSHA256:      strings.Repeat("a", 64),
		ObservedStateSHA256:      strings.Repeat("a", 64),
		TargetOwnershipVerified:  true,
		ArtifactDigestVerified:   true,
		ConfigValidated:          true,
		PreflightAdmitted:        true,
		SecretReadinessVerified:  true,
		OldWriterFenced:          true,
		DrainCapabilityAvailable: true,
		PostOpReadBackVerified:   true,
		InstalledStateReadBackOK: true,
		ServiceReady:             true,
		RollbackClass:            RollbackReversibleBinarySafe,
	}
	if v := EvaluateLifecycle(baseUpdate); !v.Admissible || v.Outcome != OutcomeAdmissible {
		t.Fatalf("valid update must be admissible, got %+v", v)
	}

	cases := []struct {
		name   string
		mutate func(*LifecycleObservation)
		want   LifecycleReasonCode
		out    LifecycleOutcome
	}{
		{"prior-unknown", func(o *LifecycleObservation) { o.PriorUnknownOutcomeUnresolved = true }, ReasonUnresolvedPriorUnknownOutcome, OutcomeUnknownFenced},
		{"current-unknown", func(o *LifecycleObservation) { o.CurrentOutcomeUnknown = true }, ReasonCurrentOutcomeUnknown, OutcomeUnknownFenced},
		{"missing-op-id", func(o *LifecycleObservation) { o.OperationID = "" }, ReasonMissingOperationIdentity, OutcomeBlocked},
		{"stale-expected", func(o *LifecycleObservation) { o.ObservedStateSHA256 = strings.Repeat("b", 64) }, ReasonStaleExpectedState, OutcomeBlocked},
		{"foreign-owner", func(o *LifecycleObservation) { o.TargetOwnershipVerified = false }, ReasonTargetOwnershipMismatch, OutcomeBlocked},
		{"old-writer-live", func(o *LifecycleObservation) { o.OldWriterFenced = false }, ReasonOldWriterNotFenced, OutcomeBlocked},
		{"no-drain", func(o *LifecycleObservation) { o.DrainCapabilityAvailable = false }, ReasonMissingDrainCapability, OutcomeBlocked},
		{"bad-rollback", func(o *LifecycleObservation) { o.RollbackClass = "unknown" }, ReasonUnknownRollbackClass, OutcomeBlocked},
		{"irreversible-binary-safe", func(o *LifecycleObservation) { o.IrreversibleMigration = true }, ReasonIrreversibleStateMigration, OutcomeBlocked},
		{"missing-backup-for-restore-class", func(o *LifecycleObservation) { o.RollbackClass = RollbackVerifiedBackupRestoreRequired }, ReasonMissingBackupEvidence, OutcomeBlocked},
		{"backup-secret-leak", func(o *LifecycleObservation) {
			o.Operation = OpBackup
			o.BackupPreflightOK = true
			o.BackupContainsSecrets = true
		}, ReasonForbiddenSecretIncluded, OutcomeBlocked},
		{"purge-without-intent", func(o *LifecycleObservation) {
			o.Operation = OpUninstallPurge
			o.ExplicitPurgeIntent = false
		}, ReasonPurgeIntentMissing, OutcomeBlocked},
		{"unknown-op", func(o *LifecycleObservation) { o.Operation = "FORCE_DROP" }, ReasonUnknownOperation, OutcomeBlocked},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			obs := baseUpdate
			tc.mutate(&obs)
			got := EvaluateLifecycle(obs)
			if got.Admissible || got.ReasonCode != tc.want || got.Outcome != tc.out {
				t.Fatalf("got %+v, want outcome=%s reason=%s", got, tc.out, tc.want)
			}
		})
	}
}

func TestD00DeployTemplatesPreserveRequiredBoundaries(t *testing.T) {
	root := filepath.Join("..", "..")
	for _, rel := range []string{"deploy/Caddyfile", "deploy/config.example.yaml", "deploy/install.sh", "deploy/.env.example"} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("missing required deploy template %s: %v", rel, err)
		}
		if len(raw) == 0 {
			t.Fatalf("empty deploy template %s", rel)
		}
	}
	cfgRaw, err := os.ReadFile(filepath.Join(root, "deploy", "config.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(cfgRaw), "allow_demo_users: true") {
		t.Fatal("production template must never enable demo users by default")
	}
}
