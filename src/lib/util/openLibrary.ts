const coversUrl = "https://covers.openlibrary.org";

/** Cover of a book, by the cover id we get as `extPosterPath`. */
export function bookCoverUrl(coverId: string) {
	return `${coversUrl}/w/id/${coverId}-L.jpg`;
}

/** Photo of an author, by the photo id we get as `extPosterPath`. */
export function authorPhotoUrl(photoId: string) {
	return `${coversUrl}/a/id/${photoId}-L.jpg`;
}

/**
 * Photo of an author, by their OpenLibrary id.
 *
 * Without `default=false` a missing photo is a blank image instead of an error.
 */
export function authorPhotoUrlById(authorId: string) {
	return `${coversUrl}/a/olid/${authorId}-L.jpg?default=false`;
}
