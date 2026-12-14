package commands

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/mail"
	"net/url"
	"strconv"
	"strings"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

const (
	maxSettingValueBytes = 16384
	minSettingPriceCents = 100
	maxSettingPriceCents = 10_000_000
)

const (
	SettingKeyMonetizationPlans = "monetization_plans_config"
	SettingKeyMonetizationAdMob = "monetization_admob_config"
)

var allowedPlatformSettingKeys = map[string]bool{
	"contact_email":             true,
	"company_name":              true,
	"support_url":               true,
	"course_min_price_pen":      true,
	SettingKeyMonetizationPlans: true,
	SettingKeyMonetizationAdMob: true,
	access.RBACSettingKey:        true,
	entities.SettingKeySM2Policy:   true,
	entities.SettingKeyTutorPolicy: true,
}

type monetizationPlansPayload struct {
	SubPrice        float64                      `json:"subPrice"`
	SubPriceUsd     float64                      `json:"subPriceUsd,omitempty"`
	ExchangeRatePen float64                      `json:"exchangeRatePen,omitempty"`
	TrialDays       int                          `json:"trialDays"`
	FreeLives       int                          `json:"freeLives"`
	CourseMin       float64                      `json:"courseMin"`
	CourseMax       float64                      `json:"courseMax"`
	TeacherSplit    int                          `json:"teacherSplit"`
	PlatformSplit   int                          `json:"platformSplit"`
	Currency        string                       `json:"currency,omitempty"`
	Gateways        map[string]map[string]string `json:"gateways,omitempty"`
}

type monetizationAdMobPayload struct {
	InterstitialFreq int  `json:"interstitialFreq"`
	BannersEnabled   bool `json:"bannersEnabled"`
	RewardedEnabled  bool `json:"rewardedEnabled"`
}

func decodeStrictJSON(raw string, dst any) error {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("unexpected trailing json")
	}
	return nil
}

func priceToCentsBounded(val float64, minCents, maxCents int) (int, bool) {
	if math.IsNaN(val) || math.IsInf(val, 0) || val <= 0 || val > float64(maxCents)/100.0 {
		return 0, false
	}
	cents := int(math.Round(val * 100))
	if cents < minCents || cents > maxCents {
		return 0, false
	}
	return cents, true
}

type SetPlatformSettingCommand struct {
	Key   string
	Value string
}

type SetPlatformSettingHandler struct {
	repo repositories.PlatformSettingRepository
}

func NewSetPlatformSettingHandler(repo repositories.PlatformSettingRepository) *SetPlatformSettingHandler {
	return &SetPlatformSettingHandler{repo: repo}
}

func (h *SetPlatformSettingHandler) Handle(ctx context.Context, cmd SetPlatformSettingCommand) error {
	key := strings.TrimSpace(cmd.Key)
	if key == "" {
		return apperrors.New("La clave de configuración es obligatoria.")
	}
	if !allowedPlatformSettingKeys[key] {
		return apperrors.New("Clave de configuración no permitida.")
	}

	val := strings.TrimSpace(cmd.Value)
	if len(val) > maxSettingValueBytes {
		return apperrors.New("El valor de configuración excede el límite permitido.")
	}

	switch key {
	case "contact_email":
		addr, err := mail.ParseAddress(val)
		if val == "" || err != nil || addr.Address != val {
			return apperrors.New("El correo de contacto institucional es obligatorio y debe ser válido.")
		}
	case "company_name":
		if val == "" {
			return apperrors.New("El nombre de la empresa es obligatorio.")
		}
	case "support_url":
		parsed, err := url.Parse(val)
		if val == "" || err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return apperrors.New("El enlace de ayuda es obligatorio y debe ser una URL válida (http/https).")
		}
	}

	if key == access.RBACSettingKey && val != "" {
		var overrides map[string]map[string]bool
		if err := json.Unmarshal([]byte(val), &overrides); err != nil {
			return apperrors.New("El formato de la matriz de permisos no es válido.")
		}
	}

	if key == SettingKeyMonetizationPlans {
		normalizedVal, minCents, err := normalizeMonetizationPlansSetting(val)
		if err != nil {
			return err
		}
		val = normalizedVal
		if err := h.repo.Set(ctx, "course_min_price_pen", strconv.Itoa(minCents)); err != nil {
			return err
		}
	}

	if key == SettingKeyMonetizationAdMob {
		var admob monetizationAdMobPayload
		if err := decodeStrictJSON(val, &admob); err != nil || admob.InterstitialFreq < 1 {
			return apperrors.New("La frecuencia de anuncios intersticiales debe ser al menos 1.")
		}
	}

	if key == "course_min_price_pen" {
		minCents, err := strconv.Atoi(val)
		if err != nil || minCents < minSettingPriceCents || minCents > maxSettingPriceCents {
			return apperrors.New("El precio mínimo en céntimos PEN debe ser válido.")
		}
	}

	if key == entities.SettingKeySM2Policy {
		var policy entities.SM2Policy
		if err := decodeStrictJSON(val, &policy); err != nil {
			return apperrors.New("El formato de configuración de repaso SM-2 no es válido.")
		}
		validated, err := entities.ValidateSM2Policy(policy)
		if err != nil {
			return apperrors.New(err.Error())
		}
		normalized, err := json.Marshal(validated)
		if err != nil {
			return err
		}
		val = string(normalized)
	}

	if key == entities.SettingKeyTutorPolicy {
		var policy entities.TutorPolicy
		if err := decodeStrictJSON(val, &policy); err != nil {
			return apperrors.New("El formato de configuración de Tutor IA no es válido.")
		}
		validated, err := entities.ValidateTutorPolicy(policy)
		if err != nil {
			return apperrors.New(err.Error())
		}
		normalized, err := json.Marshal(validated)
		if err != nil {
			return err
		}
		val = string(normalized)
	}

	return h.repo.Set(ctx, key, val)
}

