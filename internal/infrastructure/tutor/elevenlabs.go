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

	elevenLabsOutputFormat = "mp3_44100_128"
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

var presetTeacherVoices = []commands.VoiceOption{
	{ID: "JBFqnCBsd6RMkjVDRZzb", Label: "George", Locale: "en-US"},
	{ID: "21m00Tcm4TlvDq8ikWAM", Label: "Rachel", Locale: "en-US"},
	{ID: "EXAVITQu4vr4xnSDxMaL", Label: "Bella", Locale: "en-US"},
	{ID: "onwK4e9ZLuTAKqWW03F9", Label: "Daniel", Locale: "en-GB"},
}

func (c *ElevenLabs) Voices() []commands.VoiceOption {
	seen := make(map[string]struct{}, len(presetTeacherVoices)+2)
	out := make([]commands.VoiceOption, 0, len(presetTeacherVoices)+2)
	appendVoice := func(id, fallbackLabel, locale string) {
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		label := fallbackLabel
		resolvedLocale := locale
		for _, preset := range presetTeacherVoices {
			if preset.ID == id {
				label = preset.Label
				resolvedLocale = preset.Locale
				break
			}
		}
		out = append(out, commands.VoiceOption{ID: id, Label: label, Locale: resolvedLocale})
	}
	appendVoice(c.enVoiceID, "Tutor EN", "en-US")
	appendVoice(c.esVoiceID, "Tutor ES", "es-ES")
	for _, preset := range presetTeacherVoices {
		appendVoice(preset.ID, preset.Label, preset.Locale)
	}
	return out
}

func (c *ElevenLabs) IsAllowedVoice(id string) bool {
	clean := strings.TrimSpace(id)
	if clean == "" {
		return false
	}
	for _, voice := range c.Voices() {
		if voice.ID == clean {
			return true
		}
	}
	return false
}

func (c *ElevenLabs) ResolveVoice(lang, requestedID string) string {
	clean := strings.TrimSpace(requestedID)
	if clean != "" && c.IsAllowedVoice(clean) {
		return clean
	}
	return c.VoiceFor(lang)
}

func (c *ElevenLabs) CacheScope(lang string) string {
	return "v2|" + c.model + "|" + c.VoiceFor(lang)
}

func (c *ElevenLabs) CacheScopeFor(lang, requestedID string) string {
	return "v2|" + c.model + "|" + c.ResolveVoice(lang, requestedID)
}

func (c *ElevenLabs) Synthesize(ctx context.Context, req commands.SpeechRequest) (commands.SpeechAudio, error) {
	if c.apiKey == "" {
		return commands.SpeechAudio{}, errors.New("missing ElevenLabs API key")
	}
	lang := req.Lang
	if lang != commands.LangSpanish {
		lang = commands.LangEnglish
	}
	voiceID := c.ResolveVoice(lang, req.VoiceID)

	payload, err := json.Marshal(map[string]any{
		"text":          req.Text,
		"model_id":      c.model,
		"language_code": lang,
		"voice_settings": map[string]any{
			"stability":         0.45,
			"similarity_boost":  0.80,
			"style":             0.0,
			"use_speaker_boost": true,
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
