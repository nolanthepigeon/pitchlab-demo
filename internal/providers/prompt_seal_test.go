package providers

import (
	"errors"
	"testing"
)

func TestPromptBundleSealAndCrossLock(t *testing.T) {
	d, err := VerifyPromptSeal()
	if err != nil || len(d) != 64 {
		t.Fatalf("expected valid prompt seal, got digest=%q err=%v", d, err)
	}
	orig := sealedPromptBundleSHA256
	sealedPromptBundleSHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
	defer func() { sealedPromptBundleSHA256 = orig }()
	if _, err := VerifyPromptSeal(); !errors.Is(err, ErrPromptSealBroken) {
		t.Fatalf("expected ErrPromptSealBroken on seal mismatch, got %v", err)
	}
}
