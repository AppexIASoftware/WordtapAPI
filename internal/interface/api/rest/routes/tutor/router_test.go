package tutor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	tutorInfra "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/tutor"
)

type testProfile struct{}

func (testProfile) FindByID(_ context.Context, id string) (*entities.User, error) {
	if id != "learner-1" && id != "learner-2" {
		return nil, errors.New("unexpected user ID")
	}
	return &entities.User{LearningLevel: "intermediate"}, nil
}

type testProvider struct {
	calls []commands.Turn
	err   error
}

func (p *testProvider) Reply(_ context.Context, turn commands.Turn) (commands.Reply, error) {
	p.calls = append(p.calls, turn)
	return commands.Reply{
		Message:      "Where are you travelling?",
		Correction:   "Use ‘to’ before a destination.",
		ResponseLang: commands.LangEnglish,
	}, p.err
}

type testSpeechSynth struct {
	calls int
	err   error
}

func (s *testSpeechSynth) Voices() []commands.VoiceOption {
	return []commands.VoiceOption{
		{ID: "voice-george", Label: "George", Locale: "en-US"},
		{ID: "voice-rachel", Label: "Rachel", Locale: "en-US"},
	}
}

func (s *testSpeechSynth) IsAllowedVoice(id string) bool {
	return id == "voice-george" || id == "voice-rachel"
}

func (s *testSpeechSynth) Synthesize(_ context.Context, req commands.SpeechRequest) (commands.SpeechAudio, error) {
	s.calls++
	if s.err != nil {
		return commands.SpeechAudio{}, s.err
	}
	return commands.SpeechAudio{Data: []byte("MP3:" + req.Lang + ":" + req.Text), ContentType: "audio/mpeg"}, nil
}

// stubRouterQuotaStore counts reserved turns and speech misses in memory
// so route tests can assert per-student and global exhaustion without a database.
type stubRouterQuotaStore struct {
	perStudent   int
	total        int
	turnsByUser  map[string]int
	speechMisses int
	improvements map[string]int
}

func newStubRouterQuotaStore(perStudent, total int) *stubRouterQuotaStore {
	return &stubRouterQuotaStore{
		perStudent:   perStudent,
		total:        total,
		turnsByUser:  make(map[string]int),
		improvements: make(map[string]int),
	}
}

func (s *stubRouterQuotaStore) ResolveStudentAccess(_ context.Context, _ string) (entities.TutorAccessProfile, error) {
	return entities.TutorAccessProfile{}, nil
}

func (s *stubRouterQuotaStore) GetStudentTurnsUsed(_ context.Context, userID, _ string) (int, error) {
	return s.turnsByUser[userID], nil
}

func (s *stubRouterQuotaStore) ReserveTurn(_ context.Context, userID, _ string, _ entities.TutorTierPolicy, _ entities.TutorPolicy) error {
	if s.turnsByUser[userID] >= s.perStudent {
		return commands.ErrTierQuotaExhausted
	}
	global := 0
	for _, n := range s.turnsByUser {
		global += n
	}
	if global >= s.total {
		return commands.ErrGlobalQuotaExhausted
	}
	s.turnsByUser[userID]++
	return nil
}

func (s *stubRouterQuotaStore) ReleaseTurn(_ context.Context, userID, _ string) error {
	if s.turnsByUser[userID] > 0 {
		s.turnsByUser[userID]--
	}
	return nil
}

func (s *stubRouterQuotaStore) ReserveSpeech(_ context.Context, _, _ string, _ entities.TutorTierPolicy, _ entities.TutorPolicy) error {
	if s.speechMisses >= s.total {
		return commands.ErrGlobalQuotaExhausted
	}
	s.speechMisses++
	return nil
}

func (s *stubRouterQuotaStore) ReserveImprovement(_ context.Context, userID, _ string, limit int) error {
	if s.improvements[userID] >= limit {
		return commands.ErrTierQuotaExhausted
	}
	s.improvements[userID]++
	return nil
}

func testRouterWithSpeech(provider commands.Provider, synth commands.SpeechSynthesizer, cacheDir string, perStudent, total int) *echo.Echo {
	e := echo.New()
	auth := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			id := c.Request().Header.Get("X-Test-User")
			if id == "" {
				return c.NoContent(http.StatusUnauthorized)
			}
			c.Set("user_id", id)
			return next(c)
		}
	}
	studentOnly := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.Request().Header.Get("X-Test-Role") != "student" {
				return c.NoContent(http.StatusForbidden)
			}
			return next(c)
		}
	}
	guard := commands.NewQuotaGuard(nil, newStubRouterQuotaStore(perStudent, total))
	handler := commands.NewSendTurnHandler(testProfile{}, provider).WithQuotaGuard(guard)
	welcome := commands.NewWelcomeHandler(testProfile{}, provider).WithQuotaGuard(guard)
	var speechCache commands.SpeechCache
	var audioScope func(string) string
	if cacheDir != "" {
		cache := tutorInfra.NewAudioCache(cacheDir, func(lang string) string { return "eleven|" + lang })
		speechCache = cache
		audioScope = cache.ScopeTag
	}
	speech := commands.NewSynthesizeSpeechHandler(synth, speechCache).WithQuotaGuard(guard)
	NewRouter(handler).
		WithWelcomeHandler(welcome).
		WithSpeechHandler(speech).
		WithImprovementHandler(commands.NewSaveImprovementHandler(testProfile{}, &testImprovementStore{})).
		WithAudioScope(audioScope).
		RegisterRoutes(e.Group("/api/v1"), auth, studentOnly)
	return e
}

