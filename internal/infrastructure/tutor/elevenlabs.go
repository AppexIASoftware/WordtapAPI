package tutor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
)

const (
	DefaultElevenLabsModel   = "eleven_flash_v2_5"
	DefaultElevenLabsVoiceEN = "JBFqnCBsd6RMkjVDRZzb"
	DefaultElevenLabsVoiceES = "JBFqnCBsd6RMkjVDRZzb"

	elevenLabsOutputFormat = "mp3_22050_32"
	elevenLabsEndpointBase = "https://api.elevenlabs.io/v1/text-to-speech/"
	maxSpeechAudioBytes    = 2 * 1024 * 1024
)

type ElevenLabs struct {
	client       *http.Client
	endpointBase string
	apiKey       string
	model        string
	enVoiceID    string
	esVoiceID    string
}

func sanitizeElevenLabsID(raw, fallback string) string {
	clean := strings.TrimSpace(raw)
	if clean == "" || strings.Contains(clean, "..") || strings.ContainsAny(clean, "/?# \t\r\n") {
		return fallback
	}
	return clean
}

func NewElevenLabs(apiKey, model, enVoiceID, esVoiceID string) *ElevenLabs {
	en := sanitizeElevenLabsID(enVoiceID, DefaultElevenLabsVoiceEN)
	esFallback := en
	if esFallback == "" {
		esFallback = DefaultElevenLabsVoiceES
	}
	return &ElevenLabs{
		client:       newHTTPClient(),
		endpointBase: elevenLabsEndpointBase,
		apiKey:       strings.TrimSpace(apiKey),
		model:        sanitizeElevenLabsID(model, DefaultElevenLabsModel),
		enVoiceID:    en,
		esVoiceID:    sanitizeElevenLabsID(esVoiceID, esFallback),
	}
}

func (c *ElevenLabs) VoiceFor(lang string) string {
	if lang == commands.LangSpanish {
		return c.esVoiceID
	}
	return c.enVoiceID
}

func (c *ElevenLabs) CacheScope(lang string) string {
	return c.model + "|" + c.VoiceFor(lang)
}

func (c *ElevenLabs) Synthesize(ctx context.Context, req commands.SpeechRequest) (commands.SpeechAudio, error) {
	if c.apiKey == "" {
		return commands.SpeechAudio{}, errors.New("missing ElevenLabs API key")
	}
	lang := req.Lang
	if lang != commands.LangSpanish {
		lang = commands.LangEnglish
	}
	voiceID := c.VoiceFor(lang)

	payload, err := json.Marshal(map[string]any{
		"text":          req.Text,
		"model_id":      c.model,
		"language_code": lang,
		"voice_settings": map[string]float64{
			"stability":        0.5,
			"similarity_boost": 0.75,
		},
	})
	if err != nil {
		return commands.SpeechAudio{}, err
	}

	endpoint := c.endpointBase + url.PathEscape(voiceID) + "?output_format=" + elevenLabsOutputFormat
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return commands.SpeechAudio{}, err
	}
	httpReq.Header.Set("xi-api-key", c.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "audio/mpeg")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return commands.SpeechAudio{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return commands.SpeechAudio{}, errors.New("elevenlabs upstream error")
	}

	audio, err := io.ReadAll(io.LimitReader(resp.Body, maxSpeechAudioBytes+1))
	if err != nil || len(audio) == 0 || len(audio) > maxSpeechAudioBytes {
		return commands.SpeechAudio{}, errors.New("invalid elevenlabs audio response")
	}

	return commands.SpeechAudio{
		Data:        audio,
		ContentType: "audio/mpeg",
	}, nil
}
