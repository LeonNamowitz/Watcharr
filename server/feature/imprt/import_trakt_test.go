package imprt

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/feature/tag"
	"github.com/sbondCo/Watcharr/internal/testutil"
	"github.com/sbondCo/Watcharr/job"
	"gorm.io/gorm"
)

type traktWatched struct {
	WatchedProvider
	db *gorm.DB
}

func (p traktWatched) AddWatched(
	userId uint,
	ar domain.WatchedAddRequest,
	_ domain.WatchedAddExtraProps,
) (entity.Watched, error) {
	content := entity.Content{TmdbID: ar.TMDBID, Title: "x", Type: entity.MOVIE}
	if ar.ContentType == "tv" {
		content.Type = entity.SHOW
	}
	if err := p.db.Create(&content).Error; err != nil {
		return entity.Watched{}, err
	}
	w := entity.Watched{
		UserID:    userId,
		ContentID: &content.ID,
		Status:    ar.Status,
		Rating:    ar.Rating,
	}
	return w, p.db.Create(&w).Error
}

type traktEpisodes struct {
	added []domain.WatchedEpisodeSetRequest
}

func (p *traktEpisodes) SetWatchedEpisode(
	_ uint,
	ar domain.WatchedEpisodeSetRequest,
) (domain.WatchedEpisodeSetResponse, error) {
	p.added = append(p.added, ar)
	return domain.WatchedEpisodeSetResponse{}, nil
}

// The export is padded so that it is too big to be kept in memory by the
// server, which must not stop it from being read after the request is over.
func TestTraktZipImport(t *testing.T) {
	db := testutil.SetupDB(t)
	user := entity.User{Username: "owner", Password: "password"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}

	var archive bytes.Buffer
	zw := zip.NewWriter(&archive)
	for _, f := range []struct{ name, body string }{
		{"watched-history-1.json", `[
			{"type":"movie","watched_at":"2024-01-01T00:00:00Z","movie":{"title":"M","ids":{"tmdb":1}}},
			{"type":"movie","watched_at":"2024-02-01T00:00:00Z","movie":{"title":"M","ids":{"tmdb":1}}},
			{"type":"episode","watched_at":"2024-01-01T00:00:00Z","show":{"title":"S","ids":{"tmdb":2}},"episode":{"season":1,"number":3}}]`},
		{"lists-watchlist.json", `[{"type":"movie","movie":{"ids":{"tmdb":3}}}]`},
		{"ratings-movies.json", `[{"type":"movie","rating":9,"movie":{"ids":{"tmdb":1}}}]`},
		{"lists-lists.json", `[{"name":"Favourites","type":"personal","ids":{"trakt":7,"slug":"favourites"}}]`},
		{"lists-list-7-favourites.json", `[{"type":"movie","movie":{"ids":{"tmdb":1}}},{"type":"show","show":{"ids":{"tmdb":2}}}]`},
	} {
		w, err := zw.Create(f.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	w, err := zw.CreateHeader(&zip.FileHeader{Name: "padding", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(make([]byte, 40<<20)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	episodes := &traktEpisodes{}
	service := NewService(
		db, traktWatched{db: db}, nil, episodes, nil, tag.NewService(db, nil), nil)
	r := &Router{service: service, traktService: NewTraktService(service)}
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.POST("/", func(c *gin.Context) { c.Set("userId", user.ID) }, r.ImportTrakt)
	server := httptest.NewServer(engine)
	defer server.Close()

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("zip", "export.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(archive.Bytes()); err != nil {
		t.Fatal(err)
	}
	form.Close()
	resp, err := http.Post(server.URL, form.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var started TraktImportResponse
	if err := json.NewDecoder(resp.Body).Decode(&started); err != nil ||
		resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, error = %v", resp.StatusCode, err)
	}

	deadline := time.Now().Add(20 * time.Second)
	for {
		j, err := job.GetJob(started.JobId, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		if j.Status == job.JOB_DONE {
			if len(j.Errors) != 0 {
				t.Fatalf("import errors = %v", j.Errors)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("import did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}

	var items []entity.Watched
	if err := db.Preload("Content").Preload("Tags").Find(&items).Error; err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(items, func(a, b entity.Watched) int {
		return a.Content.TmdbID - b.Content.TmdbID
	})
	if len(items) != 3 {
		t.Fatalf("imported %d items, want 3", len(items))
	}
	if items[0].Status != entity.FINISHED || items[0].Rating != 9 ||
		items[2].Status != entity.PLANNED {
		t.Fatalf("imported items = %#v", items)
	}
	for i, want := range []int{1, 1, 0} {
		if len(items[i].Tags) != want {
			t.Fatalf("item %d has %d tags, want %d", i+1, len(items[i].Tags), want)
		}
	}
	var tags int64
	if err := db.Model(&entity.Tag{}).Count(&tags).Error; err != nil || tags != 1 {
		t.Fatalf("tags = %d (%v), want 1", tags, err)
	}
	if len(episodes.added) != 1 || episodes.added[0].SeasonNumber != 1 ||
		episodes.added[0].EpisodeNumber != 3 {
		t.Fatalf("imported episodes = %#v, want only S1E3", episodes.added)
	}
}
