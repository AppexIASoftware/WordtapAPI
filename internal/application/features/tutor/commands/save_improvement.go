package commands

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

const (
	MaxImprovementTargetRunes = 300
	MaxImprovementNoteRunes   = 500
)

type SaveImprovementCommand struct {
	UserID     string `json:"-"`
	TargetText string `json:"target_text"`
	Correction string `json:"correction"`
	Topic      string `json:"topic"`
}

type ImprovementResult struct {
	VocabularyID string `json:"vocabulary_id"`
	ItemID       string `json:"content_bank_item_id"`
	AlreadySaved bool   `json:"already_saved"`
}

type ImprovementStore interface {
	SaveTutorImprovement(ctx context.Context, cmd SaveImprovementCommand, cefrLevel string) (*ImprovementResult, error)
}

type SaveImprovementHandler struct {
	profiles ProfileReader
	store    ImprovementStore
	quota    *QuotaGuard
}

func NewSaveImprovementHandler(profiles ProfileReader, store ImprovementStore) *SaveImprovementHandler {
	return &SaveImprovementHandler{profiles: profiles, store: store}
}

func (h *SaveImprovementHandler) WithQuotaGuard(quota *QuotaGuard) *SaveImprovementHandler {
	h.quota = quota
	return h
}

func (h *SaveImprovementHandler) Handle(ctx context.Context, cmd SaveImprovementCommand) (*ImprovementResult, error) {
	clean := SaveImprovementCommand{
		UserID:     strings.TrimSpace(cmd.UserID),
		TargetText: sanitizeContextText(cmd.TargetText, MaxImprovementTargetRunes+1),
		Correction: sanitizeContextText(cmd.Correction, MaxImprovementNoteRunes+1),
		Topic:      sanitizeContextText(cmd.Topic, MaxTopicRunes+1),
	}
	if clean.UserID == "" || clean.TargetText == "" || clean.Correction == "" ||
		utf8.RuneCountInString(clean.TargetText) > MaxImprovementTargetRunes ||
		utf8.RuneCountInString(clean.Correction) > MaxImprovementNoteRunes ||
		utf8.RuneCountInString(clean.Topic) > MaxTopicRunes {
		return nil, ErrInvalidTurn
	}
	if h == nil || h.profiles == nil || h.store == nil || ctx.Err() != nil {
		return nil, ErrUnavailable
	}

	profile, err := h.profiles.FindByID(ctx, clean.UserID)
	if err != nil || profile == nil {
		return nil, ErrUnavailable
	}
	if h.quota != nil {
		if err := h.quota.AuthorizeAndReserveImprovement(ctx, clean.UserID); err != nil {
			return nil, err
		}
	}
	cefr := "A1"
	if rank, ok := entities.LevelRank(profile.LearningLevel); ok {
		if label := entities.LevelLabel(rank); label != "" {
			cefr = label
		}
	}

	res, err := h.store.SaveTutorImprovement(ctx, clean, cefr)
	if err != nil || res == nil {
		return nil, ErrUnavailable
	}
	return res, nil
}
