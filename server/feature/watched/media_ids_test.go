package watched

import (
	"strconv"
	"testing"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/feature/watched/addedtocontent"
	"github.com/sbondCo/Watcharr/internal/testutil"
	"github.com/sbondCo/Watcharr/util"
)

// Ids are strings since books were added, but still numbers in the database for
// everything else.
func TestStringMediaIdsMatchEveryType(t *testing.T) {
	db := testutil.SetupDB(t)
	user := entity.User{Username: "owner", Password: "password"}
	mustCreate(t, db.Create(&user).Error)
	movie := entity.Content{TmdbID: 11, Title: "Movie", Type: entity.MOVIE}
	// Same id as the movie, to be told apart by type.
	show := entity.Content{TmdbID: 11, Title: "Show", Type: entity.SHOW}
	game := entity.Game{IgdbID: 11, Name: "Game"}
	book := entity.Book{OLID: "OL11W", Title: "Book"}
	for _, v := range []any{&movie, &show, &game, &book} {
		mustCreate(t, db.Create(v).Error)
	}
	items := []entity.Watched{
		{UserID: user.ID, ContentID: &movie.ID},
		{UserID: user.ID, ContentID: &show.ID},
		{UserID: user.ID, GameID: &game.ID},
		{UserID: user.ID, BookID: &book.ID},
	}
	types := []util.SupportedMedia{
		util.SupportedMediaMovie,
		util.SupportedMediaShow,
		util.SupportedMediaGame,
		util.SupportedMediaBook,
	}
	pairs := []addedtocontent.IdToTypePair{}
	service := NewService(db, nil, nil, nil, nil, nil)
	for i := range items {
		mustCreate(t, db.Create(&items[i]).Error)
		id := strconv.Itoa(11)
		if types[i] == util.SupportedMediaBook {
			id = book.OLID
		}
		pairs = append(pairs, addedtocontent.IdToTypePair{Id: id, Type: types[i]})

		got, err := service.GetWatchedItemBySupportedMediaId(user.ID, id, types[i])
		if err != nil || got.ID != items[i].ID {
			t.Fatalf("%s: got entry %d, want %d (%v)", types[i], got.ID, items[i].ID, err)
		}
		bulk, err := service.GetWatchedItemsBySupportedMediaIds(user.ID, pairs[i:i+1])
		if err != nil || len(bulk) != 1 || bulk[0].ID != items[i].ID {
			t.Fatalf("%s in bulk: %#v (%v)", types[i], bulk, err)
		}
	}
	all, err := service.GetWatchedItemsBySupportedMediaIds(user.ID, pairs)
	if err != nil || len(all) != len(items) {
		t.Fatalf("all in bulk: %d entries, want %d (%v)", len(all), len(items), err)
	}
}
