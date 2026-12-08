package entities

import (
	"encoding/json"
	"errors"
	"strings"
)

// SettingKeyTutorPolicy stores dynamic Tutor AI subscription limits and runtime guardrails in platform_settings.
const SettingKeyTutorPolicy = "tutor_policy_config"

const (
	TutorQuotaModeTurns  = "turns"
	TutorQuotaModeTokens = "tokens"
	TutorQuotaModeBoth   = "both"

	TutorTTSModeCloudWithFallback = "cloud_with_fallback"
	TutorTTSModeNativeOnly        = "native_only"

	TutorTierFree         = "free"
	TutorTierTrial        = "trial"
	TutorTierCourseBuyer  = "course_buyer"
	TutorTierClassroom    = "classroom"
	TutorTierSubscription = "subscription"
)

var OrderedTutorTiers = []string{
	TutorTierFree,
	TutorTierTrial,
	TutorTierCourseBuyer,
	TutorTierClassroom,
	TutorTierSubscription,
}

// TutorTierPolicy defines daily quotas and Tutor AI capabilities for one student access profile.
type TutorTierPolicy struct {
	Enabled             bool `json:"enabled"`
	DailyTurnsLimit     int  `json:"daily_turns_limit"`
	DailyTokensLimit    int  `json:"daily_tokens_limit"`
	DailySpeechLimit    int  `json:"daily_speech_limit"`
	VoiceLiveEnabled    bool `json:"voice_live_enabled"`
	CustomVoicesEnabled bool `json:"custom_voices_enabled"`
	MaxInputChars       int  `json:"max_input_chars"`
}

// TutorPolicy holds dynamic Tutor AI quotas per subscription/entitlement tier and global safety caps.
type TutorPolicy struct {
	QuotaMode              string                     `json:"quota_mode"`
	Tiers                  map[string]TutorTierPolicy `json:"tiers"`
	MaxOutputTokens        int                        `json:"max_output_tokens"`
	MaxHistoryTurns        int                        `json:"max_history_turns"`
	CacheTTLHours          int                        `json:"cache_ttl_hours"`
	ImprovementsDailyLimit int                        `json:"improvements_daily_limit"`
	TTSMode                string                     `json:"tts_mode"`
	GlobalDailyTurnsCap    int                        `json:"global_daily_turns_cap"`
	GlobalDailyTokensCap   int                        `json:"global_daily_tokens_cap"`
	GlobalDailySpeechCap   int                        `json:"global_daily_speech_cap"`
}

// TutorAccessProfile summarizes a student's active commercial and academic entitlements.
type TutorAccessProfile struct {
	HasActiveSubscription bool
	IsTrialing            bool
	HasPurchasedCourse    bool
	HasActiveClassroom    bool
}

// DefaultTutorPolicy returns safe, Studio-editable defaults where paid/classroom tiers outrank Free.
func DefaultTutorPolicy() TutorPolicy {
	return TutorPolicy{
		QuotaMode: TutorQuotaModeBoth,
		Tiers: map[string]TutorTierPolicy{
			TutorTierFree: {
				Enabled:             true,
				DailyTurnsLimit:     5,
				DailyTokensLimit:    6000,
				DailySpeechLimit:    3,
				VoiceLiveEnabled:    false,
				CustomVoicesEnabled: false,
				MaxInputChars:       400,
			},
			TutorTierTrial: {
				Enabled:             true,
				DailyTurnsLimit:     20,
				DailyTokensLimit:    25000,
				DailySpeechLimit:    15,
				VoiceLiveEnabled:    true,
				CustomVoicesEnabled: true,
				MaxInputChars:       800,
			},
			TutorTierCourseBuyer: {
				Enabled:             true,
				DailyTurnsLimit:     30,
				DailyTokensLimit:    40000,
				DailySpeechLimit:    25,
				VoiceLiveEnabled:    true,
				CustomVoicesEnabled: true,
				MaxInputChars:       800,
			},
			TutorTierClassroom: {
				Enabled:             true,
				DailyTurnsLimit:     40,
				DailyTokensLimit:    55000,
				DailySpeechLimit:    30,
				VoiceLiveEnabled:    true,
				CustomVoicesEnabled: true,
				MaxInputChars:       800,
			},
			TutorTierSubscription: {
				Enabled:             true,
				DailyTurnsLimit:     80,
				DailyTokensLimit:    150000,
				DailySpeechLimit:    60,
				VoiceLiveEnabled:    true,
				CustomVoicesEnabled: true,
				MaxInputChars:       1000,
			},
		},
		MaxOutputTokens:        360,
		MaxHistoryTurns:        6,
		CacheTTLHours:          24,
		ImprovementsDailyLimit: 20,
		TTSMode:                TutorTTSModeCloudWithFallback,
		GlobalDailyTurnsCap:    2000,
		GlobalDailyTokensCap:   3000000,
		GlobalDailySpeechCap:   1500,
	}
}

