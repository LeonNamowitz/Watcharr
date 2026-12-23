package search

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/util"
)

type bookSearchProvider struct {
	bookErr error
}

func (p bookSearchProvider) Search(
	request domain.SearchRequest,
	pp util.PaginationParams,
	_ uint,
) (domain.SearchResponse, error) {
	response := domain.SearchResponse{}
	response.Page = pp.Page
	response.TotalPages = 3
	switch request.Type {
	case domain.SearchTypeMulti:
		response.Results = []domain.Media{
			{Type: domain.MediaTypeTMDBMovie, IDs: domain.MediaIDs{TMDB: 1}, Name: "Dune"},
		}
	case domain.SearchTypeBook:
		if p.bookErr != nil {
			return domain.SearchResponse{}, p.bookErr
		}
		for range 40 {
			response.Results = append(response.Results, domain.Media{
				Type: domain.MediaTypeOLWork,
				IDs:  domain.MediaIDs{OL: "OL893415W"},
				Name: "Dune",
			})
		}
	}
	response.TotalResults = int64(len(response.Results))
	return response, nil
}

func searchMedia(t *testing.T, h http.Handler, path string, token string) domain.SearchResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, body=%s", path, recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "private review") {
		t.Fatalf("%s: leaked thoughts: %s", path, recorder.Body.String())
	}
	var response domain.SearchResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return response
}

func TestSearchAllIncludesSomeBooksOnFirstPage(t *testing.T) {
	provider := &publicSearchWatchedProvider{watchedItems: []entity.Watched{{
		Book:     &entity.Book{OLID: "OL893415W"},
		Status:   entity.FINISHED,
		Rating:   9,
		Thoughts: "private review",
	}}}
	engine := newPublicSearchEngine(t, bookSearchProvider{}, provider)

	for name, test := range map[string]struct{ path, token string }{
		"public": {"/api/public/users/7/alice/search?query=dune&scope=all", ""},
		"own":    {"/api/search?query=dune&scope=all", authToken(t, 12)},
	} {
		t.Run(name, func(t *testing.T) {
			first := searchMedia(t, engine, test.path+"&page=1", test.token)
			if len(first.Results) != 1+multiSearchMaxBooks || first.TotalPages != 3 {
				t.Fatalf("first page: %d results, %d pages", len(first.Results), first.TotalPages)
			}
			if first.Results[0].Type != domain.MediaTypeTMDBMovie ||
				first.Results[1].Type != domain.MediaTypeOLWork ||
				first.Results[1].Watched.Rating != 9 {
				t.Fatalf("first page: %#v", first.Results[:2])
			}
			second := searchMedia(t, engine, test.path+"&page=2", test.token)
			if len(second.Results) != 1 {
				t.Fatalf("second page: %d results, want no books", len(second.Results))
			}
		})
	}
}

func TestSearchAllSurvivesFailedBookSearch(t *testing.T) {
	engine := newPublicSearchEngine(
		t,
		bookSearchProvider{bookErr: errors.New("openlibrary is down")},
		&publicSearchWatchedProvider{},
	)
	response := searchMedia(t, engine,
		"/api/public/users/7/alice/search?query=dune&scope=all&page=1", "")
	if len(response.Results) != 1 || response.Results[0].Name != "Dune" {
		t.Fatalf("results = %#v", response.Results)
	}
}

func TestSearchOnlyBooks(t *testing.T) {
	provider := &publicSearchWatchedProvider{}
	engine := newPublicSearchEngine(t, bookSearchProvider{}, provider)

	response := searchMedia(t, engine,
		"/api/public/users/7/alice/search?query=dune&scope=all&type=book&page=1", "")
	if len(response.Results) != 40 || response.TotalPages != 3 {
		t.Fatalf("%d results, %d pages", len(response.Results), response.TotalPages)
	}

	searchMedia(t, engine, "/api/public/users/7/alice/search?query=dune&type=book", "")
	if len(provider.request.FilterType) != 1 ||
		provider.request.FilterType[0] != util.SupportedMediaBook {
		t.Fatalf("list filter = %#v", provider.request.FilterType)
	}
}
