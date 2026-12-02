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
		Limit(1000).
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

	byUser, err := s.loadReminderSchedules(ctx, userIDs)
	if err != nil {
		return nil, err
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

// ListSM2ReminderCandidates returns active students with due SM-2 vocabulary and reminder notifications enabled.
func (s *MySQLScheduledPushStore) ListSM2ReminderCandidates(
	ctx context.Context,
	nowUTC time.Time,
	minDue int,
	cooldownHours int,
) ([]notificationdispatch.SM2ReminderCandidate, error) {
	if minDue <= 0 {
		minDue = 1
	}
	if cooldownHours <= 0 {
		cooldownHours = 24
	}
	cutoff := nowUTC.UTC().Add(-time.Duration(cooldownHours) * time.Hour)

	type candidateRow struct {
		UserID   string
		Timezone string
		Mode     string
		DueCount int
	}
	var rows []candidateRow
	err := s.db.WithContext(ctx).
		Table("notification_preferences AS np").
		Select("np.user_id, np.timezone, COALESCE(nsm.mode, 'random') AS mode, COUNT(uv.id) AS due_count").
		Joins("JOIN users u ON u.id = np.user_id AND u.is_active = ? AND u.role = ?", true, entities.RoleStudent).
		Joins("JOIN user_vocabularies uv ON uv.user_id = np.user_id AND (uv.next_review_date IS NULL OR uv.next_review_date <= ?)", nowUTC.UTC()).
		Joins("LEFT JOIN notification_schedule_modes nsm ON nsm.user_id = np.user_id").
		Where(
			"np.enabled = ? AND np.reminder_enabled = ? AND NOT EXISTS (SELECT 1 FROM notifications n WHERE n.user_id = np.user_id AND n.notification_type = ? AND n.sent_at >= ?)",
			true, true, entities.NotificationTypeReminder, cutoff,
		).
		Group("np.user_id, np.timezone, nsm.mode").
		Having("COUNT(uv.id) >= ?", minDue).
		Limit(1000).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}

	userIDs := make([]string, len(rows))
	for i, r := range rows {
		userIDs[i] = r.UserID
	}
	byUser, err := s.loadReminderSchedules(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	out := make([]notificationdispatch.SM2ReminderCandidate, len(rows))
	for i, r := range rows {
		out[i] = notificationdispatch.SM2ReminderCandidate{
			UserID:    r.UserID,
			Timezone:  r.Timezone,
			Mode:      r.Mode,
			Schedules: byUser[r.UserID],
			DueCount:  r.DueCount,
		}
	}
	return out, nil
}

func (s *MySQLScheduledPushStore) loadReminderSchedules(
	ctx context.Context,
	userIDs []string,
) (map[string][]notificationdispatch.ScheduledSlot, error) {
	var schedules []entities.NotificationSchedule
	if err := s.db.WithContext(ctx).
		Where("user_id IN ? AND notification_type = ? AND is_enabled = ?", userIDs, entities.NotificationTypeReminder, true).
		Find(&schedules).Error; err != nil {
		return nil, err
	}

	byUser := make(map[string][]notificationdispatch.ScheduledSlot, len(userIDs))
	for _, sc := range schedules {
		byUser[sc.UserID] = append(byUser[sc.UserID], notificationdispatch.ScheduledSlot{
			LocalTime:  sc.LocalTime,
			DaysOfWeek: sc.DaysOfWeek,
		})
	}
	return byUser, nil
}