func normalizeMonetizationPlansSetting(raw string) (string, int, error) {
	var cfg monetizationPlansPayload
	if err := decodeStrictJSON(raw, &cfg); err != nil {
		return "", 0, apperrors.New("El formato de la configuración de planes no es válido.")
	}
	if cfg.Currency != "" && !strings.EqualFold(strings.TrimSpace(cfg.Currency), entities.CurrencyPEN) {
		return "", 0, apperrors.New("La moneda de la plataforma debe ser PEN (Soles).")
	}
	subCents, okSub := priceToCentsBounded(cfg.SubPrice, minSettingPriceCents, maxSettingPriceCents)
	minCents, okMin := priceToCentsBounded(cfg.CourseMin, minSettingPriceCents, maxSettingPriceCents)
	maxCents, okMax := priceToCentsBounded(cfg.CourseMax, minSettingPriceCents, maxSettingPriceCents)
	if !okSub || !okMin || !okMax || maxCents < minCents || subCents <= 0 {
		return "", 0, apperrors.New("Los precios de suscripción y límites de curso en Soles deben ser válidos.")
	}
	if cfg.SubPriceUsd != 0 {
		if _, okUsd := priceToCentsBounded(cfg.SubPriceUsd, minSettingPriceCents, maxSettingPriceCents); !okUsd {
			return "", 0, apperrors.New("El precio de suscripción en USD debe ser válido.")
		}
	}
	if cfg.ExchangeRatePen != 0 && (math.IsNaN(cfg.ExchangeRatePen) || math.IsInf(cfg.ExchangeRatePen, 0) || cfg.ExchangeRatePen < 0.5 || cfg.ExchangeRatePen > 50) {
		return "", 0, apperrors.New("El tipo de cambio referencial PEN/USD debe estar entre 0.50 y 50.00.")
	}
	if cfg.TeacherSplit < 0 || cfg.PlatformSplit < 0 || cfg.TeacherSplit+cfg.PlatformSplit != 100 {
		return "", 0, apperrors.New("La distribución entre docente y plataforma debe sumar exactamente 100%.")
	}
	cfg.Currency = entities.CurrencyPEN
	if cfg.Gateways != nil {
		pp := map[string]string{
			"mode":     "subscriptions",
			"currency": entities.CurrencyUSD,
		}
		if existing, ok := cfg.Gateways["paypal"]; ok {
			if m := strings.TrimSpace(existing["mode"]); m != "" {
				pp["mode"] = m
			}
			if cur := strings.TrimSpace(existing["currency"]); cur != "" {
				pp["currency"] = cur
			}
		}
		cfg.Gateways = map[string]map[string]string{"paypal": pp}
	}
	normalized, err := json.Marshal(cfg)
	if err != nil {
		return "", 0, err
	}
	return string(normalized), minCents, nil
}
