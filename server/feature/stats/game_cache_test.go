package stats

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/internal/testutil"
	"github.com/sbondCo/Watcharr/media/igdb"
)

func newTestCachedIGDBProvider(t *testing.T, provider IGDBProvider, dir string) *cachedIGDBProvider {
	t.Helper()
	p := NewCachedIGDBProvider(provider, dir)
	t.Cleanup(p.Close)
	return p
}

func TestCachedIGDBOnlyFetchesMissingGames(t *testing.T) {
	dir := t.TempDir()
	first := &gameStatsProvider{data: map[int]igdb.GameStatsDetails{1: {ID: 1, Rating: 75}}, err: errors.New("one batch failed")}
	games, err := newTestCachedIGDBProvider(t, first, dir).GameStatsDetails([]int{1, 2})
	if err == nil || len(games) != 1 {
		t.Fatalf("partial result: %#v %v", games, err)
	}
	second := &gameStatsProvider{data: map[int]igdb.GameStatsDetails{2: {ID: 2, Rating: 80}}}
	restarted := newTestCachedIGDBProvider(t, second, dir)
	for range 2 {
		games, err = restarted.GameStatsDetails([]int{1, 2})
		if err != nil || games[1].Rating != 75 || games[2].Rating != 80 {
			t.Fatalf("restarted result: %#v %v", games, err)
		}
	}
	if second.calls != 1 || !reflect.DeepEqual(second.ids, []int{2}) {
		t.Fatalf("expected one request for the missing game, got %d for %v", second.calls, second.ids)
	}
}

func TestCachedIGDBServesOldGamesWhileRefreshing(t *testing.T) {
	provider := &gameStatsProvider{data: map[int]igdb.GameStatsDetails{1: {ID: 1, Rating: 75}}}
	cache := newTestCachedIGDBProvider(t, provider, t.TempDir())
	cache.GameStatsDetails([]int{1})
	later := time.Now().Add(providerFreshFor + time.Hour)
	cache.store.now = func() time.Time { return later }

	// A failed refresh keeps the old data and isn't retried right away.
	provider.data, provider.err = nil, errors.New("offline")
	for range 2 {
		games, err := cache.GameStatsDetails([]int{1})
		if err != nil || games[1].Rating != 75 {
			t.Fatalf("old data must be served: %#v %v", games, err)
		}
		cache.store.refresh.Wait()
	}
	if provider.calls != 2 {
		t.Fatalf("expected a single refresh attempt, got %d calls", provider.calls)
	}

	cache.store.retries.Flush()
	provider.data, provider.err = map[int]igdb.GameStatsDetails{1: {ID: 1, Rating: 90}}, nil
	cache.GameStatsDetails([]int{1})
	cache.store.refresh.Wait()
	if games, _ := cache.GameStatsDetails([]int{1}); games[1].Rating != 90 {
		t.Fatalf("refreshed data must be used: %#v", games)
	}
}

func TestRefreshMetadataFillsGameCacheUsedByStats(t *testing.T) {
	db := testutil.SetupDB(t)
	owner := entity.User{Username: "refresh-games", Password: "password", UserSettings: entity.UserSettings{Country: country("DE")}}
	db.Create(&owner)
	createStatsGame(t, db, owner.ID, 1, entity.FINISHED, 9, nil)
	db.Create(&entity.Game{IgdbID: 2, Name: "Unlisted"})
	dir := t.TempDir()
	provider := &gameStatsProvider{data: map[int]igdb.GameStatsDetails{1: {ID: 1, Rating: 75}}}
	NewService(db, nil, newTestCachedIGDBProvider(t, provider, dir)).RefreshMetadata()
	if !reflect.DeepEqual(provider.ids, []int{1}) {
		t.Fatalf("expected only the listed game to be fetched, got %v", provider.ids)
	}
	// A nil upstream panics on any lookup.
	restarted := NewService(db, nil, newTestCachedIGDBProvider(t, nil, dir))
	data := getGameStatsForTest(t, restarted, owner.ID, Query{Scope: ScopeLifetime})
	if data.Metadata.Partial || data.Posters[0].CommunityRating != 7.5 {
		t.Fatalf("game stats after refresh: %#v", data.Metadata)
	}
}
