package repositories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"gorm.io/gorm"

	usercommands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/user/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// DeleteMyAccountData anonymizes the user row and deletes personal data rows in one transaction.
// Financial transaction records are kept without personal identifiers beyond the pseudonymous account row.
func (r *MySQLUserRepository) DeleteMyAccountData(ctx context.Context, userID string) error {
	if r == nil || r.db == nil {
		return usercommands.ErrAccountDeleteUnavailable
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing entities.User
		if err := tx.Select("id").Take(&existing, "id = ?", userID).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return usercommands.ErrAccountNotFound
			}
			return err
		}

		// Preserve only keyed identity hashes so a recreated account cannot claim another free trial.
		if err := recordTrialGuardTx(tx, userID); err != nil {
			return err
		}


		deleteModels := []any{
			&entities.UserAuthAccount{},
			&entities.UserSession{},
			&entities.UserDevice{},
			&entities.LegalAcceptance{},
			&entities.TutorDailyUsage{},
			&entities.UserVocabulary{},
			&entities.UserLearningStats{},
			&entities.NotificationPreference{},
			&entities.Notification{},
		}
		for _, model := range deleteModels {
			if err := tx.Where("user_id = ?", userID).Delete(model).Error; err != nil {
				return err
			}
		}
		for _, table := range []string{"user_lesson_progresses", "notification_schedules", "notification_schedule_modes"} {
			if err := tx.Table(table).Where("user_id = ?", userID).Delete(nil).Error; err != nil {
				return err
			}
		}
		if err := tx.Table("classroom_enrollments").Where("student_id = ?", userID).Delete(nil).Error; err != nil {
			return err
		}
		// Draft phrases saved from Tutor corrections belong to this user; published/official content stays.
		if err := tx.Where("created_by = ? AND status = ? AND bank_type = ?", userID, entities.ContentStatusDraft, "phrase").
			Delete(&entities.ContentBankItem{}).Error; err != nil {
			return err
		}

		sum := sha256.Sum256([]byte(userID))
		anonymousEmail := "deleted-" + hex.EncodeToString(sum[:])[:16] + "@deleted.wordtap"
		return tx.Model(&entities.User{}).
			Where("id = ?", userID).
			Updates(map[string]any{
				"name":               "Usuario eliminado",
				"email":              anonymousEmail,
				"password_hash":      nil,
				"avatar_url":         nil,
				"bio":                nil,
				"specialty":          nil,
				"learning_level":     "beginner",
				"preferred_language": "es",
				"timezone":           "UTC",
				"is_active":          false,
			}).Error
	})
}