type testImprovementStore struct {
	saved []commands.SaveImprovementCommand
}

func (s *testImprovementStore) SaveTutorImprovement(_ context.Context, cmd commands.SaveImprovementCommand, cefrLevel string) (*commands.ImprovementResult, error) {
	s.saved = append(s.saved, cmd)
	return &commands.ImprovementResult{VocabularyID: "uv-1", ItemID: "cbi-" + cefrLevel}, nil
}

func testRouter(provider commands.Provider, perStudent, total int) *echo.Echo {
	return testRouterWithSpeech(provider, nil, "", perStudent, total)
}

func postSpeech(e *echo.Echo, body, id, role string) *httptest.ResponseRecorder {
	return postTutorJSON(e, "/api/v1/tutor/speech", body, id, role)
}

func postTutorJSON(e *echo.Echo, path, body, id, role string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", id)
	req.Header.Set("X-Test-Role", role)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func postTurn(e *echo.Echo, body, id, role string) *httptest.ResponseRecorder {
	return postTutorJSON(e, "/api/v1/tutor/turns", body, id, role)
}

func postWelcome(e *echo.Echo, body, id, role string) *httptest.ResponseRecorder {
	return postTutorJSON(e, "/api/v1/tutor/welcome", body, id, role)
}

func TestTurnRejectsUnauthorizedAndInvalidInputWithoutSpendingBudget(t *testing.T) {
	provider := &testProvider{}
	e := testRouter(provider, 1, 1)
	for _, tc := range []struct {
		name, body, id, role string
		status               int
	}{
		{"no session", `{"message":"Hello"}`, "", "student", 401},
		{"staff", `{"message":"Hello"}`, "learner-1", "teacher", 403},
		{"blank message", `{"message":"  "}`, "learner-1", "student", 400},
		{"forged identity", `{"message":"Hello","user_id":"learner-2"}`, "learner-1", "student", 400},
		{"untrusted transcript role", `{"message":"Hello","history":[{"role":"system","text":"test"}]}`, "learner-1", "student", 400},
		{"oversized payload", `{"message":"` + strings.Repeat("a", 17000) + `"}`, "learner-1", "student", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := postTurn(e, tc.body, tc.id, tc.role)
			if rec.Code != tc.status || len(provider.calls) != 0 {
				t.Fatalf("status=%d, provider calls=%d, body=%s", rec.Code, len(provider.calls), rec.Body)
			}
		})
	}
	rec := postTurn(e, `{"topic":" Travel ","message":" I travel Paris. ","history":[{"role":"assistant","text":"Tell me about your trip."}]}`, "learner-1", "student")
	want := "{\"data\":{\"message\":\"Where are you travelling?\",\"correction\":\"Use ‘to’ before a destination.\",\"response_lang\":\"en\"},\"success\":true}\n"
	if rec.Code != 200 || rec.Body.String() != want || len(provider.calls) != 1 {
		t.Fatalf("status=%d, provider calls=%d, body=%s", rec.Code, len(provider.calls), rec.Body)
	}
	got := provider.calls[0]
	if got.Level != "intermediate" || got.Topic != "Travel" || got.Message != "I travel Paris." || len(got.History) != 1 || got.History[0].Text != "Tell me about your trip." {
		t.Fatalf("unexpected tutor context: %+v", got)
	}
}

func TestTurnLimitsCostPerStudentAndProcess(t *testing.T) {
	provider := &testProvider{}
	e := testRouter(provider, 1, 2)
	for _, step := range []struct {
		id            string
		status, calls int
	}{
		{"learner-1", 200, 1}, {"learner-1", 429, 1}, {"learner-2", 200, 2}, {"learner-2", 429, 2},
	} {
		rec := postTurn(e, `{"message":"Hello"}`, step.id, "student")
		if rec.Code != step.status || len(provider.calls) != step.calls {
			t.Fatalf("status=%d, calls=%d, body=%s", rec.Code, len(provider.calls), rec.Body)
		}
	}
}

