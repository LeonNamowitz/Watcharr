package openlibrary

import (
	"errors"
	"regexp"
	"strings"
)

var (
	workIDRegex   = regexp.MustCompile(`^OL[0-9]+W$`)
	authorIDRegex = regexp.MustCompile(`^OL[0-9]+A$`)
)

// Check that `id` is the OLID of a work (eg `OL45804W`).
//
// IDs come straight from the url and end up in the path and search query of our
// api requests, so nothing else should be let through.
func ValidateWorkID(id string) error {
	if !workIDRegex.MatchString(id) {
		return errors.New("invalid id, must be of a work")
	}
	return nil
}

// Check that `id` is the OLID of an author (eg `OL34184A`).
func ValidateAuthorID(id string) error {
	if !authorIDRegex.MatchString(id) {
		return errors.New("invalid id, must be of an author")
	}
	return nil
}

// Get the OLID from a `key` (eg input `/works/OL45804W` -> output `OL45804W`).
// Could work with other things OL returns like `/type/work` or `/tags/OL169T`
// if we needed to look at those in the future.
func keyToOLID(k string) string {
	return k[strings.LastIndex(k, "/")+1:]
}
