package repositories

import (
	"context"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"gorm.io/gorm"
)

// populateCourseContentCounts fills transient Lesson.WordsCount, Lesson.LinkedGamesCount,
// and Course.WordsCount in two batched queries without preloading private lesson payloads.
func populateCourseContentCounts(ctx context.Context, db *gorm.DB, courses []entities.Course) {
	if db == nil || len(courses) == 0 {
		return
	}

	lessonIDSet := make(map[string]struct{})
	for i := range courses {
		for j := range courses[i].Lessons {
			if id := courses[i].Lessons[j].ID; id != "" {
				lessonIDSet[id] = struct{}{}
			}
		}
	}
	if len(lessonIDSet) == 0 {
		return
	}

	lessonIDs := make([]string, 0, len(lessonIDSet))
	for id := range lessonIDSet {
		lessonIDs = append(lessonIDs, id)
	}

	type countRow struct {
		LessonID string `gorm:"column:lesson_id"`
		Cnt      int    `gorm:"column:cnt"`
	}

	itemCounts := make(map[string]int, len(lessonIDs))
	var itemRows []countRow
	if err := db.WithContext(ctx).
		Table("lesson_items").
		Select("lesson_id, COUNT(*) AS cnt").
		Where("lesson_id IN ?", lessonIDs).
		Group("lesson_id").
		Scan(&itemRows).Error; err == nil {
		for _, r := range itemRows {
			itemCounts[r.LessonID] = r.Cnt
		}
	}

	gameCounts := make(map[string]int, len(lessonIDs))
	var gameRows []countRow
	if err := db.WithContext(ctx).
		Table("lesson_games lg").
		Select("lg.lesson_id, COUNT(*) AS cnt").
		Joins("INNER JOIN teacher_games tg ON tg.id = lg.teacher_game_id AND tg.is_active = ?", true).
		Where("lg.lesson_id IN ?", lessonIDs).
		Group("lg.lesson_id").
		Scan(&gameRows).Error; err == nil {
		for _, r := range gameRows {
			gameCounts[r.LessonID] = r.Cnt
		}
	}

	for i := range courses {
		courseWords := 0
		for j := range courses[i].Lessons {
			l := &courses[i].Lessons[j]
			wc := itemCounts[l.ID]
			if wc == 0 && len(l.Items) > 0 {
				wc = len(l.Items)
			}
			l.WordsCount = wc
			l.LinkedGamesCount = gameCounts[l.ID]
			courseWords += wc
		}
		courses[i].WordsCount = courseWords
	}
}
