package stats

import (
	"log/slog"
	"strings"
	"time"
	// Embedded, since the server may run where no time zone database is installed.
	_ "time/tzdata"

	"github.com/sbondCo/Watcharr/database/entity"
)

// Stats days, months and years follow the time zone of the country in the list
// owner's settings, or UTC when it is missing or unknown.
func ownerLocation(owner entity.User) *time.Location {
	if owner.Country == nil {
		return time.UTC
	}
	name, ok := countryTimeZones[strings.ToUpper(strings.TrimSpace(*owner.Country))]
	if !ok {
		return time.UTC
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		slog.Error("Stats: failed to load time zone, using UTC", "time_zone", name, "error", err)
		return time.UTC
	}
	return location
}

// in converts a date to the time zone of the stats owner.
func (q Query) in(date time.Time) time.Time {
	if q.location == nil {
		return date.UTC()
	}
	return date.In(q.location)
}

func (q Query) now() time.Time { return q.in(time.Now()) }

// effectiveDate prefers the custom date the user gave an activity.
func (q Query) effectiveDate(created time.Time, custom *time.Time) time.Time {
	if custom != nil {
		return q.in(*custom)
	}
	return q.in(created)
}
