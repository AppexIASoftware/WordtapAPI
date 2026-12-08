package rest

import (
	"os"
	"strings"

	"github.com/labstack/echo/v5"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
	tutorInfra "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/tutor"
	tutorRoute "github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/routes/tutor"
)

const (
	tutorTurnsPerStudent  = 20
	tutorTurnsPerProcess  = 200
	tutorSpeechPerStudent = 40
	tutorSpeechPerProcess = 400
	defaultAudioCacheDir  = "storage/tutor_audio_cache"
)

func registerTutor(v1 *echo.Group, profiles commands.ProfileReader, improvements commands.ImprovementStore, auth, studentOnly echo.MiddlewareFunc) {
	provider := resolveTutorProvider(os.Getenv)
	budget := commands.NewDailyBudget(tutorTurnsPerStudent, tutorTurnsPerProcess)

	synth, cacheDir := resolveTutorSpeech(os.Getenv)
	var speechCache commands.SpeechCache
	var audioScope func(string) string
	var voiceAudioScope func(string, string) string
	if el, ok := synth.(*tutorInfra.ElevenLabs); ok && el != nil {
		cache := tutorInfra.NewAudioCache(cacheDir, el.CacheScope).WithVoiceScope(el.CacheScopeFor)
		speechCache = cache
		audioScope = cache.ScopeTag
		voiceAudioScope = cache.ScopeTagFor
	}
	speechBudget := commands.NewDailyBudget(tutorSpeechPerStudent, tutorSpeechPerProcess)

	sendTurn := commands.NewSendTurnHandler(profiles, provider, budget).WithStarterCache()
	if learnerReader, ok := profiles.(commands.LearnerContextReader); ok {
		sendTurn.WithLearnerContext(learnerReader)
	}

	router := tutorRoute.NewRouter(sendTurn).
		WithWelcomeHandler(commands.NewWelcomeHandler(profiles, provider, budget)).
		WithSpeechHandler(commands.NewSynthesizeSpeechHandler(synth, speechCache, speechBudget)).
		WithAudioScope(audioScope).
		WithVoiceAudioScope(voiceAudioScope)
	if improvements != nil {
		router.WithImprovementHandler(commands.NewSaveImprovementHandler(profiles, improvements))
	}
	router.RegisterRoutes(v1, auth, studentOnly)
}

func resolveTutorSpeech(getenv func(string) string) (commands.SpeechSynthesizer, string) {
	apiKey := strings.TrimSpace(getenv("ELEVENLABS_API_KEY"))
	cacheDir := strings.TrimSpace(getenv("TUTOR_AUDIO_CACHE_DIR"))
	if cacheDir == "" {
		cacheDir = defaultAudioCacheDir
	}
	if apiKey == "" {
		return nil, cacheDir
	}
	model := strings.TrimSpace(getenv("TUTOR_ELEVENLABS_MODEL"))
	voiceEN := strings.TrimSpace(getenv("TUTOR_ELEVENLABS_VOICE_ID"))
	voiceES := strings.TrimSpace(getenv("TUTOR_ELEVENLABS_SPANISH_VOICE_ID"))
	return tutorInfra.NewElevenLabs(apiKey, model, voiceEN, voiceES), cacheDir
}

func resolveTutorProvider(getenv func(string) string) commands.Provider {
	preferred := strings.ToLower(strings.TrimSpace(getenv("TUTOR_PROVIDER")))
	geminiKey := strings.TrimSpace(getenv("GEMINI_API_KEY"))
	openAIKey := strings.TrimSpace(getenv("OPENAI_API_KEY"))
	geminiModel := strings.TrimSpace(getenv("TUTOR_GEMINI_MODEL"))
	openAIModel := strings.TrimSpace(getenv("TUTOR_OPENAI_MODEL"))

	switch preferred {
	case "openai":
		if openAIKey != "" {
			return tutorInfra.NewOpenAI(openAIKey, openAIModel)
		}
		return nil
	case "gemini":
		if geminiKey != "" {
			return tutorInfra.NewGemini(geminiKey, geminiModel)
		}
		return nil
	default:
		if geminiKey != "" {
			return tutorInfra.NewGemini(geminiKey, geminiModel)
		}
		if openAIKey != "" {
			return tutorInfra.NewOpenAI(openAIKey, openAIModel)
		}
		return nil
	}
}
