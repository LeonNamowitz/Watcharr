package game

import (
	"errors"
	"log/slog"
	"os"
	"path"
	"strconv"
	"time"

	"github.com/sbondCo/Watcharr/config"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/image"
	"github.com/sbondCo/Watcharr/media/igdb"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Service struct {
	db   *gorm.DB
	igdb *igdb.IGDB
}

func NewService(db *gorm.DB, igdb *igdb.IGDB) *Service {
	return &Service{
		db,
		igdb,
	}
}

// Download a game cover and save it to our images.
func (s *Service) cacheCover(coverID string) (entity.Image, error) {
	return image.
		NewSaver(
			s.db,
			"games",
			image.ValidateOptions{
				// To avoid losing quality, we want to keep png format
				// for our game posters.
				ToFormat: image.ValidateAllowedFormatPNG,
			},
		).
		DownloadAndInsertFromUrl(
			"https://images.igdb.com/igdb/image/upload/t_cover_big/" +
				coverID + ".png")
}

// Cache(save) game to our table
func (s *Service) saveGame(c *entity.Game, onlyUpdate bool) error {
	slog.Info("Saving game to db", "id", c.IgdbID, "name", c.Name)
	if c.IgdbID == 0 || c.Name == "" {
		slog.Error("saveGame: content missing id or name!", "id", c.IgdbID, "name", c.Name)
		return errors.New("game missing id or title")
	}
	if c.CoverID != "" {
		p, err := s.cacheCover(c.CoverID)
		if err != nil {
			slog.Error("saveGame: Failed to cache game cover.", "error", err)
		} else {
			slog.Debug("saveGame: Cached game cover", "p", p)
			c.PosterID = &p.ID
		}
	}
	var res *gorm.DB
	if onlyUpdate {
		// We only want to update an existing row, if it exists.
		res = s.db.Model(&entity.Game{}).Where("igdb_id = ?", c.IgdbID).Updates(c)
		if res.Error != nil {
			slog.Error("saveGame: Error updating game in database", "error", res.Error.Error())
			return errors.New("failed to update cached game in database")
		}
	} else {
		// On conflict, update existing row with details incase any were updated/missing.
		res = s.db.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "igdb_id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"name",
				"cover_id",
				"summary",
				"storyline",
				"release_date",
				"rating",
				"rating_count",
				"status",
				"game_modes",
				"genres",
			}),
		}).Create(&c)
		if res.Error != nil {
			// Error if anything but unique contraint error
			if res.Error != gorm.ErrDuplicatedKey {
				slog.Error("saveGame: Error creating game in database", "error", res.Error.Error())
				return errors.New("failed to cache game in database")
			}
		}
	}
	return nil
}

func (s *Service) cacheGame(g igdb.GameDetailsBasicResponse, onlyUpdate bool) (entity.Game, error) {
	slog.Debug("cacheGame", "game_details", g)
	var (
		gameModes string
		genres    string
		platforms string
	)
	if len(g.GameModes) > 0 {
		for _, v := range g.GameModes {
			gameModes += v.Name + "|"
		}
	}
	if len(g.Genres) > 0 {
		for _, v := range g.Genres {
			genres += v.Name + "|"
		}
	}
	if len(g.Platforms) > 0 {
		for _, v := range g.Platforms {
			platforms += v.Name + "|"
		}
	}
	c := entity.Game{
		IgdbID:      g.ID,
		Name:        g.Name,
		CoverID:     g.Cover.ImageID,
		Summary:     g.Summary,
		Storyline:   g.Storyline,
		ReleaseDate: &g.FirstReleaseDate.Time,
		Rating:      (g.Rating),
		RatingCount: g.RatingCount,
		Status:      g.Status,
		Category:    g.Category,
		GameModes:   gameModes,
		Genres:      genres,
		Platforms:   platforms,
	}
	err := s.saveGame(&c, onlyUpdate)
	if err != nil {
		slog.Error("cacheGame: Failed to save game!", "error", err)
		return entity.Game{}, errors.New("failed to save game")
	}
	return c, nil
}

// RefreshPosters caches covers again for games whose cover was changed on IGDB,
// or whose cached cover is missing. Old versions of the image cleanup task
// removed covers that were still in use, leaving games without their image.
func (s *Service) RefreshPosters() {
	var games []entity.Game
	if err := s.db.Preload("Poster").Find(&games).Error; err != nil {
		slog.Error("RefreshPosters: Failed to get games.", "error", err)
		return
	}
	ids := make([]int, 0, len(games))
	for _, g := range games {
		ids = append(ids, g.IgdbID)
	}
	// Covers that couldn't be fetched aren't in the map, for those we can still
	// restore a missing image using the cover id we have saved.
	covers, err := retry(func() (map[int]string, error) {
		return s.igdb.GameCovers(ids)
	})
	if err != nil {
		slog.Error("RefreshPosters: Failed to get current covers.", "error", err)
	}
	refreshed := 0
	for _, g := range games {
		coverID := g.CoverID
		if current := covers[g.IgdbID]; current != "" {
			coverID = current
		}
		if coverID == "" || (coverID == g.CoverID && posterExists(g.Poster)) {
			continue
		}
		p, err := retry(func() (entity.Image, error) {
			return s.cacheCover(coverID)
		})
		if err != nil {
			// Leave the game as is, so it will be tried again on the next run.
			slog.Error("RefreshPosters: Failed to cache cover.", "igdb_id", g.IgdbID, "error", err)
			continue
		}
		if err := s.db.Model(&entity.Game{}).Where("id = ?", g.ID).Updates(map[string]any{
			"cover_id":  coverID,
			"poster_id": p.ID,
		}).Error; err != nil {
			slog.Error("RefreshPosters: Failed to update game.", "igdb_id", g.IgdbID, "error", err)
			continue
		}
		refreshed++
		// Don't hammer the image server.
		time.Sleep(100 * time.Millisecond)
	}
	slog.Info("RefreshPosters: Finished.", "games", len(games), "refreshed", refreshed)
}

// Try up to 3 times, so a dropped connection doesn't fail the request.
// Returns the result of the last try.
func retry[T any](f func() (T, error)) (T, error) {
	res, err := f()
	for i := 1; err != nil && i < 3; i++ {
		time.Sleep(time.Duration(i) * time.Second)
		res, err = f()
	}
	return res, err
}

// If the image is in the db and its file is on disk.
func posterExists(p *entity.Image) bool {
	if p == nil {
		return false
	}
	_, err := os.Stat(path.Join(config.DataPath, p.Path))
	return !errors.Is(err, os.ErrNotExist)
}

func (s *Service) GetOrCache(igdbID int) (entity.Game, error) {
	var game entity.Game
	s.db.Where("igdb_id = ?", igdbID).Find(&game)

	// Create game if not found from our db
	if game == (entity.Game{}) {
		slog.Debug("GetOrCache: Game not in db, fetching...")

		resp, err := s.igdb.GameDetailsBasic(strconv.Itoa(igdbID))
		if err != nil {
			slog.Error("GetOrCache: content api request failed", "error", err)
			return game, errors.New("failed to find requested games")
		}

		game, err = s.cacheGame(resp, false)
		if err != nil {
			slog.Error("GetOrCache: failed to cache game",
				"igdb_id", igdbID,
				"err", err)
			return game, errors.New("failed to cache content")
		}
	}

	return game, nil
}
