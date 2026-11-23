package entities

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
)

// SettingKeySM2Policy stores platform-wide spaced repetition & reminder defaults in platform_settings.
const SettingKeySM2Policy = "sm2_policy_config"

// SM2Policy holds global spaced-repetition algorithm bounds and automated reminder defaults.
type SM2Policy struct {
	InitialEaseFactor     float64 `json:"initial_ease_factor"`
	MinEaseFactor         float64 `json:"min_ease_factor"`
	FirstIntervalDays     int     `json:"first_interval_days"`
	SecondIntervalDays    int     `json:"second_interval_days"`
	CriticalFailThreshold int     `json:"critical_fail_threshold"`
	AutoReminderEnabled   bool    `json:"auto_reminder_enabled"`
	AutoReminderMinDue    int     `json:"auto_reminder_min_due"`
	AutoReminderCooldownH int     `json:"auto_reminder_cooldown_hours"`
}

// DefaultSM2Policy returns the baseline spaced-repetition configuration.
func DefaultSM2Policy() SM2Policy {
	return SM2Policy{
		InitialEaseFactor:     2.50,
		MinEaseFactor:         1.30,
		FirstIntervalDays:     1,
		SecondIntervalDays:    6,
		CriticalFailThreshold: 40,
		AutoReminderEnabled:   true,
		AutoReminderMinDue:    3,
		AutoReminderCooldownH: 24,
	}
}

// Normalized clamps any unset or out-of-range fields back to safe runtime defaults.
func (p SM2Policy) Normalized() SM2Policy {
	def := DefaultSM2Policy()
	if math.IsNaN(p.InitialEaseFactor) || math.IsInf(p.InitialEaseFactor, 0) || p.InitialEaseFactor < 1.50 || p.InitialEaseFactor > 3.00 {
		p.InitialEaseFactor = def.InitialEaseFactor
	}
	if math.IsNaN(p.MinEaseFactor) || math.IsInf(p.MinEaseFactor, 0) || p.MinEaseFactor < 1.10 || p.MinEaseFactor > 2.00 {
		p.MinEaseFactor = def.MinEaseFactor
	}
	if p.MinEaseFactor > p.InitialEaseFactor {
		p.MinEaseFactor = def.MinEaseFactor
	}
	if p.FirstIntervalDays < 1 || p.FirstIntervalDays > 7 {
		p.FirstIntervalDays = def.FirstIntervalDays
	}
	if p.SecondIntervalDays < p.FirstIntervalDays || p.SecondIntervalDays > 30 {
		p.SecondIntervalDays = def.SecondIntervalDays
	}
	if p.CriticalFailThreshold < 10 || p.CriticalFailThreshold > 90 {
		p.CriticalFailThreshold = def.CriticalFailThreshold
	}
	if p.AutoReminderMinDue < 1 || p.AutoReminderMinDue > 50 {
		p.AutoReminderMinDue = def.AutoReminderMinDue
	}
	if p.AutoReminderCooldownH < 6 || p.AutoReminderCooldownH > 168 {
		p.AutoReminderCooldownH = def.AutoReminderCooldownH
	}
	return p
}

// ValidateSM2Policy enforces strict boundaries when updating platform settings from Studio.
func ValidateSM2Policy(p SM2Policy) (SM2Policy, error) {
	if math.IsNaN(p.InitialEaseFactor) || math.IsInf(p.InitialEaseFactor, 0) || p.InitialEaseFactor < 1.5 || p.InitialEaseFactor > 3.0 {
		return p, errors.New("la facilidad inicial debe estar entre 1.5 y 3.0")
	}
	if math.IsNaN(p.MinEaseFactor) || math.IsInf(p.MinEaseFactor, 0) || p.MinEaseFactor < 1.1 || p.MinEaseFactor > 2.0 {
		return p, errors.New("la facilidad mínima debe estar entre 1.1 y 2.0")
	}
	if p.MinEaseFactor > p.InitialEaseFactor {
		return p, errors.New("la facilidad mínima no puede superar a la inicial")
	}
	if p.FirstIntervalDays < 1 || p.FirstIntervalDays > 7 {
		return p, errors.New("el primer intervalo debe estar entre 1 y 7 días")
	}
	if p.SecondIntervalDays < p.FirstIntervalDays || p.SecondIntervalDays > 30 {
		return p, errors.New("el segundo intervalo debe estar entre el primer intervalo y 30 días")
	}
	if p.CriticalFailThreshold < 10 || p.CriticalFailThreshold > 90 {
		return p, errors.New("el umbral de fallo crítico debe estar entre 10% y 90%")
	}
	if p.AutoReminderMinDue < 1 || p.AutoReminderMinDue > 50 {
		return p, errors.New("el mínimo de palabras para recordatorio debe estar entre 1 y 50")
	}
	if p.AutoReminderCooldownH < 6 || p.AutoReminderCooldownH > 168 {
		return p, errors.New("la frecuencia de recordatorios debe estar entre 6 y 168 horas")
	}
	p.InitialEaseFactor = math.Round(p.InitialEaseFactor*100) / 100
	p.MinEaseFactor = math.Round(p.MinEaseFactor*100) / 100
	return p, nil
}

// ParseSM2PolicyJSON decodes JSON policy falling back to defaults if empty or malformed.
func ParseSM2PolicyJSON(raw string) SM2Policy {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultSM2Policy()
	}
	var p SM2Policy
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return DefaultSM2Policy()
	}
	return p.Normalized()
}
