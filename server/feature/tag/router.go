package tag

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/feature/auth/authmiddleware"
	"github.com/sbondCo/Watcharr/router"
	"github.com/sbondCo/Watcharr/util"
)

type Router struct {
	br      *router.BaseRouter
	service *Service
}

func NewRouter(br *router.BaseRouter, service *Service) *Router {
	return &Router{
		br,
		service,
	}
}

func (r *Router) AddRoutes() {
	tag := r.br.Router.Group("/tag").Use(authmiddleware.AuthRequired(r.br.Cfg))

	tag.GET("", r.GetTags)
	tag.GET(":id/suggestion-options", r.GetSuggestionOptions)
	tag.GET(":id/candidates", router.PaginatedRequest(true), r.GetCandidates)
	tag.GET(":id", r.GetTag)
	tag.POST("", r.CreateTag)
	tag.POST(":id/watched", r.BulkAddWatched)
	tag.PUT("order", r.ReorderTags)
	tag.PUT(":id", r.UpdateTag)
	tag.DELETE(":id", r.DeleteTag)
}

func (r *Router) GetSuggestionOptions(c *gin.Context) {
	userID := c.MustGet("userId").(uint)
	tagID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: "invalid tag id"})
		return
	}
	response, err := r.service.getSuggestionOptions(userID, uint(tagID), suggestionKind(c.DefaultQuery("kind", string(suggestionKindAll))))
	if err != nil {
		c.JSON(http.StatusBadGateway, router.ErrorResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, response)
}

func (r *Router) GetCandidates(c *gin.Context) {
	userID := c.MustGet("userId").(uint)
	tagID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: "invalid tag id"})
		return
	}
	criterionID := 0
	if criterion := c.Query("criterionId"); criterion != "" {
		criterionID, err = strconv.Atoi(criterion)
		if err != nil {
			c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: "invalid suggestion criterion"})
			return
		}
	}
	response, err := r.service.GetCandidates(
		userID,
		uint(tagID),
		suggestionKind(c.DefaultQuery("kind", string(suggestionKindAll))),
		criterionID,
		c.Query("criterion"),
		c.Query("language"),
		c.Query("q"),
		c.MustGet("paginationParams").(util.PaginationParams),
	)
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, response)
}

func (r *Router) BulkAddWatched(c *gin.Context) {
	userID := c.MustGet("userId").(uint)
	tagID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: "invalid tag id"})
		return
	}
	var request domain.TagBulkAddRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	added, err := r.service.BulkAddWatched(userID, uint(tagID), request.WatchedIDs)
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, domain.TagBulkAddResponse{Added: added})
}

// Get all of our tags.
func (r *Router) GetTags(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	tags, err := r.service.GetTags(userId)
	if err != nil {
		c.JSON(http.StatusInternalServerError, router.ErrorResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, tags)
}

// Get a tag details.
func (r *Router) GetTag(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		slog.Error("getTag route failed to convert id param to int", "error", err)
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: "invalid id"})
		return
	}
	tags, err := r.service.GetTag(userId, uint(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, router.ErrorResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, tags)
}

// Create a tag.
func (r *Router) CreateTag(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	var tr domain.TagAddRequest
	err := c.ShouldBindJSON(&tr)
	if err == nil {
		response, err := r.service.Add(userId, tr)
		if err != nil {
			c.JSON(http.StatusInternalServerError, router.ErrorResponse{Error: err.Error()})
			return
		}
		c.JSON(http.StatusOK, response)
		return
	}
	c.AbortWithStatusJSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
}

func (r *Router) UpdateTag(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(400)
		slog.Error("tag update rote: failed to process tag id.", "error", err.Error(), "id", c.Param("id"))
		return
	}
	var tr domain.TagAddRequest
	err = c.ShouldBindJSON(&tr)
	if err == nil {
		err := r.service.Update(userId, uint(id), tr)
		if err != nil {
			c.JSON(http.StatusInternalServerError, router.ErrorResponse{Error: err.Error()})
			return
		}
		c.Status(http.StatusOK)
		return
	}
	c.AbortWithStatusJSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
}

func (r *Router) ReorderTags(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	var tr domain.TagOrderRequest
	if err := c.ShouldBindJSON(&tr); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	if err := r.service.ReorderTags(userId, tr.TagIDs); err != nil {
		c.JSON(http.StatusInternalServerError, router.ErrorResponse{Error: err.Error()})
		return
	}
	c.Status(http.StatusOK)
}

func (r *Router) DeleteTag(c *gin.Context) {
	userId := c.MustGet("userId").(uint)
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.Status(400)
		slog.Error("tag delete rote: failed to process tag id.", "error", err.Error(), "id", c.Param("id"))
		return
	}
	err = r.service.Delete(userId, uint(id))
	if err != nil {
		c.JSON(http.StatusInternalServerError, router.ErrorResponse{Error: err.Error()})
		return
	}
	c.Status(http.StatusOK)
}