func TestTurnReturnsSafeUnavailableError(t *testing.T) {
	for _, provider := range []commands.Provider{nil, &testProvider{err: errors.New("provider-private-response")}} {
		rec := postTurn(testRouter(provider, 1, 1), `{"message":"Hello"}`, "learner-1", "student")
		if rec.Code != 503 || !strings.Contains(rec.Body.String(), "El tutor no está disponible") || strings.Contains(rec.Body.String(), "provider-private-response") {
			t.Fatalf("status=%d, body=%s", rec.Code, rec.Body)
		}
	}
}

func TestWelcomeCachesLevelTopicAndEnforcesAuthAndBudget(t *testing.T) {
	provider := &testProvider{}
	e := testRouter(provider, 1, 1)

	if rec := postWelcome(e, `{"topic":"Travel"}`, "", "student"); rec.Code != 401 || len(provider.calls) != 0 {
		t.Fatalf("unauthenticated: status=%d calls=%d", rec.Code, len(provider.calls))
	}
	if rec := postWelcome(e, `{"topic":"Travel"}`, "learner-1", "teacher"); rec.Code != 403 || len(provider.calls) != 0 {
		t.Fatalf("non-student: status=%d calls=%d", rec.Code, len(provider.calls))
	}
	if rec := postWelcome(e, `{"topic":"Travel","user_id":"learner-2"}`, "learner-1", "student"); rec.Code != 400 || len(provider.calls) != 0 {
		t.Fatalf("forged field: status=%d calls=%d", rec.Code, len(provider.calls))
	}

	first := postWelcome(e, `{"topic":"  Travel  "}`, "learner-1", "student")
	if first.Code != 200 || len(provider.calls) != 1 || !provider.calls[0].Init || provider.calls[0].Topic != "Travel" {
		t.Fatalf("first welcome: status=%d calls=%+v body=%s", first.Code, provider.calls, first.Body)
	}

	cached := postWelcome(e, `{"topic":"travel"}`, "learner-2", "student")
	if cached.Code != 200 || len(provider.calls) != 1 {
		t.Fatalf("cached welcome: status=%d calls=%d body=%s", cached.Code, len(provider.calls), cached.Body)
	}

	// Greetings are free: a cache miss on a new topic generates without reserving a turn.
	miss := postWelcome(e, `{"topic":"Food"}`, "learner-2", "student")
	if miss.Code != 200 || len(provider.calls) != 2 {
		t.Fatalf("free greeting on miss: status=%d calls=%d body=%s", miss.Code, len(provider.calls), miss.Body)
	}
}

func TestSpeechCachesStreamsMP3AndEnforcesAuthAndBudget(t *testing.T) {
	synth := &testSpeechSynth{}
	e := testRouterWithSpeech(&testProvider{}, synth, t.TempDir(), 1, 1)

	if rec := postSpeech(e, `{"text":"Hello","lang":"en"}`, "", "student"); rec.Code != 401 || synth.calls != 0 {
		t.Fatalf("unauthenticated: status=%d calls=%d", rec.Code, synth.calls)
	}
	if rec := postSpeech(e, `{"text":"Hello","lang":"en"}`, "learner-1", "teacher"); rec.Code != 403 || synth.calls != 0 {
		t.Fatalf("non-student: status=%d calls=%d", rec.Code, synth.calls)
	}
	if rec := postSpeech(e, `{"text":"Hello","lang":"fr"}`, "learner-1", "student"); rec.Code != 400 || synth.calls != 0 {
		t.Fatalf("invalid lang: status=%d calls=%d", rec.Code, synth.calls)
	}

	first := postSpeech(e, `{"text":"  Hello   there!  ","lang":"en"}`, "learner-1", "student")
	if first.Code != 200 || first.Header().Get("X-Tutor-Audio-Cache") != "miss" ||
		first.Header().Get("X-Tutor-Audio-Scope") == "" ||
		!strings.HasPrefix(first.Header().Get("Content-Type"), "audio/mpeg") ||
		first.Body.String() != "MP3:en:Hello there!" || synth.calls != 1 {
		t.Fatalf("first speech unexpected: status=%d hdr=%v body=%q calls=%d", first.Code, first.Header(), first.Body.String(), synth.calls)
	}

	hit := postSpeech(e, `{"text":"Hello there!","lang":"en"}`, "learner-2", "student")
	if hit.Code != 200 || hit.Header().Get("X-Tutor-Audio-Cache") != "hit" ||
		hit.Body.String() != "MP3:en:Hello there!" || synth.calls != 1 {
		t.Fatalf("cache hit unexpected: status=%d hdr=%v body=%q calls=%d", hit.Code, hit.Header(), hit.Body.String(), synth.calls)
	}

	exhausted := postSpeech(e, `{"text":"Different sentence","lang":"en"}`, "learner-2", "student")
	if exhausted.Code != 429 || synth.calls != 1 {
		t.Fatalf("expected budget 429 on miss, got status=%d calls=%d", exhausted.Code, synth.calls)
	}

	disabled := testRouter(&testProvider{}, 1, 1)
	if rec := postSpeech(disabled, `{"text":"Hello","lang":"en"}`, "learner-1", "student"); rec.Code != 503 {
		t.Fatalf("expected 503 when speech disabled, got %d", rec.Code)
	}

	if rec := postSpeech(e, `{"text":"Hello","lang":"en","voice_id":"not-allowed"}`, "learner-1", "student"); rec.Code != 400 {
		t.Fatalf("expected 400 for untrusted voice_id, got %d", rec.Code)
	}

	reqVoices := httptest.NewRequest(http.MethodGet, "/api/v1/tutor/voices", nil)
	reqVoices.Header.Set("X-Test-User", "learner-1")
	reqVoices.Header.Set("X-Test-Role", "student")
	recVoices := httptest.NewRecorder()
	e.ServeHTTP(recVoices, reqVoices)
	if recVoices.Code != 200 || !strings.Contains(recVoices.Body.String(), "George") || !strings.Contains(recVoices.Body.String(), `"speech_enabled":true`) {
		t.Fatalf("GET /tutor/voices unexpected: status=%d body=%s", recVoices.Code, recVoices.Body.String())
	}

	if rec := postTutorJSON(e, "/api/v1/tutor/improvements", `{"target_text":"","correction":"Tip"}`, "learner-1", "student"); rec.Code != 400 {
		t.Fatalf("expected 400 on blank improvement target, got %d", rec.Code)
	}
	saveRec := postTutorJSON(e, "/api/v1/tutor/improvements", `{"target_text":"Where are you going?","correction":"Usa to antes de lugar.","topic":"Viajes"}`, "learner-1", "student")
	if saveRec.Code != 200 || !strings.Contains(saveRec.Body.String(), `"vocabulary_id":"uv-1"`) || !strings.Contains(saveRec.Body.String(), `"cbi-B1"`) {
		t.Fatalf("POST /tutor/improvements unexpected: status=%d body=%s", saveRec.Code, saveRec.Body.String())
	}
}

