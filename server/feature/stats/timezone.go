package stats

import (
	"time"
	// Embedded, since the server may run where no time zone database is installed.
	_ "time/tzdata"
)

// Stats days, months and years follow this time zone.
// Keep in sync with STATS_TIME_ZONE in src/lib/stats/format.ts.
var statsLocation = mustLoadLocation("Europe/Berlin")

func mustLoadLocation(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return location
}

func statsNow() time.Time { return time.Now().In(statsLocation) }
