package repositories

import "testing"

func TestHashTrialIdentityIsKeyedAndNormalized(t *testing.T) {
	t.Setenv("TRIAL_GUARD_HMAC_KEY", "test-trial-guard-key")
	t.Setenv("JWT_SECRET", "test-jwt-secret")

	first := hashTrialIdentity(" User@Example.com ")
	second := hashTrialIdentity("user@example.com")
	if first == "" || first != second {
		t.Fatalf("expected deterministic normalized hash, got %q vs %q", first, second)
	}
	if len(first) != 64 {
		t.Fatalf("expected 64-char hex hash, got %d chars", len(first))
	}
	if other := hashTrialIdentity("other@example.com"); other == first {
		t.Fatalf("different emails must hash differently")
	}
}

func TestHashTrialIdentityRequiresKey(t *testing.T) {
	t.Setenv("TRIAL_GUARD_HMAC_KEY", "")
	t.Setenv("JWT_SECRET", "")

	if got := hashTrialIdentity("user@example.com"); got != "" {
		t.Fatalf("expected empty hash without key, got %q", got)
	}
}
