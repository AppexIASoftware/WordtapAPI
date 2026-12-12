package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// ErrGameOutOfSequence is returned when a required lesson game is completed before an earlier required game.
var ErrGameOutOfSequence = errors.New("required game completed out of sequence")

// UserRepository defines the persistence contract for users, OAuth accounts, and sessions.
type UserRepository interface {
	FindByID(ctx context.Context, id string) (*entities.User, error)
	FindByEmail(ctx context.Context, email string) (*entities.User, error)
	FindAuthAccount(ctx context.Context, provider, providerAccountID string) (*entities.UserAuthAccount, error)
	CreateWithInitialState(ctx context.Context, user *entities.User, authAccount *entities.UserAuthAccount) error
	CreateAuthAccount(ctx context.Context, authAccount *entities.UserAuthAccount) error
	CreateSession(ctx context.Context, session *entities.UserSession) error
	FindSessionByTokenHash(ctx context.Context, tokenHash string) (*entities.UserSession, error)
	RotateSession(ctx context.Context, oldTokenHash string, newSession *entities.UserSession) (bool, error)
	RevokeSession(ctx context.Context, tokenHash string) error
	RevokeAllSessions(ctx context.Context, userID string) error
	UpdateUser(ctx context.Context, user *entities.User) error
	ListUserIDs(ctx context.Context, role *entities.UserRole, learningLevel *string) ([]string, error)
}

// StaffRepository defines persistence operations for staff directory & role management.
type StaffRepository interface {
	FindByID(ctx context.Context, id string) (*entities.User, error)
	FindByEmail(ctx context.Context, email string) (*entities.User, error)
	CreateWithInitialState(ctx context.Context, user *entities.User, authAccount *entities.UserAuthAccount) error
	UpdateUser(ctx context.Context, user *entities.User) error
	RevokeAllSessions(ctx context.Context, userID string) error
	ListStaff(ctx context.Context) ([]entities.User, error)
	DeleteUser(ctx context.Context, userID string) error
}

// RecordProgressParams defines the parameters for recording game completion progress.
type RecordProgressParams struct {
	UserID         string
	LessonID       string
	TeacherGameID  string
	ClassroomID    string
	StarsEarned    int
	WordsPracticed int
}

// RecordProgressResult holds the updated progress state after game completion.
type RecordProgressResult struct {
	LessonCompleted   bool `json:"lesson_completed"`
	StarsEarned       int  `json:"stars_earned"`
	PointsEarned      int  `json:"points_earned"`
	TotalStars        int  `json:"total_stars"`
	TotalPoints       int  `json:"total_points"`
	CurrentStreakDays int  `json:"current_streak_days"`
	WordsLearned      int  `json:"words_learned"`
	LessonsCompleted  int  `json:"lessons_completed"`
	GamesCompleted    int  `json:"games_completed"`
}

// Lives contexts: where a life deduction happens. The server uses them to apply exemptions.
const (
	LivesContextGlobal    = "global"
	LivesContextCourse    = "course"
	LivesContextClassroom = "classroom"
)

// DeductLifeParams identifies a life deduction and its gameplay context.
type DeductLifeParams struct {
	UserID        string
	Context       string
	LessonID      string
	CourseID      string
	ClassroomID   string
	TeacherGameID string
}

// LivesState is the authoritative daily-lives balance and play decision for a context.
type LivesState struct {
	Stats        *entities.UserLearningStats
	CanPlay      bool
	DeductsLives bool
	NextResetAt  time.Time
}

// UserLearningStatsRepository defines operations for student telemetry, lives, and streaks.
type UserLearningStatsRepository interface {
	GetLearningStats(ctx context.Context, userID string) (*entities.UserLearningStats, error)
	DeductUserLife(ctx context.Context, params DeductLifeParams) (*entities.UserLearningStats, error)
	GetLivesState(ctx context.Context, params DeductLifeParams) (*LivesState, error)
	RecordGameVictory(ctx context.Context, params RecordProgressParams) (*RecordProgressResult, error)
	GetCompletedLessonIDs(ctx context.Context, userID string) ([]string, error)
	GetCompletedGameIDs(ctx context.Context, userID string) ([]string, error)
}
