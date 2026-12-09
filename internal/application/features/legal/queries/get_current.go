package queries

import (
	"context"

	legal "github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal"
)

// GetCurrentLegalQuery lists the vigente version of every legal document.
type GetCurrentLegalQuery struct {
	IncludeBody bool
}

type GetCurrentLegalHandler struct {
	store legal.Store
}

func NewGetCurrentLegalHandler(store legal.Store) *GetCurrentLegalHandler {
	return &GetCurrentLegalHandler{store: store}
}

func (h *GetCurrentLegalHandler) Handle(ctx context.Context, query GetCurrentLegalQuery) ([]legal.CurrentDocument, error) {
	if h == nil || h.store == nil || ctx.Err() != nil {
		return nil, legal.ErrLegalUnavailable
	}
	return h.store.CurrentDocuments(ctx, query.IncludeBody)
}
