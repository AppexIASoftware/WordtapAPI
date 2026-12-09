package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

const monetizationPlansSettingKey = "monetization_plans_config"

const (
	defaultMaxLives  = 5
	maxLivesUpperCap = 50
)

// resolveMaxLives reads the Studio-configured free lives cap (monetization setting), clamping defensively.
func (r *MySQLUserRepository) resolveMaxLives(ctx context.Context, fallback int) int {
	if fallback <= 0 {
		fallback = defaultMaxLives
	}
	if r == nil || r.settings == nil {
		return fallback
	}
	setting, err := r.settings.Get(ctx, monetizationPlansSettingKey)
	if err != nil || setting == nil || strings.TrimSpace(setting.Value) == "" {
		return fallback
	}
	var payload struct {
		FreeLives int `json:"freeLives"`
	}
	if err := json.Unmarshal([]byte(setting.Value), &payload); err != nil {
		return fallback
	}
	if payload.FreeLives < 1 || payload.FreeLives > maxLivesUpperCap {
		return fallback
	}
	return payload.FreeLives
}

// ensureDailyResetTx refills lives when the stored reset date is from a previous UTC day.
func (r *MySQLUserRepository) ensureDailyResetTx(ctx context.Context, tx *gorm.DB, stats *entities.UserLearningStats) error {
	now := time.Now().UTC()
	if !stats.NeedsDailyReset(now) {
		return nil
	}
	stats.ApplyDailyReset(r.resolveMaxLives(ctx, stats.MaxLives), now)
	return tx.Model(&entities.UserLearningStats{}).
		Where("user_id = ?", stats.UserID).
		Updates(map[string]any{
			"lives_remaining":   stats.LivesRemaining,
			"max_lives":         stats.MaxLives,
			"last_life_lost_at": nil,
			"lives_reset_date":  stats.LivesResetDate,
			"updated_at":        now,
		}).Error
}

// isLifeDeductionExemptTx reports whether this deduction must not consume a life:
// active subscription (trialing included), or a course/classroom lesson the user is entitled to.
func (r *MySQLUserRepository) isLifeDeductionExemptTx(tx *gorm.DB, params domainRepo.DeductLifeParams, now time.Time) (bool, error) {
	var subCount int64
	if err := tx.Model(&entities.Subscription{}).
		Where("user_id = ? AND status IN ? AND (current_period_end IS NULL OR current_period_end > ?)",
			params.UserID, []string{"active", "trialing"}, now).
		Count(&subCount).Error; err != nil {
		return false, err
	}
	if subCount > 0 {
		return true, nil
	}
	if params.Context != domainRepo.LivesContextCourse && params.Context != domainRepo.LivesContextClassroom {
		return false, nil
	}

	courseID := params.CourseID
	if params.LessonID != "" {
		var lesson entities.Lesson
		if err := tx.Select("course_id").Take(&lesson, "id = ?", params.LessonID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return false, nil
			}
			return false, err
		}
		courseID = lesson.CourseID
	}
	if courseID == "" {
		return false, nil
	}

	if params.Context == domainRepo.LivesContextCourse {
		var entitled int64
		if err := tx.Model(&entities.UserEntitlement{}).
			Where("user_id = ? AND is_active = ? AND starts_at <= ? AND (ends_at IS NULL OR ends_at > ?) AND entitlement_type = ? AND course_id = ?",
				params.UserID, true, now, now, entities.ProductTypeOneTimeCourse, courseID).
			Count(&entitled).Error; err != nil {
			return false, err
		}
		return entitled > 0, nil
	}

	var enrolled int64
	if err := tx.Table("classroom_enrollments ce").
		Joins("JOIN classrooms c ON c.id = ce.classroom_id").
		Where("ce.student_id = ? AND c.course_id = ? AND c.is_active = ?", params.UserID, courseID, true).
		Count(&enrolled).Error; err != nil {
		return false, err
	}
	return enrolled > 0, nil
}

func lockOrInitLearningStats(tx *gorm.DB, userID string) (*entities.UserLearningStats, error) {
	seed := entities.UserLearningStats{
		UserID:         userID,
		LivesRemaining: 5,
		MaxLives:       5,
	}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seed).Error; err != nil {
		return nil, err
	}
	var stats entities.UserLearningStats
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ?", userID).
		First(&stats).Error; err != nil {
		return nil, err
	}
	return &stats, nil
}

