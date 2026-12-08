package commands

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

type stubQuotaSettingReader struct {
	raw string
}

func (s stubQuotaSettingReader) Get(_ context.Context, key string) (*entities.PlatformSetting, error) {
	if key != entities.SettingKeyTutorPolicy || s.raw == "" {
		return nil, nil
	}
	return &entities.PlatformSetting{Key: key, Value: s.raw}, nil
}

type memQuotaStore struct {
	access     map[string]entities.TutorAccessProfile
	usage      map[string]*entities.TutorDailyUsage
	globalDate string
}

func newMemQuotaStore() *memQuotaStore {
	return &memQuotaStore{
		access: make(map[string]entities.TutorAccessProfile),
		usage:  make(map[string]*entities.TutorDailyUsage),
	}
}

func (m *memQuotaStore) getOrCreate(userID, dateUTC string) *entities.TutorDailyUsage {
	key := userID + "|" + dateUTC
	u, ok := m.usage[key]
	if !ok {
		u = &entities.TutorDailyUsage{UserID: userID, UsageDate: dateUTC}
		m.usage[key] = u
	}
	return u
}

func (m *memQuotaStore) ResolveStudentAccess(_ context.Context, userID string) (entities.TutorAccessProfile, error) {
	return m.access[userID], nil
}

func (m *memQuotaStore) GetUsageSummary(_ context.Context, userID, dateUTC string) (entities.TutorDailyUsage, entities.TutorDailyUsage, error) {
	u := *m.getOrCreate(userID, dateUTC)
	var global entities.TutorDailyUsage
	global.UsageDate = dateUTC
	for _, entry := range m.usage {
		if entry.UsageDate == dateUTC {
			global.TurnsUsed += entry.TurnsUsed
			global.TokensUsed += entry.TokensUsed
			global.SpeechUsed += entry.SpeechUsed
			global.ImprovementsUsed += entry.ImprovementsUsed
		}
	}
	return u, global, nil
}

