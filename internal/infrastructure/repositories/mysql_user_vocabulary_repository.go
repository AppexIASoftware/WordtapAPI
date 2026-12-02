package repositories

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

type MySQLUserVocabularyRepository struct {
	db          *gorm.DB
	settingRepo domainRepo.PlatformSettingRepository
}

func NewMySQLUserVocabularyRepository(db *gorm.DB) *MySQLUserVocabularyRepository {
	return &MySQLUserVocabularyRepository{db: db}
}

// WithSettingRepo attaches a PlatformSettingRepository so SM-2 reads global policy configuration.
func (r *MySQLUserVocabularyRepository) WithSettingRepo(repo domainRepo.PlatformSettingRepository) *MySQLUserVocabularyRepository {
	r.settingRepo = repo
	return r
}

func (r *MySQLUserVocabularyRepository) ListDueReviews(
	ctx context.Context,
	userID string,
	asOf time.Time,
	limit int,
) ([]entities.UserVocabulary, error) {
	var items []entities.UserVocabulary
	err := r.db.WithContext(ctx).
		Preload("VocabularyItem").
		Preload("ContentBankItem").
		Where("user_id = ? AND (next_review_date IS NULL OR next_review_date <= ?)", userID, asOf.UTC()).
		Order("is_difficult DESC, next_review_date ASC").
		Limit(limit).
		Find(&items).Error
	return items, err
}

// ListDueReviewsByIDs retrieves reinforced/requested SM-2 items for a user by item ID.
func (r *MySQLUserVocabularyRepository) ListDueReviewsByIDs(
	ctx context.Context,
	userID string,
	itemIDs []string,
	limit int,
) ([]entities.UserVocabulary, error) {
	if len(itemIDs) == 0 {
		return []entities.UserVocabulary{}, nil
	}
	var items []entities.UserVocabulary
	err := r.db.WithContext(ctx).
		Preload("VocabularyItem").
		Preload("ContentBankItem").
		Where("user_id = ? AND (content_bank_item_id IN ? OR vocabulary_item_id IN ?)", userID, itemIDs, itemIDs).
		Order("is_difficult DESC, next_review_date ASC").
		Limit(limit).
		Find(&items).Error
	return items, err
}

func (r *MySQLUserVocabularyRepository) ApplySM2Review(
	ctx context.Context,
	userID, itemID, itemKind string,
	quality int,
) (*entities.UserVocabulary, error) {
	policy := entities.DefaultSM2Policy()
	if r.settingRepo != nil {
		if setting, err := r.settingRepo.Get(ctx, entities.SettingKeySM2Policy); err == nil && setting != nil {
			policy = entities.ParseSM2PolicyJSON(setting.Value)
		}
	}

	var result entities.UserVocabulary
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		col := "content_bank_item_id"
		if itemKind == domainRepo.VocabularyItemKindCatalog {
			col = "vocabulary_item_id"
			var exists int64
			if err := tx.Model(&entities.VocabularyItem{}).Where("id = ?", itemID).Limit(1).Count(&exists).Error; err != nil {
				return err
			}
			if exists == 0 {
				return errors.New("vocabulario no encontrado para seguimiento SM-2")
			}
		} else {
			var exists int64
			if err := tx.Model(&entities.ContentBankItem{}).Where("id = ?", itemID).Limit(1).Count(&exists).Error; err != nil {
				return err
			}
			if exists == 0 {
				return errors.New("ítem de contenido no encontrado para seguimiento SM-2")
			}
		}

		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND "+col+" = ?", userID, itemID).
			First(&result).Error

		if errors.Is(err, gorm.ErrRecordNotFound) {
			result = entities.UserVocabulary{
				UserID:     userID,
				EaseFactor: policy.InitialEaseFactor,
			}
			if itemKind == domainRepo.VocabularyItemKindCatalog {
				result.VocabularyItemID = &itemID
			} else {
				result.ContentBankItemID = &itemID
			}
			result.ApplySM2WithPolicy(quality, policy)
			return tx.Create(&result).Error
		}
		if err != nil {
			return err
		}

		result.ApplySM2WithPolicy(quality, policy)
		return tx.Save(&result).Error
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}
