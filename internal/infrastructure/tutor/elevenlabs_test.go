package tutor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
)

func TestElevenLabsSynthesizesExpectedPayloadAndVoiceRouting(t *testing.T) {
	var seenPath, seenQuery, seenKey, seenModel, seenLang, seenText string
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenQuery = r.URL.RawQuery
		seenKey = r.Header.Get("xi-api-key")
		var body struct {
			Text         string `json:"text"`
			ModelID      string `json:"model_id"`
			LanguageCode string `json:"language_code"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode payload: %v", err)
		}
		seenModel = body.ModelID
		seenLang = body.LanguageCode
		seenText = body.Text
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3-MP3-DATA"))
	}))
	defer remote.Close()

	client := NewElevenLabs("el-secret-key", "", "voice-en", "voice-es")
	client.endpointBase = remote.URL + "/v1/text-to-speech/"

	enOut, err := client.Synthesize(context.Background(), commands.SpeechRequest{Text: "Hello!", Lang: "en"})
	if err != nil || string(enOut.Data) != "ID3-MP3-DATA" || enOut.ContentType != "audio/mpeg" {
		t.Fatalf("enOut=%+v err=%v", enOut, err)
	}
	if seenPath != "/v1/text-to-speech/voice-en" || seenQuery != "output_format=mp3_44100_128" ||
		seenKey != "el-secret-key" || seenModel != DefaultElevenLabsModel || seenLang != "en" || seenText != "Hello!" {
		t.Fatalf("unexpected EN request: path=%s query=%s key=%s model=%s lang=%s text=%s",
			seenPath, seenQuery, seenKey, seenModel, seenLang, seenText)
	}

	if _, err := client.Synthesize(context.Background(), commands.SpeechRequest{Text: "Hola", Lang: "es"}); err != nil {
		t.Fatalf("es synth failed: %v", err)
	}
	if seenPath != "/v1/text-to-speech/voice-es" || seenLang != "es" {
		t.Fatalf("unexpected ES voice routing: path=%s lang=%s", seenPath, seenLang)
	}

	if _, err := client.Synthesize(context.Background(), commands.SpeechRequest{Text: "Hello", Lang: "en", VoiceID: "21m00Tcm4TlvDq8ikWAM"}); err != nil {
		t.Fatalf("explicit curated voice synth failed: %v", err)
	}
	if seenPath != "/v1/text-to-speech/21m00Tcm4TlvDq8ikWAM" {
		t.Fatalf("unexpected explicit voice path=%s", seenPath)
	}
	if !client.IsAllowedVoice("voice-en") || !client.IsAllowedVoice("21m00Tcm4TlvDq8ikWAM") || client.IsAllowedVoice("untrusted-id") {
		t.Fatalf("unexpected voice allowlist result for voices=%+v", client.Voices())
	}
}

func TestElevenLabsSanitizesVoiceAndRejectsFailures(t *testing.T) {
	client := NewElevenLabs("key", "bad/model", "voice/../evil", "")
	if client.VoiceFor("en") != DefaultElevenLabsVoiceEN || client.CacheScope("en") != "v2|"+DefaultElevenLabsModel+"|"+DefaultElevenLabsVoiceEN {
		t.Fatalf("sanitization failed: scope=%s", client.CacheScope("en"))
	}

	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer remote.Close()

	client.endpointBase = remote.URL + "/v1/text-to-speech/"
	if _, err := client.Synthesize(context.Background(), commands.SpeechRequest{Text: "Hi", Lang: "en"}); err == nil {
		t.Fatal("expected error on 429")
	}
}
