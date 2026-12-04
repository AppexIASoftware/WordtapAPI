package repositories

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"gorm.io/gorm"
)

type itemCourseMeta struct {
	CourseID    string
	CourseTitle string
}

// ListDynamicStumbles computes real SM-2 group stumble diagnostics from user_vocabularies
// scoped to the classroom's enrolled students and assigned courses.
func (r *MySQLClassroomRepository) ListDynamicStumbles(
	ctx context.Context,
	classroom *entities.Classroom,
	courseIDFilter string,
	minFailRate int,
) ([]entities.StudentStumble, error) {
	if classroom == nil || strings.TrimSpace(classroom.ID) == "" {
		return []entities.StudentStumble{}, nil
	}

	var studentIDs []string
	if err := r.db.WithContext(ctx).
		Table("classroom_enrollments").
		Where("classroom_id = ?", classroom.ID).
		Pluck("student_id", &studentIDs).Error; err != nil {
		return nil, err
	}
	if len(studentIDs) == 0 {
		return []entities.StudentStumble{}, nil
	}

	targetCourses, ok := r.resolveTargetPublishedClassroomCourses(ctx, classroom, courseIDFilter)
	if !ok || len(targetCourses) == 0 {
		return []entities.StudentStumble{}, nil
	}

	rows, err := queryAggregatedStumbles(ctx, r.db, stumblesAggOpts{
		StudentIDs:  studentIDs,
		CourseIDs:   targetCourses,
		MinFailRate: minFailRate,
		Limit:       24,
	})
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	out := make([]entities.StudentStumble, 0, len(rows))
	for _, row := range rows {
		fails := row.TotalAttempts - row.TotalCorrect
		if fails < 0 {
			fails = 0
		}
		note := formatStumbleNote(row.Translation, fails, row.TotalAttempts, row.AffectedStudents, row.CourseTitle)
		grammarType := "Vocabulario"
		if row.ItemKind == "content_bank" {
			grammarType = "SM-2 Lección"
		}
		out = append(out, entities.StudentStumble{
			ID:               fmt.Sprintf("%s:%s", row.ItemKind, row.ItemID),
			ClassroomID:      classroom.ID,
			ItemID:           row.ItemID,
			ItemKind:         row.ItemKind,
			Term:             row.Term,
			Translation:      row.Translation,
			FailRate:         row.FailRate,
			TotalAttempts:    row.TotalAttempts,
			AffectedStudents: row.AffectedStudents,
			CourseID:         row.CourseID,
			CourseTitle:      row.CourseTitle,
			Notes:            &note,
			GrammarType:      grammarType,
			CreatedAt:        now,
			UpdatedAt:        now,
		})
	}
	return out, nil
}

// FindStrugglingStudentIDs narrows enrolled student IDs to learners who struggled with the selected
// terms or hold under 75% overall SM-2 accuracy across the classroom's assigned courses.
func (r *MySQLClassroomRepository) FindStrugglingStudentIDs(
	ctx context.Context,
	classroom *entities.Classroom,
	studentIDs []string,
	terms []notificationdispatch.ReinforceTermInput,
) ([]string, error) {
	return findStrugglingStudentIDs(ctx, r.db, studentIDs, assignedCourseIDs(*classroom), terms)
}

