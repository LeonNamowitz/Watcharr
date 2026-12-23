package imprt

import (
	"testing"

	"github.com/sbondCo/Watcharr/database/entity"
	"github.com/sbondCo/Watcharr/domain"
	"github.com/sbondCo/Watcharr/util"
)

type bookWatched struct {
	WatchedProvider
	added domain.WatchedAddRequest
}

func (p *bookWatched) AddWatched(
	_ uint,
	ar domain.WatchedAddRequest,
	_ domain.WatchedAddExtraProps,
) (entity.Watched, error) {
	p.added = ar
	return entity.Watched{}, nil
}

func TestImportBookByOpenLibraryID(t *testing.T) {
	wp := &bookWatched{}
	resp, err := NewService(nil, wp, nil, nil, nil, nil, nil).ImportContent(1, domain.ImportRequest{
		Name:   "Dune",
		OLID:   "OL893415W",
		Type:   domain.ImportContentTypeBook,
		Status: entity.WATCHING,
		Rating: 8,
	})
	if err != nil || resp.Type != domain.IMPORT_SUCCESS {
		t.Fatalf("response = %#v, error = %v", resp, err)
	}
	if wp.added.ContentType != util.SupportedMediaBook || wp.added.OLID != "OL893415W" ||
		wp.added.Status != entity.WATCHING || wp.added.Rating != 8 {
		t.Fatalf("added = %#v", wp.added)
	}
}