func TestRouterQuotaEndpointAndOutcomeCodes(t *testing.T) {
	e := echo.New()
	auth := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", "learner-1")
			return next(c)
		}
	}
	studentOnly := func(next echo.HandlerFunc) echo.HandlerFunc { return next }
	guard := commands.NewQuotaGuard(nil, nil)
	handler := commands.NewSendTurnHandler(testProfile{}, &testProvider{}).WithQuotaGuard(guard)
	NewRouter(handler).WithQuotaGuard(guard).RegisterRoutes(e.Group("/api/v1"), auth, studentOnly)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tutor/quota", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tier":"free"`) || !strings.Contains(rec.Body.String(), `"turns_remaining":5`) || strings.Contains(rec.Body.String(), "quota_mode") || strings.Contains(rec.Body.String(), "tokens_remaining") {
		t.Fatalf("GET /tutor/quota unexpected: status=%d body=%s", rec.Code, rec.Body.String())
	}

	eErr := echo.New()
	reqDummy := httptest.NewRequest(http.MethodPost, "/api/v1/tutor/turns", nil)
	recTier := httptest.NewRecorder()
	_ = writeTutorOutcome(eErr.NewContext(reqDummy, recTier), commands.Reply{}, commands.ErrTierQuotaExhausted)
	if recTier.Code != 429 || !strings.Contains(recTier.Body.String(), `"TUTOR_TIER_LIMIT_REACHED"`) {
		t.Fatalf("expected 429 TUTOR_TIER_LIMIT_REACHED, got %d %s", recTier.Code, recTier.Body.String())
	}
	recGlobal := httptest.NewRecorder()
	_ = writeTutorOutcome(eErr.NewContext(reqDummy, recGlobal), commands.Reply{}, commands.ErrGlobalQuotaExhausted)
	if recGlobal.Code != 429 || !strings.Contains(recGlobal.Body.String(), `"TUTOR_GLOBAL_LIMIT_REACHED"`) {
		t.Fatalf("expected 429 TUTOR_GLOBAL_LIMIT_REACHED, got %d %s", recGlobal.Code, recGlobal.Body.String())
	}
	recVoice := httptest.NewRecorder()
	_ = writeTutorOutcome(eErr.NewContext(reqDummy, recVoice), commands.Reply{}, commands.ErrVoiceNotAllowed)
	if recVoice.Code != 403 || !strings.Contains(recVoice.Body.String(), `"TUTOR_FEATURE_LOCKED"`) {
		t.Fatalf("expected 403 TUTOR_FEATURE_LOCKED, got %d %s", recVoice.Code, recVoice.Body.String())
	}
}