func isValidQuotaMode(mode string) bool {
	return mode == TutorQuotaModeTurns || mode == TutorQuotaModeTokens || mode == TutorQuotaModeBoth
}

func isValidTTSMode(mode string) bool {
	return mode == TutorTTSModeCloudWithFallback || mode == TutorTTSModeNativeOnly
}

func clampInt(val, minVal, maxVal, fallback int) int {
	if val < minVal || val > maxVal {
		return fallback
	}
	return val
}

// Normalized fills missing tiers and clamps out-of-range fields to safe runtime bounds.
func (p TutorPolicy) Normalized() TutorPolicy {
	def := DefaultTutorPolicy()
	p.QuotaMode = strings.ToLower(strings.TrimSpace(p.QuotaMode))
	if !isValidQuotaMode(p.QuotaMode) {
		p.QuotaMode = def.QuotaMode
	}
	p.TTSMode = strings.ToLower(strings.TrimSpace(p.TTSMode))
	if !isValidTTSMode(p.TTSMode) {
		p.TTSMode = def.TTSMode
	}
	p.MaxOutputTokens = clampInt(p.MaxOutputTokens, 120, 800, def.MaxOutputTokens)
	p.MaxHistoryTurns = clampInt(p.MaxHistoryTurns, 1, 12, def.MaxHistoryTurns)
	p.CacheTTLHours = clampInt(p.CacheTTLHours, 1, 168, def.CacheTTLHours)
	p.ImprovementsDailyLimit = clampInt(p.ImprovementsDailyLimit, 0, 200, def.ImprovementsDailyLimit)
	p.GlobalDailyTurnsCap = clampInt(p.GlobalDailyTurnsCap, 0, 1000000, def.GlobalDailyTurnsCap)
	p.GlobalDailyTokensCap = clampInt(p.GlobalDailyTokensCap, 0, 100000000, def.GlobalDailyTokensCap)
	p.GlobalDailySpeechCap = clampInt(p.GlobalDailySpeechCap, 0, 1000000, def.GlobalDailySpeechCap)

	normalizedTiers := make(map[string]TutorTierPolicy, len(OrderedTutorTiers))
	for _, key := range OrderedTutorTiers {
		base := def.Tiers[key]
		raw, ok := p.Tiers[key]
		if !ok {
			normalizedTiers[key] = base
			continue
		}
		raw.DailyTurnsLimit = clampInt(raw.DailyTurnsLimit, 0, 10000, base.DailyTurnsLimit)
		raw.DailyTokensLimit = clampInt(raw.DailyTokensLimit, 0, 2000000, base.DailyTokensLimit)
		raw.DailySpeechLimit = clampInt(raw.DailySpeechLimit, 0, 5000, base.DailySpeechLimit)
		raw.MaxInputChars = clampInt(raw.MaxInputChars, 100, 2000, base.MaxInputChars)
		normalizedTiers[key] = raw
	}
	p.Tiers = normalizedTiers
	return p
}

