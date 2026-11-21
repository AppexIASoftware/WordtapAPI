package commands

import (
	"context"
	"errors"
	"strings"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

type RecordSM2ReviewCommand struct {
	UserID   string
	ItemID   string
	ItemKind string
	Quality  int
}

type RecordSM2ReviewHandler struct {
	repo domainRepo.UserVocabularyRepository
}

func NewRecordSM2ReviewHandler(repo domainRepo.UserVocabularyRepository) *RecordSM2ReviewHandler {
	return &RecordSM2ReviewHandler{repo: repo}
}

func (h *RecordSM2ReviewHandler) Handle(ctx context.Context, cmd RecordSM2ReviewCommand) (*entities.UserVocabulary, error) {
	userID := strings.TrimSpace(cmd.UserID)
	itemID := strings.TrimSpace(cmd.ItemID)
	if userID == "" || itemID == "" {
		return nil, errors.New("user_id e item_id son obligatorios")
	}
	if cmd.Quality < 0 || cmd.Quality > 5 {
		return nil, errors.New("quality debe estar entre 0 y 5")
	}

	kind := strings.TrimSpace(cmd.ItemKind)
	if kind == "" {
		kind = domainRepo.VocabularyItemKindContentBank
	}
	if kind != domainRepo.VocabularyItemKindContentBank && kind != domainRepo.VocabularyItemKindCatalog {
		return nil, errors.New("item_kind inválido")
	}

	return h.repo.ApplySM2Review(ctx, userID, itemID, kind, cmd.Quality)
}
