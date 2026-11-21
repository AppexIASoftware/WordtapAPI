package repositories

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

type MySQLScheduledPushStore struct {
	db *gorm.DB
}

func NewMySQLScheduledPushStore(db *gorm.DB) *MySQLScheduledPushStore {
	return &MySQLScheduledPushStore{db: db}
}

func (s *MySQLScheduledPushStore) ListDueCandidateUsers(ctx context.Context, hourStartUTC time.Time) ([]notificationdispatch.ScheduledUser, error) {
	type prefRow struct {
		UserID   string
		Timezone string
		Mode     string
	}
	var prefs []prefRow
	err := s.db.WithContext(ctx).
		Table("notification_preferences AS np").
		Select("np.user_id, np.timezone, COALESCE(nsm.mode, 'random') AS mode").
		Joins("JOIN users u ON u.id = np.user_id AND u.is_active = ?", true).
		Joins("LEFT JOIN notification_schedule_modes nsm ON nsm.user_id = np.user_id").
		Where(
			"np.enabled = ? AND np.daily_word_enabled = ? AND NOT EXISTS (SELECT 1 FROM notifications n WHERE n.user_id = np.user_id AND n.notification_type = ? AND n.sent_at >= ?)",
			true, true, entities.NotificationTypeDailyWord, hourStartUTC.UTC(),
		).
		Scan(&prefs).Error
	if err != nil {
		return nil, err
	}
	if len(prefs) == 0 {
		return nil, nil
	}

	userIDs := make([]string, len(prefs))
	for i, p := range prefs {
		userIDs[i] = p.UserID
	}

	var schedules []entities.NotificationSchedule
	if err := s.db.WithContext(ctx).
		Where("user_id IN ? AND notification_type = ? AND is_enabled = ?", userIDs, entities.NotificationTypeReminder, true).
		Find(&schedules).Error; err != nil {
		return nil, err
	}

	byUser := make(map[string][]notificationdispatch.ScheduledSlot, len(prefs))
	for _, sc := range schedules {
		byUser[sc.UserID] = append(byUser[sc.UserID], notificationdispatch.ScheduledSlot{
			LocalTime:  sc.LocalTime,
			DaysOfWeek: sc.DaysOfWeek,
		})
	}

	result := make([]notificationdispatch.ScheduledUser, len(prefs))
	for i, p := range prefs {
		result[i] = notificationdispatch.ScheduledUser{
			UserID:    p.UserID,
			Timezone:  p.Timezone,
			Mode:      p.Mode,
			Schedules: byUser[p.UserID],
		}
	}
	return result, nil
}
