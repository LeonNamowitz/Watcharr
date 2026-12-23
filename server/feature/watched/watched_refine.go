// Watched sorting & filtering.

package watched

import (
	"log/slog"
	"strings"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/util"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Applies 'Type' filter.
func refineFilterType(db *gorm.DB, ft []util.SupportedMedia) {
	if len(ft) <= 0 {
		return
	}
	qstr := []string{}
	astr := []any{}
	for _, v := range ft {
		switch v {
		case util.SupportedMediaMovie:
			qstr = append(qstr, "Content.type = ?")
			astr = append(astr, "movie")
		case util.SupportedMediaShow:
			qstr = append(qstr, "Content.type = ?")
			astr = append(astr, "tv")
		case util.SupportedMediaGame:
			qstr = append(qstr, "watcheds.game_id IS NOT NULL")
		case util.SupportedMediaBook:
			qstr = append(qstr, "watcheds.book_id IS NOT NULL")
		}
	}
	q := strings.Join(qstr, " OR ")
	slog.Debug("watchedRefine: Filter type.", "q", q, "astr", astr)
	db.Where(q, astr...)
}

// Applies 'Status' filter.
func refineFilterStatus(
	db *gorm.DB,
	f []entity.WatchedStatus,
	userSettings *entity.UserSettings,
) {
	if len(f) <= 0 {
		return
	}
	// Process the input data.
	fIncludesFinished := false
	for i := range f {
		// Ensure string **case** is valid WatchedStatus by converting to uppercase.
		f[i] = entity.WatchedStatus(strings.ToUpper(string(f[i])))
		if f[i] == entity.FINISHED {
			fIncludesFinished = true
			slog.Debug("refineFilterStatus: f includes FINISHED")
		}
	}
	// Apply the query.
	if fIncludesFinished &&
		userSettings != nil && util.Deref(userSettings.IncludePreviouslyWatched, false) {
		slog.Debug("refineFilterStatus: Performing query that includes previously watched.")
		db.
			// If status IN `f` OR any activity counts as a play for this
			// watched item.
			// NOTE: GORM adds parenthesis around this WHERE so that the OR
			// doesn't confuse the whole WHERE on the main query, so we don't
			// need to do that.
			Where(`watcheds.status IN ? OR EXISTS (
				SELECT 1
				FROM activities
				WHERE activities.watched_id = watcheds.id
					AND activities.count_as_play = 1
			)`, f)
	} else {
		slog.Debug("refineFilterStatus: Performing standard query.")
		db.Where("watcheds.status IN ?", f)
	}
}

// Applies meta 'Thoughts' filter.
func refineFilterThoughts(db *gorm.DB, b *bool) {
	if b == nil {
		return
	}
	v := *b
	if v {
		db.Where("watcheds.thoughts IS NOT NULL AND watcheds.thoughts != ''")
		return
	}
	db.Where("watcheds.thoughts IS NULL OR watcheds.thoughts = ''")
}

// Applies meta 'Rated' filter.
func refineFilterRated(db *gorm.DB, b *bool) {
	if b == nil {
		return
	}
	v := *b
	if v {
		db.Where("watcheds.rating IS NOT NULL AND watcheds.rating != 0")
		return
	}
	db.Where("watcheds.rating IS NULL OR watcheds.rating = 0")
}

// Applies sorts to list.
// Takes in userId of user who owns the list we are sorting, since some sorts
// may require it for subqueries (eg LastFinished).
func refineSort(
	db *gorm.DB,
	userId uint,
	sort domain.WatchedSort,
	dir domain.SortDirection,
) {
	if sort == "" {
		return
	}
	obc := func(c clause.Column) clause.OrderByColumn {
		o := clause.OrderByColumn{}
		if dir == domain.WatchedSortDirAsc {
			o.Desc = false
		} else {
			o.Desc = true
		}
		o.Column = c
		return o
	}
	switch sort {
	case domain.WatchedSortDateAdded:
		db.
			// An edited add/import activity date is the user-visible date added.
			// Ignore import activity creation dates because they describe when
			// the import ran, then fall back to the watched entry's created_at.
			Joins(`LEFT JOIN (
					SELECT
						watched_id AS a_watched_id,
						MAX(COALESCE(custom_date, created_at)) AS a_date_added
					FROM activities
					WHERE
						(
							type = ?
							OR (type IN ? AND custom_date IS NOT NULL)
						)
						AND deleted_at IS NULL
						AND user_id = ?
					GROUP BY watched_id
				) date_added_activity ON date_added_activity.a_watched_id = watcheds.id`,
				entity.ADDED_WATCHED,
				[]entity.ActivityType{
					entity.IMPORTED_WATCHED,
					entity.IMPORTED_WATCHED_JF,
					entity.IMPORTED_WATCHED_PLEX,
				},
				userId).
			Order(obc(clause.Column{
				Name: "COALESCE(date_added_activity.a_date_added, watcheds.created_at)",
				Raw:  true,
			}))
	case domain.WatchedSortLastChanged:
		db.
			// Match the date shown in the activity feed, including custom dates.
			// Keep updated_at as the fallback for entries without activity.
			Joins(`LEFT JOIN (
					SELECT
						watched_id AS a_watched_id,
						MAX(COALESCE(custom_date, created_at)) AS a_last_changed
					FROM activities
					WHERE
						deleted_at IS NULL
						AND user_id = ?
					GROUP BY watched_id
				) last_changed_activity ON last_changed_activity.a_watched_id = watcheds.id`,
				userId).
			Order(obc(clause.Column{
				Name: "COALESCE(last_changed_activity.a_last_changed, watcheds.updated_at)",
				Raw:  true,
			}))
	case domain.WatchedSortLastFinished:
		db.
			// This join looks for the latest activity that counts as a play
			// for each watched entry. The date of these is used in the sort
			// below.
			// Note: Technically the join subquery will process ALL activities
			// that the user has by their user_id, BUT this is okay since we
			// use this sorting over the users entire watched list, so we want
			// to process every activity to join to main list for the sort
			// anyways. I'm making this note because previously I had left out
			// the user_id WHERE, which results in all activities in the table
			// being processed, which is obviously NOT wanted (cuz its slower).
			Joins(`LEFT JOIN (
					SELECT
						watched_id AS a_watched_id,
						MAX(COALESCE(custom_date, created_at)) AS a_sort_by_date
					FROM activities
					WHERE
						count_as_play = 1
						AND deleted_at IS NULL
						AND user_id = ?
					GROUP BY watched_id
				) q ON q.a_watched_id = watcheds.id`, userId).
			Order(obc(clause.Column{Name: "q.a_sort_by_date"}))
	case domain.WatchedSortRating:
		db.Order(obc(clause.Column{Name: "watcheds.rating"}))
	case domain.WatchedSortPlaytime:
		// Only games with recorded playtime participate in this sort. Other
		// media, and games without playtime, retain their insertion order.
		db.
			Order(clause.OrderByColumn{
				Column: clause.Column{
					Name: "CASE WHEN watcheds.game_id IS NOT NULL AND watcheds.playtime_hours IS NOT NULL THEN 0 ELSE 1 END",
					Raw:  true,
				},
			}).
			Order(obc(clause.Column{Name: "watcheds.playtime_hours"})).
			Order(clause.OrderByColumn{
				Column: clause.Column{Name: "watcheds.id"},
			})
	case domain.WatchedSortAlphabetical:
		db.Order(obc(clause.Column{
			Name: "COALESCE(`Content`.`title`, `Game`.`name`, `Book`.`title`)",
			Raw:  true,
		}))
	case domain.WatchedSortDateReleased:
		db.Order(obc(clause.Column{
			Name: "COALESCE(`Content`.`release_date`, `Game`.`release_date`, `Book`.`release_date`)",
			Raw:  true,
		}))
	}
}

// Keep pinned items to top.
func refineSortPinned(db *gorm.DB) {
	db.Order(clause.OrderByColumn{
		Column: clause.Column{Name: "watcheds.pinned"},
		Desc:   true,
	})
}

// GORM SCOPE. Applies Tag filter.
//
// This isn't included in the `watchedRefineFilter` scope because the queries
// need control over where a COUNT is ran for the MaximumResults.
//
// **IMPORTANT NOTE**: tagID must be verified for ownership outside this func!
func watchedRefineFilterTag(tagID uint) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		if tagID == 0 {
			return db
		}
		return db.Where(`EXISTS (
			SELECT 1 FROM watched_tags wt
			WHERE wt.watched_id = watcheds.id AND wt.tag_id = ?
		)`, tagID)
	}
}

// list data.
// gorm scope for applying filters to watched
func watchedRefineFilter(
	wr domain.WatchedGetPageRequest,
	userSettings *entity.UserSettings,
) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		// Apply filters
		refineFilterType(db, wr.FilterType)
		refineFilterStatus(db, wr.FilterStatus, userSettings)
		refineFilterThoughts(db, wr.FilterThoughts)
		refineFilterRated(db, wr.FilterRated)
		return db
	}
}

// list data.
// gorm scope for applying sort to watched
func watchedRefineSort(wr domain.WatchedGetPageRequest, userId uint) func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		// Apply sort
		refineSortPinned(db)
		refineSort(db, userId, wr.Sort, wr.SortDir)
		return db
	}
}
