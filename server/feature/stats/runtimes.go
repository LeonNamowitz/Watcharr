package stats

import (
	"errors"
	"math"
	"strconv"
	"sync"

	"github.com/sbondCo/Watcharr/database/entity"
)

// TMDB has no episode runtime for many shows, but does for their episodes.
// Averages all given seasons, ignoring any that can't be loaded.
func (s *Service) averageEpisodeRuntime(tmdbID int, seasons []int) (uint32, error) {
	provider, ok := s.tmdb.(seasonProvider)
	if !ok {
		return 0, nil
	}
	total, count := 0, 0
	var failures []error
	for _, season := range seasons {
		if err := s.db.Statement.Context.Err(); err != nil {
			return 0, err
		}
		details, err := provider.SeasonDetails(strconv.Itoa(tmdbID), strconv.Itoa(season))
		if err != nil {
			failures = append(failures, err)
			continue
		}
		for _, ep := range details.Episodes {
			if ep.Runtime > 0 {
				total += ep.Runtime
				count++
			}
		}
	}
	if count == 0 {
		return 0, errors.Join(failures...)
	}
	return uint32(math.Round(float64(total) / float64(count))), errors.Join(failures...)
}

// Sets the average episode runtime on the metadata of shows without a runtime.
// Returns the titles of shows with seasons that failed to load.
func (s *Service) fillShowRuntimes(records []*watchedRecord, metadata map[string]contentMetadata) []string {
	shows := map[string]*entity.Content{}
	for _, r := range records {
		key := contentKey(r.content)
		if data := metadata[key]; data.card != nil && len(data.runtimeSeasons) > 0 {
			shows[key] = data.card
		}
	}
	failed := []string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, metadataWorkers)
	for key, show := range shows {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			runtime, err := s.averageEpisodeRuntime(show.TmdbID, metadata[key].runtimeSeasons)
			show.Runtime = runtime
			if err != nil {
				mu.Lock()
				failed = append(failed, show.Title)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return failed
}