func (r *MySQLUserRepository) GetLearningStats(ctx context.Context, userID string) (*entities.UserLearningStats, error) {
	var stats entities.UserLearningStats
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&stats).Error
	if err == nil && !stats.NeedsDailyReset(time.Now().UTC()) {
		return &stats, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	var initialized *entities.UserLearningStats
	if txErr := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var lockErr error
		initialized, lockErr = lockOrInitLearningStats(tx, userID)
		if lockErr != nil {
			return lockErr
		}
		return r.ensureDailyResetTx(ctx, tx, initialized)
	}); txErr != nil {
		return nil, txErr
	}
	return initialized, nil
}

func (r *MySQLUserRepository) DeductUserLife(ctx context.Context, params domainRepo.DeductLifeParams) (*entities.UserLearningStats, error) {
	var stats *entities.UserLearningStats
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		stats, txErr = lockOrInitLearningStats(tx, params.UserID)
		if txErr != nil {
			return txErr
		}
		if err := r.ensureDailyResetTx(ctx, tx, stats); err != nil {
			return err
		}
		exempt, txErr := r.isLifeDeductionExemptTx(tx, params, time.Now().UTC())
		if txErr != nil {
			return txErr
		}
		if exempt {
			return nil
		}
		if !stats.DeductLife() {
			return nil
		}
		now := time.Now().UTC()
		stats.UpdatedAt = now
		return tx.Model(&entities.UserLearningStats{}).
			Where("user_id = ?", params.UserID).
			Updates(map[string]any{
				"lives_remaining":   stats.LivesRemaining,
				"last_life_lost_at": stats.LastLifeLostAt,
				"updated_at":        now,
			}).Error
	})
	if err != nil {
		return nil, err
	}
	return stats, nil
}

func (r *MySQLUserRepository) RefillUserLives(ctx context.Context, userID string) (*entities.UserLearningStats, error) {
	var stats *entities.UserLearningStats
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var txErr error
		stats, txErr = lockOrInitLearningStats(tx, userID)
		if txErr != nil {
			return txErr
		}
		if err := r.ensureDailyResetTx(ctx, tx, stats); err != nil {
			return err
		}
		stats.RefillLives()
		now := time.Now().UTC()
		stats.UpdatedAt = now
		return tx.Model(&entities.UserLearningStats{}).
			Where("user_id = ?", userID).
			Updates(map[string]any{
				"lives_remaining":   stats.LivesRemaining,
				"max_lives":         stats.MaxLives,
				"last_life_lost_at": nil,
				"lives_reset_date":  stats.LivesResetDate,
				"updated_at":        now,
			}).Error
	})
	if err != nil {
		return nil, err
	}
	return stats, nil
}

