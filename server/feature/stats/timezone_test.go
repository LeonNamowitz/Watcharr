package stats

import (
	"testing"
	"time"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/internal/testutil"
)

func country(code string) *string { return &code }

func TestCountryTimeZonesExist(t *testing.T) {
	for code, name := range countryTimeZones {
		if _, err := time.LoadLocation(name); err != nil {
			t.Errorf("%s: %v", code, err)
		}
	}
}

func TestOwnerLocationFollowsCountry(t *testing.T) {
	for want, code := range map[string]*string{
		"UTC":              nil,
		"Europe/Berlin":    country("DE"),
		"America/New_York": country("us"),
		"Australia/Sydney": country("AU"),
	} {
		owner := entity.User{UserSettings: entity.UserSettings{Country: code}}
		if got := ownerLocation(owner).String(); got != want {
			t.Errorf("location = %s, want %s", got, want)
		}
	}
	for _, code := range []string{"", "ZZ"} {
		owner := entity.User{UserSettings: entity.UserSettings{Country: country(code)}}
		if got := ownerLocation(owner); got != time.UTC {
			t.Errorf("country %q: location = %s, want UTC", code, got)
		}
	}
}

func TestStatsDatesFollowOwnerCountry(t *testing.T) {
	db := testutil.SetupDB(t)
	content := entity.Content{TmdbID: 1, Title: "New Year", Type: entity.MOVIE}
	if err := db.Create(&content).Error; err != nil {
		t.Fatal(err)
	}
	// Already 2025 in Berlin, still 2024 in New York.
	watchedAt := time.Date(2024, 12, 31, 23, 30, 0, 0, time.UTC)
	for code, want := range map[string]string{"DE": "2025-01-01", "US": "2024-12-31"} {
		owner := entity.User{Username: code, Password: "password", UserSettings: entity.UserSettings{Country: country(code)}}
		if err := db.Create(&owner).Error; err != nil {
			t.Fatal(err)
		}
		watched := entity.Watched{UserID: owner.ID, ContentID: &content.ID, Status: entity.FINISHED}
		if err := db.Create(&watched).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&entity.Activity{UserID: owner.ID, WatchedID: watched.ID, Type: entity.ADDED_WATCHED, Data: `{"status":"FINISHED"}`, CountAsPlay: true, CustomDate: &watchedAt}).Error; err != nil {
			t.Fatal(err)
		}
		data, err := NewService(db, nil).GetStats(owner.ID, Query{Scope: ScopeLifetime, Media: "movie"})
		if err != nil || len(data.Calendar) != 1 || data.Calendar[0].Date != want {
			t.Fatalf("%s: calendar = %#v, error = %v, want %s", code, data.Calendar, err, want)
		}
	}
}
