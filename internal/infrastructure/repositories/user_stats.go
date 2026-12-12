package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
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

// ensureExhaustionResetTx refills lives once a full day has passed since the balance was exhausted.
func (r *MySQLUserRepository) ensureExhaustionResetTx(ctx context.Context, tx *gorm.DB, stats *entities.UserLearningStats) error {
	now := time.Now().UTC()
	if !stats.NeedsExhaustionReset(now) {
		return nil
	}
	stats.ApplyExhaustionReset(r.resolveMaxLives(ctx, stats.MaxLives))
	return tx.Model(&entities.UserLearningStats{}).
		Where("user_id = ?", stats.UserID).
		Updates(map[string]any{
			"lives_remaining":   stats.LivesRemaining,
			"max_lives":         stats.MaxLives,
			"last_life_lost_at": nil,
			"updated_at":        now,
		}).Error
}

// isLifeDeductionExemptTx reports whether this deduction must not consume a life:
// active subscription (trialing included), or a course/classroom lesson the user is entitled to.
func (r *MySQLUserRepository) isLifeDeductionExemptTx(tx *gorm.DB, params domainRepo.DeductLifeParams, now time.Time) (bool, error) {
	// Classroom games are governed solely by the classroom purchase rule:
	// a platform subscription does not exempt deductions inside a classroom.
	if params.Context != domainRepo.LivesContextClassroom {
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
		// A current monthly entitlement also counts as an active subscription,
		// mirroring billing.HasActiveSubscription used by content access.
		if err := tx.Model(&entities.UserEntitlement{}).
			Where("user_id = ? AND entitlement_type = ? AND is_active = ? AND starts_at <= ? AND (ends_at IS NULL OR ends_at > ?)",
				params.UserID, entities.ProductTypeMonthlySubscription, true, now, now).
			Count(&subCount).Error; err != nil {
			return false, err
		}
		if subCount > 0 {
			return true, nil
		}
		if params.Context != domainRepo.LivesContextCourse {
			return false, nil
		}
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

	if params.Context == domainRepo.LivesContextCourse {
		if courseID == "" {
			return false, nil
		}
		// Mirror billing entitlement resolution: a direct course link or a
		// product attached to the course both grant the exemption.
		return hasCourseEntitlementTx(tx, params.UserID, courseID, now)
	}

	if params.ClassroomID == "" && courseID == "" {
		return false, nil
	}

	var candidates []entities.Classroom
	classroomQuery := tx.Model(&entities.Classroom{}).Where("is_active = ?", true)
	if params.ClassroomID != "" {
		classroomQuery = classroomQuery.Where("id = ?", params.ClassroomID)
	} else {
		classroomQuery = classroomQuery.Where("course_id = ? OR assigned_courses LIKE ?", courseID, "%"+courseID+"%")
	}
	if err := classroomQuery.Find(&candidates).Error; err != nil {
		return false, err
	}
	for _, classroom := range candidates {
		var enrolled int64
		if err := tx.Model(&entities.ClassroomEnrollment{}).
			Where("classroom_id = ? AND student_id = ?", classroom.ID, params.UserID).
			Count(&enrolled).Error; err != nil {
			return false, err
		}
		if enrolled == 0 {
			continue
		}

		assignedIDs := assignedCourseIDs(classroom)
		unlocked := false
		for _, assignedID := range assignedIDs {
			entitled, err := hasCourseEntitlementTx(tx, params.UserID, assignedID, now)
			if err != nil {
				return false, err
			}
			if entitled {
				unlocked = true
				break
			}
		}
		if !unlocked {
			continue
		}

		if courseID != "" && slices.Contains(assignedIDs, courseID) {
			return true, nil
		}

		if params.TeacherGameID != "" {
			var game entities.TeacherGame
			if err := tx.Where("id = ?", params.TeacherGameID).First(&game).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return false, nil
				}
				return false, err
			}
			if teacherGameBelongsToClassroom(&game, classroom, assignedIDs) {
				return true, nil
			}
		}
	}

	return false, nil
}

