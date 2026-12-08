package commands

import (
	"context"
	"strings"
	"unicode/utf8"
)

type VoiceOption struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Locale string `json:"locale"`
}

type VoiceCatalog interface {
	Voices() []VoiceOption
	IsAllowedVoice(id string) bool
}

type SpeechRequest struct {
	Text    string `json:"text"`
	Lang    string `json:"lang"`
	VoiceID string `json:"voice_id,omitempty"`
}

type SpeechAudio struct {
	Data        []byte
	ContentType string
	Cached      bool
}

type SpeechSynthesizer interface {
	Synthesize(ctx context.Context, req SpeechRequest) (SpeechAudio, error)
}

type SpeechCache interface {
	Get(req SpeechRequest) ([]byte, string, bool)
	Do(ctx context.Context, req SpeechRequest, load func(context.Context, SpeechRequest) ([]byte, string, error)) ([]byte, string, bool, error)
}

type SynthesizeSpeechCommand struct {
	UserID  string `json:"-"`
	Text    string `json:"text"`
	Lang    string `json:"lang"`
	VoiceID string `json:"voice_id"`
}

// SynthesizeSpeechHandler generates and caches tutor speech audio with daily miss budgeting.
type SynthesizeSpeechHandler struct {
	synth  SpeechSynthesizer
	cache  SpeechCache
	budget *DailyBudget
	quota  *QuotaGuard
}

func NewSynthesizeSpeechHandler(synth SpeechSynthesizer, cache SpeechCache, budget *DailyBudget) *SynthesizeSpeechHandler {
	return &SynthesizeSpeechHandler{synth: synth, cache: cache, budget: budget}
}

func (h *SynthesizeSpeechHandler) WithQuotaGuard(quota *QuotaGuard) *SynthesizeSpeechHandler {
	h.quota = quota
	return h
}

func (h *SynthesizeSpeechHandler) Voices() []VoiceOption {
	if h == nil || h.synth == nil {
		return nil
	}
	if catalog, ok := h.synth.(VoiceCatalog); ok {
		return catalog.Voices()
	}
	return nil
}

func (h *SynthesizeSpeechHandler) Handle(ctx context.Context, cmd SynthesizeSpeechCommand) (SpeechAudio, error) {
	req, err := validateSpeechCommand(cmd)
	if err != nil {
		return SpeechAudio{}, err
	}
	if h.synth == nil || ctx.Err() != nil {
		return SpeechAudio{}, ErrUnavailable
	}
	if req.VoiceID != "" {
		catalog, ok := h.synth.(VoiceCatalog)
		if !ok || !catalog.IsAllowedVoice(req.VoiceID) {
			return SpeechAudio{}, ErrInvalidTurn
		}
	}

	var resolved ResolvedTutorAccess
	hasQuota := h.quota != nil
	if hasQuota {
		var authErr error
		resolved, authErr = h.quota.AuthorizeSpeechRequest(ctx, cmd.UserID, req.VoiceID)
		if authErr != nil {
			return SpeechAudio{}, authErr
		}
	}

	if h.cache != nil {
		if data, ct, ok := h.cache.Get(req); ok {
			return SpeechAudio{Data: data, ContentType: ct, Cached: true}, nil
		}
		data, ct, cached, err := h.cache.Do(ctx, req, func(callCtx context.Context, r SpeechRequest) ([]byte, string, error) {
			return h.loadSpeech(callCtx, cmd.UserID, r, resolved, hasQuota)
		})
		if err != nil {
			return SpeechAudio{}, err
		}
		return SpeechAudio{Data: data, ContentType: ct, Cached: cached}, nil
	}

	data, ct, err := h.loadSpeech(ctx, cmd.UserID, req, resolved, hasQuota)
	if err != nil {
		return SpeechAudio{}, err
	}
	return SpeechAudio{Data: data, ContentType: ct, Cached: false}, nil
}

func (h *SynthesizeSpeechHandler) loadSpeech(ctx context.Context, userID string, req SpeechRequest, resolved ResolvedTutorAccess, hasQuota bool) ([]byte, string, error) {
	if hasQuota {
		if err := h.quota.ReserveSpeechMiss(ctx, resolved, userID); err != nil {
			return nil, "", err
		}
	} else if h.budget != nil && !h.budget.allow(userID) {
		return nil, "", ErrBudget
	}
	out, err := h.synth.Synthesize(ctx, req)
	if err != nil || len(out.Data) == 0 {
		return nil, "", ErrUnavailable
	}
	ct := out.ContentType
	if ct == "" {
		ct = "audio/mpeg"
	}
	return out.Data, ct, nil
}

func validateSpeechCommand(cmd SynthesizeSpeechCommand) (SpeechRequest, error) {
	text := strings.Join(strings.Fields(cmd.Text), " ")
	if cmd.UserID == "" || text == "" || utf8.RuneCountInString(text) > MaxMessageRunes {
		return SpeechRequest{}, ErrInvalidTurn
	}
	lang := strings.ToLower(strings.TrimSpace(cmd.Lang))
	if lang == "" {
		lang = LangEnglish
	}
	if lang != LangEnglish && lang != LangSpanish {
		return SpeechRequest{}, ErrInvalidTurn
	}
	voiceID := strings.TrimSpace(cmd.VoiceID)
	if utf8.RuneCountInString(voiceID) > 64 {
		return SpeechRequest{}, ErrInvalidTurn
	}
	return SpeechRequest{Text: text, Lang: lang, VoiceID: voiceID}, nil
}
