package entities

import "testing"

func TestTutorPolicyResolveTierAndValidation(t *testing.T) {
	policy := DefaultTutorPolicy()

	t.Run("resolves free, trial, course_buyer, classroom, and subscription tiers without downgrading overlaps", func(t *testing.T) {
		if tier, _ := policy.ResolveTier(TutorAccessProfile{}); tier != TutorTierFree {
			t.Fatalf("expected free tier, got %s", tier)
		}
		if tier, _ := policy.ResolveTier(TutorAccessProfile{HasPurchasedCourse: true}); tier != TutorTierCourseBuyer {
			t.Fatalf("expected course_buyer tier, got %s", tier)
		}
		if tier, _ := policy.ResolveTier(TutorAccessProfile{HasPurchasedCourse: true, HasActiveClassroom: true}); tier != TutorTierClassroom {
			t.Fatalf("expected classroom tier to outrank course_buyer by default, got %s", tier)
		}
		if tier, _ := policy.ResolveTier(TutorAccessProfile{HasActiveSubscription: true, IsTrialing: true}); tier != TutorTierTrial {
			t.Fatalf("expected trial tier, got %s", tier)
		}
		if tier, _ := policy.ResolveTier(TutorAccessProfile{HasActiveSubscription: true, HasActiveClassroom: true}); tier != TutorTierSubscription {
			t.Fatalf("expected subscription tier to outrank classroom by default, got %s", tier)
		}
	})

	t.Run("picks highest turns allowance when classroom exceeds subscription", func(t *testing.T) {
		p := DefaultTutorPolicy()
		cls := p.Tiers[TutorTierClassroom]
		cls.DailyTurnsLimit = 200
		p.Tiers[TutorTierClassroom] = cls

		if tier, _ := p.ResolveTier(TutorAccessProfile{HasActiveSubscription: true, HasActiveClassroom: true}); tier != TutorTierClassroom {
			t.Fatalf("expected classroom with higher turns allowance to win, got %s", tier)
		}
	})

	t.Run("rejects unknown tier keys", func(t *testing.T) {
		p := DefaultTutorPolicy()
		p.Tiers["vip_hacker"] = TutorTierPolicy{Enabled: true}
		if _, err := ValidateTutorPolicy(p); err == nil {
			t.Fatal("expected error for unknown tier key")
		}
	})
}
