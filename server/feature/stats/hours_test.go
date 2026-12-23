package stats

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/internal/testutil"
	"github.com/sbondCo/Watcharr/media/tmdb"
)

func TestHoursFinishedShowAndEpisodeCoverage(t *testing.T) {
	d := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	show := &watchedRecord{content: &entity.Content{Type: entity.SHOW, Runtime: 30, NumberOfEpisodes: 10}, plays: []time.Time{d}}
	show.watched.ID = 1
	episode := &watchedRecord{parent: show, content: &entity.Content{Runtime: 30}, plays: []time.Time{d}}
	if got := *estimatedHours([]*watchedRecord{show}, []*watchedRecord{episode}, nil); got != 5 {
		t.Fatalf("show completion must cover all episodes without counting explicit finishes twice: %v", got)
	}
	if got := *estimatedHours(nil, []*watchedRecord{episode}, nil); got != 0.5 {
		t.Fatalf("episode-only viewing must still contribute: %v", got)
	}
	show.plays = append(show.plays, d)
	if got := *estimatedHours([]*watchedRecord{show}, []*watchedRecord{episode}, nil); got != 10 {
		t.Fatalf("whole-show rewatches must contribute another full runtime: %v", got)
	}
}

func TestHoursFinishedLegacyShowUsesRecordedYear(t *testing.T) {
	show := &watchedRecord{content: &entity.Content{Type: entity.SHOW, Runtime: 30, NumberOfEpisodes: 10}}
	show.watched.Status = entity.FINISHED
	show.watched.CreatedAt = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, year := range []int{2024, 2025} {
		got := *estimatedHours(recordsForHours([]*watchedRecord{show}, Query{Scope: ScopeYear, Year: year}), nil, nil)
		want := float64(0)
		if year == 2025 {
			want = 5
		}
		if got != want {
			t.Fatalf("year %d hours: got %v, want %v", year, got, want)
		}
	}
}

func TestHoursDoesNotInferFinishesFromStatusHistory(t *testing.T) {
	for _, status := range []entity.WatchedStatus{entity.PLANNED, entity.FINISHED} {
		t.Run(string(status), func(t *testing.T) {
			movie := libraryRecord(1, entity.FINISHED,
				libraryActivity(1, entity.ADDED_WATCHED, string(status), "2024-01-01", false),
				libraryActivity(2, entity.STATUS_CHANGED, "FINISHED", "2025-02-01", false),
			)
			movie.watched.CreatedAt = date("2024-01-01")
			movie.content.Runtime = 120
			for _, q := range []Query{{Scope: ScopeLifetime}, {Scope: ScopeYear, Year: 2024}, {Scope: ScopeYear, Year: 2025}} {
				if hours := *estimatedHours(recordsForHours([]*watchedRecord{movie}, q), nil, nil); hours != 0 {
					t.Fatalf("uncounted finish must not infer hours from creation date for %#v: %v", q, hours)
				}
			}
		})
	}
}

func TestStatsLegacyFinishYearsAreAvailable(t *testing.T) {
	for _, media := range []entity.ContentType{entity.MOVIE, entity.SHOW} {
		t.Run(string(media), func(t *testing.T) {
			db := testutil.SetupDB(t)
			owner := entity.User{Username: "legacy-hours-owner", Password: "password", UserSettings: entity.UserSettings{Country: country("DE")}}
			if err := db.Create(&owner).Error; err != nil {
				t.Fatal(err)
			}
			content := entity.Content{TmdbID: 11231, Type: media, Title: "Legacy finish", Runtime: 120, NumberOfEpisodes: 1}
			if err := db.Create(&content).Error; err != nil {
				t.Fatal(err)
			}
			watched := entity.Watched{UserID: owner.ID, ContentID: &content.ID, Status: entity.FINISHED}
			watched.CreatedAt = date("2019-01-01")
			if err := db.Create(&watched).Error; err != nil {
				t.Fatal(err)
			}
			service := NewService(db, nil)
			for _, q := range []Query{{Scope: ScopeLifetime, Media: string(media)}, {Scope: ScopeYear, Year: 2019, Media: string(media)}} {
				data, err := service.GetStats(owner.ID, q)
				if err != nil {
					t.Fatal(err)
				}
				if !containsYear(data.AvailableYears, 2019) || data.Summary.Hours == nil || *data.Summary.Hours != 2 {
					t.Fatalf("legacy finish hours must have a selectable year: years=%v hours=%v", data.AvailableYears, data.Summary.Hours)
				}
			}
		})
	}
}

