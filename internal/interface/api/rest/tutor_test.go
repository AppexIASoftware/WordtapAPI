package rest

import (
	"testing"

	tutorInfra "github.com/AppexIASoftware/WordtapAPI/internal/infrastructure/tutor"
)

func envFromMap(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestResolveTutorProvider(t *testing.T) {
	if got := resolveTutorProvider(envFromMap(map[string]string{})); got != nil {
		t.Fatalf("expected nil provider when no key is set, got %T", got)
	}

	got := resolveTutorProvider(envFromMap(map[string]string{
		"GEMINI_API_KEY": "g-key",
		"OPENAI_API_KEY": "o-key",
	}))
	if _, ok := got.(*tutorInfra.Gemini); !ok {
		t.Fatalf("expected Gemini provider by default when GEMINI_API_KEY is set, got %T", got)
	}

	got = resolveTutorProvider(envFromMap(map[string]string{
		"TUTOR_PROVIDER": "openai",
		"GEMINI_API_KEY": "g-key",
		"OPENAI_API_KEY": "o-key",
	}))
	if _, ok := got.(*tutorInfra.OpenAI); !ok {
		t.Fatalf("expected OpenAI provider when TUTOR_PROVIDER=openai, got %T", got)
	}

	got = resolveTutorProvider(envFromMap(map[string]string{
		"TUTOR_PROVIDER": "gemini",
		"OPENAI_API_KEY": "o-key",
	}))
	if got != nil {
		t.Fatalf("expected nil when TUTOR_PROVIDER=gemini without GEMINI_API_KEY, got %T", got)
	}
}

func TestResolveTutorSpeech(t *testing.T) {
	synth, dir := resolveTutorSpeech(envFromMap(map[string]string{}))
	if synth != nil || dir != defaultAudioCacheDir {
		t.Fatalf("expected nil synth with default dir, got synth=%v dir=%s", synth, dir)
	}

	synth, dir = resolveTutorSpeech(envFromMap(map[string]string{
		"ELEVENLABS_API_KEY":               "el-key",
		"TUTOR_ELEVENLABS_MODEL":           "eleven_flash_v2_5",
		"TUTOR_ELEVENLABS_VOICE_ID":        "voice-en",
		"TUTOR_ELEVENLABS_SPANISH_VOICE_ID": "voice-es",
		"TUTOR_AUDIO_CACHE_DIR":            "custom_cache",
	}))
	el, ok := synth.(*tutorInfra.ElevenLabs)
	if !ok || el == nil || dir != "custom_cache" || el.VoiceFor("es") != "voice-es" {
		t.Fatalf("unexpected resolved speech synth=%T dir=%s", synth, dir)
	}
}
