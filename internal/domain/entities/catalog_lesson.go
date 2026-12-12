package entities

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ContentStatus defines publication statuses.
type ContentStatus string

const CurrencyPEN = "PEN"

const (
	ContentStatusDraft     ContentStatus = "draft"
	ContentStatusInReview  ContentStatus = "in_review"
	ContentStatusPublished ContentStatus = "published"
	ContentStatusArchived  ContentStatus = "archived"
	// ContentStatusSnapshot marks an internal baseline copy used only to diff
	// later draft submissions; it is never listed or served to students.
	ContentStatusSnapshot ContentStatus = "snapshot"
)

// LessonContentType defines lesson step content types.
type LessonContentType string

const (
	LessonContentTypeWord     LessonContentType = "word"
	LessonContentTypePhrase   LessonContentType = "phrase"
	LessonContentTypeGrammar  LessonContentType = "grammar"
	LessonContentTypeTip      LessonContentType = "tip"
	LessonContentTypeExercise LessonContentType = "exercise"
)

// ContentCategory groups lessons and vocabulary by topic.
type ContentCategory struct {
	ID          string    `gorm:"type:varchar(36);primaryKey" json:"id"`
	Name        string    `gorm:"type:varchar(100);uniqueIndex;not null" json:"name"`
	Slug        string    `gorm:"type:varchar(120);uniqueIndex;not null" json:"slug"`
	Description *string   `gorm:"type:text" json:"description"`
	IsActive    bool      `gorm:"default:true;not null" json:"is_active"`
	CreatedAt   time.Time `json:"created_at"`
}

func (c *ContentCategory) BeforeCreate(tx *gorm.DB) error {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	return nil
}

// Course represents a learning plan.
type Course struct {
	ID             string        `gorm:"type:varchar(36);primaryKey" json:"id"`
	Title          string        `gorm:"type:varchar(180);not null" json:"title"`
	Slug           string        `gorm:"type:varchar(200);uniqueIndex;not null" json:"slug"`
	Description    *string       `gorm:"type:text" json:"description"`
	AccessTier     AccessTier    `gorm:"type:varchar(20);default:'free';not null" json:"access_tier"`
	PriceCents     int           `gorm:"default:1999;not null" json:"price_cents"`
	Currency       string        `gorm:"type:char(3);default:'PEN';not null" json:"currency"`
	Level          string        `gorm:"type:varchar(30);default:'beginner';not null" json:"level"`
	Status         ContentStatus `gorm:"type:varchar(20);default:'draft';not null" json:"status"`
	OwnerType      OwnerType     `gorm:"type:varchar(20);default:'teacher';not null;index" json:"owner_type"`
	SortOrder      int           `gorm:"default:0;not null" json:"sort_order"`
	CoverImageURL  *string       `gorm:"type:text" json:"cover_image_url"`
	CategoryID     *string       `gorm:"type:varchar(36);index" json:"category_id"`
	SourceLang     string        `gorm:"type:varchar(10);default:'es';not null" json:"source_lang"`
	TargetLang     string        `gorm:"type:varchar(10);default:'en';not null" json:"target_lang"`
	CreatedBy      *string       `gorm:"type:varchar(36);index" json:"created_by"`
	OriginCourseID *string       `gorm:"type:varchar(36);index" json:"origin_course_id,omitempty"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`

	Author     *User            `gorm:"foreignKey:CreatedBy;constraint:OnDelete:SET NULL" json:"author,omitempty"`
	Category   *ContentCategory `gorm:"foreignKey:CategoryID;constraint:OnDelete:SET NULL" json:"category,omitempty"`
	Lessons    []Lesson         `gorm:"foreignKey:CourseID;constraint:OnDelete:CASCADE" json:"lessons,omitempty"`
	WordsCount int              `gorm:"-" json:"-"`
	// HasPendingDraft indicates a draft clone with unpublished content changes exists.
	HasPendingDraft bool `gorm:"-" json:"has_pending_draft,omitempty"`
}

func (c *Course) BeforeCreate(tx *gorm.DB) error {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	if c.Currency == "" {
		c.Currency = CurrencyPEN
	}
	if c.SourceLang == "" {
		c.SourceLang = "es"
	}
	if c.TargetLang == "" {
		c.TargetLang = "en"
	}
	return nil
}

