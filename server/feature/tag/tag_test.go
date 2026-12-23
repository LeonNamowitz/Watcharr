package tag

import (
	"errors"
	"testing"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/internal/testutil"
)

func TestDeleteLeavesOtherUsersTagsAlone(t *testing.T) {
	db := testutil.SetupDB(t)
	create := func(v any) {
		t.Helper()
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	owner := entity.User{Username: "owner", Password: "password"}
	other := entity.User{Username: "other", Password: "password"}
	create(&owner)
	create(&other)
	game := entity.Game{IgdbID: 1, Name: "Game"}
	create(&game)
	watched := entity.Watched{UserID: owner.ID, GameID: &game.ID, Status: entity.FINISHED}
	create(&watched)
	tag := entity.Tag{UserID: owner.ID, Name: "Tag", Watched: []entity.Watched{watched}}
	create(&tag)

	countLinks := func() int64 {
		t.Helper()
		var c int64
		if err := db.Table("watched_tags").Where("tag_id = ?", tag.ID).Count(&c).Error; err != nil {
			t.Fatal(err)
		}
		return c
	}

	service := &Service{db: db}
	if err := service.Delete(other.ID, tag.ID); !errors.Is(err, ErrNotExist) {
		t.Fatalf("deleting another users tag = %v, want ErrNotExist", err)
	}
	if c := countLinks(); c != 1 {
		t.Fatalf("tagged items after foreign delete = %d, want 1", c)
	}
	if err := service.Delete(owner.ID, tag.ID); err != nil {
		t.Fatal(err)
	}
	if c := countLinks(); c != 0 {
		t.Fatalf("tagged items after owner delete = %d, want 0", c)
	}
}
