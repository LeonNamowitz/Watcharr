package tag

import (
	"testing"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/internal/testutil"
	"github.com/sbondCo/Watcharr/util"
)

func TestBooksCanBeAddedToTags(t *testing.T) {
	db := testutil.SetupDB(t)
	user := entity.User{Username: "owner", Password: "password"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	book := entity.Book{OLID: "OL893415W", Title: "Dune"}
	if err := db.Create(&book).Error; err != nil {
		t.Fatal(err)
	}
	tag := entity.Tag{UserID: user.ID, Name: "Sci-Fi"}
	if err := db.Create(&tag).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&entity.Watched{UserID: user.ID, BookID: &book.ID}).Error; err != nil {
		t.Fatal(err)
	}

	service := NewService(db, nil)
	if _, err := service.GetSuggestionOptions(user.ID, tag.ID); err != nil {
		t.Fatalf("suggestions failed with a book on the list: %v", err)
	}
	found, err := service.GetCandidates(user.ID, tag.ID, suggestionKindAll, 0, "", "", "dun",
		util.PaginationParams{Page: 1, Limit: 40})
	if err != nil || len(found.Results) != 1 || found.Results[0].Media.IDs.OL != book.OLID {
		t.Fatalf("candidates = %#v, error = %v", found.Results, err)
	}
}
