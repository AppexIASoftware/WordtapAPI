package tutor

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/labstack/echo/v5"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

const maxTurnBytes = 16 * 1024

type Router struct {
	handler         *commands.SendTurnHandler
	welcome         *commands.WelcomeHandler
	speech          *commands.SynthesizeSpeechHandler
	improvements    *commands.SaveImprovementHandler
	quota           *commands.QuotaGuard
	audioScope      func(lang string) string
	voiceAudioScope func(lang, voiceID string) string
}

func NewRouter(handler *commands.SendTurnHandler) *Router {
	return &Router{handler: handler}
}

func (r *Router) WithQuotaGuard(quota *commands.QuotaGuard) *Router {
	r.quota = quota
	return r
}

func (r *Router) WithWelcomeHandler(welcome *commands.WelcomeHandler) *Router {
	r.welcome = welcome
	return r
}

func (r *Router) WithSpeechHandler(speech *commands.SynthesizeSpeechHandler) *Router {
	r.speech = speech
	return r
}

func (r *Router) WithAudioScope(fn func(lang string) string) *Router {
	r.audioScope = fn
	return r
}

func (r *Router) WithVoiceAudioScope(fn func(lang, voiceID string) string) *Router {
	r.voiceAudioScope = fn
	return r
}

func (r *Router) WithImprovementHandler(improvements *commands.SaveImprovementHandler) *Router {
	r.improvements = improvements
	return r
}

func (r *Router) RegisterRoutes(v1 *echo.Group, auth, studentOnly echo.MiddlewareFunc) {
	group := v1.Group("/tutor", auth, studentOnly)
	group.POST("/turns", r.sendTurn)
	if r.welcome != nil {
		group.POST("/welcome", r.sendWelcome)
	}
	if r.speech != nil {
		group.POST("/speech", r.synthesizeSpeech)
	}
	if r.improvements != nil {
		group.POST("/improvements", r.saveImprovement)
	}
	group.GET("/voices", r.listVoices)
	if r.quota != nil {
		group.GET("/quota", r.getQuota)
	}
}

func (r *Router) sendTurn(c *echo.Context) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	cmd, err := decodeTurn(c.Request().Body)
	if err != nil {
		return response.Fail(c, http.StatusBadRequest, "Revisa el mensaje y vuelve a intentar.")
	}
	cmd.UserID = userID
	reply, err := r.handler.Handle(c.Request().Context(), cmd)
	return writeTutorOutcome(c, reply, err)
}

func (r *Router) sendWelcome(c *echo.Context) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	var payload struct {
		Topic string `json:"topic"`
	}
	if err := decodeJSONBody(c.Request().Body, &payload); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Revisa el mensaje y vuelve a intentar.")
	}
	reply, err := r.welcome.Handle(c.Request().Context(), commands.WelcomeCommand{
		UserID: userID,
		Topic:  payload.Topic,
	})
	if err == nil && r.audioScope != nil {
		if scope := r.audioScope(reply.ResponseLang); scope != "" {
			c.Response().Header().Set("X-Tutor-Audio-Scope", scope)
		}
	}
	return writeTutorOutcome(c, reply, err)
}

func (r *Router) getQuota(c *echo.Context) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	status, err := r.quota.InspectQuota(c.Request().Context(), userID)
	if err != nil {
		return response.Fail(c, http.StatusServiceUnavailable, "No se pudo consultar la cuota del tutor.")
	}
	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data":    status,
	})
}

func (r *Router) listVoices(c *echo.Context) error {
	voices := []commands.VoiceOption{}
	if r.speech != nil {
		if catalog := r.speech.Voices(); len(catalog) > 0 {
			voices = catalog
		}
	}
	speechEnabled := len(voices) > 0
	customVoicesEnabled := true
	if r.quota != nil {
		userID, _ := c.Get("user_id").(string)
		if res, err := r.quota.ResolveAccess(c.Request().Context(), userID); err == nil {
			if res.Policy.TTSMode == "native_only" || !res.Tier.Enabled || res.Tier.DailySpeechLimit <= 0 {
				speechEnabled = false
			}
			customVoicesEnabled = res.Tier.Enabled && res.Tier.CustomVoicesEnabled
		}
	}
	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{
			"voices":                voices,
			"speech_enabled":        speechEnabled,
			"custom_voices_enabled": customVoicesEnabled,
		},
	})
}

