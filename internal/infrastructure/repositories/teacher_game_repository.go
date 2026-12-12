package repositories

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	domainRepo "github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

// MySQLTeacherGameRepository implements TeacherGameRepository using GORM and MySQL.
type MySQLTeacherGameRepository struct {
	db *gorm.DB
}

// NewMySQLTeacherGameRepository creates the repository for teacher games.
func NewMySQLTeacherGameRepository(db *gorm.DB) domainRepo.TeacherGameRepository {
	return &MySQLTeacherGameRepository{db: db}
}

// Create inserts a custom game into the database.
func (r *MySQLTeacherGameRepository) Create(ctx context.Context, game *entities.TeacherGame) error {
	return r.db.WithContext(ctx).Create(game).Error
}

// FindByID retrieves a game by ID with its associated course.
func (r *MySQLTeacherGameRepository) FindByID(ctx context.Context, id string) (*entities.TeacherGame, error) {
	var game entities.TeacherGame
	err := r.db.WithContext(ctx).
		Preload("Course").
		Preload("Category").
		First(&game, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &game, nil
}

// FindByTeacher lists a teacher's games in catalog order.
func (r *MySQLTeacherGameRepository) FindByTeacher(ctx context.Context, teacherID string) ([]entities.TeacherGame, error) {
	games := make([]entities.TeacherGame, 0)
	err := r.db.WithContext(ctx).
		Where("teacher_id = ?", teacherID).
		Preload("Course").
		Preload("Category").
		Order(accessTierOrder("access_tier") + ", sort_order ASC, created_at ASC").
		Find(&games).Error
	if err != nil {
		return nil, err
	}
	if err := r.fillUsage(ctx, games); err != nil {
		return nil, err
	}
	return games, nil
}

// FindGlobal excludes ambiguous legacy records that identify a specific lesson.
func (r *MySQLTeacherGameRepository) FindGlobal(ctx context.Context) ([]entities.TeacherGame, error) {
	games := make([]entities.TeacherGame, 0)
	err := r.db.WithContext(ctx).
		Where("is_global = ? AND is_active = ?", true, true).
		Where("NOT (source_type = ? AND source_id IS NOT NULL AND source_id <> '')", "course_lesson").
		Preload("Teacher").
		Preload("Category").
		Order(accessTierOrder("access_tier") + ", sort_order ASC, created_at ASC").
		Find(&games).Error
	if err != nil {
		return nil, err
	}
	if err := r.fillUsage(ctx, games); err != nil {
		return nil, err
	}
	return games, nil
}

// FindStandaloneByTeachers retrieves standalone published games created by the specified teachers.
func (r *MySQLTeacherGameRepository) FindStandaloneByTeachers(ctx context.Context, teacherIDs []string) ([]entities.TeacherGame, error) {
	if len(teacherIDs) == 0 {
		return []entities.TeacherGame{}, nil
	}
	games := make([]entities.TeacherGame, 0)
	err := r.db.WithContext(ctx).
		Where("teacher_id IN ? AND is_active = ? AND is_published_standalone = ?", teacherIDs, true, true).
		Preload("Teacher").
		Preload("Course").
		Preload("Category").
		Order(accessTierOrder("access_tier") + ", sort_order ASC, created_at ASC").
		Find(&games).Error
	if err != nil {
		return nil, err
	}
	return games, nil
}

// FindGlobalForUser returns active global games plus archived ones the user already completed.
func (r *MySQLTeacherGameRepository) FindGlobalForUser(ctx context.Context, userID string) ([]entities.TeacherGame, error) {
	if userID == "" {
		return r.FindGlobal(ctx)
	}
	games := make([]entities.TeacherGame, 0)
	err := r.db.WithContext(ctx).
		Where("is_global = ? AND NOT (source_type = ? AND source_id IS NOT NULL AND source_id <> '')", true, "course_lesson").
		Where("is_active = ? OR id IN (?)", true, r.db.Table("user_game_completions").Select("teacher_game_id").Where("user_id = ?", userID)).
		Preload("Teacher").
		Preload("Category").
		Order(accessTierOrder("access_tier") + ", sort_order ASC, created_at ASC").
		Find(&games).Error
	if err != nil {
		return nil, err
	}
	return games, nil
}

// FindStandaloneForStudent returns standalone games by the teachers, including archived ones the student already completed.
func (r *MySQLTeacherGameRepository) FindStandaloneForStudent(ctx context.Context, teacherIDs []string, userID string) ([]entities.TeacherGame, error) {
	if len(teacherIDs) == 0 {
		return []entities.TeacherGame{}, nil
	}
	if userID == "" {
		return r.FindStandaloneByTeachers(ctx, teacherIDs)
	}
	games := make([]entities.TeacherGame, 0)
	err := r.db.WithContext(ctx).
		Where("teacher_id IN ? AND is_published_standalone = ?", teacherIDs, true).
		Where("is_active = ? OR id IN (?)", true, r.db.Table("user_game_completions").Select("teacher_game_id").Where("user_id = ?", userID)).
		Preload("Teacher").
		Preload("Course").
		Preload("Category").
		Order(accessTierOrder("access_tier") + ", sort_order ASC, created_at ASC").
		Find(&games).Error
	if err != nil {
		return nil, err
	}
	return games, nil
}

// FindCompletionsByUser returns the user's completion rows for the given games (all of them when gameIDs is empty).
func (r *MySQLTeacherGameRepository) FindCompletionsByUser(ctx context.Context, userID string, gameIDs []string) (map[string]entities.UserGameCompletion, error) {
	out := make(map[string]entities.UserGameCompletion)
	if userID == "" {
		return out, nil
	}
	q := r.db.WithContext(ctx).Where("user_id = ?", userID)
	if len(gameIDs) > 0 {
		q = q.Where("teacher_game_id IN ?", gameIDs)
	}
	var rows []entities.UserGameCompletion
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.TeacherGameID] = row
	}
	return out, nil
}

