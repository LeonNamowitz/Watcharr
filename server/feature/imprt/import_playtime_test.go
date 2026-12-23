package imprt

import (
	"testing"

	"github.com/sbondCo/Watcharr/domain"
)

func TestImportPlaytimeOnlyForGames(t *testing.T) {
	hours := uint(42)
	for _, test := range []struct {
		request domain.ImportRequest
		want    *uint
	}{
		{domain.ImportRequest{IgdbID: 1, Type: domain.ImportContentTypeGame, PlaytimeHours: &hours}, &hours},
		{domain.ImportRequest{IgdbID: 1, Type: domain.ImportContentTypeGame}, nil},
		// Adding playtime to anything else is rejected, so it must be left out.
		{domain.ImportRequest{TmdbID: 1, Type: domain.ImportContentTypeMovie, PlaytimeHours: &hours}, nil},
	} {
		wp := &bookWatched{}
		resp, err := NewService(nil, wp, nil, nil, nil, nil, nil).ImportContent(1, test.request)
		if err != nil || resp.Type != domain.IMPORT_SUCCESS {
			t.Fatalf("response = %#v, error = %v", resp, err)
		}
		if wp.added.PlaytimeHours != test.want {
			t.Fatalf("%s: playtime = %v, want %v", test.request.Type, wp.added.PlaytimeHours, test.want)
		}
	}
}
