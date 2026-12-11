package mysql

import (
	"fmt"

	"gorm.io/gorm"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// AutoMigrate executes schema migrations and view definitions in MySQL.
func AutoMigrate(db *gorm.DB) error {
	fmt.Println("Running database migrations...")

	if err := prepareUniqueConstraints(db); err != nil {
		return fmt.Errorf("failed to prepare unique constraints: %w", err)
	}

	err := db.AutoMigrate(
		// Authentication & User
		&entities.User{},
		&entities.UserAuthAccount{},
		&entities.UserSession{},
		&entities.UserDevice{},
		&entities.TeacherApplication{},
		&entities.PlatformSetting{},

		// Catalog & Learning
		&entities.ContentCategory{},
		&entities.ContentBankType{},
		&entities.ContentBankItem{},
		&entities.Course{},
		&entities.CourseReviewRequest{},
		&entities.Lesson{},
		&entities.LessonItem{},

		// Aulas y Cohortes Docente
		&entities.Classroom{},
		&entities.ClassroomEnrollment{},
		&entities.StudentStumble{},

		// Progreso y Estadísticas
		&entities.UserLessonProgress{},
		&entities.UserVocabulary{},
		&entities.UserLearningStats{},
		&entities.UserDailyActivity{},

		// Juegos
		&entities.TeacherGame{},
		&entities.LessonGame{},
		&entities.UserLessonGame{},
		&entities.UserGameCompletion{},
		&entities.TeacherReviewCalibration{},

		// Notificaciones
		&entities.ClassroomNotification{},
		&entities.Notification{},
		&entities.NotificationPreference{},
		&entities.NotificationSchedule{},
		&entities.NotificationScheduleMode{},

		// Productos y Facturación
		&entities.Product{},
		&entities.Order{},
		&entities.UserEntitlement{},
		&entities.Subscription{},
		&entities.PaymentEvent{},
		&entities.TutorDailyUsage{},
		&entities.LegalDocument{},
		&entities.LegalAcceptance{},
		&entities.TrialGuard{},

		// Administración y Moderación
		&entities.AuditLog{},
		&entities.ContentReport{},
	)
	if err != nil {
		return fmt.Errorf("failed to auto migrate database tables: %w", err)
	}

	// 1.b. Backfill ownership for existing records
	// Global activities belong to the platform; remaining items preserve teacher
	// ownership. Administrator-created courses are platform content. Statements are idempotent.
	if err := db.Exec(
		`UPDATE teacher_games SET owner_type = ? WHERE is_global = ? AND owner_type <> ?`,
		entities.OwnerTypePlatform, true, entities.OwnerTypePlatform,
	).Error; err != nil {
		return fmt.Errorf("failed to backfill platform game ownership: %w", err)
	}
	if err := db.Exec(
		`UPDATE courses c JOIN users u ON u.id = c.created_by
		 SET c.owner_type = ?
		 WHERE u.role = ? AND c.owner_type <> ?`,
		entities.OwnerTypePlatform, entities.RoleAdmin, entities.OwnerTypePlatform,
	).Error; err != nil {
		return fmt.Errorf("failed to backfill platform course ownership: %w", err)
	}
	if err := db.Exec(
		`UPDATE teacher_games SET owner_type = ? WHERE owner_type IS NULL OR owner_type = ''`,
		entities.OwnerTypeTeacher,
	).Error; err != nil {
		return fmt.Errorf("failed to backfill teacher game ownership: %w", err)
	}
	if err := db.Exec(
		`UPDATE teacher_games SET access_tier = ? WHERE access_tier IS NULL OR access_tier = ''`,
		entities.AccessTierFree,
	).Error; err != nil {
		return fmt.Errorf("failed to backfill teacher game access tier: %w", err)
	}
	if err := db.Exec(
		`UPDATE courses SET owner_type = ? WHERE owner_type IS NULL OR owner_type = ''`,
		entities.OwnerTypeTeacher,
	).Error; err != nil {
		return fmt.Errorf("failed to backfill course ownership: %w", err)
	}
	if err := db.Exec(
		`UPDATE lessons l JOIN courses c ON l.course_id = c.id
		 SET l.status = ?
		 WHERE c.status = ? AND l.status <> ?`,
		entities.ContentStatusPublished, entities.ContentStatusPublished, entities.ContentStatusPublished,
	).Error; err != nil {
		return fmt.Errorf("failed to sync published lesson status: %w", err)
	}
	if err := db.Exec(
		`UPDATE courses SET currency = ? WHERE currency IS NULL OR currency = '' OR currency <> ?`,
		entities.CurrencyPEN, entities.CurrencyPEN,
	).Error; err != nil {
		return fmt.Errorf("failed to backfill course currency: %w", err)
	}
	if err := db.Exec(
		`UPDATE products SET currency = ? WHERE currency IS NULL OR currency = '' OR currency = 'USD'`,
		entities.CurrencyPEN,
	).Error; err != nil {
		return fmt.Errorf("failed to backfill product currency: %w", err)
	}

	// 2. High-performance composite indexes to eliminate filesort and full table scans
	indexes := []string{
		`CREATE INDEX idx_courses_author_created ON courses (created_by, created_at DESC)`,
		`CREATE INDEX idx_teacher_apps_status_created ON teacher_applications (status, created_at DESC)`,
		`CREATE INDEX idx_course_reviews_instructor ON course_review_requests (instructor_id, submitted_at DESC)`,
		`CREATE INDEX idx_lessons_course_order_created ON lessons (course_id, sort_order ASC, created_at ASC)`,
		`CREATE INDEX idx_items_lesson_order ON lesson_items (lesson_id, sort_order ASC)`,
		`CREATE INDEX idx_notifications_user_read_created ON notifications (user_id, is_read, created_at DESC)`,
		`CREATE INDEX idx_orders_status_created ON orders (status, created_at DESC)`,
		`CREATE INDEX idx_user_sessions_user_revoked_expires ON user_sessions (user_id, revoked_at, expires_at)`,
	}
	for _, idx := range indexes {
		_ = db.Exec(idx)
	}

	fmt.Println("Database migration completed successfully!")
	return nil
}

func prepareUniqueConstraints(db *gorm.DB) error {
	if db == nil || db.Dialector == nil || db.Dialector.Name() != "mysql" {
		return nil
	}

	if db.Migrator().HasTable(&entities.UserAuthAccount{}) {
		var idxCols int64
		if err := db.Raw(`
			SELECT COUNT(*) FROM information_schema.STATISTICS
			WHERE TABLE_SCHEMA = DATABASE()
			  AND TABLE_NAME = 'user_auth_accounts'
			  AND INDEX_NAME = 'idx_provider_account'
		`).Scan(&idxCols).Error; err != nil {
			return err
		}
		if idxCols > 2 {
			// Ensure user_id stays indexed before dropping legacy 3-column index backing FK
			if !db.Migrator().HasIndex(&entities.UserAuthAccount{}, "idx_user_auth_accounts_user_id") {
				if err := db.Exec(`CREATE INDEX idx_user_auth_accounts_user_id ON user_auth_accounts (user_id)`).Error; err != nil {
					return err
				}
			}
			if err := db.Exec(`DROP INDEX idx_provider_account ON user_auth_accounts`).Error; err != nil {
				return err
			}
		}
		if !db.Migrator().HasIndex(&entities.UserAuthAccount{}, "idx_provider_account") {
			if err := db.Exec(`
				DELETE ua1 FROM user_auth_accounts ua1
				INNER JOIN user_auth_accounts ua2
				  ON ua1.provider = ua2.provider
				 AND ua1.provider_account_id = ua2.provider_account_id
				 AND (ua1.created_at > ua2.created_at OR (ua1.created_at = ua2.created_at AND ua1.id > ua2.id))
			`).Error; err != nil {
				return err
			}
		}
	}

	if db.Migrator().HasTable(&entities.ClassroomEnrollment{}) && !db.Migrator().HasIndex(&entities.ClassroomEnrollment{}, "idx_classroom_student") {
		if err := db.Exec(`
			DELETE ce1 FROM classroom_enrollments ce1
			INNER JOIN classroom_enrollments ce2
			  ON ce1.classroom_id = ce2.classroom_id
			 AND ce1.student_id = ce2.student_id
			 AND (ce1.enrolled_at > ce2.enrolled_at OR (ce1.enrolled_at = ce2.enrolled_at AND ce1.id > ce2.id))
		`).Error; err != nil {
			return err
		}
	}

	if db.Migrator().HasTable(&entities.Order{}) && db.Migrator().HasIndex(&entities.Order{}, "idx_orders_idempotency_key") {
		if err := db.Exec(`DROP INDEX idx_orders_idempotency_key ON orders`).Error; err != nil {
			return err
		}
	}

	// Tutor quota control is turns-only: legacy tokens_used column is no longer read or written.
	if db.Migrator().HasTable(&entities.TutorDailyUsage{}) && db.Migrator().HasColumn(&entities.TutorDailyUsage{}, "tokens_used") {
		if err := db.Migrator().DropColumn(&entities.TutorDailyUsage{}, "tokens_used"); err != nil {
			return err
		}
	}

	return nil
}
