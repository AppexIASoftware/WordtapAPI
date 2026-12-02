package vocabulary

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	vocabCmd "github.com/AppexIASoftware/WordtapAPI/internal/application/features/vocabulary/commands"
	vocabQuery "github.com/AppexIASoftware/WordtapAPI/internal/application/features/vocabulary/queries"
	"github.com/AppexIASoftware/WordtapAPI/internal/interface/api/rest/response"
)

type SM2Router struct {
	listDueHandler *vocabQuery.ListDueReviewsHandler
	recordHandler  *vocabCmd.RecordSM2ReviewHandler
}

func NewSM2Router(
	listDueHandler *vocabQuery.ListDueReviewsHandler,
	recordHandler *vocabCmd.RecordSM2ReviewHandler,
) *SM2Router {
	return &SM2Router{
		listDueHandler: listDueHandler,
		recordHandler:  recordHandler,
	}
}

func (r *SM2Router) RegisterRoutes(v1 *echo.Group, authRequired echo.MiddlewareFunc) {
	group := v1.Group("/vocabulary")
	group.Use(authRequired)
	group.GET("/review-due", r.ListDue)
	group.POST("/review-answer", r.RecordAnswer)
}

func (r *SM2Router) ListDue(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	limit, _ := strconv.Atoi(c.QueryParam("limit"))

	var itemIDs []string
	if rawItems := strings.TrimSpace(c.QueryParam("items")); rawItems != "" {
		for _, part := range strings.Split(rawItems, ",") {
			if id := strings.TrimSpace(part); id != "" {
				itemIDs = append(itemIDs, id)
				if len(itemIDs) >= 50 {
					break
				}
			}
		}
	}

	items, err := r.listDueHandler.Handle(c.Request().Context(), vocabQuery.ListDueReviewsQuery{
		UserID:  userID,
		Limit:   limit,
		ItemIDs: itemIDs,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, "No se pudieron cargar los repasos pendientes.", err)
	}
	return c.JSON(http.StatusOK, map[string]any{"items": items, "count": len(items)})
}

type recordSM2AnswerRequest struct {
	ItemID   string `json:"item_id"`
	ItemKind string `json:"item_kind"`
	Quality  int    `json:"quality"`
}

func (r *SM2Router) RecordAnswer(c *echo.Context) error {
	userID, _ := c.Get("user_id").(string)
	var req recordSM2AnswerRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, http.StatusBadRequest, "Formato de solicitud inválido.", err)
	}

	updated, err := r.recordHandler.Handle(c.Request().Context(), vocabCmd.RecordSM2ReviewCommand{
		UserID:   userID,
		ItemID:   req.ItemID,
		ItemKind: req.ItemKind,
		Quality:  req.Quality,
	})
	if err != nil {
		return response.Error(c, http.StatusBadRequest, err.Error(), err)
	}
	return c.JSON(http.StatusOK, updated)
}