// teacherGameBelongsToClassroom mirrors the audience rules used when listing
// the classroom's Desafíos: a game of the classroom's teacher counts when it
// is tied to an assigned course, explicitly assigned to this classroom,
// targeted at one of its courses, or a published standalone open to all of
// the teacher's students. Owning any assigned course (checked by the caller)
// then exempts life deductions for every challenge shown in that classroom.
func teacherGameBelongsToClassroom(game *entities.TeacherGame, classroom entities.Classroom, assignedIDs []string) bool {
	if game == nil || !classroom.IsActive || classroom.TeacherID != game.TeacherID {
		return false
	}
	if game.CourseID != nil && slices.Contains(assignedIDs, *game.CourseID) {
		return true
	}
	switch strings.TrimSpace(game.AudienceScope) {
	case "selected_classrooms":
		return teacherGameMatchesClassroom(game, classroom)
	case "selected_courses":
		if game.AssignedCourseIDs == nil {
			return false
		}
		for _, id := range parseIDListOrCSV(*game.AssignedCourseIDs) {
			if slices.Contains(assignedIDs, id) {
				return true
			}
		}
		return false
	case "", "all_students":
		return game.IsPublishedStandalone
	}
	return false
}

func parseIDListOrCSV(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var ids []string
	if err := json.Unmarshal([]byte(trimmed), &ids); err == nil {
		cleaned := make([]string, 0, len(ids))
		for _, id := range ids {
			if clean := strings.TrimSpace(id); clean != "" {
				cleaned = append(cleaned, clean)
			}
		}
		return cleaned
	}
	var out []string
	for _, part := range strings.Split(trimmed, ",") {
		if clean := strings.TrimSpace(part); clean != "" {
			out = append(out, clean)
		}
	}
	return out
}

