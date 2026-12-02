package classroom

type CreateClassroomRequest struct {
	Name                   string   `json:"name"`
	Level                  string   `json:"level"`
	CourseID               *string  `json:"course_id"`
	CourseIDs              []string `json:"course_ids"`
	LessonIDs              []string `json:"lesson_ids"`
	GameIDs                []string `json:"game_ids"`
	WeeklyGoalWords        int      `json:"weekly_goal_words"`
	Description            *string  `json:"description"`
	AutoReinforceEnabled   *bool    `json:"auto_reinforce_enabled"`
	AutoReinforceMinFail   *int     `json:"auto_reinforce_min_fail"`
	AutoReinforceCooldownH *int     `json:"auto_reinforce_cooldown_hours"`
	AutoReinforceGameKey   *string  `json:"auto_reinforce_game_key"`
}

type UpdateClassroomRequest = CreateClassroomRequest