func (r *MySQLUserRepository) RecordGameVictory(ctx context.Context, params domainRepo.RecordProgressParams) (*domainRepo.RecordProgressResult, error) {
	now := time.Now().UTC()
	res := &domainRepo.RecordProgressResult{
		StarsEarned: params.StarsEarned,
	}

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		stats, err := lockOrInitLearningStats(tx, params.UserID)
		if err != nil {
			return err
		}
		if err := r.ensureDailyResetTx(ctx, tx, stats); err != nil {
			return err
		}

		if params.LessonID != "" {
			if params.TeacherGameID != "" {
				var link entities.LessonGame
				linkErr := tx.Select("sort_order", "is_required").
					Where("lesson_id = ? AND teacher_game_id = ?", params.LessonID, params.TeacherGameID).
					Take(&link).Error
				if linkErr != nil && !errors.Is(linkErr, gorm.ErrRecordNotFound) {
					return linkErr
				}
				if linkErr == nil && link.IsRequired {
					var incomplete int64
					if err := tx.Model(&entities.LessonGame{}).
						Where("lesson_id = ? AND is_required = ? AND sort_order < ?", params.LessonID, true, link.SortOrder).
						Where("NOT EXISTS (SELECT 1 FROM user_lesson_games ulg WHERE ulg.user_id = ? AND ulg.lesson_id = lesson_games.lesson_id AND ulg.teacher_game_id = lesson_games.teacher_game_id)", params.UserID).
						Count(&incomplete).Error; err != nil {
						return err
					}
					if incomplete > 0 {
						return domainRepo.ErrGameOutOfSequence
					}
				}
			}
			seedProg := entities.UserLessonProgress{
				UserID:         params.UserID,
				LessonID:       params.LessonID,
				CompletedItems: 0,
				TotalItems:     params.WordsPracticed,
				StartedAt:      &now,
				UpdatedAt:      now,
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seedProg).Error; err != nil {
				return err
			}
			var prog entities.UserLessonProgress
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("user_id = ? AND lesson_id = ?", params.UserID, params.LessonID).
				First(&prog).Error; err != nil {
				return err
			}
			wasCompleted := prog.CompletedAt != nil || prog.ProgressPercent >= 100.0
			allGamesDone := true
			totalRequired := int64(0)
			completedRequired := int64(0)

			if params.TeacherGameID != "" {
				ulg := entities.UserLessonGame{
					UserID:        params.UserID,
					LessonID:      params.LessonID,
					TeacherGameID: params.TeacherGameID,
					StarsEarned:   params.StarsEarned,
					CompletedAt:   now,
				}
				if err := tx.Clauses(clause.OnConflict{
					Columns: []clause.Column{{Name: "user_id"}, {Name: "lesson_id"}, {Name: "teacher_game_id"}},
					DoUpdates: clause.Assignments(map[string]any{
						"stars_earned": gorm.Expr("GREATEST(stars_earned, ?)", params.StarsEarned),
						"completed_at": now,
					}),
				}).Create(&ulg).Error; err != nil {
					return err
				}

				if err := tx.Table("lesson_games lg").
					Joins("INNER JOIN teacher_games tg ON tg.id = lg.teacher_game_id AND tg.is_active = ?", true).
					Where("lg.lesson_id = ? AND lg.is_required = ?", params.LessonID, true).
					Count(&totalRequired).Error; err != nil {
					return err
				}
				if totalRequired > 0 {
					if err := tx.Table("user_lesson_games ulg").
						Joins("INNER JOIN lesson_games lg ON lg.lesson_id = ulg.lesson_id AND lg.teacher_game_id = ulg.teacher_game_id AND lg.is_required = ?", true).
						Joins("INNER JOIN teacher_games tg ON tg.id = lg.teacher_game_id AND tg.is_active = ?", true).
						Where("ulg.user_id = ? AND ulg.lesson_id = ?", params.UserID, params.LessonID).
						Count(&completedRequired).Error; err != nil {
						return err
					}
					allGamesDone = completedRequired >= totalRequired
				}
			}

			if allGamesDone {
				if params.WordsPracticed > prog.TotalItems {
					prog.TotalItems = params.WordsPracticed
				}
				if prog.TotalItems <= 0 {
					prog.TotalItems = 1
				}
				prog.CompletedItems = prog.TotalItems
				prog.ProgressPercent = 100.0
				prog.CompletedAt = &now
				prog.UpdatedAt = now
				if err := tx.Save(&prog).Error; err != nil {
					return err
				}
				if !wasCompleted {
					stats.LessonsCompleted++
				}
				res.LessonCompleted = true
			} else {
				prog.TotalItems = int(totalRequired)
				prog.CompletedItems = int(completedRequired)
				prog.ProgressPercent = (float64(completedRequired) * 100.0) / float64(totalRequired)
				prog.UpdatedAt = now
				if err := tx.Save(&prog).Error; err != nil {
					return err
				}
			}
		}

		stats.RecordVictory(params.StarsEarned, params.WordsPracticed, now)
		if err := tx.Save(stats).Error; err != nil {
			return err
		}

		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		seedDaily := entities.UserDailyActivity{
			UserID:       params.UserID,
			ActivityDate: today,
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&seedDaily).Error; err != nil {
			return err
		}
		var daily entities.UserDailyActivity
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND activity_date = ?", params.UserID, today).
			First(&daily).Error; err != nil {
			return err
		}
		points := params.StarsEarned * 10
		if points == 0 {
			points = 5
		}
		daily.MinutesStudied += 2
		daily.QuestionsAnswered += params.WordsPracticed
		daily.CorrectAnswers += params.WordsPracticed
		daily.PointsEarned += points
		if err := tx.Save(&daily).Error; err != nil {
			return err
		}

		res.TotalStars = stats.TotalStars
		res.TotalPoints = stats.TotalPoints
		res.CurrentStreakDays = stats.CurrentStreakDays
		res.WordsLearned = stats.WordsLearned
		res.LessonsCompleted = stats.LessonsCompleted
		res.GamesCompleted = stats.GamesCompleted

		return nil
	})

	if err != nil {
		return nil, err
	}
	return res, nil
}

func (r *MySQLUserRepository) GetCompletedLessonIDs(ctx context.Context, userID string) ([]string, error) {
	var lessonIDs []string
	err := r.db.WithContext(ctx).
		Model(&entities.UserLessonProgress{}).
		Where("user_id = ? AND (completed_at IS NOT NULL OR progress_percent >= 100.0)", userID).
		Pluck("lesson_id", &lessonIDs).Error
	if err != nil {
		return nil, err
	}
	return lessonIDs, nil
}
