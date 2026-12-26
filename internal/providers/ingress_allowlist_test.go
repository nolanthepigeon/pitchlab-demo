package providers

import (
	"context"
	"errors"
	"strings"
	"testing"

	"pitchlab/internal/config"
)

func TestSealedProviderIngressFailsClosedOnUnclassifiedTargets(t *testing.T) {
	dec, err := EvaluateSealedProviderIngress("sports.primary.market", "https://unqualified.example.invalid/feed", "")
	if !errors.Is(err, ErrProviderNotInSealedAllowlist) {
		t.Fatalf("expected ErrProviderNotInSealedAllowlist, got %v", err)
	}
	if dec.Admitted {
		t.Fatal("unqualified target must never be admitted")
	}
	if dec.ReasonCode != "TARGET_DIGEST_NOT_IN_SEALED_ALLOWLIST" {
		t.Fatalf("unexpected reason code: %s", dec.ReasonCode)
	}
	if len(dec.TargetSHA256) != 64 || len(dec.PolicySHA256) != 64 {
		t.Fatalf("expected 64-hex digests, got target=%q policy=%q", dec.TargetSHA256, dec.PolicySHA256)
	}
}

func TestSealedProviderIngressRejectsUnknownScope(t *testing.T) {
	dec, err := EvaluateSealedProviderIngress("sports.unclassified.wildcard", "https://example.com/x", "")
	if !errors.Is(err, ErrProviderNotInSealedAllowlist) {
		t.Fatalf("expected allowlist error for unknown scope, got %v", err)
	}
	if dec.ReasonCode != "UNCLASSIFIED_PROVIDER_SCOPE_BLOCKED" {
		t.Fatalf("unexpected reason code: %s", dec.ReasonCode)
	}
}

func TestSportsAdapterLiveEndpointsRemainGated(t *testing.T) {
	ad := NewSportsAdapter(config.Config{})
	ad.SetSportteryURL("https://example.invalid/market")
	ad.Set500URL("https://example.invalid/schedule")
	ad.SetLive500URL("https://example.invalid/scores")

	if _, err := ad.FetchSportteryPublic(context.Background()); !errors.Is(err, ErrProviderNotInSealedAllowlist) {
		t.Fatalf("FetchSportteryPublic must fail closed: %v", err)
	}
	if _, err := ad.Fetch500Public(context.Background()); !errors.Is(err, ErrProviderNotInSealedAllowlist) {
		t.Fatalf("Fetch500Public must fail closed: %v", err)
	}
	if _, err := ad.FetchScores(context.Background()); !errors.Is(err, ErrProviderNotInSealedAllowlist) {
		t.Fatalf("FetchScores must fail closed: %v", err)
	}
	if _, err := ad.Fetch500PendingSchedule(context.Background()); !errors.Is(err, ErrProviderNotInSealedAllowlist) {
		t.Fatalf("Fetch500PendingSchedule must fail closed: %v", err)
	}
}

func TestIngressTargetDigestIsCanonicalAndOneWay(t *testing.T) {
	d1 := IngressTargetDigest("SPORTS.PRIMARY.MARKET", "HTTPS://Example.COM/Path")
	d2 := IngressTargetDigest("sports.primary.market", "https://example.com/Path")
	if d1 != d2 {
		t.Fatalf("canonical digest mismatch: %s != %s", d1, d2)
	}
	if strings.Contains(d1, "example.com") {
		t.Fatal("target digest must never leak cleartext coordinates")
	}
}

func TestResolveSalePreservesTerminalProvenance(t *testing.T) {
	settled := SaleFact{Status: "finished", Source: "sealed_snapshot", ObservedAt: 100}
	regressed := SaleFact{Status: "selling", Source: "stale_probe", ObservedAt: 120}
	got := ResolveSale(settled, regressed)
	if got.Status != "finished" {
		t.Fatalf("terminal sale provenance must not regress, got %+v", got)
	}
}
