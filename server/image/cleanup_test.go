package image

import (
	"testing"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/internal/testutil"
)

func TestCleanupKeepsBookCovers(t *testing.T) {
	db := testutil.SetupDB(t)
	cover := entity.Image{Hash: "a", Path: "test/book-cover-that-does-not-exist.jpg"}
	unused := entity.Image{Hash: "b", Path: "test/unused-that-does-not-exist.jpg"}
	for _, v := range []any{&cover, &unused} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&entity.Book{OLID: "OL1W", Title: "Book", CoverID: &cover.ID}).Error; err != nil {
		t.Fatal(err)
	}

	CleanupImages(db)

	var left []entity.Image
	if err := db.Find(&left).Error; err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0].ID != cover.ID {
		t.Fatalf("images left = %#v", left)
	}
}
