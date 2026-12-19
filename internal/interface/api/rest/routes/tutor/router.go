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

// @Schema Reply {"properties":{"correction":{"type":"string"},"message":{"type":"string"},"response_lang":{"type":"string"},"session_memory":{"type":"string"}},"title":"Reply","type":"object"}
// @Schema PostTutorTurnsRequest {"type":"object","properties":{"topic":{"type":"string"},"message":{"type":"string"},"summary":{"type":"string"},"history":{"type":"array","items":{"type":"object","properties":{"role":{"type":"string"},"text":{"type":"string"}}}}}}
// @Tags Tutor IA
// @Summary Enviar un mensaje al Tutor IA
// @Description Acceso: sesión Bearer requerida. Estudiante. Implementación: `internal/interface/api/rest/routes/tutor/router.go:sendTurn`.
// @ID post_api_v1_tutor_turns
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostTutorTurnsRequest"}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/Reply"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"503":{"description":"Servicio no disponible.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/tutor/turns [post]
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

// @Tags Tutor IA
// @Summary Generar el saludo inicial del Tutor IA
// @Description Acceso: sesión Bearer requerida. Estudiante. Implementación: `internal/interface/api/rest/routes/tutor/router.go:sendWelcome`.
// @ID post_api_v1_tutor_welcome
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"topic":{"type":"string"}}}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/Reply"},"success":{"type":"boolean"}},"type":"object"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"503":{"description":"Servicio no disponible.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/tutor/welcome [post]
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

// @Schema TutorQuotaStatus {"nullable":true,"properties":{"cloud_voice_enabled":{"type":"boolean"},"custom_voices_enabled":{"type":"boolean"},"enabled":{"type":"boolean"},"max_history_turns":{"type":"integer"},"max_input_chars":{"type":"integer"},"reset_at":{"type":"string"},"tier":{"type":"string"},"turns_remaining":{"type":"integer"},"voice_live_enabled":{"type":"boolean"}},"title":"TutorQuotaStatus","type":"object"}
// @Tags Tutor IA
// @Summary Consultar la cuota diaria del Tutor IA
// @Description Acceso: sesión Bearer requerida. Estudiante. Implementación: `internal/interface/api/rest/routes/tutor/router.go:getQuota`.
// @ID get_api_v1_tutor_quota
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"$ref":"#/components/schemas/TutorQuotaStatus"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"503":{"description":"Servicio no disponible.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/tutor/quota [get]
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

// @Tags Tutor IA
// @Summary Consultar las voces del Tutor IA
// @Description Acceso: sesión Bearer requerida. Estudiante. Implementación: `internal/interface/api/rest/routes/tutor/router.go:listVoices`.
// @ID get_api_v1_tutor_voices
// @Security BearerAuth
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"properties":{"data":{"properties":{"custom_voices_enabled":{"type":"boolean"},"speech_enabled":{"type":"boolean"},"voices":{"items":{"properties":{"id":{},"label":{},"locale":{}},"title":"VoiceOption","type":"object"},"nullable":true,"type":"array"}},"type":"object"},"success":{"type":"boolean"}},"type":"object"}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."}}
// @Router /api/v1/tutor/voices [get]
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
			if res.Policy.TTSMode == "native_only" || !res.Tier.Enabled || !res.Tier.CloudVoiceEnabled {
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

// @Schema PostTutorImprovementsResponse {"properties":{"data":{"nullable":true,"properties":{"already_saved":{"type":"boolean"},"content_bank_item_id":{"type":"string"},"vocabulary_id":{"type":"string"}},"title":"ImprovementResult","type":"object"},"success":{"type":"boolean"}},"type":"object"}
// @Tags Tutor IA
// @Summary Guardar una corrección del Tutor IA
// @Description Acceso: sesión Bearer requerida. Estudiante. Implementación: `internal/interface/api/rest/routes/tutor/router.go:saveImprovement`.
// @ID post_api_v1_tutor_improvements
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"target_text":{"type":"string"},"correction":{"type":"string"},"topic":{"type":"string"}}}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"application/json":{"schema":{"$ref":"#/components/schemas/PostTutorImprovementsResponse"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"503":{"description":"Servicio no disponible.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/tutor/improvements [post]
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

// @Tags Tutor IA
// @Summary Sintetizar audio del Tutor IA
// @Description Acceso: sesión Bearer requerida. Estudiante. Implementación: `internal/interface/api/rest/routes/tutor/router.go:synthesizeSpeech`.
// @ID post_api_v1_tutor_speech
// @Security BearerAuth
// @Request {"required":true,"content":{"application/json":{"schema":{"type":"object","properties":{"text":{"type":"string"},"lang":{"type":"string"},"voice_id":{"type":"string"}}}}}}
// @Responses {"200":{"description":"Operación exitosa.","content":{"audio/mpeg":{"schema":{"type":"string","format":"binary"}}}},"400":{"description":"Solicitud inválida.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}},"401":{"description":"No se pudo autenticar la solicitud."},"403":{"description":"Acceso denegado."},"429":{"description":"Límite de solicitudes alcanzado."},"503":{"description":"Servicio no disponible.","content":{"application/json":{"schema":{"type":"object","properties":{"error":{"type":"string"}}}}}}}
// @Router /api/v1/tutor/speech [post]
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
