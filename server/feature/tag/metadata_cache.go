package tag

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
)

const (
	metadataRefreshAfter = 7 * 24 * time.Hour
	// Failures in a row before a refresh assumes TMDB is unavailable.
	metadataMaxFailures = 10
)

func validSuggestionKind(kind suggestionKind) bool {
	switch kind {
	case suggestionKindAll, suggestionKindGenre, suggestionKindKeyword, suggestionKindComposer,
		suggestionKindLanguage, suggestionKindCollection, suggestionKindFuture,
		suggestionKindGameGenre, suggestionKindGameMode, suggestionKindGameFuture, suggestionKindGameCategory:
		return true
	}
	return false
}

// Game and release date suggestions only need what is already in our database.
func needsContentMetadata(kind suggestionKind) bool {
	switch kind {
	case suggestionKindFuture, suggestionKindGameGenre, suggestionKindGameMode, suggestionKindGameFuture, suggestionKindGameCategory:
		return false
	}
	return true
}

// Every facet is requested at once, so each title costs a single request no
// matter how many suggestion categories are opened.
func metadataParams(contentType entity.ContentType) map[string]string {
	credits := "credits"
	if contentType == entity.SHOW {
		credits = "aggregate_credits"
	}
	return map[string]string{"append_to_response": "keywords," + credits}
}

type metadataCacheEntry struct {
	Version int
	// When the entry is due a background refresh. It is still served after this.
	ExpiresAt time.Time
	Metadata  contentMetadata
}

func metadataCacheKey(content *entity.Content) string {
	return fmt.Sprintf("%s-%d-all", content.Type, content.TmdbID)
}

// Cache public provider facets only. Ownership and tag membership are queried
// afresh by each endpoint; never persist an owner's watched data or candidates.
//
// Cached facets are returned regardless of age, only titles we have never seen
// make the user wait. RefreshMetadata is responsible for updating old entries.
func (s *Service) cachedContentMetadata(item entity.Watched) (contentMetadata, error) {
	metadata, err := s.getMetadata(item.Content, true)
	if err != nil {
		return contentMetadata{}, err
	}
	metadata.media = domain.NewMediaFromWatched(&item, ptr(domain.NewWatchedDtoForLists(&item)))
	return metadata, nil
}

func (s *Service) getMetadata(content *entity.Content, allowStale bool) (contentMetadata, error) {
	key := metadataCacheKey(content)
	result, err, _ := s.metadataRequests.Do(key, func() (any, error) {
		if entry, ok := s.loadMetadata(key); ok && (allowStale || s.now().Before(entry.ExpiresAt)) {
			return entry.Metadata, nil
		}
		metadata, err := s.fetchContentMetadata(content)
		if err != nil {
			return contentMetadata{}, err
		}
		entry := metadataCacheEntry{Version: 1, ExpiresAt: s.now().Add(metadataRefreshAfter), Metadata: metadata}
		s.metadataCache.Store(key, entry)
		if s.metadataCacheDir != "" {
			if err := s.saveMetadata(key, entry); err != nil {
				slog.Warn("Tag suggestions: failed saving metadata cache", "error", err)
			}
		}
		return metadata, nil
	})
	if err != nil {
		return contentMetadata{}, err
	}
	return result.(contentMetadata), nil
}

// RefreshMetadata fetches facets that are missing or old for all content on
// users lists, so the bulk editor doesn't have to when it is opened.
// Works through one title at a time to leave room for requests made by users.
// Progress is saved per title, so a restart continues where it stopped.
func (s *Service) RefreshMetadata() {
	if s.tmdb == nil || !s.metadataRefreshing.TryLock() {
		return
	}
	defer s.metadataRefreshing.Unlock()
	s.removeLegacyMetadata()

	var contents []entity.Content
	listed := s.db.Model(&entity.Watched{}).Select("content_id").Where("content_id IS NOT NULL")
	if err := s.db.Where("id IN (?)", listed).Find(&contents).Error; err != nil {
		slog.Error("RefreshMetadata: Failed to get content.", "error", err)
		return
	}
	refreshed, failed, failedInRow := 0, 0, 0
	for i := range contents {
		content := &contents[i]
		if entry, ok := s.loadMetadata(metadataCacheKey(content)); ok && s.now().Before(entry.ExpiresAt) {
			continue
		}
		if _, err := s.getMetadata(content, false); err != nil {
			slog.Debug("RefreshMetadata: Failed to get metadata.", "type", content.Type, "tmdb_id", content.TmdbID, "error", err)
			failed++
			failedInRow++
			if failedInRow >= metadataMaxFailures {
				slog.Warn("RefreshMetadata: Stopping early, too many failed requests.", "error", err)
				break
			}
			continue
		}
		failedInRow = 0
		refreshed++
	}
	slog.Info("RefreshMetadata: Finished.", "content", len(contents), "refreshed", refreshed, "failed", failed)
}

// Facets used to be saved in one file per category, these are no longer read.
func (s *Service) removeLegacyMetadata() {
	if s.metadataCacheDir == "" {
		return
	}
	for _, category := range []string{"basic", "keywords", "composers"} {
		files, _ := filepath.Glob(filepath.Join(s.metadataCacheDir, "*-"+category+".json"))
		for _, file := range files {
			if err := os.Remove(file); err != nil {
				slog.Debug("RefreshMetadata: Failed to remove legacy cache file.", "error", err)
			}
		}
	}
}

func (s *Service) loadMetadata(key string) (metadataCacheEntry, bool) {
	if cached, ok := s.metadataCache.Load(key); ok {
		return cached.(metadataCacheEntry), true
	}
	if s.metadataCacheDir != "" {
		data, err := os.ReadFile(filepath.Join(s.metadataCacheDir, key+".json"))
		var entry metadataCacheEntry
		if err == nil && json.Unmarshal(data, &entry) == nil && entry.Version == 1 {
			s.metadataCache.Store(key, entry)
			return entry, true
		}
	}
	return metadataCacheEntry{}, false
}

func (s *Service) saveMetadata(key string, entry metadataCacheEntry) error {
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.metadataCacheDir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(s.metadataCacheDir, ".metadata-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(s.metadataCacheDir, key+".json"))
}