// FindAll returns every teacher game regardless of author (for admin management).
func (r *MySQLTeacherGameRepository) FindAll(ctx context.Context) ([]entities.TeacherGame, error) {
	games := make([]entities.TeacherGame, 0)
	err := r.db.WithContext(ctx).
		Preload("Teacher").
		Preload("Course").
		Preload("Category").
		Order(accessTierOrder("access_tier") + ", sort_order ASC, created_at ASC").
		Find(&games).Error
	if err != nil {
		return nil, err
	}
	if err := r.fillUsage(ctx, games); err != nil {
		return nil, err
	}
	return games, nil
}

// fillUsage populates UsageCount with the grouped count of lesson links.
func (r *MySQLTeacherGameRepository) fillUsage(ctx context.Context, games []entities.TeacherGame) error {
	ids := make([]string, 0, len(games))
	for _, game := range games {
		ids = append(ids, game.ID)
	}

	usage, err := countLessonGamesByGameIDs(ctx, r.db, ids)
	if err != nil {
		return err
	}

	var completionRows []struct {
		GameID string `gorm:"column:teacher_game_id"`
		Count  int64  `gorm:"column:count"`
	}
	if err := r.db.WithContext(ctx).
		Table("user_game_completions").
		Select("teacher_game_id, COUNT(*) AS count").
		Where("teacher_game_id IN ?", ids).
		Group("teacher_game_id").
		Scan(&completionRows).Error; err != nil {
		return err
	}
	completions := make(map[string]int, len(completionRows))
	for _, row := range completionRows {
		completions[row.GameID] = int(row.Count)
	}

	for i := range games {
		games[i].UsageCount = usage[games[i].ID]
		games[i].CompletionsCount = completions[games[i].ID]
		games[i].HasProgress = games[i].CompletionsCount > 0
	}
	return nil
}

// Update persists only the mutable game columns. The explicit list prevents
// rewriting associations and fields that no handler modifies.
func (r *MySQLTeacherGameRepository) Update(ctx context.Context, game *entities.TeacherGame) error {
	return r.db.WithContext(ctx).
		Model(&entities.TeacherGame{}).
		Where("id = ?", game.ID).
		Updates(map[string]any{
			"base_archetype":          game.BaseArchetype,
			"course_id":               game.CourseID,
			"category_id":             game.CategoryID,
			"title":                   game.Title,
			"description":             game.Description,
			"level":                   game.Level,
			"access_tier":             game.AccessTier,
			"time_limit_seconds":      game.TimeLimitSeconds,
			"allowed_mistakes":        game.AllowedMistakes,
			"reward_xp":               game.RewardXP,
			"item_count":              game.ItemCount,
			"source_type":             game.SourceType,
			"source_id":               game.SourceID,
			"custom_words_json":       game.CustomWordsJSON,
			"is_published_standalone": game.IsPublishedStandalone,
			"audience_scope":          game.AudienceScope,
			"assigned_course_ids":     game.AssignedCourseIDs,
			"assigned_classroom_ids":  game.AssignedClassroomIDs,
			"is_active":               game.IsActive,
			"updated_at":              game.UpdatedAt,
		}).Error
}

// Delete permanently removes a teacher's custom game and any lesson links it has.
func (r *MySQLTeacherGameRepository) Delete(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("teacher_game_id = ?", id).Delete(&entities.LessonGame{}).Error; err != nil {
			return err
		}
		return tx.Delete(&entities.TeacherGame{}, "id = ?", id).Error
	})
}

// NextSortOrder returns the next free position in the global or teacher scope.
func (r *MySQLTeacherGameRepository) NextSortOrder(ctx context.Context, accessTier entities.AccessTier, teacherID string, isGlobal, isStandalone bool) (int, error) {
	query := r.db.WithContext(ctx).
		Model(&entities.TeacherGame{}).
		Where("access_tier = ?", accessTier)
	if isGlobal {
		query = query.Where("is_global = ?", true)
	} else if teacherID != "" {
		query = query.Where("teacher_id = ? AND is_published_standalone = ?", teacherID, isStandalone)
	}
	var maxOrder int
	if err := query.Select("COALESCE(MAX(sort_order), 0)").Scan(&maxOrder).Error; err != nil {
		return 0, err
	}
	return maxOrder + catalogSortStep, nil
}

// UpdateSortOrders atomically persists a batch of catalog positions.
func (r *MySQLTeacherGameRepository) UpdateSortOrders(ctx context.Context, updates []domainRepo.TeacherGameSortOrderUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	now := time.Now()
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, update := range updates {
			if err := tx.Model(&entities.TeacherGame{}).
				Where("id = ?", update.ID).
				Updates(map[string]any{
					"sort_order": update.SortOrder,
					"updated_at": now,
				}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// CountLessonUsage counts how many lessons use an activity.
func (r *MySQLTeacherGameRepository) CountLessonUsage(ctx context.Context, gameID string) (int, error) {
	return countLessonGamesByGameID(ctx, r.db, gameID)
}

// CountCompletions counts distinct students with recorded completion progress
// for a game, across catalog/classroom completions and lesson completions.
func (r *MySQLTeacherGameRepository) CountCompletions(ctx context.Context, gameID string) (int, error) {
	var count int64
	err := r.db.WithContext(ctx).Raw(
		"SELECT COUNT(*) FROM (SELECT user_id FROM user_game_completions WHERE teacher_game_id = ? UNION SELECT user_id FROM user_lesson_games WHERE teacher_game_id = ?) AS u",
		gameID, gameID,
	).Scan(&count).Error
	return int(count), err
}
