package commands

import (
	"context"
	"strings"
	"unicode/utf8"
)

type SpeechRequest struct {
	Text string `json:"text"`
	Lang string `json:"lang"`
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
	UserID string `json:"-"`
	Text   string `json:"text"`
	Lang   string `json:"lang"`
}

// SynthesizeSpeechHandler generates and caches tutor speech audio with daily miss budgeting.
type SynthesizeSpeechHandler struct {
	synth  SpeechSynthesizer
	cache  SpeechCache
	budget *DailyBudget
}

func NewSynthesizeSpeechHandler(synth SpeechSynthesizer, cache SpeechCache, budget *DailyBudget) *SynthesizeSpeechHandler {
	return &SynthesizeSpeechHandler{synth: synth, cache: cache, budget: budget}
}

func (h *SynthesizeSpeechHandler) Handle(ctx context.Context, cmd SynthesizeSpeechCommand) (SpeechAudio, error) {
	req, err := validateSpeechCommand(cmd)
	if err != nil {
		return SpeechAudio{}, err
	}
	if h.synth == nil || ctx.Err() != nil {
		return SpeechAudio{}, ErrUnavailable
	}

	if h.cache != nil {
		if data, ct, ok := h.cache.Get(req); ok {
			return SpeechAudio{Data: data, ContentType: ct, Cached: true}, nil
		}
		data, ct, cached, err := h.cache.Do(ctx, req, func(callCtx context.Context, r SpeechRequest) ([]byte, string, error) {
			return h.loadSpeech(callCtx, cmd.UserID, r)
		})
		if err != nil {
			return SpeechAudio{}, err
		}
		return SpeechAudio{Data: data, ContentType: ct, Cached: cached}, nil
	}

	data, ct, err := h.loadSpeech(ctx, cmd.UserID, req)
	if err != nil {
		return SpeechAudio{}, err
	}
	return SpeechAudio{Data: data, ContentType: ct, Cached: false}, nil
}

func (h *SynthesizeSpeechHandler) loadSpeech(ctx context.Context, userID string, req SpeechRequest) ([]byte, string, error) {
	if h.budget != nil && !h.budget.allow(userID) {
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
	return SpeechRequest{Text: text, Lang: lang}, nil
}
