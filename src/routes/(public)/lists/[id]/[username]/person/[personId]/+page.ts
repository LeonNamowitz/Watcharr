import { error } from "@sveltejs/kit";
import { parsePersonId } from "@/lib/person/personId";
import type { PageLoad } from "./$types";

export const load = (async ({ params }) => {
	const personId = parsePersonId(params.personId);
	if (!personId) error(400, "Invalid person ID");

	return { personId };
}) satisfies PageLoad;
