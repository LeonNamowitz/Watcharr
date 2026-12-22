package stats

import (
	"time"

	"github.com/sbondCo/Watcharr/database/entity"
)

// Legacy finishes have no recorded status history to supply or suppress a play.
func hasLegacyFinish(r *watchedRecord) bool {
	if len(r.plays) > 0 || r.watched.Status != entity.FINISHED || r.watched.CreatedAt.IsZero() {
		return false
	}
	for _, activity := range r.watched.Activity {
		if topLevelStatus(activity) != "" {
			return false
		}
	}
	return true
}

// Finished legacy rows without status history use their original recorded date.
func recordsForHours(records []*watchedRecord, q Query) []*watchedRecord {
	result := []*watchedRecord{}
	for _, r := range records {
		clone := *r
		clone.plays = gameDatesInScope(r.plays, q)
		if hasLegacyFinish(r) {
			clone.plays = gameDatesInScope([]time.Time{r.watched.CreatedAt.In(statsLocation)}, q)
		}
		if len(clone.plays) > 0 {
			result = append(result, &clone)
		}
	}
	return result
}

// Finishing a show covers all of its episodes, including those watched in the
// years before. Counts them by watched ID, so a year only gets the hours that
// aren't part of an earlier one. Episodes up to a previous finish belong to that
// finish, which makes the next one a full rewatch.
func episodesFromEarlierYears(records, episodes []*watchedRecord, q Query) map[uint]int {
	result := map[uint]int{}
	if q.Scope != ScopeYear {
		return result
	}
	previousFinish := map[uint]time.Time{}
	for _, r := range records {
		for _, d := range r.plays {
			if d.Year() < q.Year && d.After(previousFinish[r.watched.ID]) {
				previousFinish[r.watched.ID] = d
			}
		}
	}
	for _, ep := range episodes {
		// Specials aren't part of a show's episode count.
		if ep.episode.SeasonNumber == 0 {
			continue
		}
		id := ep.parent.watched.ID
		for _, d := range ep.plays {
			if d.Year() < q.Year && d.After(previousFinish[id]) {
				result[id]++
				break
			}
		}
	}
	return result
}

// Whole-show finishes cover all episodes. Explicit episode finishes only add
// time beyond that coverage, so marking both does not double the estimate.
// Episodes in earlier were already counted for a previous year.
func estimatedHours(records, episodes []*watchedRecord, earlier map[uint]int) *float64 {
	whole, individual := map[uint]float64{}, map[uint]float64{}
	for _, r := range records {
		minutes := float64(r.content.Runtime) * float64(len(r.plays))
		if r.content.Type == entity.SHOW {
			count := int(r.content.NumberOfEpisodes)
			minutes = float64(r.content.Runtime) * float64(len(r.plays)*count-min(earlier[r.watched.ID], count))
		}
		whole[r.watched.ID] += minutes
	}
	for _, ep := range episodes {
		runtime := ep.content.Runtime
		if runtime == 0 {
			runtime = ep.parent.content.Runtime
		}
		individual[ep.parent.watched.ID] += float64(runtime) * float64(len(ep.plays))
	}
	for id, minutes := range individual {
		if minutes > whole[id] {
			whole[id] = minutes
		}
	}
	hours := float64(0)
	for _, minutes := range whole {
		hours += minutes / 60
	}
	return &hours
}
