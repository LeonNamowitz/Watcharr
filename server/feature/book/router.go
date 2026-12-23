package book

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/feature/auth/authmiddleware"
	"github.com/sbondCo/Watcharr/feature/watched/addedtocontent"
	"github.com/sbondCo/Watcharr/media/openlibrary"
	"github.com/sbondCo/Watcharr/router"
	"github.com/sbondCo/Watcharr/util"
)

type WatchedProvider interface {
	GetWatchedItemBySupportedMediaId(userId uint, id string, t util.SupportedMedia) (entity.Watched, error)
	GetWatchedItemsBySupportedMediaIds(userId uint, c []addedtocontent.IdToTypePair) ([]entity.Watched, error)
	GetOptionalPublicWatchedItem(userId uint, username string, mediaId string, mediaType util.SupportedMedia) (*entity.Watched, bool, error)
	ValidatePublicWatchedList(userId uint, username string) error
}

type Router struct {
	br              *router.BaseRouter
	service         *Service
	watchedProvider WatchedProvider
}

func NewRouter(br *router.BaseRouter, service *Service, watchedProvider WatchedProvider) *Router {
	return &Router{
		br,
		service,
		watchedProvider,
	}
}

func (r *Router) AddRoutes() {
	bookRouter := r.br.Router.Group("/book").
		Use(authmiddleware.AuthRequired(r.br.Cfg))

	// Get Work details
	bookRouter.GET("/:id", r.GetWorkDetails)
	// Get author details
	bookRouter.GET("/author/:id", r.GetAuthor)
	// Get author Works.
	bookRouter.GET("/author/:id/works", r.GetAuthorWorks)

	// Read-only variants for public lists.
	publicOwnerContent := r.br.Router.
		Group("/public/users/:id/:username/content/book").
		Use(r.publicOwnerRequired)
	publicOwnerContent.GET("/:mediaId", r.GetPublicWorkDetails)
	publicOwnerContent.GET("/author/:personId", r.GetPublicAuthor)
	publicOwnerContent.GET("/author/:personId/works", r.GetPublicAuthorWorks)
}

// Only continue when the requested owner exists and has a public list.
func (r *Router) publicOwnerRequired(c *gin.Context) {
	userId, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.AbortWithStatusJSON(
			http.StatusBadRequest,
			router.ErrorResponse{Error: "invalid public list owner id"},
		)
		return
	}
	if err := r.watchedProvider.ValidatePublicWatchedList(
		uint(userId),
		c.Param("username"),
	); err != nil {
		c.AbortWithStatusJSON(
			http.StatusForbidden,
			router.ErrorResponse{Error: "failed validating the public list owner"},
		)
		return
	}
	c.Set("publicOwnerId", uint(userId))
	c.Next()
}

// GetPublicWorkDetails returns the normal book page data with the public list
// owner's watched entry attached instead of the visitor's.
func (r *Router) GetPublicWorkDetails(c *gin.Context) {
	ownerId := c.MustGet("publicOwnerId").(uint)
	mediaId := c.Param("mediaId")
	if err := openlibrary.ValidateWorkID(mediaId); err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: "invalid media id"})
		return
	}
	watched, thoughtsPublic, err := r.watchedProvider.GetOptionalPublicWatchedItem(
		ownerId,
		c.Param("username"),
		mediaId,
		util.SupportedMediaBook,
	)
	if err != nil {
		c.JSON(http.StatusForbidden, router.ErrorResponse{Error: "failed fetching the public list item"})
		return
	}
	content, err := r.service.openLibrary.Work(mediaId)
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: "failed to get book"})
		return
	}
	media := content.AsMedia()
	if watched != nil {
		media.Watched = domain.NewWatchedDtoForPublicContentPage(watched, thoughtsPublic)
	} else {
		thoughtsPublic = false
	}
	c.JSON(http.StatusOK, domain.PublicMediaDetailsResponse{
		Media:          media,
		ThoughtsPublic: thoughtsPublic,
	})
}

func (r *Router) GetPublicAuthor(c *gin.Context) {
	r.respondWithAuthor(c, c.Param("personId"))
}

// GetPublicAuthorWorks returns an author's works with the public list owner's
// watched data instead of the visitor's.
func (r *Router) GetPublicAuthorWorks(c *gin.Context) {
	r.respondWithAuthorWorks(
		c,
		c.MustGet("publicOwnerId").(uint),
		c.Param("personId"),
		domain.NewWatchedDtoForPublicLists,
	)
}

func (r *Router) GetWorkDetails(c *gin.Context) {
	userId := c.MustGet("userId").(uint)

	if c.Param("id") == "" {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: "an id was not provided"})
		return
	}

	content, err := r.service.openLibrary.Work(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}
	contentAsMedia := content.AsMedia()
	if err := addedtocontent.AddSingularAndList(
		r.watchedProvider,
		userId,
		contentAsMedia,
		func(w *entity.Watched) {
			contentAsMedia.Watched = domain.NewWatchedDtoForContentPage(w)
		},
		[]*addedtocontent.AddListCall[domain.Media]{
			addedtocontent.NewAddListCall(
				contentAsMedia.Similar,
				func(i int, w *entity.Watched) {
					contentAsMedia.Similar[i].Watched = domain.NewWatchedDtoForLists(w)
				},
			),
		},
	); err != nil {
		slog.Error("GetBookDetails: Failed to add watched to content!", "error", err)
		c.JSON(
			http.StatusInternalServerError,
			router.ErrorResponse{Error: "failed to add watched data to response"},
		)
		return
	}
	c.JSON(http.StatusOK, contentAsMedia)
}

func (r *Router) GetAuthor(c *gin.Context) {
	r.respondWithAuthor(c, c.Param("id"))
}

func (r *Router) respondWithAuthor(c *gin.Context, authorId string) {
	if err := openlibrary.ValidateAuthorID(authorId); err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}

	content, err := r.service.openLibrary.Author(authorId)
	if err != nil {
		c.JSON(http.StatusInternalServerError, router.ErrorResponse{Error: "request failed"})
		return
	}
	contentAsMedia := content.AsPersonDetailsResponse()
	c.JSON(http.StatusOK, contentAsMedia)
}

func (r *Router) GetAuthorWorks(c *gin.Context) {
	r.respondWithAuthorWorks(
		c,
		c.MustGet("userId").(uint),
		c.Param("id"),
		domain.NewWatchedDtoForLists,
	)
}

// Respond with an author's works, including the watched data of `userId`.
// `newWatchedDto` decides which of that data is shown.
func (r *Router) respondWithAuthorWorks(
	c *gin.Context,
	userId uint,
	authorId string,
	newWatchedDto func(w *entity.Watched) domain.WatchedDto,
) {
	if err := openlibrary.ValidateAuthorID(authorId); err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}

	works, err := r.service.openLibrary.AuthorWorks(authorId)
	if err != nil {
		c.JSON(http.StatusBadRequest, router.ErrorResponse{Error: err.Error()})
		return
	}

	resp := domain.PersonCreditsResponse{}
	for i := range works.Docs {
		resp.Credits = append(resp.Credits, works.Docs[i].AsMedia())
	}
	if err := addedtocontent.AddList(
		r.watchedProvider,
		userId,
		resp.Credits,
		func(i int, w *entity.Watched) {
			resp.Credits[i].Watched = newWatchedDto(w)
		},
	); err != nil {
		slog.Error("GetAuthorWorks: Failed to add watched!", "error", err)
		c.JSON(
			http.StatusInternalServerError,
			router.ErrorResponse{Error: "failed to add watched data to response"},
		)
		return
	}
	c.JSON(http.StatusOK, resp)
}
