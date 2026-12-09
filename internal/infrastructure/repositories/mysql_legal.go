package repositories

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	legal "github.com/AppexIASoftware/WordtapAPI/internal/application/features/legal"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// MySQLLegalStore persists versioned legal documents and user acceptances.
type MySQLLegalStore struct {
	db *gorm.DB
}

func NewMySQLLegalStore(db *gorm.DB) *MySQLLegalStore {
	return &MySQLLegalStore{db: db}
}

// Publish assigns the next version for the slug and marks it as the only current one.
func (s *MySQLLegalStore) Publish(ctx context.Context, doc entities.LegalDocument) (entities.LegalDocument, error) {
	if s == nil || s.db == nil {
		return entities.LegalDocument{}, legal.ErrLegalUnavailable
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var agg struct{ MaxVersion int }
		if err := tx.Model(&entities.LegalDocument{}).
			Where("slug = ?", doc.Slug).
			Select("COALESCE(MAX(version), 0) AS max_version").
			Scan(&agg).Error; err != nil {
			return err
		}
		if err := tx.Model(&entities.LegalDocument{}).
			Where("slug = ? AND is_current = ?", doc.Slug, true).
			Update("is_current", false).Error; err != nil {
			return err
		}
		doc.Version = agg.MaxVersion + 1
		doc.IsCurrent = true
		return tx.Create(&doc).Error
	})
	if err != nil {
		return entities.LegalDocument{}, err
	}
	return doc, nil
}

// CurrentDocuments returns the vigente version of every slug, optionally with body markdown.
func (s *MySQLLegalStore) CurrentDocuments(ctx context.Context, includeBody bool) ([]legal.CurrentDocument, error) {
	if s == nil || s.db == nil {
		return nil, legal.ErrLegalUnavailable
	}
	var docs []entities.LegalDocument
	query := s.db.WithContext(ctx).Where("is_current = ?", true).Order("slug ASC")
	if !includeBody {
		query = query.Omit("body_markdown")
	}
	if err := query.Find(&docs).Error; err != nil {
		return nil, err
	}
	out := make([]legal.CurrentDocument, 0, len(docs))
	for _, doc := range docs {
		out = append(out, legal.CurrentDocument{
			Slug:         doc.Slug,
			Version:      doc.Version,
			Title:        doc.Title,
			PublishedAt:  doc.PublishedAt,
			BodyMarkdown: doc.BodyMarkdown,
		})
	}
	return out, nil
}

// RecordAcceptance stores an acceptance only when that exact version is currently vigente.
// Re-accepting the same version is idempotent.
func (s *MySQLLegalStore) RecordAcceptance(ctx context.Context, acc entities.LegalAcceptance) error {
	if s == nil || s.db == nil {
		return legal.ErrLegalUnavailable
	}
	var current entities.LegalDocument
	err := s.db.WithContext(ctx).
		Select("id").
		Where("slug = ? AND version = ? AND is_current = ?", acc.Slug, acc.Version, true).
		Take(&current).Error
	if err == gorm.ErrRecordNotFound {
		return legal.ErrLegalVersionNotCurrent
	}
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).
		Clauses(clause.OnConflict{DoNothing: true}).
		Create(&acc).Error
}

// ListAcceptances returns every acceptance row recorded for the user.
func (s *MySQLLegalStore) ListAcceptances(ctx context.Context, userID string) ([]entities.LegalAcceptance, error) {
	if s == nil || s.db == nil {
		return nil, legal.ErrLegalUnavailable
	}
	var rows []entities.LegalAcceptance
	err := s.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("slug ASC, version DESC").
		Find(&rows).Error
	return rows, err
}
