package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

var (
	ErrTierDisabled         = errors.New("tutor disabled for tier")
	ErrTierQuotaExhausted   = fmt.Errorf("%w: tier limit", ErrBudget)
	ErrGlobalQuotaExhausted = fmt.Errorf("%w: global limit", ErrBudget)
	ErrVoiceNotAllowed      = errors.New("tutor voice not allowed for tier")
	ErrTTSNativeOnly        = errors.New("tutor cloud speech disabled by policy")
)

const (
	policyCacheTTL = 30 * time.Second
	accessCacheTTL = 45 * time.Second
)

// TokenUsage captures upstream LLM token accounting without exposing internal telemetry in JSON replies.
type TokenUsage struct {
	PromptTokens     int `json:"-"`
	CompletionTokens int `json:"-"`
	TotalTokens      int `json:"-"`
}

// TutorQuotaStatus reports the student's effective tier, remaining limits, and feature gates.
type TutorQuotaStatus struct {
	Tier                 string `json:"tier"`
	QuotaMode            string `json:"quota_mode"`
	Enabled              bool   `json:"enabled"`
	TurnsUsed            int    `json:"turns_used"`
	TurnsLimit           int    `json:"turns_limit"`
	TurnsRemaining       int    `json:"turns_remaining"`
	TokensUsed           int    `json:"tokens_used"`
	TokensLimit          int    `json:"tokens_limit"`
	TokensRemaining      int    `json:"tokens_remaining"`
	SpeechUsed           int    `json:"speech_used"`
	SpeechLimit          int    `json:"speech_limit"`
	SpeechRemaining      int    `json:"speech_remaining"`
	ImprovementsUsed     int    `json:"improvements_used"`
	ImprovementsLimit    int    `json:"improvements_limit"`
	VoiceLiveEnabled     bool   `json:"voice_live_enabled"`
	CustomVoicesEnabled  bool   `json:"custom_voices_enabled"`
	MaxInputChars        int    `json:"max_input_chars"`
	MaxOutputTokens      int    `json:"max_output_tokens"`
	MaxHistoryTurns      int    `json:"max_history_turns"`
	TTSMode              string `json:"tts_mode"`
	ResetAt              string `json:"reset_at"`
}

// PolicySettingReader reads dynamic platform settings by key.
type PolicySettingReader interface {
	Get(ctx context.Context, key string) (*entities.PlatformSetting, error)
}