// ValidateTutorPolicy validates Studio updates before persisting to platform_settings.
func ValidateTutorPolicy(p TutorPolicy) (TutorPolicy, error) {
	p.QuotaMode = strings.ToLower(strings.TrimSpace(p.QuotaMode))
	if !isValidQuotaMode(p.QuotaMode) {
		return p, errors.New("el modo de control debe ser mensajes, tokens o ambos")
	}
	p.TTSMode = strings.ToLower(strings.TrimSpace(p.TTSMode))
	if p.TTSMode == "" {
		p.TTSMode = TutorTTSModeCloudWithFallback
	}
	if !isValidTTSMode(p.TTSMode) {
		return p, errors.New("el modo de voz TTS no es válido")
	}
	if p.MaxOutputTokens < 120 || p.MaxOutputTokens > 800 {
		return p, errors.New("el límite de tokens de salida debe estar entre 120 y 800")
	}
	if p.MaxHistoryTurns < 1 || p.MaxHistoryTurns > 12 {
		return p, errors.New("el historial máximo debe estar entre 1 y 12 turnos")
	}
	if p.CacheTTLHours < 1 || p.CacheTTLHours > 168 {
		return p, errors.New("la vigencia de caché debe estar entre 1 y 168 horas")
	}
	if p.ImprovementsDailyLimit < 0 || p.ImprovementsDailyLimit > 200 {
		return p, errors.New("el límite diario de mejoras guardadas debe estar entre 0 y 200")
	}
	if p.GlobalDailyTurnsCap < 0 || p.GlobalDailyTurnsCap > 1000000 {
		return p, errors.New("el tope global diario de mensajes debe estar entre 0 y 1,000,000")
	}
	if p.GlobalDailyTokensCap < 0 || p.GlobalDailyTokensCap > 100000000 {
		return p, errors.New("el tope global diario de tokens debe estar entre 0 y 100,000,000")
	}
	if p.GlobalDailySpeechCap < 0 || p.GlobalDailySpeechCap > 1000000 {
		return p, errors.New("el tope global diario de audios debe estar entre 0 y 1,000,000")
	}

	def := DefaultTutorPolicy()
	cleanTiers := make(map[string]TutorTierPolicy, len(OrderedTutorTiers))
	for k := range p.Tiers {
		found := false
		for _, allowed := range OrderedTutorTiers {
			if k == allowed {
				found = true
				break
			}
		}
		if !found {
			return p, errors.New("nivel de suscripción de tutor no reconocido")
		}
	}
	for _, key := range OrderedTutorTiers {
		tier, ok := p.Tiers[key]
		if !ok {
			tier = def.Tiers[key]
		}
		if tier.DailyTurnsLimit < 0 || tier.DailyTurnsLimit > 10000 {
			return p, errors.New("el límite diario de mensajes por plan debe estar entre 0 y 10,000")
		}
		if tier.DailyTokensLimit < 0 || tier.DailyTokensLimit > 2000000 {
			return p, errors.New("el límite diario de tokens por plan debe estar entre 0 y 2,000,000")
		}
		if tier.DailySpeechLimit < 0 || tier.DailySpeechLimit > 5000 {
			return p, errors.New("el límite diario de audios por plan debe estar entre 0 y 5,000")
		}
		if tier.MaxInputChars < 100 || tier.MaxInputChars > 2000 {
			return p, errors.New("el largo máximo de mensaje por plan debe estar entre 100 y 2,000 caracteres")
		}
		cleanTiers[key] = tier
	}
	p.Tiers = cleanTiers
	return p, nil
}

// ParseTutorPolicyJSON decodes JSON policy falling back to defaults if empty or malformed.
func ParseTutorPolicyJSON(raw string) TutorPolicy {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultTutorPolicy()
	}
	var p TutorPolicy
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return DefaultTutorPolicy()
	}
	return p.Normalized()
}

// ResolveTier picks the best active tier matching the student's entitlements so overlapping access never downgrades.
func (p TutorPolicy) ResolveTier(access TutorAccessProfile) (string, TutorTierPolicy) {
	norm := p.Normalized()
	candidates := []string{TutorTierFree}
	if access.HasPurchasedCourse {
		candidates = append(candidates, TutorTierCourseBuyer)
	}
	if access.HasActiveClassroom {
		candidates = append(candidates, TutorTierClassroom)
	}
	if access.HasActiveSubscription {
		if access.IsTrialing {
			candidates = append(candidates, TutorTierTrial)
		} else {
			candidates = append(candidates, TutorTierSubscription)
		}
	}

	bestKey := TutorTierFree
	bestTier := norm.Tiers[TutorTierFree]
	hasEnabled := bestTier.Enabled
	for _, key := range candidates[1:] {
		tier := norm.Tiers[key]
		if !tier.Enabled {
			continue
		}
		if !hasEnabled || tierOutranks(norm.QuotaMode, tier, bestTier) {
			bestKey = key
			bestTier = tier
			hasEnabled = true
		}
	}
	return bestKey, bestTier
}

func tierOutranks(mode string, candidate, current TutorTierPolicy) bool {
	if mode == TutorQuotaModeTokens {
		if candidate.DailyTokensLimit != current.DailyTokensLimit {
			return candidate.DailyTokensLimit > current.DailyTokensLimit
		}
		return candidate.DailyTurnsLimit > current.DailyTurnsLimit
	}
	if candidate.DailyTurnsLimit != current.DailyTurnsLimit {
		return candidate.DailyTurnsLimit > current.DailyTurnsLimit
	}
	if candidate.DailyTokensLimit != current.DailyTokensLimit {
		return candidate.DailyTokensLimit > current.DailyTokensLimit
	}
	return candidate.DailySpeechLimit > current.DailySpeechLimit
}
