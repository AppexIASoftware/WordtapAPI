package commands

import (
	"context"
	"strings"
	"time"

	legal "github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// AcceptLegalCommand records that the authenticated user accepted a current legal version.
type AcceptLegalCommand struct {
	UserID  string `json:"-"`
	Slug    string `json:"slug"`
	Version int    `json:"version"`
	Source  string `json:"source"`
}

// AcceptLegalHandler validates input and delegates the current-version check to the store.
type AcceptLegalHandler struct {
	store legal.Store
}

func NewAcceptLegalHandler(store legal.Store) *AcceptLegalHandler {
	return &AcceptLegalHandler{store: store}
}

func (h *AcceptLegalHandler) Handle(ctx context.Context, cmd AcceptLegalCommand) error {
	userID := strings.TrimSpace(cmd.UserID)
	slug := strings.ToLower(strings.TrimSpace(cmd.Slug))
	source := strings.ToLower(strings.TrimSpace(cmd.Source))
	if h == nil || h.store == nil || ctx.Err() != nil {
		return legal.ErrLegalUnavailable
	}
	if userID == "" || !entities.IsValidLegalSlug(slug) || cmd.Version <= 0 || !legal.IsValidAcceptanceSource(source) {
		return legal.ErrInvalidLegalDocument
	}
	return h.store.RecordAcceptance(ctx, entities.LegalAcceptance{
		UserID:     userID,
		Slug:       slug,
		Version:    cmd.Version,
		Source:     source,
		AcceptedAt: time.Now().UTC(),
	})
}
