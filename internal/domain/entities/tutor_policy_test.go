package entities

import "testing"

func TestTutorPolicyResolveTierAndValidation(t *testing.T) {
	policy := DefaultTutorPolicy()

	t.Run("resolves free, trial, course_buyer, and subscription tiers without downgrading overlaps", func(t *testing.T) {
		if tier, _ := policy.ResolveTier(TutorAccessProfile{}); tier != TutorTierFree {
			t.Fatalf("expected free tier, got %s", tier)
		}
		if tier, _ := policy.ResolveTier(TutorAccessProfile{HasPurchasedCourse: true}); tier != TutorTierCourseBuyer {
			t.Fatalf("expected course_buyer tier, got %s", tier)
		}
		if tier, _ := policy.ResolveTier(TutorAccessProfile{HasActiveSubscription: true, IsTrialing: true}); tier != TutorTierTrial {
			t.Fatalf("expected trial tier, got %s", tier)
		}
		if tier, _ := policy.ResolveTier(TutorAccessProfile{HasActiveSubscription: true, HasPurchasedCourse: true}); tier != TutorTierSubscription {
			t.Fatalf("expected subscription tier to outrank course_buyer by default, got %s", tier)
		}
	})

	t.Run("fixed precedence wins over numeric limits", func(t *testing.T) {
		p := DefaultTutorPolicy()
		buyer := p.Tiers[TutorTierCourseBuyer]
		buyer.DailyTurnsLimit = 200
		p.Tiers[TutorTierCourseBuyer] = buyer
		free := p.Tiers[TutorTierFree]
		free.DailyTurnsLimit = 50
		p.Tiers[TutorTierFree] = free

		if tier, _ := p.ResolveTier(TutorAccessProfile{HasActiveSubscription: true, HasPurchasedCourse: true}); tier != TutorTierSubscription {
			t.Fatalf("expected subscription precedence over higher course_buyer limit, got %s", tier)
		}
		if tier, _ := p.ResolveTier(TutorAccessProfile{HasPurchasedCourse: true}); tier != TutorTierCourseBuyer {
			t.Fatalf("expected course_buyer precedence over higher free limit, got %s", tier)
		}
		if tier, _ := p.ResolveTier(TutorAccessProfile{HasPurchasedCourse: true, HasActiveSubscription: true, IsTrialing: true}); tier != TutorTierCourseBuyer {
			t.Fatalf("expected course_buyer precedence over trial, got %s", tier)
		}
	})

	t.Run("disabled qualified tier falls through to next enabled", func(t *testing.T) {
		p := DefaultTutorPolicy()
		buyer := p.Tiers[TutorTierCourseBuyer]
		buyer.Enabled = false
		p.Tiers[TutorTierCourseBuyer] = buyer

		if tier, _ := p.ResolveTier(TutorAccessProfile{HasPurchasedCourse: true, HasActiveSubscription: true, IsTrialing: true}); tier != TutorTierTrial {
			t.Fatalf("expected fallthrough to trial, got %s", tier)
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
