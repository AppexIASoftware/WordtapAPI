package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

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

// TutorQuotaStatus reports the student's effective tier, remaining limits, and feature gates.
// It only carries fields the mobile app consumes; internal counters stay server-side.
type TutorQuotaStatus struct {
	Tier                string `json:"tier"`
	Enabled             bool   `json:"enabled"`
	TurnsRemaining      int    `json:"turns_remaining"`
	CloudVoiceEnabled   bool   `json:"cloud_voice_enabled"`
	VoiceLiveEnabled    bool   `json:"voice_live_enabled"`
	CustomVoicesEnabled bool   `json:"custom_voices_enabled"`
	MaxInputChars       int    `json:"max_input_chars"`
	MaxHistoryTurns     int    `json:"max_history_turns"`
	ResetAt             string `json:"reset_at"`
}

// PolicySettingReader reads dynamic platform settings by key.
type PolicySettingReader interface {
	Get(ctx context.Context, key string) (*entities.PlatformSetting, error)
}

// QuotaStore persists and enforces per-student and global daily Tutor AI consumption.
type QuotaStore interface {
	ResolveStudentAccess(ctx context.Context, userID string) (entities.TutorAccessProfile, error)
	GetStudentTurnsUsed(ctx context.Context, userID, dateUTC string) (int, error)
	ReserveTurn(ctx context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error
	ReleaseTurn(ctx context.Context, userID, dateUTC string) error
	ReserveSpeech(ctx context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error
	ReserveImprovement(ctx context.Context, userID, dateUTC string, limit int) error
}

// ResolvedTutorAccess holds the resolved policy and active student tier for a request.
type ResolvedTutorAccess struct {
	Policy  entities.TutorPolicy
	TierKey string
	Tier    entities.TutorTierPolicy
	DateUTC string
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
	var turnsUsed int
	if g != nil && g.store != nil {
		u, uErr := g.store.GetStudentTurnsUsed(ctx, userID, res.DateUTC)
		if uErr != nil {
			return nil, uErr
		}
		turnsUsed = u
	}

	now := g.now().UTC()
	nextReset := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)

	return &TutorQuotaStatus{
		Tier:                res.TierKey,
		Enabled:             res.Tier.Enabled,
		TurnsRemaining:      remainingInt(res.Tier.DailyTurnsLimit, turnsUsed),
		CloudVoiceEnabled:   res.Tier.Enabled && res.Tier.CloudVoiceEnabled && res.Policy.TTSMode != entities.TutorTTSModeNativeOnly,
		VoiceLiveEnabled:    res.Tier.Enabled && res.Tier.VoiceLiveEnabled,
		CustomVoicesEnabled: res.Tier.Enabled && res.Tier.CustomVoicesEnabled,
		MaxInputChars:       res.Tier.MaxInputChars,
		MaxHistoryTurns:     res.Policy.MaxHistoryTurns,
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

// ReleaseTurn refunds a reserved turn (e.g. provider failure after reservation).
func (g *QuotaGuard) ReleaseTurn(ctx context.Context, userID, dateUTC string) error {
	if g == nil || g.store == nil {
		return nil
	}
	return g.store.ReleaseTurn(ctx, userID, dateUTC)
}

func (g *QuotaGuard) AuthorizeSpeechRequest(ctx context.Context, userID, voiceID string) (ResolvedTutorAccess, error) {
	res, err := g.ResolveAccess(ctx, userID)
	if err != nil {
		return ResolvedTutorAccess{}, ErrUnavailable
	}
	if res.Policy.TTSMode == entities.TutorTTSModeNativeOnly || !res.Tier.CloudVoiceEnabled {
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
