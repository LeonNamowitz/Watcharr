package stats

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"time"

	"github.com/sbondCo/Watcharr/media/igdb"
)

// Persists public IGDB metadata with the same rules as TMDB responses. Games are
// stored one by one, but still requested together since IGDB supports batches.
type cachedIGDBProvider struct {
	provider IGDBProvider
	// Only used for storage and its refresh queue, it has no TMDB provider.
	store *cachedTMDBProvider
}

func NewCachedIGDBProvider(provider IGDBProvider, dir string) *cachedIGDBProvider {
	return &cachedIGDBProvider{provider: provider, store: NewCachedTMDBProvider(nil, dir)}
}

// Close stops the cache cleanup worker.
func (p *cachedIGDBProvider) Close() { p.store.Close() }

func gameCacheKey(id int) string {
	return providerCacheKey("game", strconv.Itoa(id), "", nil)
}

// GameStatsDetails only waits for games that were never fetched before. Old ones
// are returned as they are and refreshed in the background.
func (p *cachedIGDBProvider) GameStatsDetails(ids []int) (map[int]igdb.GameStatsDetails, error) {
	return p.details(p.provider, ids)
}

func (p *cachedIGDBProvider) details(provider IGDBProvider, ids []int) (map[int]igdb.GameStatsDetails, error) {
	result := make(map[int]igdb.GameStatsDetails, len(ids))
	missing, stale := []int{}, []int{}
	for _, id := range ids {
		game, savedAt, ok := loadProviderEntry[igdb.GameStatsDetails](p.store, gameCacheKey(id))
		if !ok {
			missing = append(missing, id)
			continue
		}
		result[id] = game
		if p.store.now().Sub(savedAt) >= providerFreshFor {
			stale = append(stale, id)
		}
	}
	if len(stale) > 0 {
		p.refresh(stale)
	}
	if len(missing) == 0 {
		return result, nil
	}
	// Batches that succeeded are returned even if another one failed.
	fetched, err := provider.GameStatsDetails(missing)
	p.save(fetched)
	for id, game := range fetched {
		result[id] = game
	}
	return result, err
}

// One refresh runs at a time. Games skipped because of that are still stale the
// next time they are needed.
func (p *cachedIGDBProvider) refresh(ids []int) {
	const key = "games"
	p.store.enqueue(key, func() {
		games, err := p.provider.GameStatsDetails(ids)
		p.save(games)
		if err != nil {
			slog.Debug("Stats: background game metadata refresh failed", "error", err)
		}
		// IGDB may not know a game anymore, don't ask again on every load.
		if err != nil || len(games) < len(ids) {
			p.store.retries.Set(key, true, 5*time.Minute)
		}
	})
}

func (p *cachedIGDBProvider) save(games map[int]igdb.GameStatsDetails) {
	for id, game := range games {
		data, err := json.Marshal(game)
		if err != nil {
			slog.Warn("Stats: failed encoding game metadata", "error", err)
			continue
		}
		key, now := gameCacheKey(id), p.store.now()
		p.store.memory.Set(key, providerCacheEntry{SavedAt: now, value: game}, providerKeepFor)
		if err := p.store.save(key, providerCacheEntry{Version: 1, SavedAt: now, Data: data}); err != nil {
			slog.Warn("Stats: failed saving game metadata cache", "error", err)
		}
	}
}

// A request-scoped view, so cancelling a request only stops its own lookups.
type contextualIGDBCache struct {
	cache    *cachedIGDBProvider
	provider IGDBProvider
}

func (p *contextualIGDBCache) GameStatsDetails(ids []int) (map[int]igdb.GameStatsDetails, error) {
	return p.cache.details(p.provider, ids)
}

func bindIGDBContext(ctx context.Context, provider IGDBProvider) IGDBProvider {
	switch p := provider.(type) {
	case *igdb.IGDB:
		return p.WithContext(ctx)
	case *cachedIGDBProvider:
		return &contextualIGDBCache{cache: p, provider: bindIGDBContext(ctx, p.provider)}
	default:
		return provider
	}
}