func (r *Router) saveImprovement(c *echo.Context) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	var payload commands.SaveImprovementCommand
	if err := decodeJSONBody(c.Request().Body, &payload); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Revisa los datos y vuelve a intentar.")
	}
	payload.UserID = userID
	result, err := r.improvements.Handle(c.Request().Context(), payload)
	if err != nil {
		return writeTutorOutcome(c, commands.Reply{}, err)
	}
	return c.JSON(http.StatusOK, map[string]any{"success": true, "data": result})
}

func (r *Router) synthesizeSpeech(c *echo.Context) error {
	userID, err := requireUserID(c)
	if err != nil {
		return err
	}
	var payload struct {
		Text    string `json:"text"`
		Lang    string `json:"lang"`
		VoiceID string `json:"voice_id"`
	}
	if err := decodeJSONBody(c.Request().Body, &payload); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Revisa el mensaje y vuelve a intentar.")
	}
	audio, err := r.speech.Handle(c.Request().Context(), commands.SynthesizeSpeechCommand{
		UserID:  userID,
		Text:    payload.Text,
		Lang:    payload.Lang,
		VoiceID: payload.VoiceID,
	})
	if err != nil {
		return writeTutorOutcome(c, commands.Reply{}, err)
	}
	if audio.Cached {
		c.Response().Header().Set("X-Tutor-Audio-Cache", "hit")
	} else {
		c.Response().Header().Set("X-Tutor-Audio-Cache", "miss")
	}
	var scope string
	if r.voiceAudioScope != nil {
		scope = r.voiceAudioScope(payload.Lang, payload.VoiceID)
	} else if r.audioScope != nil {
		scope = r.audioScope(payload.Lang)
	}
	if scope != "" {
		c.Response().Header().Set("X-Tutor-Audio-Scope", scope)
	}
	c.Response().Header().Set("Cache-Control", "private, max-age=86400")
	return c.Blob(http.StatusOK, audio.ContentType, audio.Data)
}

func requireUserID(c *echo.Context) (string, error) {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return "", response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	return userID, nil
}

func writeTutorOutcome(c *echo.Context, reply commands.Reply, err error) error {
	switch {
	case err == nil:
		return c.JSON(http.StatusOK, map[string]any{"success": true, "data": reply})
	case errors.Is(err, commands.ErrInvalidTurn):
		return response.Fail(c, http.StatusBadRequest, "Revisa el mensaje y vuelve a intentar.")
	case errors.Is(err, commands.ErrTierDisabled):
		return c.JSON(http.StatusForbidden, map[string]any{
			"error": "Tu plan actual no incluye acceso al Tutor IA.",
			"code":  "TUTOR_TIER_DISABLED",
		})
	case errors.Is(err, commands.ErrVoiceNotAllowed):
		return c.JSON(http.StatusForbidden, map[string]any{
			"error": "Tu plan actual no permite cambiar la voz del tutor.",
			"code":  "TUTOR_FEATURE_LOCKED",
		})
	case errors.Is(err, commands.ErrTTSNativeOnly):
		return c.JSON(http.StatusServiceUnavailable, map[string]any{
			"error": "La síntesis de voz en la nube está desactivada por configuración.",
			"code":  "TUTOR_TTS_NATIVE_ONLY",
		})
	case errors.Is(err, commands.ErrGlobalQuotaExhausted):
		return c.JSON(http.StatusTooManyRequests, map[string]any{
			"error": "El tutor alcanzó el límite diario global. Intenta más tarde.",
			"code":  "TUTOR_GLOBAL_LIMIT_REACHED",
		})
	case errors.Is(err, commands.ErrTierQuotaExhausted):
		return c.JSON(http.StatusTooManyRequests, map[string]any{
			"error": "Alcanzaste el límite diario de tu plan en el Tutor IA.",
			"code":  "TUTOR_TIER_LIMIT_REACHED",
		})
	case errors.Is(err, commands.ErrBudget):
		return c.JSON(http.StatusTooManyRequests, map[string]any{
			"error": "Se alcanzó el límite de práctica del tutor por hoy.",
			"code":  "TUTOR_TIER_LIMIT_REACHED",
		})
	default:
		return response.Fail(c, http.StatusServiceUnavailable, "El tutor no está disponible por ahora.")
	}
}

func decodeTurn(body io.Reader) (commands.SendTurnCommand, error) {
	var turn commands.SendTurnCommand
	err := decodeJSONBody(body, &turn)
	return turn, err
}

func decodeJSONBody(body io.Reader, dst any) error {
	data, err := io.ReadAll(io.LimitReader(body, maxTurnBytes+1))
	if err != nil || len(data) > maxTurnBytes {
		return commands.ErrInvalidTurn
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(dst) != nil || decoder.Decode(new(any)) != io.EOF {
		return commands.ErrInvalidTurn
	}
	return nil
}
