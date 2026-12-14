package entities

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AuditLog bitácora de auditoría para trazabilidad de cambios administrativos.
type AuditLog struct {
	ID          string    `gorm:"type:varchar(36);primaryKey" json:"id"`
	ActorUserID *string   `gorm:"type:varchar(36);index" json:"actor_user_id"`
	Action      string    `gorm:"type:varchar(100);not null" json:"action"`
	EntityType  string    `gorm:"type:varchar(80);not null" json:"entity_type"`
	EntityID    *string   `gorm:"type:varchar(36);index" json:"entity_id"`
	Changes     string    `gorm:"type:json" json:"changes"`
	IPAddress   *string   `gorm:"type:varchar(45)" json:"ip_address"`
	CreatedAt   time.Time `json:"created_at"`

	ActorUser *User `gorm:"foreignKey:ActorUserID;constraint:OnDelete:SET NULL" json:"actor_user,omitempty"`
}

func (al *AuditLog) BeforeCreate(tx *gorm.DB) error {
	if al.ID == "" {
		al.ID = uuid.NewString()
	}
	return nil
}

// ContentReport almacena incidencias o errores en palabras y preguntas reportados por alumnos.
type ContentReport struct {
	ID             string     `gorm:"type:varchar(36);primaryKey" json:"id"`
	ReporterUserID *string    `gorm:"type:varchar(36);index" json:"reporter_user_id"`
	LessonID       *string    `gorm:"type:varchar(36);index" json:"lesson_id"`
	GameQuestionID *string    `gorm:"type:varchar(36);index" json:"game_question_id"`
	GameID         *string    `gorm:"type:varchar(36);index" json:"game_id"`
	ClassroomID    *string    `gorm:"type:varchar(36);index" json:"classroom_id"`
	Reason         string     `gorm:"type:varchar(120);not null" json:"reason"`
	Description    *string    `gorm:"type:text" json:"description"`
	Status         string     `gorm:"type:varchar(30);default:'open';not null" json:"status"`
	ResolvedBy     *string    `gorm:"type:varchar(36);index" json:"resolved_by"`
	ResolvedAt     *time.Time `json:"resolved_at"`
	CreatedAt      time.Time  `json:"created_at"`

	ReporterUser *User   `gorm:"foreignKey:ReporterUserID;constraint:OnDelete:SET NULL" json:"reporter_user,omitempty"`
	Lesson       *Lesson `gorm:"foreignKey:LessonID;constraint:OnDelete:SET NULL" json:"lesson,omitempty"`
	Game         *TeacherGame `gorm:"foreignKey:GameID;constraint:OnDelete:SET NULL" json:"game,omitempty"`
	Classroom    *Classroom   `gorm:"foreignKey:ClassroomID;constraint:OnDelete:SET NULL" json:"classroom,omitempty"`
}

func (cr *ContentReport) BeforeCreate(tx *gorm.DB) error {
	if cr.ID == "" {
		cr.ID = uuid.NewString()
	}
	return nil
}
