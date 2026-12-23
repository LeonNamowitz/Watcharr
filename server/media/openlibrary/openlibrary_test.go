package openlibrary

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestLibrary(t *testing.T, h http.HandlerFunc) *OpenLibrary {
	t.Helper()
	Store.Flush()
	server := httptest.NewServer(h)
	t.Cleanup(func() {
		server.Close()
		Store.Flush()
	})
	return &OpenLibrary{client: server.Client(), baseUrl: server.URL}
}

func TestInvalidIDsNeverReachOpenLibrary(t *testing.T) {
	ol := newTestLibrary(t, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s", r.URL)
	})
	for _, id := range []string{
		"", "W", "123", "OL1M", "ol1w", "../authors/OL1W", "OL1W?x=W", "OL1W\nOL2W", "OL1W OR title:W",
	} {
		if _, err := ol.Work(id); err == nil {
			t.Errorf("work id %q was accepted", id)
		}
		if _, err := ol.Author(id); err == nil {
			t.Errorf("author id %q was accepted", id)
		}
		if _, err := ol.AuthorWorks(id); err == nil {
			t.Errorf("author works id %q was accepted", id)
		}
	}
}

func TestWorkCombinesDetailsAndSearch(t *testing.T) {
	ol := newTestLibrary(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/works/OL893415W.json" {
			w.Write([]byte(`{"key":"/works/OL893415W","title":"Dune","covers":[-1,55],
				"description":{"type":"/type/text","value":"Sand."},"subjects":["Science Fiction","Deserts"]}`))
			return
		}
		if q := r.URL.Query().Get("q"); r.URL.Path != "/search.json" || q != "key:/works/OL893415W" {
			t.Errorf("unexpected request: %s", r.URL)
		}
		w.Write([]byte(`{"num_found":1,"docs":[{"key":"/works/OL893415W","title":"Dune",
			"author_key":["OL79034A"],"author_name":["Frank Herbert"],
			"first_publish_year":1965,"ratings_average":4.2,"ratings_count":10}]}`))
	})
	work, err := ol.Work("OL893415W")
	if err != nil {
		t.Fatal(err)
	}
	m := work.AsMedia()
	if m.IDs.OL != "OL893415W" || m.Summary != "Sand." || m.ExtPosterPath != "55" ||
		m.Rating != 84 || m.ReleaseDate.Year() != 1965 ||
		len(m.Authors) != 1 || m.Authors[0].ID != "OL79034A" ||
		len(m.Genres) != 1 || m.Genres[0].Name != "science fiction" {
		t.Fatalf("media = %#v", m)
	}
}

func TestErrorResponsesAreNotPassedOn(t *testing.T) {
	ol := newTestLibrary(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "<html>internal details</html>", http.StatusInternalServerError)
	})
	_, err := ol.Work("OL1W")
	if err == nil || strings.Contains(err.Error(), "internal details") {
		t.Fatalf("err = %v", err)
	}
}