func (r *MySQLClassroomRepository) enrichClassroomsDiagnostics(ctx context.Context, classrooms []entities.Classroom, includeGroupStumbles bool) error {
	if len(classrooms) == 0 {
		return nil
	}
	if err := r.loadAssignedCourses(ctx, classrooms); err != nil {
		return err
	}

	allStudentSet := make(map[string]struct{})
	for i := range classrooms {
		for _, enr := range classrooms[i].Enrollments {
			if enr.StudentID != "" {
				allStudentSet[enr.StudentID] = struct{}{}
			}
		}
	}

	statsMap := make(map[string]entities.UserLearningStats, len(allStudentSet))
	if len(allStudentSet) > 0 {
		allStudentIDs := make([]string, 0, len(allStudentSet))
		for sid := range allStudentSet {
			allStudentIDs = append(allStudentIDs, sid)
		}
		var statsRows []entities.UserLearningStats
		if err := r.db.WithContext(ctx).Where("user_id IN ?", allStudentIDs).Find(&statsRows).Error; err == nil {
			for _, st := range statsRows {
				statsMap[st.UserID] = st
			}
		}
	}

	for i := range classrooms {
		courseIDs := assignedCourseIDs(classrooms[i])
		if len(classrooms[i].Enrollments) > 0 {
			studentIDs := make([]string, 0, len(classrooms[i].Enrollments))
			for _, enr := range classrooms[i].Enrollments {
				if enr.StudentID != "" {
					studentIDs = append(studentIDs, enr.StudentID)
				}
			}

			vocabAggByStudent := r.aggregateStudentCourseMetrics(ctx, studentIDs, courseIDs)
			for j := range classrooms[i].Enrollments {
				enr := &classrooms[i].Enrollments[j]
				if st, ok := statsMap[enr.StudentID]; ok {
					enr.StreakDays = st.CurrentStreakDays
					if st.LastActivityDate != nil {
						t := *st.LastActivityDate
						enr.LastActiveAt = &t
					}
				}
				if agg, ok := vocabAggByStudent[enr.StudentID]; ok {
					enr.WordsMastered = agg.WordsMastered
					enr.HasActivity = agg.TotalSeen > 0
					if agg.TotalSeen > 0 {
						enr.AccuracyPct = roundedPercent(agg.TotalCorrect, agg.TotalSeen)
					} else {
						enr.AccuracyPct = 0
					}
				} else {
					enr.WordsMastered = 0
					enr.AccuracyPct = 0
					enr.HasActivity = false
				}
			}
		}

		if includeGroupStumbles {
			stumbles, err := r.ListDynamicStumbles(ctx, &classrooms[i], "", 40)
			if err == nil {
				if len(stumbles) > 6 {
					stumbles = stumbles[:6]
				}
				classrooms[i].Stumbles = stumbles
			} else {
				classrooms[i].Stumbles = []entities.StudentStumble{}
			}
		} else {
			classrooms[i].Stumbles = []entities.StudentStumble{}
		}
	}
	return nil
}

