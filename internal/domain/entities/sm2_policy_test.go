package entities

import "testing"

func TestSM2PolicyValidationAndApply(t *testing.T) {
	def := DefaultSM2Policy()
	if _, err := ValidateSM2Policy(def); err != nil {
		t.Fatalf("expected default policy valid, got %v", err)
	}

	bad := def
	bad.MinEaseFactor = 2.8
	bad.InitialEaseFactor = 2.0
	if _, err := ValidateSM2Policy(bad); err == nil {
		t.Fatalf("expected error when min_ease_factor > initial_ease_factor")
	}

	custom := SM2Policy{
		InitialEaseFactor:     2.60,
		MinEaseFactor:         1.40,
		FirstIntervalDays:     2,
		SecondIntervalDays:    10,
		CriticalFailThreshold: 35,
		AutoReminderEnabled:   true,
		AutoReminderMinDue:    4,
		AutoReminderCooldownH: 48,
	}
	uv := UserVocabulary{UserID: "u-1"}
	uv.ApplySM2WithPolicy(5, custom)
	if uv.IntervalDays != 2 || uv.RepetitionNumber != 1 {
		t.Fatalf("expected first interval 2 & rep 1, got interval=%d rep=%d", uv.IntervalDays, uv.RepetitionNumber)
	}
	uv.ApplySM2WithPolicy(5, custom)
	if uv.IntervalDays != 10 || uv.RepetitionNumber != 2 {
		t.Fatalf("expected second interval 10 & rep 2, got interval=%d rep=%d", uv.IntervalDays, uv.RepetitionNumber)
	}
	for i := 0; i < 6; i++ {
		uv.ApplySM2WithPolicy(0, custom)
	}
	if uv.EaseFactor < 1.40 {
		t.Fatalf("expected ease factor floor >= 1.40, got %.2f", uv.EaseFactor)
	}
}
