package queries

import (
	"context"
	"strings"

	legal "github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// ListMyAcceptancesQuery returns the highest accepted version per slug for a user.
type ListMyAcceptancesQuery struct {
	UserID string
}

type ListMyAcceptancesHandler struct {
	store legal.Store
}

func NewListMyAcceptancesHandler(store legal.Store) *ListMyAcceptancesHandler {
	return &ListMyAcceptancesHandler{store: store}
}

func (h *ListMyAcceptancesHandler) Handle(ctx context.Context, query ListMyAcceptancesQuery) ([]entities.LegalAcceptance, error) {
	userID := strings.TrimSpace(query.UserID)
	if h == nil || h.store == nil || ctx.Err() != nil {
		return nil, legal.ErrLegalUnavailable
	}
	if userID == "" {
		return nil, legal.ErrInvalidLegalDocument
	}
	rows, err := h.store.ListAcceptances(ctx, userID)
	if err != nil {
		return nil, err
	}
	latest := make(map[string]entities.LegalAcceptance, len(rows))
	for _, row := range rows {
		if current, ok := latest[row.Slug]; !ok || row.Version > current.Version {
			latest[row.Slug] = row
		}
	}
	out := make([]entities.LegalAcceptance, 0, len(latest))
	for _, row := range latest {
		out = append(out, row)
	}
	return out, nil
}