// enrichStudentClassroomSummary fills transient per-student completion and pending SM-2 counts
// on loaded classrooms in two batched queries.
func (r *MySQLClassroomRepository) enrichStudentClassroomSummary(
	ctx context.Context,
	classrooms []entities.Classroom,
	studentID string,
) {
	if len(classrooms) == 0 || strings.TrimSpace(studentID) == "" {
		return
	}

	lessonSet := make(map[string]struct{})
	courseSet := make(map[string]struct{})
	for i := range classrooms {
		for j := range classrooms[i].ResolvedCourses {
			course := &classrooms[i].ResolvedCourses[j]
			courseSet[course.ID] = struct{}{}
			for _, l := range course.Lessons {
				if l.ID != "" {
					lessonSet[l.ID] = struct{}{}
				}
			}
		}
	}

	completedMap := make(map[string]bool)
	if len(lessonSet) > 0 {
		lessonIDs := make([]string, 0, len(lessonSet))
		for id := range lessonSet {
			lessonIDs = append(lessonIDs, id)
		}
		var doneIDs []string
		if err := r.db.WithContext(ctx).
			Model(&entities.UserLessonProgress{}).
			Where("user_id = ? AND lesson_id IN ? AND (completed_at IS NOT NULL OR progress_percent >= 100.0)", studentID, lessonIDs).
			Pluck("lesson_id", &doneIDs).Error; err == nil {
			for _, id := range doneIDs {
				completedMap[id] = true
			}
		}
	}

	type vocabState struct {
		uvID      string
		due       bool
		difficult bool
	}
	byCourse := make(map[string][]vocabState)
	if len(courseSet) > 0 {
		courseIDs := make([]string, 0, len(courseSet))
		for id := range courseSet {
			courseIDs = append(courseIDs, id)
		}
		now := time.Now().UTC()
		var rows []struct {
			UVID        string     `gorm:"column:uv_id"`
			CourseID    string     `gorm:"column:course_id"`
			IsDifficult bool       `gorm:"column:is_difficult"`
			EaseFactor  float64    `gorm:"column:ease_factor"`
			RepNum      int        `gorm:"column:repetition_number"`
			Interval    int        `gorm:"column:interval_days"`
			NextReview  *time.Time `gorm:"column:next_review_date"`
		}
		if err := applyAccessibleCourseFilter(
			r.db.WithContext(ctx).
				Table("user_vocabularies uv").
				Select(`uv.id AS uv_id, l.course_id, uv.is_difficult, uv.ease_factor, uv.repetition_number, uv.interval_days, uv.next_review_date`).
				Joins(`INNER JOIN lesson_items li ON ((uv.content_bank_item_id IS NOT NULL AND uv.content_bank_item_id <> '' AND li.content_bank_item_id = uv.content_bank_item_id) OR (uv.vocabulary_item_id IS NOT NULL AND uv.vocabulary_item_id <> '' AND li.vocabulary_item_id = uv.vocabulary_item_id))`).
				Joins("INNER JOIN lessons l ON l.id = li.lesson_id").
				Joins("INNER JOIN courses c ON c.id = l.course_id").
				Where("uv.user_id = ? AND uv.times_seen > 0 AND l.course_id IN ? AND c.status = ? AND l.status = ?", studentID, courseIDs, entities.ContentStatusPublished, entities.ContentStatusPublished),
			now,
		).Scan(&rows).Error; err == nil {
			for _, row := range rows {
				mastered := row.RepNum >= 3 && row.Interval >= 7
				due := row.NextReview == nil || !row.NextReview.After(now)
				diff := (row.IsDifficult || row.EaseFactor < 2.3) && !mastered
				if due || diff {
					byCourse[row.CourseID] = append(byCourse[row.CourseID], vocabState{
						uvID:      row.UVID,
						due:       due,
						difficult: diff,
					})
				}
			}
		}
	}

	for i := range classrooms {
		classrooms[i].StudentCompletedLessonIDs = completedMap
		seenDue := make(map[string]struct{})
		seenDiff := make(map[string]struct{})
		seenPending := make(map[string]struct{})
		for _, cID := range assignedCourseIDs(classrooms[i]) {
			for _, st := range byCourse[cID] {
				if st.due {
					seenDue[st.uvID] = struct{}{}
					seenPending[st.uvID] = struct{}{}
				}
				if st.difficult {
					seenDiff[st.uvID] = struct{}{}
					seenPending[st.uvID] = struct{}{}
				}
			}
		}
		classrooms[i].StudentDueWords = len(seenDue)
		classrooms[i].StudentDifficultWords = len(seenDiff)
		classrooms[i].StudentPendingWords = len(seenPending)
	}
}

type studentVocabMetric struct {
	WordsMastered int
	TotalSeen     int
	TotalCorrect  int
}

func (r *MySQLClassroomRepository) aggregateStudentCourseMetrics(
	ctx context.Context,
	studentIDs []string,
	courseIDs []string,
) map[string]studentVocabMetric {
	out := make(map[string]studentVocabMetric, len(studentIDs))
	if len(studentIDs) == 0 || len(courseIDs) == 0 {
		return out
	}

	var rows []struct {
		UserID        string `gorm:"column:user_id"`
		WordsMastered int    `gorm:"column:words_mastered"`
		TotalSeen     int    `gorm:"column:total_seen"`
		TotalCorrect  int    `gorm:"column:total_correct"`
	}
	err := scopeVocabToCourses(courseIDs)(r.db.WithContext(ctx).Table("user_vocabularies uv")).
		Select(`uv.user_id,
			COALESCE(SUM(CASE WHEN uv.repetition_number >= 3 AND uv.interval_days >= 7 THEN 1 ELSE 0 END), 0) AS words_mastered,
			COALESCE(SUM(uv.times_seen), 0) AS total_seen,
			COALESCE(SUM(uv.times_correct), 0) AS total_correct`).
		Where("uv.user_id IN ?", studentIDs).
		Group("uv.user_id").
		Scan(&rows).Error
	if err != nil {
		return out
	}
	for _, rRow := range rows {
		out[rRow.UserID] = studentVocabMetric{
			WordsMastered: rRow.WordsMastered,
			TotalSeen:     rRow.TotalSeen,
			TotalCorrect:  rRow.TotalCorrect,
		}
	}
	return out
}

