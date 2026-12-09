package commands

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	legal "github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

const (
	MaxLegalTitleRunes = 160
	MaxLegalBodyRunes  = 200000
)

// PublishLegalDocumentCommand publishes a new current version of a legal document (admin only at route level).
type PublishLegalDocumentCommand struct {
	Slug         string `json:"slug"`
	Title        string `json:"title"`
	BodyMarkdown string `json:"body_markdown"`
}

// PublishLegalDocumentHandler assigns the next version and replaces the current one.
type PublishLegalDocumentHandler struct {
	store legal.Store
}

func NewPublishLegalDocumentHandler(store legal.Store) *PublishLegalDocumentHandler {
	return &PublishLegalDocumentHandler{store: store}
}

func (h *PublishLegalDocumentHandler) Handle(ctx context.Context, cmd PublishLegalDocumentCommand) (entities.LegalDocument, error) {
	slug := strings.ToLower(strings.TrimSpace(cmd.Slug))
	title := strings.TrimSpace(cmd.Title)
	body := strings.TrimSpace(cmd.BodyMarkdown)
	if h == nil || h.store == nil || ctx.Err() != nil {
		return entities.LegalDocument{}, legal.ErrLegalUnavailable
	}
	if !entities.IsValidLegalSlug(slug) ||
		title == "" || utf8.RuneCountInString(title) > MaxLegalTitleRunes ||
		body == "" || utf8.RuneCountInString(body) > MaxLegalBodyRunes {
		return entities.LegalDocument{}, legal.ErrInvalidLegalDocument
	}
	return h.store.Publish(ctx, entities.LegalDocument{
		Slug:         slug,
		Title:        title,
		BodyMarkdown: body,
		IsCurrent:    true,
		PublishedAt:  time.Now().UTC(),
	})
}
