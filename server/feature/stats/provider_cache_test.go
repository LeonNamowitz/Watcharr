package stats

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/internal/testutil"
	"github.com/sbondCo/Watcharr/media/tmdb"
)

type persistedTMDB struct {
	episodeTMDB
	calls atomic.Int32
	fetch func() (tmdb.MovieDetails, error)
}

func (p *persistedTMDB) MovieDetails(tmdb.MovieDetailsOptions) (tmdb.MovieDetails, error) {
	p.calls.Add(1)
	if p.fetch != nil {
		return p.fetch()
	}
	var details tmdb.MovieDetails
	err := json.Unmarshal([]byte(`{"runtime":90,"genres":[{"name":"Drama"}],"credits":{"cast":[{"id":1,"name":"Actor"}]}}`), &details)
	return details, err
}

func newTestCachedTMDBProvider(t *testing.T, provider statsMetadataProvider, dir string) *cachedTMDBProvider {
	t.Helper()
	p := NewCachedTMDBProvider(provider, dir)
	t.Cleanup(p.Close)
	return p
}

func TestProviderCachePrunesExpiredFilesAtStartup(t *testing.T) {
	dir := t.TempDir()
	write := func(id string, age time.Duration) string {
		t.Helper()
		data, err := json.Marshal(providerCacheEntry{Version: 1, SavedAt: time.Now().Add(-age), Data: json.RawMessage(`{"runtime":90}`)})
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, providerCacheKey("movie", id, "", nil)+".json")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	expired := write("expired", providerKeepFor)
	fresh := write("fresh", time.Hour)
	stale := write("stale", providerFreshFor+time.Hour)
	unrelated := filepath.Join(dir, "unrelated.json")
	if err := os.WriteFile(unrelated, []byte(`{"version":1,"savedAt":"2000-01-01T00:00:00Z","data":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	newTestCachedTMDBProvider(t, nil, dir)
	if _, err := os.Stat(expired); !os.IsNotExist(err) {
		t.Fatalf("expired file was not removed: %v", err)
	}
	for _, path := range []string{fresh, stale, unrelated} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("cleanup removed a retained or unrelated file: %v", err)
		}
	}
}

func TestProviderCachePeriodicallyPrunesWithoutLookups(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newTestCachedTMDBProvider(t, &persistedTMDB{}, t.TempDir())
		if _, err := p.MovieDetails(tmdb.MovieDetailsOptions{ID: "10"}); err != nil {
			t.Fatal(err)
		}
		p.retries.Set("failed", true, 5*time.Minute)
		// No Get calls: inspect serialized entries so an access cannot remove them.
		synctest.Wait()
		time.Sleep(providerCleanupEvery)
		synctest.Wait()
		var retries strings.Builder
		if err := p.retries.Save(&retries); err != nil || strings.Contains(retries.String(), "failed") {
			t.Fatalf("expired retry entry retained without lookups: %v", err)
		}
		time.Sleep(providerKeepFor)
		synctest.Wait()
		var memory strings.Builder
		if err := p.memory.Save(&memory); err != nil || strings.Contains(memory.String(), providerCacheKey("movie", "10", "", nil)) {
			t.Fatalf("expired metadata retained without lookups: %v", err)
		}
		files, err := os.ReadDir(p.dir)
		if err != nil || len(files) != 0 {
			t.Fatalf("expired disk cache retained without lookups: %v %v", files, err)
		}
		if _, err := p.MovieDetails(tmdb.MovieDetailsOptions{ID: "10"}); err != nil {
			t.Fatalf("pruning prevented a later lookup: %v", err)
		}
	})
}

func TestProviderCacheSurvivesRestartForAllStatsLookups(t *testing.T) {
	dir := t.TempDir()
	first := newTestCachedTMDBProvider(t, &persistedTMDB{}, dir)
	lookup := func(p *cachedTMDBProvider) {
		t.Helper()
		movie, err := p.MovieDetails(tmdb.MovieDetailsOptions{ID: "10"})
		if err != nil || movie.Runtime != 90 {
			t.Fatalf("movie metadata: %#v %v", movie, err)
		}
		show, err := p.ShowDetails(tmdb.ShowDetailsOptions{ID: "10"})
		if err != nil || show.FirstAirDate != "2020-01-01" {
			t.Fatalf("show metadata: %#v %v", show, err)
		}
		season, err := p.SeasonDetails("10", "1")
		if err != nil || len(season.Episodes) != 2 {
			t.Fatalf("season metadata: %#v %v", season, err)
		}
		credits, err := p.EpisodeCredits("10", "1", "1")
		if err != nil || len(credits.Cast) != 2 {
			t.Fatalf("episode metadata: %#v %v", credits, err)
		}
	}
	lookup(first)
	// A nil upstream panics on any lookup, proving this new instance uses disk.
	lookup(newTestCachedTMDBProvider(t, nil, dir))
	files, _ := os.ReadDir(dir)
	if len(files) != 4 {
		t.Fatalf("expected four provider responses, got %d", len(files))
	}
}

func TestProviderCacheServesStaleWhileRefreshIsBlockedAndCoalesces(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		options := tmdb.MovieDetailsOptions{ID: "10"}
		first := newTestCachedTMDBProvider(t, &persistedTMDB{}, dir)
		if _, err := first.MovieDetails(options); err != nil {
			t.Fatal(err)
		}
		time.Sleep(providerFreshFor + time.Hour)
		release := make(chan struct{})
		provider := &persistedTMDB{fetch: func() (tmdb.MovieDetails, error) {
			<-release
			var result tmdb.MovieDetails
			result.Runtime = 120
			return result, nil
		}}
		p := newTestCachedTMDBProvider(t, provider, dir)
		started := time.Now()
		for range 20 {
			result, err := p.MovieDetails(options)
			if err != nil || result.Runtime != 90 || time.Since(started) != 0 {
				t.Fatalf("stale response blocked or changed: %d %v", result.Runtime, err)
			}
		}
		synctest.Wait()
		if provider.calls.Load() != 1 {
			t.Fatalf("duplicate refreshes: %d", provider.calls.Load())
		}
		close(release)
		p.refresh.Wait()
		result, err := newTestCachedTMDBProvider(t, nil, dir).MovieDetails(options)
		if err != nil || result.Runtime != 120 {
			t.Fatalf("refreshed metadata wasn't persisted: %d %v", result.Runtime, err)
		}
	})
}

func TestProviderCacheFailureRetainsStaleAndDoesNotExtendRetention(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir := t.TempDir()
		opts := tmdb.MovieDetailsOptions{ID: "10"}
		if _, err := newTestCachedTMDBProvider(t, &persistedTMDB{}, dir).MovieDetails(opts); err != nil {
			t.Fatal(err)
		}
		time.Sleep(providerFreshFor + time.Hour)
		provider := &persistedTMDB{fetch: func() (tmdb.MovieDetails, error) { return tmdb.MovieDetails{}, errors.New("offline") }}
		p := newTestCachedTMDBProvider(t, provider, dir)
		for range 3 {
			result, err := p.MovieDetails(opts)
			if err != nil || result.Runtime != 90 {
				t.Fatal("refresh failure discarded last successful metadata")
			}
			p.refresh.Wait()
		}
		if provider.calls.Load() != 1 {
			t.Fatal("failed background refresh wasn't cooled down")
		}
		time.Sleep(5*time.Minute + time.Nanosecond)
		p.MovieDetails(opts)
		p.refresh.Wait()
		if provider.calls.Load() != 2 {
			t.Fatal("refresh couldn't retry after cooldown")
		}
		time.Sleep(providerKeepFor)
		if _, err := p.MovieDetails(opts); err == nil {
			t.Fatal("metadata older than retention must be fetched or report failure")
		}
		p.MovieDetails(opts)
		if provider.calls.Load() != 4 {
			t.Fatal("cold failures must not be cached")
		}
	})
}

func TestProviderCacheCoalescesColdRequestsAndBoundsBackgroundWorkers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		provider := &persistedTMDB{fetch: func() (tmdb.MovieDetails, error) {
			<-release
			return tmdb.MovieDetails{}, nil
		}}
		p := newTestCachedTMDBProvider(t, provider, t.TempDir())
		var wg sync.WaitGroup
		for range 20 {
			wg.Go(func() { p.MovieDetails(tmdb.MovieDetailsOptions{ID: "10"}) })
		}
		synctest.Wait()
		if provider.calls.Load() != 1 {
			t.Fatalf("cold cache didn't coalesce requests: %d", provider.calls.Load())
		}
		close(release)
		wg.Wait()
		blocked := make(chan struct{})
		var active, peak atomic.Int32
		for i := range 30 {
			p.enqueue(string(rune('a'+i)), func() {
				a := active.Add(1)
				for old := peak.Load(); a > old; old = peak.Load() {
					if peak.CompareAndSwap(old, a) {
						break
					}
				}
				<-blocked
				active.Add(-1)
			})
		}
		synctest.Wait()
		if peak.Load() != metadataWorkers {
			t.Fatalf("expected six refresh workers, got %d", peak.Load())
		}
		close(blocked)
		p.refresh.Wait()
	})
}

func TestProviderCacheInvalidFilesAndStableKeys(t *testing.T) {
	if providerCacheKey("movie", "1", "", map[string]string{"a": "1", "b": "2"}) != providerCacheKey("movie", "1", "", map[string]string{"b": "2", "a": "1"}) {
		t.Fatal("map order changed cache key")
	}
	for _, data := range []string{"broken", `{"version":2}`, `{"version":1,"savedAt":"2099-01-01T00:00:00Z","data":{}}`, `{"version":1,"savedAt":"2000-01-01T00:00:00Z","data":{}}`} {
		p := newTestCachedTMDBProvider(t, &persistedTMDB{}, t.TempDir())
		key := providerCacheKey("movie", "1", "", nil)
		if err := os.WriteFile(filepath.Join(p.dir, key+".json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		value, err := p.MovieDetails(tmdb.MovieDetailsOptions{ID: "1"})
		if err != nil || value.Runtime != 90 {
			t.Fatalf("invalid file must be a cache miss: %v", err)
		}
	}
	// Disk caching is best effort: read-only/unusable storage must not break stats.
	p := newTestCachedTMDBProvider(t, &persistedTMDB{}, filepath.Join(t.TempDir(), "file"))
	if err := os.WriteFile(p.dir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if value, err := p.MovieDetails(tmdb.MovieDetailsOptions{ID: "1"}); err != nil || value.Runtime != 90 {
		t.Fatal("disk failure broke provider lookup")
	}
}

func TestPersistedMetadataStillUsesCurrentOwnerStatsAndReviewPrivacy(t *testing.T) {
	db := testutil.SetupDB(t)
	owner := entity.User{Username: "cache-owner", Password: "password", UserSettings: entity.UserSettings{Country: country("DE")}}
	db.Create(&owner)
	c := entity.Content{TmdbID: 10, Title: "Film", Type: entity.MOVIE}
	db.Create(&c)
	w := entity.Watched{UserID: owner.ID, ContentID: &c.ID, Rating: 9, Thoughts: "private review words"}
	db.Create(&w)
	db.Create(&entity.Activity{UserID: owner.ID, WatchedID: w.ID, CountAsPlay: true, CustomDate: dateTime("2025-01-01")})
	dir := t.TempDir()
	q := Query{Scope: ScopeYear, Year: 2025, Media: "movie"}
	if _, err := NewService(db, newTestCachedTMDBProvider(t, &persistedTMDB{}, dir)).GetStats(owner.ID, q); err != nil {
		t.Fatal(err)
	}
	db.Model(&w).Update("rating", 3)
	q.HideReviews = true
	data, err := NewService(db, newTestCachedTMDBProvider(t, nil, dir)).GetStats(owner.ID, q)
	if err != nil || data.Summary.AverageRating != 3 || data.ReviewLengths != nil || data.Breakdown.Reviews != nil || data.Metadata.Partial {
		t.Fatalf("cache bypassed current rating/privacy: %#v %v", data, err)
	}
	files, _ := os.ReadDir(dir)
	for _, file := range files {
		contents, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil || strings.Contains(string(contents), owner.Username) || strings.Contains(string(contents), w.Thoughts) {
			t.Fatal("owner data leaked into metadata cache")
		}
	}
}

func TestRefreshMetadataFillsCacheUsedByStats(t *testing.T) {
	db := testutil.SetupDB(t)
	owner := entity.User{Username: "refresh-owner", Password: "password", UserSettings: entity.UserSettings{Country: country("DE")}}
	db.Create(&owner)
	movie := entity.Content{TmdbID: 10, Title: "Film", Type: entity.MOVIE}
	show := entity.Content{TmdbID: 10, Title: "Show", Type: entity.SHOW}
	unlisted := entity.Content{TmdbID: 11, Title: "Unlisted", Type: entity.MOVIE}
	db.Create(&movie)
	db.Create(&show)
	db.Create(&unlisted)
	for _, c := range []entity.Content{movie, show} {
		w := entity.Watched{UserID: owner.ID, ContentID: &c.ID, Status: entity.FINISHED}
		db.Create(&w)
		db.Create(&entity.Activity{UserID: owner.ID, WatchedID: w.ID, CountAsPlay: true, CustomDate: dateTime("2025-01-01")})
		if c.Type == entity.SHOW {
			db.Create(&entity.WatchedEpisode{UserID: owner.ID, WatchedID: w.ID, SeasonNumber: 1, EpisodeNumber: 1, Status: entity.FINISHED})
		}
	}
	dir := t.TempDir()
	provider := &persistedTMDB{}
	NewService(db, newTestCachedTMDBProvider(t, provider, dir)).RefreshMetadata()
	if provider.calls.Load() != 1 {
		t.Fatalf("expected only the listed movie to be fetched, got %d", provider.calls.Load())
	}
	// A nil upstream panics on any lookup, so everything stats needs must be on
	// disk after a refresh, no matter how long ago stats were last opened.
	restarted := NewService(db, newTestCachedTMDBProvider(t, nil, dir))
	for _, media := range []string{"movie", "tv"} {
		data, err := restarted.GetStats(owner.ID, Query{Scope: ScopeLifetime, Media: media})
		if err != nil || data.Metadata.Partial {
			t.Fatalf("%s stats after refresh: %#v %v", media, data.Metadata, err)
		}
	}
}

func TestRefreshMetadataStopsWhenProviderIsUnavailable(t *testing.T) {
	db := testutil.SetupDB(t)
	owner := entity.User{Username: "offline-owner", Password: "password", UserSettings: entity.UserSettings{Country: country("DE")}}
	db.Create(&owner)
	for i := range refreshMaxFailures + 5 {
		c := entity.Content{TmdbID: 100 + i, Title: "Film", Type: entity.MOVIE}
		db.Create(&c)
		db.Create(&entity.Watched{UserID: owner.ID, ContentID: &c.ID})
	}
	provider := &persistedTMDB{fetch: func() (tmdb.MovieDetails, error) { return tmdb.MovieDetails{}, errors.New("offline") }}
	NewService(db, newTestCachedTMDBProvider(t, provider, t.TempDir())).RefreshMetadata()
	if provider.calls.Load() != refreshMaxFailures {
		t.Fatalf("expected refresh to stop after %d failures, got %d", refreshMaxFailures, provider.calls.Load())
	}
}

func TestRespondCompressed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, encoding := range []string{"", "gzip, br"} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest("GET", "/", nil)
		c.Request.Header.Set("Accept-Encoding", encoding)
		respondCompressed(c, StatsResponse{Media: "movie"})
		var body io.Reader = recorder.Body
		if encoding != "" {
			if recorder.Header().Get("Content-Encoding") != "gzip" {
				t.Fatal("response wasn't compressed")
			}
			var err error
			if body, err = gzip.NewReader(recorder.Body); err != nil {
				t.Fatal(err)
			}
		}
		var data StatsResponse
		if err := json.NewDecoder(body).Decode(&data); err != nil || data.Media != "movie" {
			t.Fatalf("%q: unexpected response: %v", encoding, err)
		}
	}
}