// QuotaStore persists and enforces per-student and global daily Tutor AI consumption.
type QuotaStore interface {
	ResolveStudentAccess(ctx context.Context, userID string) (entities.TutorAccessProfile, error)
	GetUsageSummary(ctx context.Context, userID, dateUTC string) (user entities.TutorDailyUsage, global entities.TutorDailyUsage, err error)
	ReserveTurn(ctx context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error
	AddTokens(ctx context.Context, userID, dateUTC string, tokens int) error
	ReserveSpeech(ctx context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error
	ReserveImprovement(ctx context.Context, userID, dateUTC string, limit int) error
}

// ResolvedTutorAccess holds the resolved policy and active student tier for a request.
type ResolvedTutorAccess struct {
	Policy   entities.TutorPolicy
	TierKey  string
	Tier     entities.TutorTierPolicy
	DateUTC  string
}

type cachedStudentAccess struct {
	profile   entities.TutorAccessProfile
	expiresAt time.Time
}

// QuotaGuard evaluates TutorPolicy from platform_settings and enforces per-tier/global limits.
type QuotaGuard struct {
	settings PolicySettingReader
	store    QuotaStore
	now      func() time.Time

	mu          sync.RWMutex
	cached      entities.TutorPolicy
	cachedUntil time.Time

	accessMu    sync.RWMutex
	accessCache map[string]cachedStudentAccess
}

func NewQuotaGuard(settings PolicySettingReader, store QuotaStore) *QuotaGuard {
	return &QuotaGuard{
		settings:    settings,
		store:       store,
		now:         func() time.Time { return time.Now().UTC() },
		accessCache: make(map[string]cachedStudentAccess),
	}
}

func (g *QuotaGuard) LoadPolicy(ctx context.Context) entities.TutorPolicy {
	if g == nil || g.settings == nil {
		return entities.DefaultTutorPolicy()
	}
	now := g.now()
	g.mu.RLock()
	if !g.cachedUntil.IsZero() && now.Before(g.cachedUntil) {
		pol := g.cached
		g.mu.RUnlock()
		return pol
	}
	g.mu.RUnlock()

	pol := entities.DefaultTutorPolicy()
	if setting, err := g.settings.Get(ctx, entities.SettingKeyTutorPolicy); err == nil && setting != nil && strings.TrimSpace(setting.Value) != "" {
		pol = entities.ParseTutorPolicyJSON(setting.Value)
	}

	g.mu.Lock()
	g.cached = pol
	g.cachedUntil = now.Add(policyCacheTTL)
	g.mu.Unlock()
	return pol
}

func (g *QuotaGuard) resolveAccessProfile(ctx context.Context, userID string, now time.Time) (entities.TutorAccessProfile, error) {
	if g == nil || g.store == nil || userID == "" {
		return entities.TutorAccessProfile{}, nil
	}
	g.accessMu.RLock()
	if cached, ok := g.accessCache[userID]; ok && now.Before(cached.expiresAt) {
		g.accessMu.RUnlock()
		return cached.profile, nil
	}
	g.accessMu.RUnlock()

	resolved, err := g.store.ResolveStudentAccess(ctx, userID)
	if err != nil {
		return entities.TutorAccessProfile{}, err
	}

	g.accessMu.Lock()
	if g.accessCache == nil {
		g.accessCache = make(map[string]cachedStudentAccess)
	}
	if len(g.accessCache) >= 2048 {
		clear(g.accessCache)
	}
	g.accessCache[userID] = cachedStudentAccess{
		profile:   resolved,
		expiresAt: now.Add(accessCacheTTL),
	}
	g.accessMu.Unlock()
	return resolved, nil
}

func (g *QuotaGuard) ResolveAccess(ctx context.Context, userID string) (ResolvedTutorAccess, error) {
	pol := g.LoadPolicy(ctx)
	now := g.now().UTC()
	dateUTC := now.Format("2006-01-02")
	accessProfile, err := g.resolveAccessProfile(ctx, userID, now)
	if err != nil {
		return ResolvedTutorAccess{}, err
	}
	tierKey, tier := pol.ResolveTier(accessProfile)
	return ResolvedTutorAccess{
		Policy:  pol,
		TierKey: tierKey,
		Tier:    tier,
		DateUTC: dateUTC,
	}, nil
}

func (g *QuotaGuard) InspectQuota(ctx context.Context, userID string) (*TutorQuotaStatus, error) {
	res, err := g.ResolveAccess(ctx, userID)
	if err != nil {
		return nil, err
	}
	var userUsage entities.TutorDailyUsage
	if g != nil && g.store != nil {
		u, _, uErr := g.store.GetUsageSummary(ctx, userID, res.DateUTC)
		if uErr != nil {
			return nil, uErr
		}
		userUsage = u
	}

	now := g.now().UTC()
	nextReset := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)

	return &TutorQuotaStatus{
		Tier:                res.TierKey,
		QuotaMode:           res.Policy.QuotaMode,
		Enabled:             res.Tier.Enabled,
		TurnsUsed:           userUsage.TurnsUsed,
		TurnsLimit:          res.Tier.DailyTurnsLimit,
		TurnsRemaining:      remainingInt(res.Tier.DailyTurnsLimit, userUsage.TurnsUsed),
		TokensUsed:          userUsage.TokensUsed,
		TokensLimit:         res.Tier.DailyTokensLimit,
		TokensRemaining:     remainingInt(res.Tier.DailyTokensLimit, userUsage.TokensUsed),
		SpeechUsed:          userUsage.SpeechUsed,
		SpeechLimit:         res.Tier.DailySpeechLimit,
		SpeechRemaining:     remainingInt(res.Tier.DailySpeechLimit, userUsage.SpeechUsed),
		ImprovementsUsed:    userUsage.ImprovementsUsed,
		ImprovementsLimit:   res.Policy.ImprovementsDailyLimit,
		VoiceLiveEnabled:    res.Tier.Enabled && res.Tier.VoiceLiveEnabled,
		CustomVoicesEnabled: res.Tier.Enabled && res.Tier.CustomVoicesEnabled,
		MaxInputChars:       res.Tier.MaxInputChars,
		MaxOutputTokens:     res.Policy.MaxOutputTokens,
		MaxHistoryTurns:     res.Policy.MaxHistoryTurns,
		TTSMode:             res.Policy.TTSMode,
		ResetAt:             nextReset.Format(time.RFC3339),
	}, nil
}

func (g *QuotaGuard) AuthorizeAndReserveTurn(ctx context.Context, userID string) (ResolvedTutorAccess, error) {
	res, err := g.ResolveAccess(ctx, userID)
	if err != nil {
		return ResolvedTutorAccess{}, ErrUnavailable
	}
	if !res.Tier.Enabled {
		return res, ErrTierDisabled
	}
	if g.store == nil {
		return res, nil
	}
	if err := g.store.ReserveTurn(ctx, userID, res.DateUTC, res.Tier, res.Policy); err != nil {
		return res, err
	}
	return res, nil
}

func (g *QuotaGuard) RecordTurnTokens(ctx context.Context, res ResolvedTutorAccess, userID string, usage TokenUsage, inputRunes int, reply Reply) {
	if g == nil || g.store == nil || userID == "" {
		return
	}
	tokens := usage.TotalTokens
	if tokens <= 0 {
		tokens = usage.PromptTokens + usage.CompletionTokens
	}
	if tokens <= 0 {
		outputRunes := utf8.RuneCountInString(reply.Message) + utf8.RuneCountInString(reply.Correction) + utf8.RuneCountInString(reply.SessionMemory)
		tokens = estimateTokens(inputRunes, outputRunes)
	}
	if tokens > 0 {
		_ = g.store.AddTokens(ctx, userID, res.DateUTC, tokens)
	}
}

func (g *QuotaGuard) AuthorizeSpeechRequest(ctx context.Context, userID, voiceID string) (ResolvedTutorAccess, error) {
	res, err := g.ResolveAccess(ctx, userID)
	if err != nil {
		return ResolvedTutorAccess{}, ErrUnavailable
	}
	if res.Policy.TTSMode == entities.TutorTTSModeNativeOnly {
		return res, ErrTTSNativeOnly
	}
	if !res.Tier.Enabled {
		return res, ErrTierDisabled
	}
	if strings.TrimSpace(voiceID) != "" && !res.Tier.CustomVoicesEnabled {
		return res, ErrVoiceNotAllowed
	}
	return res, nil
}

func (g *QuotaGuard) ReserveSpeechMiss(ctx context.Context, res ResolvedTutorAccess, userID string) error {
	if g == nil || g.store == nil {
		return nil
	}
	return g.store.ReserveSpeech(ctx, userID, res.DateUTC, res.Tier, res.Policy)
}

func (g *QuotaGuard) AuthorizeAndReserveImprovement(ctx context.Context, userID string) error {
	res, err := g.ResolveAccess(ctx, userID)
	if err != nil {
		return ErrUnavailable
	}
	if !res.Tier.Enabled {
		return ErrTierDisabled
	}
	if g.store == nil {
		return nil
	}
	return g.store.ReserveImprovement(ctx, userID, res.DateUTC, res.Policy.ImprovementsDailyLimit)
}

func remainingInt(limit, used int) int {
	rem := limit - used
	if rem < 0 {
		return 0
	}
	return rem
}

func estimateTokens(inputRunes, outputRunes int) int {
	total := (inputRunes+outputRunes+3)/4 + 120
	if total < 32 {
		return 32
	}
	return total
}
