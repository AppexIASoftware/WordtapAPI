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
	handler    *commands.SendTurnHandler
	welcome    *commands.WelcomeHandler
	speech     *commands.SynthesizeSpeechHandler
	audioScope func(lang string) string
}

func NewRouter(handler *commands.SendTurnHandler) *Router {
	return &Router{handler: handler}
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

func (r *Router) RegisterRoutes(v1 *echo.Group, auth, studentOnly echo.MiddlewareFunc) {
	group := v1.Group("/tutor", auth, studentOnly)
	group.POST("/turns", r.sendTurn)
	if r.welcome != nil {
		group.POST("/welcome", r.sendWelcome)
	}
	if r.speech != nil {
		group.POST("/speech", r.synthesizeSpeech)
	}
}

func (r *Router) sendTurn(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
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
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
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

func (r *Router) synthesizeSpeech(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	if userID == "" {
		return response.Fail(c, http.StatusUnauthorized, "Sesión no válida.")
	}
	var payload struct {
		Text string `json:"text"`
		Lang string `json:"lang"`
	}
	if err := decodeJSONBody(c.Request().Body, &payload); err != nil {
		return response.Fail(c, http.StatusBadRequest, "Revisa el mensaje y vuelve a intentar.")
	}
	audio, err := r.speech.Handle(c.Request().Context(), commands.SynthesizeSpeechCommand{
		UserID: userID,
		Text:   payload.Text,
		Lang:   payload.Lang,
	})
	if err != nil {
		return writeTutorOutcome(c, commands.Reply{}, err)
	}
	if audio.Cached {
		c.Response().Header().Set("X-Tutor-Audio-Cache", "hit")
	} else {
		c.Response().Header().Set("X-Tutor-Audio-Cache", "miss")
	}
	if r.audioScope != nil {
		if scope := r.audioScope(payload.Lang); scope != "" {
			c.Response().Header().Set("X-Tutor-Audio-Scope", scope)
		}
	}
	c.Response().Header().Set("Cache-Control", "private, max-age=86400")
	return c.Blob(http.StatusOK, audio.ContentType, audio.Data)
}

func writeTutorOutcome(c *echo.Context, reply commands.Reply, err error) error {
	switch {
	case err == nil:
		return c.JSON(http.StatusOK, map[string]any{"success": true, "data": reply})
	case errors.Is(err, commands.ErrInvalidTurn):
		return response.Fail(c, http.StatusBadRequest, "Revisa el mensaje y vuelve a intentar.")
	case errors.Is(err, commands.ErrBudget):
		return response.Fail(c, http.StatusTooManyRequests, "Se alcanzó el límite de práctica del tutor por hoy.")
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