func (m *memQuotaStore) ReserveTurn(_ context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error {
	u, g, _ := m.GetUsageSummary(context.Background(), userID, dateUTC)
	checkTurns := policy.QuotaMode == entities.TutorQuotaModeTurns || policy.QuotaMode == entities.TutorQuotaModeBoth
	checkTokens := policy.QuotaMode == entities.TutorQuotaModeTokens || policy.QuotaMode == entities.TutorQuotaModeBoth
	if checkTurns && policy.GlobalDailyTurnsCap > 0 && g.TurnsUsed >= policy.GlobalDailyTurnsCap {
		return ErrGlobalQuotaExhausted
	}
	if checkTokens && policy.GlobalDailyTokensCap > 0 && g.TokensUsed >= policy.GlobalDailyTokensCap {
		return ErrGlobalQuotaExhausted
	}
	if checkTurns && u.TurnsUsed >= tier.DailyTurnsLimit {
		return ErrTierQuotaExhausted
	}
	if checkTokens && u.TokensUsed >= tier.DailyTokensLimit {
		return ErrTierQuotaExhausted
	}
	m.getOrCreate(userID, dateUTC).TurnsUsed++
	return nil
}

func (m *memQuotaStore) AddTokens(_ context.Context, userID, dateUTC string, tokens int) error {
	m.getOrCreate(userID, dateUTC).TokensUsed += tokens
	return nil
}

func (m *memQuotaStore) ReserveSpeech(_ context.Context, userID, dateUTC string, tier entities.TutorTierPolicy, policy entities.TutorPolicy) error {
	u, g, _ := m.GetUsageSummary(context.Background(), userID, dateUTC)
	if policy.GlobalDailySpeechCap > 0 && g.SpeechUsed >= policy.GlobalDailySpeechCap {
		return ErrGlobalQuotaExhausted
	}
	if u.SpeechUsed >= tier.DailySpeechLimit {
		return ErrTierQuotaExhausted
	}
	m.getOrCreate(userID, dateUTC).SpeechUsed++
	return nil
}

func (m *memQuotaStore) ReserveImprovement(_ context.Context, userID, dateUTC string, limit int) error {
	u := m.getOrCreate(userID, dateUTC)
	if u.ImprovementsUsed >= limit {
		return ErrTierQuotaExhausted
	}
	u.ImprovementsUsed++
	return nil
}

type tokenStubProvider struct {
	calls int
	usage TokenUsage
}

func (p *tokenStubProvider) Reply(_ context.Context, turn Turn) (Reply, error) {
	p.calls++
	return Reply{
		Message:      "Practice " + turn.Message,
		Correction:   "",
		ResponseLang: LangEnglish,
		Usage:        p.usage,
	}, nil
}

func TestQuotaGuardModesAndTierResolution(t *testing.T) {
	pol := entities.DefaultTutorPolicy()
	pol.QuotaMode = entities.TutorQuotaModeBoth
	freeTier := pol.Tiers[entities.TutorTierFree]
	freeTier.DailyTurnsLimit = 2
	freeTier.DailyTokensLimit = 500
	freeTier.CustomVoicesEnabled = false
	pol.Tiers[entities.TutorTierFree] = freeTier

	clsTier := pol.Tiers[entities.TutorTierClassroom]
	clsTier.DailyTurnsLimit = 10
	clsTier.DailyTokensLimit = 5000
	pol.Tiers[entities.TutorTierClassroom] = clsTier

	raw, _ := json.Marshal(pol)
	store := newMemQuotaStore()
	store.access["cls-student"] = entities.TutorAccessProfile{HasActiveClassroom: true}
	guard := NewQuotaGuard(stubQuotaSettingReader{raw: string(raw)}, store)
	guard.now = func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }

	profiles := stubProfileReader{levels: map[string]string{"free-u": "beginner", "cls-student": "intermediate"}}
	provider := &tokenStubProvider{usage: TokenUsage{PromptTokens: 200, CompletionTokens: 100, TotalTokens: 300}}
	handler := NewSendTurnHandler(profiles, provider, nil).WithQuotaGuard(guard).WithStarterCache()

	// Turn 1 consumes 1 turn + 300 tokens -> remaining 1 turn and 200 tokens.
	if _, err := handler.Handle(context.Background(), SendTurnCommand{
		UserID:  "free-u",
		Message: "Hi",
		History: []Message{{Role: AssistantRole, Text: "Hello"}},
	}); err != nil {
		t.Fatalf("free turn 1 failed: %v", err)
	}

	// Turn 2 consumes 1 turn + 300 tokens (total 600 >= 500 tokens).
	if _, err := handler.Handle(context.Background(), SendTurnCommand{
		UserID:  "free-u",
		Message: "How are you?",
		History: []Message{{Role: AssistantRole, Text: "Hello"}},
	}); err != nil {
		t.Fatalf("free turn 2 failed: %v", err)
	}

	// Turn 3 blocked because both turns and tokens hit limit.
	if _, err := handler.Handle(context.Background(), SendTurnCommand{
		UserID:  "free-u",
		Message: "Another",
		History: []Message{{Role: AssistantRole, Text: "Hello"}},
	}); !errors.Is(err, ErrTierQuotaExhausted) {
		t.Fatalf("expected ErrTierQuotaExhausted, got %v", err)
	}

	// Token-only mode ignores turns limit when tokens remain, and blocks when tokens exceed.
	pol.QuotaMode = entities.TutorQuotaModeTokens
	freeTier.DailyTurnsLimit = 1
	freeTier.DailyTokensLimit = 900
	pol.Tiers[entities.TutorTierFree] = freeTier
	raw2, _ := json.Marshal(pol)
	guard2 := NewQuotaGuard(stubQuotaSettingReader{raw: string(raw2)}, newMemQuotaStore())
	handler2 := NewSendTurnHandler(profiles, provider, nil).WithQuotaGuard(guard2)
	for i := 0; i < 3; i++ {
		if _, err := handler2.Handle(context.Background(), SendTurnCommand{
			UserID:  "free-u",
			Message: "Turn",
			History: []Message{{Role: AssistantRole, Text: "Hi"}},
		}); err != nil {
			t.Fatalf("token-only turn %d should pass despite turns limit=1: %v", i+1, err)
		}
	}
	if _, err := handler2.Handle(context.Background(), SendTurnCommand{
		UserID:  "free-u",
		Message: "Turn 4",
		History: []Message{{Role: AssistantRole, Text: "Hi"}},
	}); !errors.Is(err, ErrTierQuotaExhausted) {
		t.Fatalf("expected token-only exhaustion on turn 4, got %v", err)
	}

	// Classroom student gets classroom tier & higher limits.
	status, err := guard.InspectQuota(context.Background(), "cls-student")
	if err != nil || status.Tier != entities.TutorTierClassroom || status.TurnsLimit != 10 || !status.VoiceLiveEnabled {
		t.Fatalf("unexpected classroom quota status: %+v err=%v", status, err)
	}

	// Free student cannot use custom voices when CustomVoicesEnabled is false.
	if _, err := guard.AuthorizeSpeechRequest(context.Background(), "free-u", "voice-rachel"); !errors.Is(err, ErrVoiceNotAllowed) {
		t.Fatalf("expected ErrVoiceNotAllowed for free custom voice, got %v", err)
	}
}
