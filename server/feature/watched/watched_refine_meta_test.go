package watched

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sbondCo/Watcharr/config"
	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/feature/tag"
	"github.com/sbondCo/Watcharr/internal/testutil"
	appRouter "github.com/sbondCo/Watcharr/router"
	"github.com/sbondCo/Watcharr/util"
	"gorm.io/gorm"
)

type metaFilterUserProvider struct{ db *gorm.DB }

func (p metaFilterUserProvider) UserGetSettings(userId uint) (entity.UserSettings, error) {
	var user entity.User
	err := p.db.Where("id = ?", userId).Take(&user).Error
	return user.UserSettings, err
}

func TestWatchedMetaAndTagFilters(t *testing.T) {
	db := testutil.SetupDB(t)
	public := false
	owner := entity.User{
		Username:     "owner",
		Password:     "password",
		UserSettings: entity.UserSettings{Private: &public},
	}
	other := entity.User{Username: "other", Password: "password"}
	mustCreate(t, db.Create(&owner).Error)
	mustCreate(t, db.Create(&other).Error)

	items := []entity.Watched{
		{Status: entity.FINISHED, Rating: 8, Thoughts: "Great"},
		{Status: entity.FINISHED, Rating: 5},
		{Status: entity.PLANNED, Thoughts: "Looks fun"},
		{Status: entity.PLANNED},
	}
	for i := range items {
		content := entity.Content{TmdbID: i + 1, Title: "Film", Type: entity.MOVIE}
		mustCreate(t, db.Create(&content).Error)
		items[i].UserID = owner.ID
		items[i].ContentID = &content.ID
		mustCreate(t, db.Create(&items[i]).Error)
	}
	ownerTag := entity.Tag{
		UserID:  owner.ID,
		Name:    "Mine",
		Watched: []entity.Watched{items[0], items[2]},
	}
	otherTag := entity.Tag{UserID: other.ID, Name: "Theirs"}
	mustCreate(t, db.Create(&ownerTag).Error)
	mustCreate(t, db.Create(&otherTag).Error)

	service := NewService(
		db, nil, nil, nil, metaFilterUserProvider{db}, tag.NewService(db, nil))
	yes, no := true, false
	pp := util.PaginationParams{Page: 1, Limit: 10}

	tests := []struct {
		name    string
		request domain.WatchedGetPageRequest
		want    []int
		hidden  int64
	}{
		{"none", domain.WatchedGetPageRequest{}, []int{1, 2, 3, 4}, 0},
		{"thoughts", domain.WatchedGetPageRequest{FilterThoughts: &yes}, []int{1, 3}, 2},
		{"no thoughts", domain.WatchedGetPageRequest{FilterThoughts: &no}, []int{2, 4}, 2},
		{"rated", domain.WatchedGetPageRequest{FilterRated: &yes}, []int{1, 2}, 2},
		{"not rated", domain.WatchedGetPageRequest{FilterRated: &no}, []int{3, 4}, 2},
		{
			"combined with status",
			domain.WatchedGetPageRequest{
				FilterStatus:   []entity.WatchedStatus{entity.PLANNED},
				FilterThoughts: &no,
				FilterRated:    &no,
			},
			[]int{4}, 3,
		},
		{"tag", domain.WatchedGetPageRequest{Tag: ownerTag.ID}, []int{1, 3}, 0},
		{
			"tag and rated",
			domain.WatchedGetPageRequest{Tag: ownerTag.ID, FilterRated: &yes},
			[]int{1}, 1,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			page, err := service.GetWatchedPage(owner.ID, pp, test.request, nil)
			if err != nil {
				t.Fatal(err)
			}
			got := []int{}
			for _, w := range page.Results {
				got = append(got, w.Content.TmdbID)
			}
			slices.Sort(got)
			if !slices.Equal(got, test.want) || page.HiddenResults != test.hidden {
				t.Fatalf("got %v with %d hidden, want %v with %d hidden",
					got, page.HiddenResults, test.want, test.hidden)
			}
		})
	}

	if _, err := service.GetWatchedPage(
		owner.ID, pp, domain.WatchedGetPageRequest{Tag: otherTag.ID}, nil,
	); err == nil {
		t.Fatal("filtering by another users tag must fail")
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	br := appRouter.NewBaseRouter(db, engine.Group("/api"),
		&config.ServerConfig{JWT_SECRET: "test"})
	NewRouter(br, service).AddRoutes()
	publicCount := func(query string) int64 {
		t.Helper()
		r := request(t, engine, http.MethodGet, "/api/public/users/"+
			strconv.FormatUint(uint64(owner.ID), 10)+"/owner/watched?page=1&"+query)
		if r.Code != http.StatusOK {
			t.Fatalf("public list status = %d, body=%s", r.Code, r.Body.String())
		}
		var resp util.PaginationResponse[domain.Media, util.None]
		if err := json.Unmarshal(r.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp.TotalResults
	}

	tagQuery := "tag=" + strconv.FormatUint(uint64(ownerTag.ID), 10)
	if got := publicCount(tagQuery); got != 4 {
		t.Fatalf("public tag filter returned %d items, want it ignored (4)", got)
	}
	if got := publicCount("rated=1"); got != 2 {
		t.Fatalf("public rated filter returned %d items, want 2", got)
	}
	if got := publicCount("thoughts=1"); got != 2 {
		t.Fatalf("public thoughts filter returned %d items, want 2", got)
	}
	mustCreate(t, db.Model(&owner).Update("private_thoughts", true).Error)
	if got := publicCount("thoughts=1"); got != 4 {
		t.Fatalf("filter on private thoughts returned %d items, want it ignored (4)", got)
	}
}