// teacherGameMatchesClassroom mirrors the selected-classrooms audience rule:
// the game must belong to the classroom's teacher and explicitly assign it.
func teacherGameMatchesClassroom(game *entities.TeacherGame, classroom entities.Classroom) bool {
	if game == nil || game.AssignedClassroomIDs == nil || !classroom.IsActive {
		return false
	}
	if classroom.TeacherID != game.TeacherID {
		return false
	}
	var ids []string
	if json.Unmarshal([]byte(*game.AssignedClassroomIDs), &ids) != nil {
		return false
	}
	for _, id := range ids {
		if id == classroom.ID {
			return true
		}
	}
	return false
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
	if err == nil && !stats.NeedsExhaustionReset(time.Now().UTC()) {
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
		return r.ensureExhaustionResetTx(ctx, tx, initialized)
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
		if err := r.ensureExhaustionResetTx(ctx, tx, stats); err != nil {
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

// GetLivesState returns the authoritative balance and play decision for a
// context after applying any due daily reset.
func (r *MySQLUserRepository) GetLivesState(ctx context.Context, params domainRepo.DeductLifeParams) (*domainRepo.LivesState, error) {
	var state *domainRepo.LivesState
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		stats, txErr := lockOrInitLearningStats(tx, params.UserID)
		if txErr != nil {
			return txErr
		}
		if err := r.ensureExhaustionResetTx(ctx, tx, stats); err != nil {
			return err
		}
		now := time.Now().UTC()
		exempt, txErr := r.isLifeDeductionExemptTx(tx, params, now)
		if txErr != nil {
			return txErr
		}
		state = &domainRepo.LivesState{
			Stats:        stats,
			DeductsLives: !exempt,
			CanPlay:      exempt || stats.LivesRemaining > 0,
			NextResetAt:  stats.NextLivesResetAt(),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return state, nil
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
		if err := r.ensureExhaustionResetTx(ctx, tx, stats); err != nil {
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
						"stars_earned": params.StarsEarned,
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

		awardedPoints := params.StarsEarned * 10
		if awardedPoints == 0 {
			awardedPoints = 5
		}
		pointsEarnedForResult := awardedPoints
		countAsNewGame := true
		if params.TeacherGameID != "" {
			var gameRow struct {
				RewardXP int `gorm:"column:reward_xp"`
			}
			rewardErr := tx.Model(&entities.TeacherGame{}).
				Select("reward_xp").
				Where("id = ?", params.TeacherGameID).
				Take(&gameRow).Error
			if rewardErr != nil && !errors.Is(rewardErr, gorm.ErrRecordNotFound) {
				return rewardErr
			}

			var existing entities.UserGameCompletion
			existingErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("user_id = ? AND teacher_game_id = ?", params.UserID, params.TeacherGameID).
				Take(&existing).Error
			if existingErr != nil && !errors.Is(existingErr, gorm.ErrRecordNotFound) {
				return existingErr
			}
			isNewCompletion := errors.Is(existingErr, gorm.ErrRecordNotFound)
			prevBestXP := 0
			if !isNewCompletion {
				prevBestXP = existing.BestXP
			}
			obtainedXP, deltaXP, newBestXP := completionReplacement(prevBestXP, gameRow.RewardXP, params.StarsEarned)
			awardedPoints = deltaXP
			pointsEarnedForResult = obtainedXP
			countAsNewGame = isNewCompletion

			completion := entities.UserGameCompletion{
				UserID:         params.UserID,
				TeacherGameID:  params.TeacherGameID,
				StarsEarned:    params.StarsEarned,
				BestXP:         newBestXP,
				TimesCompleted: 1,
				CompletedAt:    now,
			}
			assignments := map[string]any{
				"stars_earned":    params.StarsEarned,
				"best_xp":         newBestXP,
				"times_completed": gorm.Expr("times_completed + 1"),
				"updated_at":      now,
			}
			if params.ClassroomID != "" {
				classroomID := params.ClassroomID
				completion.ClassroomID = &classroomID
				assignments["classroom_id"] = classroomID
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "user_id"}, {Name: "teacher_game_id"}},
				DoUpdates: clause.Assignments(assignments),
			}).Create(&completion).Error; err != nil {
				return err
			}
		}

		stats.RecordVictoryWithPoints(params.StarsEarned, params.WordsPracticed, now, awardedPoints, countAsNewGame)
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
		points := awardedPoints
		daily.MinutesStudied += 2
		daily.QuestionsAnswered += params.WordsPracticed
		daily.CorrectAnswers += params.WordsPracticed
		daily.PointsEarned += points
		if daily.PointsEarned < 0 {
			daily.PointsEarned = 0
		}
		if err := tx.Save(&daily).Error; err != nil {
			return err
		}

		res.PointsEarned = pointsEarnedForResult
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

// completionReplacement returns the XP obtained in this win, the delta against
// the previously stored value, and the new stored value: always the latest
// result (scaled by stars over the game's reward, base 30 when unset matching
// the legacy stars*10 formula), even when it lowers the stored score.
func completionReplacement(prevBestXP int, rewardXP int, starsEarned int) (obtainedXP int, deltaXP int, newBestXP int) {
	stars := starsEarned
	if stars < 0 {
		stars = 0
	} else if stars > 3 {
		stars = 3
	}
	base := rewardXP
	if base <= 0 {
		base = 30
	}
	scaled := int(math.Round(float64(base*stars) / 3))
	return scaled, scaled - prevBestXP, scaled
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

func (r *MySQLUserRepository) GetCompletedGameIDs(ctx context.Context, userID string) ([]string, error) {
	var gameIDs []string
	err := r.db.WithContext(ctx).
		Model(&entities.UserGameCompletion{}).
		Where("user_id = ?", userID).
		Pluck("teacher_game_id", &gameIDs).Error
	if err != nil {
		return nil, err
	}
	return gameIDs, nil
}
