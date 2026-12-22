package stats

import (
	"log/slog"
	"strconv"

	"github.com/sbondCo/Watcharr/database/entity"
)

// Failures in a row before a refresh assumes TMDB is unavailable.
const refreshMaxFailures = 10

// RefreshMetadata looks up everything the stats pages need from TMDB and IGDB,
// for all content and games on users lists, so nobody has to wait for it when opening stats.
// Missing responses are fetched, old ones are queued for a refresh by the cache
// and the rest is only read from disk into memory.
//
// Works through one lookup at a time to leave room for requests made by users.
// Every response is saved on its own, so a restart continues where it stopped.
func (s *Service) RefreshMetadata() {
	if !s.refreshing.TryLock() {
		return
	}
	defer s.refreshing.Unlock()
	// First, since it only takes a few requests.
	s.refreshGameMetadata()
	if s.tmdb == nil {
		return
	}

	var contents []entity.Content
	listed := s.db.Model(&entity.Watched{}).Select("content_id").Where("content_id IS NOT NULL")
	if err := s.db.Where("id IN (?)", listed).Find(&contents).Error; err != nil {
		slog.Error("Stats: RefreshMetadata: Failed to get content.", "error", err)
		return
	}
	var episodes []struct{ TmdbID, SeasonNumber, EpisodeNumber int }
	if err := s.db.Model(&entity.WatchedEpisode{}).
		Distinct("contents.tmdb_id", "watched_episodes.season_number", "watched_episodes.episode_number").
		Joins("JOIN watcheds ON watcheds.id = watched_episodes.watched_id AND watcheds.deleted_at IS NULL").
		Joins("JOIN contents ON contents.id = watcheds.content_id").
		Order("contents.tmdb_id, watched_episodes.season_number, watched_episodes.episode_number").
		Scan(&episodes).Error; err != nil {
		slog.Error("Stats: RefreshMetadata: Failed to get episodes.", "error", err)
		return
	}

	failed, failedInRow := 0, 0
	// Returns false once the refresh should stop.
	track := func(err error) bool {
		if err == nil {
			failedInRow = 0
			return true
		}
		slog.Debug("Stats: RefreshMetadata: Lookup failed.", "error", err)
		failed++
		failedInRow++
		if failedInRow >= refreshMaxFailures {
			slog.Warn("Stats: RefreshMetadata: Stopping early, too many failed requests.", "error", err)
			return false
		}
		return true
	}

	// Only finished shows need the average runtime of their episodes.
	var finishedIDs []int
	if err := s.db.Model(&entity.Watched{}).Distinct("content_id").
		Where("content_id IS NOT NULL").
		Where("status = ? OR id IN (?)", entity.FINISHED,
			s.db.Model(&entity.Activity{}).Select("watched_id").Where("count_as_play = ?", true)).
		Pluck("content_id", &finishedIDs).Error; err != nil {
		slog.Error("Stats: RefreshMetadata: Failed to get finished content.", "error", err)
		return
	}
	finished := make(map[int]bool, len(finishedIDs))
	for _, id := range finishedIDs {
		finished[id] = true
	}

	for i := range contents {
		metadata, err := s.fetchMetadata(&contents[i])
		if !track(err) {
			return
		}
		if finished[contents[i].ID] && len(metadata.runtimeSeasons) > 0 {
			if _, err := s.averageEpisodeRuntime(contents[i].TmdbID, metadata.runtimeSeasons); !track(err) {
				return
			}
		}
	}
	seasons, hasSeasons := s.tmdb.(seasonProvider)
	credits, hasCredits := s.tmdb.(episodeCreditsProvider)
	type seasonKey struct{ show, season int }
	// Episodes TMDB knows of. Stats don't request credits for any others.
	known := map[seasonKey]map[int]bool{}
	for _, ep := range episodes {
		if !hasSeasons {
			break
		}
		show, season := strconv.Itoa(ep.TmdbID), strconv.Itoa(ep.SeasonNumber)
		key := seasonKey{ep.TmdbID, ep.SeasonNumber}
		if _, ok := known[key]; !ok {
			known[key] = map[int]bool{}
			details, err := seasons.SeasonDetails(show, season)
			if !track(err) {
				return
			}
			for _, e := range details.Episodes {
				known[key][e.EpisodeNumber] = true
			}
		}
		if hasCredits && known[key][ep.EpisodeNumber] {
			if _, err := credits.EpisodeCredits(show, season, strconv.Itoa(ep.EpisodeNumber)); !track(err) {
				return
			}
		}
	}
	slog.Info("Stats: RefreshMetadata: Finished.", "content", len(contents), "episodes", len(episodes), "failed", failed)
}

func (s *Service) refreshGameMetadata() {
	if s.igdb == nil {
		return
	}
	var ids []int
	listed := s.db.Model(&entity.Watched{}).Select("game_id").Where("game_id IS NOT NULL")
	if err := s.db.Model(&entity.Game{}).Where("id IN (?)", listed).Order("igdb_id").Pluck("igdb_id", &ids).Error; err != nil {
		slog.Error("Stats: RefreshMetadata: Failed to get games.", "error", err)
		return
	}
	if len(ids) == 0 {
		return
	}
	games, err := s.igdb.GameStatsDetails(ids)
	if err != nil {
		slog.Warn("Stats: RefreshMetadata: Failed to get metadata for some games.", "error", err)
	}
	slog.Info("Stats: RefreshMetadata: Finished games.", "games", len(ids), "missing", len(ids)-len(games))
}