func (r *MySQLClassroomRepository) resolveTargetPublishedClassroomCourses(
	ctx context.Context,
	classroom *entities.Classroom,
	courseIDFilter string,
) ([]string, bool) {
	candidates, ok := resolveTargetClassroomCourses(classroom, courseIDFilter)
	if !ok || len(candidates) == 0 {
		return nil, ok
	}
	var published []string
	if err := r.db.WithContext(ctx).
		Table("courses").
		Where("id IN ? AND status = ?", candidates, entities.ContentStatusPublished).
		Pluck("id", &published).Error; err != nil {
		return candidates, true
	}
	if len(published) == 0 {
		return nil, false
	}
	return published, true
}

func resolveTargetClassroomCourses(classroom *entities.Classroom, courseIDFilter string) ([]string, bool) {
	assigned := assignedCourseIDs(*classroom)
	clean := strings.TrimSpace(courseIDFilter)
	if clean == "" {
		return assigned, true
	}
	for _, id := range assigned {
		if id == clean {
			return []string{clean}, true
		}
	}
	return nil, false
}

func loadItemCourseMeta(ctx context.Context, db *gorm.DB, courseIDs []string) map[string]itemCourseMeta {
	out := make(map[string]itemCourseMeta)
	if len(courseIDs) == 0 {
		return out
	}
	var rows []struct {
		ContentBankItemID *string `gorm:"column:content_bank_item_id"`
		VocabularyItemID  *string `gorm:"column:vocabulary_item_id"`
		CourseID          string  `gorm:"column:course_id"`
		CourseTitle       string  `gorm:"column:course_title"`
	}
	if err := db.WithContext(ctx).
		Table("lesson_items li").
		Select("li.content_bank_item_id, li.vocabulary_item_id, l.course_id, COALESCE(c.title, '') AS course_title").
		Joins("INNER JOIN lessons l ON l.id = li.lesson_id").
		Joins("INNER JOIN courses c ON c.id = l.course_id").
		Where("l.course_id IN ? AND c.status = ? AND l.status = ?", courseIDs, entities.ContentStatusPublished, entities.ContentStatusPublished).
		Scan(&rows).Error; err != nil {
		return out
	}
	for _, row := range rows {
		meta := itemCourseMeta{CourseID: row.CourseID, CourseTitle: row.CourseTitle}
		if row.ContentBankItemID != nil && *row.ContentBankItemID != "" {
			key := "content_bank:" + *row.ContentBankItemID
			if _, exists := out[key]; !exists {
				out[key] = meta
			}
		}
		if row.VocabularyItemID != nil && *row.VocabularyItemID != "" {
			key := "vocabulary:" + *row.VocabularyItemID
			if _, exists := out[key]; !exists {
				out[key] = meta
			}
		}
	}
	return out
}

func formatStumbleNote(translation string, fails, attempts, affected int, courseTitle string) string {
	parts := make([]string, 0, 3)
	if strings.TrimSpace(translation) != "" {
		parts = append(parts, translation)
	}
	parts = append(parts, fmt.Sprintf("%d/%d fallos · %d alumno(s)", fails, attempts, affected))
	if strings.TrimSpace(courseTitle) != "" {
		parts = append(parts, courseTitle)
	}
	return strings.Join(parts, " · ")
}