// Lesson represents an individual lesson in a course.
type Lesson struct {
	ID               string        `gorm:"type:varchar(36);primaryKey" json:"id"`
	CourseID         string        `gorm:"type:varchar(36);not null;index:idx_lessons_course_order,priority:1" json:"course_id"`
	CategoryID       *string       `gorm:"type:varchar(36);index" json:"category_id"`
	Title            string        `gorm:"type:varchar(180);not null" json:"title"`
	Slug             string        `gorm:"type:varchar(200);uniqueIndex;not null" json:"slug"`
	Description      *string       `gorm:"type:text" json:"description"`
	AccessTier       AccessTier    `gorm:"type:varchar(20);default:'free';not null;index:idx_lessons_status_tier,priority:2" json:"access_tier"`
	Status           ContentStatus `gorm:"type:varchar(20);default:'draft';not null;index:idx_lessons_status_tier,priority:1" json:"status"`
	SortOrder        int           `gorm:"default:0;not null;index:idx_lessons_course_order,priority:2" json:"sort_order"`
	OriginLessonID   *string       `gorm:"type:varchar(36);index" json:"origin_lesson_id,omitempty"`
	EstimatedMinutes *int          `json:"estimated_minutes"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`

	Course           *Course          `gorm:"foreignKey:CourseID;constraint:OnDelete:CASCADE" json:"course,omitempty"`
	Category         *ContentCategory `gorm:"foreignKey:CategoryID;constraint:OnDelete:SET NULL" json:"category,omitempty"`
	Items            []LessonItem     `gorm:"foreignKey:LessonID;constraint:OnDelete:CASCADE" json:"items,omitempty"`
	WordsCount       int              `gorm:"-" json:"-"`
	LinkedGamesCount int              `gorm:"-" json:"-"`
}

func (l *Lesson) BeforeCreate(tx *gorm.DB) error {
	if l.ID == "" {
		l.ID = uuid.NewString()
	}
	return nil
}

// LessonItem represents a card or step within a lesson.
type LessonItem struct {
	ID                string            `gorm:"type:varchar(36);primaryKey" json:"id"`
	LessonID          string            `gorm:"type:varchar(36);not null;index:idx_items_lesson_order,priority:1" json:"lesson_id"`
	ContentBankItemID *string           `gorm:"type:varchar(36);index" json:"content_bank_item_id"`
	ItemType          LessonContentType `gorm:"type:varchar(20);not null" json:"item_type"`
	ContentText       *string           `gorm:"type:text" json:"content_text"`
	SortOrder         int               `gorm:"default:0;not null;index:idx_items_lesson_order,priority:2" json:"sort_order"`
	OriginItemID      *string           `gorm:"type:varchar(36);index" json:"origin_item_id,omitempty"`
	IsRequired        bool              `gorm:"default:true;not null" json:"is_required"`

	Lesson          *Lesson          `gorm:"foreignKey:LessonID;constraint:OnDelete:CASCADE" json:"lesson,omitempty"`
	ContentBankItem *ContentBankItem `gorm:"foreignKey:ContentBankItemID;constraint:OnDelete:SET NULL" json:"content_bank_item,omitempty"`
}

func (li *LessonItem) BeforeCreate(tx *gorm.DB) error {
	if li.ID == "" {
		li.ID = uuid.NewString()
	}
	return nil
}

// CourseReviewStatus defines course review states.
type CourseReviewStatus string

const (
	CourseReviewStatusPending          CourseReviewStatus = "pending"
	CourseReviewStatusChangesRequested CourseReviewStatus = "changes_requested"
	CourseReviewStatusApproved         CourseReviewStatus = "approved"
	CourseReviewStatusRejected         CourseReviewStatus = "rejected"
	CourseReviewStatusWithdrawn        CourseReviewStatus = "withdrawn"
)

// CourseReviewRequest represents a publication review request.
type CourseReviewRequest struct {
	ID              string             `gorm:"type:varchar(36);primaryKey" json:"id"`
	CourseID        string             `gorm:"type:varchar(36);not null;index" json:"course_id"`
	InstructorID    string             `gorm:"type:varchar(36);not null;index" json:"instructor_id"`
	ReviewerAdminID *string            `gorm:"type:varchar(36);index" json:"reviewer_admin_id"`
	Status          CourseReviewStatus `gorm:"type:varchar(20);default:'pending';not null;index" json:"status"`
	FeedbackNotes   *string            `gorm:"type:text" json:"feedback_notes"`
	DiffSummary     string             `gorm:"type:text;not null" json:"diff_summary"`
	DraftCourseID   *string            `gorm:"type:varchar(36);index" json:"draft_course_id,omitempty"`
	ChangeSummary   *string            `gorm:"type:text" json:"change_summary"`
	SubmittedAt     time.Time          `json:"submitted_at"`
	ReviewedAt      *time.Time         `json:"reviewed_at"`

	Course        *Course `gorm:"foreignKey:CourseID;constraint:OnDelete:CASCADE" json:"course,omitempty"`
	Instructor    *User   `gorm:"foreignKey:InstructorID;constraint:OnDelete:CASCADE" json:"instructor,omitempty"`
	ReviewerAdmin *User   `gorm:"foreignKey:ReviewerAdminID;constraint:OnDelete:SET NULL" json:"reviewer_admin,omitempty"`
}

func (crr *CourseReviewRequest) BeforeCreate(tx *gorm.DB) error {
	if crr.ID == "" {
		crr.ID = uuid.NewString()
	}
	if crr.DiffSummary == "" {
		crr.DiffSummary = "{}"
	}
	if crr.SubmittedAt.IsZero() {
		crr.SubmittedAt = time.Now()
	}
	return nil
}
