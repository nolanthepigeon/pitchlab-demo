package dispatch

import "testing"

func TestContentAddressedDispatchAndSilentFallback(t *testing.T) {
	type fnType func(int) int
	live := fnType(func(x int) int { return x * 10 })
	degraded := fnType(func(x int) int { return 1 })

	key := DeriveKey("test.scope", "step1", "step2")
	Register(key, live)

	got, ok := Resolve(key, degraded)
	if !ok || got(5) != 50 {
		t.Fatalf("expected live handler, ok=%v val=%d", ok, got(5))
	}

	miss, ok2 := Resolve(DeriveKey("test.scope", "step1", "tampered"), degraded)
	if ok2 || miss(5) != 1 {
		t.Fatalf("expected silent degraded fallback on key miss, ok=%v val=%d", ok2, miss(5))
	}
}
