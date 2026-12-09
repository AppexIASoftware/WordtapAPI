package repositories

import (
	"context"
	"errors"
	"time"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SaveTutorImprovement stores a tutor correction phrase as a draft ContentBankItem and schedules it in SM-2.
func (r *MySQLUserVocabularyRepository) SaveTutorImprovement(
	ctx context.Context,
	cmd commands.SaveImprovementCommand,
	cefrLevel string,
) (*commands.ImprovementResult, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("vocabulary repository unavailable")
	}

	promptText := "Mejora del Tutor IA"
	if cmd.Topic != "" {
		promptText = "Tutor (" + cmd.Topic + ")"
	}
	if cefrLevel == "" {
		cefrLevel = "A1"
	}
	nowUTC := time.Now().UTC()
	out := &commands.ImprovementResult{}

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item entities.ContentBankItem
		findItemErr := tx.Where(
			"created_by = ? AND bank_type = ? AND status = ? AND target_text = ?",
			cmd.UserID,
			"phrase",
			entities.ContentStatusDraft,
			cmd.TargetText,
		).First(&item).Error

		if errors.Is(findItemErr, gorm.ErrRecordNotFound) {
			explanation := cmd.Correction
			userID := cmd.UserID
			item = entities.ContentBankItem{
				BankType:    "phrase",
				SourceLang:  "es",
				TargetLang:  "en",
				PromptText:  promptText,
				TargetText:  cmd.TargetText,
				CEFRLevel:   cefrLevel,
				Difficulty:  1,
				Explanation: &explanation,
				Metadata:    `{"source":"tutor"}`,
				Status:      entities.ContentStatusDraft,
				CreatedBy:   &userID,
			}
			if err := tx.Create(&item).Error; err != nil {
				return err
			}
		} else if findItemErr != nil {
			return findItemErr
		} else {
			out.AlreadySaved = true
		}

		var uv entities.UserVocabulary
		findUVErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND content_bank_item_id = ?", cmd.UserID, item.ID).
			First(&uv).Error
		if errors.Is(findUVErr, gorm.ErrRecordNotFound) {
			itemID := item.ID
			uv = entities.UserVocabulary{
				UserID:            cmd.UserID,
				ContentBankItemID: &itemID,
				IsDifficult:       true,
				EaseFactor:        2.50,
				IntervalDays:      1,
				TimesSeen:         1,
				NextReviewDate:    &nowUTC,
				LastReviewedAt:    &nowUTC,
			}
			if err := tx.Create(&uv).Error; err != nil {
				return err
			}
		} else if findUVErr != nil {
			return findUVErr
		} else {
			out.AlreadySaved = true
			uv.IsDifficult = true
			uv.NextReviewDate = &nowUTC
			if uv.TimesSeen < 1 {
				uv.TimesSeen = 1
			}
			if err := tx.Save(&uv).Error; err != nil {
				return err
			}
		}

		out.VocabularyID = uv.ID
		out.ItemID = item.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
