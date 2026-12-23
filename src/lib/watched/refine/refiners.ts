import { Sorts } from "@/types";

/**
 * Sort data name to user readable value.
 */
export function sortToReadable(n: string) {
	switch (n) {
		case Sorts.DateAdded:
			return "Date Added";
		case Sorts.LastChanged:
			return "Last Changed";
		case Sorts.LastFinished:
			return "Last Finished";
		case Sorts.Rating:
			return "Rating";
		case Sorts.Playtime:
			return "Playtime";
		case Sorts.Alphabetical:
			return "Alphabetical";
		case Sorts.DateReleased:
			return "Release Date";
		default:
			return n;
	}
}