func TestHoursLeaveEpisodesWatchedInEarlierYearsToThoseYears(t *testing.T) {
	content := &entity.Content{Type: entity.SHOW, Runtime: 60, NumberOfEpisodes: 10}
	show := &watchedRecord{content: content, plays: []time.Time{date("2025-06-01")}}
	show.watched.ID = 1
	episodes := []*watchedRecord{}
	watch := func(season, count int, day string) {
		for i := 1; i <= count; i++ {
			episodes = append(episodes, &watchedRecord{
				parent: show, content: &entity.Content{Runtime: 60}, plays: []time.Time{date(day)},
				episode: &entity.WatchedEpisode{SeasonNumber: season, EpisodeNumber: i},
			})
		}
	}
	hours := func(year int) float64 {
		q := Query{Scope: ScopeYear, Year: year}
		if year == 0 {
			q = Query{Scope: ScopeLifetime}
		}
		records := []*watchedRecord{show}
		return *estimatedHours(recordsForHours(records, q), recordsForHours(episodes, q), episodesFromEarlierYears(records, episodes, q))
	}
	watch(1, 7, "2024-06-01")
	watch(2, 3, "2025-05-01")
	for year, want := range map[int]float64{2024: 7, 2025: 3, 0: 10} {
		if got := hours(year); got != want {
			t.Fatalf("year %d hours: got %v, want %v", year, got, want)
		}
	}
	// Those episodes belong to the first finish, so the next one is a rewatch.
	show.plays = append(show.plays, date("2026-06-01"))
	if got := hours(2026); got != 10 {
		t.Fatalf("a rewatch must count the whole show: %v", got)
	}
	// Specials aren't part of the episodes covered by a finish.
	episodes = nil
	watch(0, 2, "2024-06-01")
	if got := hours(2025); got != 10 {
		t.Fatalf("specials must not reduce a finish: %v", got)
	}
}

type runtimeTMDB struct{ failingTMDB }

func (runtimeTMDB) ShowDetails(tmdb.ShowDetailsOptions) (tmdb.ShowDetails, error) {
	var d tmdb.ShowDetails
	err := json.Unmarshal([]byte(`{"number_of_episodes":4,"seasons":[{"season_number":0,"episode_count":1},{"season_number":1,"episode_count":2},{"season_number":2,"episode_count":2}]}`), &d)
	return d, err
}

func (runtimeTMDB) SeasonDetails(_, season string) (tmdb.SeasonDetails, error) {
	var d tmdb.SeasonDetails
	body, ok := map[string]string{
		"1": `{"episodes":[{"runtime":40},{"runtime":50}]}`,
		// Episodes without a runtime must not lower the average.
		"2": `{"episodes":[{"runtime":60},{"runtime":0}]}`,
	}[season]
	if !ok {
		return d, errors.New("unexpected season " + season)
	}
	err := json.Unmarshal([]byte(body), &d)
	return d, err
}

func TestHoursUseAverageEpisodeRuntimeWhenShowHasNone(t *testing.T) {
	db := testutil.SetupDB(t)
	owner := entity.User{Username: "runtime-owner", Password: "password", UserSettings: entity.UserSettings{Country: country("DE")}}
	db.Create(&owner)
	content := entity.Content{TmdbID: 5, Type: entity.SHOW, Title: "No runtime"}
	db.Create(&content)
	w := entity.Watched{UserID: owner.ID, ContentID: &content.ID, Status: entity.FINISHED}
	db.Create(&w)
	db.Create(&entity.Activity{UserID: owner.ID, WatchedID: w.ID, CountAsPlay: true, CustomDate: dateTime("2025-01-01")})
	for _, q := range []Query{{Scope: ScopeLifetime, Media: "tv"}, {Scope: ScopeYear, Year: 2025, Media: "tv"}} {
		data, err := NewService(db, runtimeTMDB{}).GetStats(owner.ID, q)
		if err != nil || data.Metadata.Partial {
			t.Fatalf("%#v %v", data.Metadata, err)
		}
		// 4 episodes of 50 minutes.
		if got := *data.Summary.Hours; got < 3.33 || got > 3.34 {
			t.Fatalf("%s hours: %v", q.Scope, got)
		}
		if data.HighsLows.Longest == nil {
			t.Fatal("shows with an average runtime must be ranked by it")
		}
	}
}
