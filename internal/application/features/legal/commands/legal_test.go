package commands

import (
	"context"
	"errors"
	"strconv"
	"testing"

	legal "github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

type memLegalStore struct {
	docs        []entities.LegalDocument
	acceptances map[string]entities.LegalAcceptance
}

func newMemLegalStore() *memLegalStore {
	return &memLegalStore{acceptances: make(map[string]entities.LegalAcceptance)}
}

func (m *memLegalStore) Publish(_ context.Context, doc entities.LegalDocument) (entities.LegalDocument, error) {
	maxVersion := 0
	for i := range m.docs {
		if m.docs[i].Slug == doc.Slug {
			if m.docs[i].Version > maxVersion {
				maxVersion = m.docs[i].Version
			}
			m.docs[i].IsCurrent = false
		}
	}
	doc.Version = maxVersion + 1
	doc.IsCurrent = true
	m.docs = append(m.docs, doc)
	return doc, nil
}

func (m *memLegalStore) CurrentDocuments(_ context.Context, includeBody bool) ([]legal.CurrentDocument, error) {
	out := []legal.CurrentDocument{}
	for _, doc := range m.docs {
		if !doc.IsCurrent {
			continue
		}
		current := legal.CurrentDocument{Slug: doc.Slug, Version: doc.Version, Title: doc.Title, PublishedAt: doc.PublishedAt}
		if includeBody {
			current.BodyMarkdown = doc.BodyMarkdown
		}
		out = append(out, current)
	}
	return out, nil
}

func (m *memLegalStore) RecordAcceptance(_ context.Context, acc entities.LegalAcceptance) error {
	isCurrent := false
	for _, doc := range m.docs {
		if doc.Slug == acc.Slug && doc.Version == acc.Version && doc.IsCurrent {
			isCurrent = true
		}
	}
	if !isCurrent {
		return legal.ErrLegalVersionNotCurrent
	}
	key := acc.UserID + "|" + acc.Slug + "|" + strconv.Itoa(acc.Version)
	if _, exists := m.acceptances[key]; !exists {
		m.acceptances[key] = acc
	}
	return nil
}

func (m *memLegalStore) ListAcceptances(_ context.Context, userID string) ([]entities.LegalAcceptance, error) {
	out := []entities.LegalAcceptance{}
	for _, acc := range m.acceptances {
		if acc.UserID == userID {
			out = append(out, acc)
		}
	}
	return out, nil
}

func TestLegalPublishAcceptAndVersioning(t *testing.T) {
	store := newMemLegalStore()
	publish := NewPublishLegalDocumentHandler(store)
	accept := NewAcceptLegalHandler(store)

	ctx := context.Background()
	v1, err := publish.Handle(ctx, PublishLegalDocumentCommand{Slug: "privacidad", Title: "Política de privacidad", BodyMarkdown: "# Privacidad v1"})
	if err != nil || v1.Version != 1 || !v1.IsCurrent {
		t.Fatalf("publish v1: doc=%+v err=%v", v1, err)
	}
	v2, err := publish.Handle(ctx, PublishLegalDocumentCommand{Slug: "privacidad", Title: "Política de privacidad", BodyMarkdown: "# Privacidad v2"})
	if err != nil || v2.Version != 2 || !v2.IsCurrent {
		t.Fatalf("publish v2: doc=%+v err=%v", v2, err)
	}

	if err := accept.Handle(ctx, AcceptLegalCommand{UserID: "u1", Slug: "privacidad", Version: 2, Source: legal.AcceptanceSourceSignup}); err != nil {
		t.Fatalf("accept current failed: %v", err)
	}
	// Idempotent: accepting the same version twice succeeds and stores one row.
	if err := accept.Handle(ctx, AcceptLegalCommand{UserID: "u1", Slug: "privacidad", Version: 2, Source: legal.AcceptanceSourceSignup}); err != nil {
		t.Fatalf("re-accept failed: %v", err)
	}
	if got := len(store.acceptances); got != 1 {
		t.Fatalf("expected 1 acceptance row, got %d", got)
	}

	if err := accept.Handle(ctx, AcceptLegalCommand{UserID: "u1", Slug: "privacidad", Version: 1, Source: legal.AcceptanceSourceForced}); !errors.Is(err, legal.ErrLegalVersionNotCurrent) {
		t.Fatalf("expected ErrLegalVersionNotCurrent for superseded version, got %v", err)
	}
	if err := accept.Handle(ctx, AcceptLegalCommand{UserID: "u1", Slug: "inexistente", Version: 1, Source: legal.AcceptanceSourceSignup}); !errors.Is(err, legal.ErrInvalidLegalDocument) {
		t.Fatalf("expected ErrInvalidLegalDocument for unknown slug, got %v", err)
	}
	if _, err := publish.Handle(ctx, PublishLegalDocumentCommand{Slug: "terminos", Title: "Términos", BodyMarkdown: " "}); !errors.Is(err, legal.ErrInvalidLegalDocument) {
		t.Fatalf("expected ErrInvalidLegalDocument for empty body, got %v", err)
	}
}
