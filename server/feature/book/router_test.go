package book

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/sbondCo/Watcharr/cache"
	"github.com/sbondCo/Watcharr/config"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/feature/tag"
	"github.com/sbondCo/Watcharr/feature/watched"
	"github.com/sbondCo/Watcharr/internal/testutil"
	"github.com/sbondCo/Watcharr/media/openlibrary"
	"github.com/sbondCo/Watcharr/router"
	"github.com/sbondCo/Watcharr/util"
	"gorm.io/gorm"
)

const (
	dune     = "OL893415W"
	messiah  = "OL893502W"
	herbert  = "OL79034A"
	noteText = "private note"
)

type userSettings struct{ db *gorm.DB }

func (p userSettings) UserGetSettings(userId uint) (entity.UserSettings, error) {
	var user entity.User
	err := p.db.First(&user, userId).Error
	return user.UserSettings, err
}

// Fill the in-memory cache so nothing is requested from OpenLibrary.
func cacheBooks(t *testing.T) {
	t.Helper()
	openlibrary.Store.Flush()
	t.Cleanup(openlibrary.Store.Flush)
	docs := []openlibrary.SearchResponseBook{}
	for id, title := range map[string]string{dune: "Dune", messiah: "Dune Messiah"} {
		doc := openlibrary.SearchResponseBook{
			Key:              "/works/" + id,
			Title:            title,
			AuthorKey:        []string{herbert},
			AuthorName:       []string{"Frank Herbert"},
			FirstPublishYear: 1965,
		}
		docs = append(docs, doc)
		openlibrary.Store.Set(cache.CreateCacheKey("Work", id), &openlibrary.WorkResponse{
			Key: doc.Key, Title: title, Search: doc,
		}, time.Hour)
	}
	openlibrary.Store.Set(cache.CreateCacheKey("Author", herbert),
		&openlibrary.AuthorResponse{Name: "Frank Herbert"}, time.Hour)
	openlibrary.Store.Set(cache.CreateCacheKey("Search", "", herbert, "editions", 1, 1000),
		&openlibrary.SearchResponse{Found: len(docs), Docs: docs}, time.Hour)
}

type bookTest struct {
	db      *gorm.DB
	engine  *gin.Engine
	watched *watched.Service
}

func setup(t *testing.T) bookTest {
	t.Helper()
	cacheBooks(t)
	db := testutil.SetupDB(t)
	service := NewService(db, openlibrary.New())
	ws := watched.NewService(db, nil, nil, service, userSettings{db}, tag.NewService(db, nil))
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	br := router.NewBaseRouter(db, engine.Group("/api"), &config.ServerConfig{JWT_SECRET: "test"})
	NewRouter(br, service, ws).AddRoutes()
	watched.NewRouter(br, ws).AddRoutes()
	return bookTest{db, engine, ws}
}

func (b bookTest) addUser(t *testing.T, name string, private, privateThoughts bool) entity.User {
	t.Helper()
	user := entity.User{
		Username: name,
		Password: "password",
		UserSettings: entity.UserSettings{
			Private:         &private,
			PrivateThoughts: &privateThoughts,
		},
	}
	if err := b.db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	return user
}

func (b bookTest) addBook(t *testing.T, userId uint, olid string, thoughts string) entity.Watched {
	t.Helper()
	w, err := b.watched.AddWatched(userId, domain.WatchedAddRequest{
		ContentType: util.SupportedMediaBook,
		OLID:        olid,
		Status:      entity.FINISHED,
		Rating:      9,
		Thoughts:    thoughts,
	}, domain.WatchedAddExtraProps{})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (b bookTest) get(path string, userId uint) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api"+path, nil)
	if userId != 0 {
		token, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, entity.TokenClaims{
			UserID:           userId,
			RegisteredClaims: jwt.RegisteredClaims{IssuedAt: jwt.NewNumericDate(time.Now())},
		}).SignedString([]byte("test"))
		req.Header.Set("Authorization", token)
	}
	recorder := httptest.NewRecorder()
	b.engine.ServeHTTP(recorder, req)
	return recorder
}

func decode[T any](t *testing.T, r *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if r.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", r.Code, r.Body.String())
	}
	if err := json.Unmarshal(r.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func publicPath(user entity.User, path string) string {
	return "/public/users/" + strconv.Itoa(int(user.ID)) + "/" + user.Username + path
}

func TestBookPagesShowTheUsersOwnData(t *testing.T) {
	b := setup(t)
	user := b.addUser(t, "owner", false, false)
	other := b.addUser(t, "other", false, false)
	b.addBook(t, user.ID, dune, "loved it")

	book := decode[domain.Media](t, b.get("/book/"+dune, user.ID))
	if book.Name != "Dune" || book.Watched.Thoughts != "loved it" || len(book.Watched.Activity) != 1 {
		t.Fatalf("book = %#v", book)
	}
	if book := decode[domain.Media](t, b.get("/book/"+dune, other.ID)); book.Watched.ID != 0 {
		t.Fatalf("another user's data was shown: %#v", book.Watched)
	}
	works := decode[domain.PersonCreditsResponse](t, b.get("/book/author/"+herbert+"/works", user.ID))
	if len(works.Credits) != 2 {
		t.Fatalf("works = %#v", works)
	}
	for _, w := range works.Credits {
		if listed := w.IDs.OL == dune; (w.Watched.Rating == 9) != listed {
			t.Fatalf("%s: watched = %#v", w.Name, w.Watched)
		}
	}
	if author := decode[domain.PersonDetailsResponse](t, b.get("/book/author/"+herbert, user.ID)); author.Name != "Frank Herbert" {
		t.Fatalf("author = %#v", author)
	}
	if r := b.get("/book/"+dune, 0); r.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d", r.Code)
	}
}

