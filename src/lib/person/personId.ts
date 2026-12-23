/**
 * Id of a person: a number for people from TMDB, or an OpenLibrary id (eg
 * `OL79034A`) for book authors.
 */
export type PersonId = number | string;

const authorIdPattern = /^OL\d+A$/;

export function isAuthorId(id: PersonId | undefined): id is string {
	return typeof id === "string" && authorIdPattern.test(id);
}

/** Get the person id from a url parameter, if it is valid. */
export function parsePersonId(param: string): PersonId | undefined {
	if (isAuthorId(param)) return param;
	const id = Number(param);
	return Number.isInteger(id) && id > 0 ? id : undefined;
}
