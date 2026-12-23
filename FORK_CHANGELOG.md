# Fork Changelog

What [LeonNamowitz/Watcharr](https://github.com/LeonNamowitz/Watcharr) adds,
fixes and does differently compared to
[sbondCo/Watcharr](https://github.com/sbondCo/Watcharr).

- **Based on:** upstream v4.6.1, fully merged. The fork's own version number
  (`4.3.0-lv8`) has not been raised since, so it looks older than it is.
- **Last updated:** 2026-12-23

This page describes the fork as it is now, not every step along the way. For
upstream's own changes, see [CHANGELOG.md](CHANGELOG.md).

- [New features](#new-features)
- [Fixes](#fixes)
- [Differences from upstream](#differences-from-upstream)
- [Compatibility](#compatibility)

## New features

### Public lists

Upstream only shows shared lists to logged-in users. Here, anyone with the link
can open a list that is not set to private, without an account.

- Browse, sort, filter and search the list.
- Open read-only pages for movies, shows, games and books, with the owner's
  rating, review and activity. Reviews are hidden behind a spoiler button.
- Open actor, crew and author pages, based on the list owner's data.
- See the owner's stats page.
- Shared links show a preview with title and image in chat apps and on social
  media.

Private lists stay closed. Private thoughts, activity notes and tags are never
sent to visitors, and nothing can be changed from a public page. Global searches
from public pages are rate limited.

### Stats page

A page for movies, TV and games, either for a single year or for all time. Open
it from the profile menu or from a public list.

- Totals, hours, average rating and activity over time.
- A calendar with streaks and the busiest day.
- Highest rated titles, episodes and decades, and where your ratings differ most
  from TMDB or IGDB.
- Genres, countries, languages, studios, cast and crew. Games get platforms,
  modes, themes, developers and publishers.
- Watchlist growth, and how long titles wait before you get to them.
- Milestones, longest and shortest reviews, and highly rated titles you have not
  seen yet.
- Most charts open the list of titles behind them.
- Sections can be reordered per media type. The order also applies to your public
  stats.

Hours for movies and shows are estimates. Hours for games are the ones you enter.

Dates follow the time zone of the country in your settings. Countries with several
time zones use a single one, for example New York for the US. Without a country,
UTC is used.

### Games

- Track hours played. They appear on the game page, on posters, in the activity
  and on public lists, and you can sort by them. Watcharr exports and imports
  include them.
- Link to a HowLongToBeat search for the game.
- Switch between **Movies & TV** and **Games** with one click.

### Rating Helper

A guided way to rate a movie, show or game, opened from its page. Start with a
first impression, compare it with titles you have already rated, then adjust and
save the suggested rating.

### Tags

- Reorder tags with drag and drop, on desktop and mobile.
- Add many titles to a tag at once. Search your list, or use suggestions by genre,
  keyword, composer, original language, collection, game mode, game category or
  future release.

### Search

- Switch between **Your list** and **Global**. Your list comes first, and the main
  app switches to Global by itself if your list has no match.
- List search tolerates typos and ignores punctuation, spacing and word order.
- Combine several media types, or search for people only.
- Searching all types globally also returns books.

### Watched list and posters

- **Finished**, **All Items** and **Watchlist** buttons set filter and sort in one
  click.
- New poster details: hours played and the date you last finished a title. The
  date is also shown on the title's own page.
- Going back restores your scroll position and the loaded items on lists, search
  and person pages.

### Person pages

- Filter credits by **All**, **Watched**, **Planned** and **Missing**, with counts.
- Sort by your own rating.
- Titles you have seen are dimmed. Turn this off with **Highlight Seen** under
  Shown Details.
- Sorting and filters are remembered until you close the browser.
- Book authors have the same kind of page, and book pages link to it.

## Fixes

Problems that also exist in upstream v4.6.1.

- **Ratings:** decimal and 0-100 ratings were cut to whole numbers in the activity
  history.
- **Sorting:** "Date Added" and "Last Changed" ignored custom activity dates.
- **Activity:** adding only a note also set a custom date.
- **Posters:** some stayed stuck on an old or broken image. They now fall back to
  the online image, and game covers are refreshed daily.
- **Posters:** the fly-in animation could run out of order, and enlarging a poster
  at the bottom edge could make the scrollbar flicker.
- **Person pages:** a credit went missing when a movie and a show shared the same
  TMDB ID.
- **Filters:** unset "Thoughts" and "Rated" filters counted as active.
- **Trakt import:** movies got an extra empty episode, and large files could fail.
- **Watcharr import:** books in an export file could not be imported again.
- **Book pages:** the providers block stayed empty. It now links to Open Library,
  as does the rating source on public book pages.
- **Open Library:** slow requests, invalid IDs and some birth and death dates
  caused errors.
- **Search:** searching for games failed when game support was turned off.
- **TMDB and IGDB:** requests are now spaced out to stay within the rate limits.

## Differences from upstream

### Left out on purpose

- **The filter bar above lists.** Upstream shows a row with a heading, item count,
  labels for every active filter and sort, and the Sort and Filter buttons. Sort and Filter stay as icons in the top navigation, with a dot when they are active, and only a small "N of M items"
  line sits above the list.

  While the idea is nice, it currently does not fit into our own header.
  The "Thoughts" and "Rated" filters that came with it
  are kept.

- **The following button in the header.** You can still follow people, but the
  menu listing them is gone.

### Works differently

- **Shown Details** has fewer options. Type, Media Release and Media Rating are
  gone, status and rating are combined, and "Watching Season" is now "Progress".
  Status & Rating and Progress are on by default.
- **Person links** use `/person/<id>`. Upstream's `/person?id=...` links do not
  work here.
- **Person pages** do not show "Known Credits" and "First Credit".
- **Sorting** starts in descending order on the first click, not ascending.
- **Setting the same status again** adds a new activity, so setting "Finished"
  again counts as a rewatch. Upstream ignores it.
- **Pressing Enter in the search box** does not search immediately. Results appear
  shortly after you stop typing.
- **Header menus** stay open while you reorder tags, so a stray click does not
  lose the new order.
- **Requests from the browser** time out after 10 seconds like in upstream, but
  slow ones such as imports, uploads, book pages and tag suggestions get 60
  seconds.

## Compatibility

- **Database:** three columns are added automatically on first start:
  `tags.sort_order`, `users.stats_layout` and `watcheds.playtime_hours`. There are
  no new tables.
- **Moving from upstream:** a v4.6.1 database should work directly. Make a backup
  first.
- **Moving back to upstream:** not tested. The added columns should be ignored, but
  some rating and playtime activity may not display properly.
- **Daily tasks:** Refresh Game Posters, Refresh Tag Suggestions and Refresh Stats
  Metadata. They also run at startup, together with the existing image cleanup.
- **Cache:** stats and tag suggestions are cached in `cache/` in the data folder.
- **Configuration:** one new optional environment variable,
  `WATCHARR_INTERNAL_API_URL`. The frontend uses it to load link previews. The
  default is `http://127.0.0.1:3080/api`.