func TestPublicBookPagesAreOwnerScoped(t *testing.T) {
	b := setup(t)
	open := b.addUser(t, "open", false, false)
	discreet := b.addUser(t, "discreet", false, true)
	private := b.addUser(t, "private", true, false)
	for _, user := range []entity.User{open, discreet, private} {
		w := b.addBook(t, user.ID, dune, "thoughts of "+user.Username)
		if err := b.db.Model(&entity.Activity{}).Where("watched_id = ?", w.ID).
			Update("note", noteText).Error; err != nil {
			t.Fatal(err)
		}
	}

	for _, path := range []string{"/content/book/" + dune, "/media/book/" + dune} {
		for _, user := range []entity.User{open, discreet} {
			// Signed in as somebody else, which must make no difference.
			r := b.get(publicPath(user, path), private.ID)
			details := decode[domain.PublicMediaDetailsResponse](t, r)
			if details.Media.Name != "Dune" || details.Media.Watched.Rating != 9 {
				t.Fatalf("%s %s: %#v", user.Username, path, details)
			}
			want := ""
			if user.ID == open.ID {
				want = "thoughts of open"
			}
			if details.Media.Watched.Thoughts != want || details.ThoughtsPublic != (want != "") {
				t.Fatalf("%s %s: thoughts = %q", user.Username, path, details.Media.Watched.Thoughts)
			}
			if strings.Contains(r.Body.String(), noteText) {
				t.Fatalf("%s %s: leaked a note", user.Username, path)
			}
		}
	}

	offList := decode[domain.PublicMediaDetailsResponse](t,
		b.get(publicPath(open, "/content/book/"+messiah), 0))
	if offList.Media.Name != "Dune Messiah" || offList.Media.Watched.ID != 0 || offList.ThoughtsPublic {
		t.Fatalf("off-list book = %#v", offList)
	}

	r := b.get(publicPath(open, "/content/book/author/"+herbert+"/works"), 0)
	works := decode[domain.PersonCreditsResponse](t, r)
	if len(works.Credits) != 2 || strings.Contains(r.Body.String(), "thoughts of") {
		t.Fatalf("works = %s", r.Body.String())
	}

	for _, path := range []string{
		"/content/book/" + dune,
		"/content/book/author/" + herbert,
		"/content/book/author/" + herbert + "/works",
		"/media/book/" + dune,
	} {
		if r := b.get(publicPath(private, path), 0); r.Code != http.StatusForbidden {
			t.Fatalf("private owner %s: status = %d", path, r.Code)
		}
	}
	for _, path := range []string{
		"/content/book/123", "/content/book/author/" + dune, "/media/book/123", "/media/movie/" + dune,
	} {
		if r := b.get(publicPath(open, path), 0); r.Code != http.StatusBadRequest {
			t.Fatalf("invalid id %s: status = %d", path, r.Code)
		}
	}
}

func TestBooksInWatchedList(t *testing.T) {
	b := setup(t)
	user := b.addUser(t, "owner", false, false)
	added := b.addBook(t, user.ID, dune, "")
	b.addBook(t, user.ID, messiah, "")
	movie := entity.Content{TmdbID: 438631, Title: "Dune (film)", Type: entity.MOVIE}
	game := entity.Game{IgdbID: 5, Name: "Dune II", Genres: "Strategy|"}
	for _, v := range []any{&movie, &game} {
		if err := b.db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, w := range []entity.Watched{
		{UserID: user.ID, ContentID: &movie.ID, Status: entity.PLANNED},
		{UserID: user.ID, GameID: &game.ID, Status: entity.PLANNED},
	} {
		if err := b.db.Create(&w).Error; err != nil {
			t.Fatal(err)
		}
	}

	for query, want := range map[string]string{
		"sort=ALPHA&sortDir=asc":              "Dune,Dune (film),Dune II,Dune Messiah",
		"type=book&sort=ALPHA&sortDir=asc":    "Dune,Dune Messiah",
		"type=book,tv&sort=ALPHA&sortDir=asc": "Dune,Dune Messiah",
	} {
		page := decode[util.PaginationResponse[domain.Media, util.None]](t,
			b.get("/watched?page=1&"+query, user.ID))
		names := []string{}
		for _, m := range page.Results {
			names = append(names, m.Name)
			if m.Name == "Dune II" && len(m.Genres) != 1 {
				t.Fatalf("game genres = %#v", m.Genres)
			}
		}
		if got := strings.Join(names, ","); got != want {
			t.Fatalf("%s: got %s, want %s", query, got, want)
		}
	}

	found, err := b.watched.GetWatchedPage(
		user.ID,
		util.PaginationParams{Page: 1, Limit: 40},
		domain.WatchedGetPageRequest{},
		&domain.WatchedGetPageExtraProps{Query: "mesiah"},
	)
	if err != nil || len(found.Results) != 1 || found.Results[0].Book == nil {
		t.Fatalf("fuzzy search: %#v, %v", found.Results, err)
	}

	if _, err := b.watched.AddWatched(user.ID, domain.WatchedAddRequest{
		ContentType: util.SupportedMediaBook, OLID: dune,
	}, domain.WatchedAddExtraProps{}); err != domain.ErrWatchedExists {
		t.Fatalf("adding a listed book: %v", err)
	}
	// A removed book gets its entry back when added again.
	if err := b.db.Delete(&entity.Watched{}, added.ID).Error; err != nil {
		t.Fatal(err)
	}
	if again := b.addBook(t, user.ID, dune, ""); again.ID != added.ID {
		t.Fatalf("re-added book has id %d, want %d", again.ID, added.ID)
	}
}
