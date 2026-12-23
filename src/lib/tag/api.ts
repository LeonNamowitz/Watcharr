import { req } from "../util/api";
import { slowRequestSignal } from "../util/fetch";
import { notify } from "../util/notify";
import type { Tag, TagBulkAddResponse } from "@/types";

export async function tagWatched(
	watchedId: number,
	tag: Tag,
): Promise<boolean> {
	const nid = notify({ text: `Tagging`, type: "loading" });
	if (typeof watchedId !== "number") {
		notify({
			id: nid,
			text: "Failed To Tag! Watched entry not found.",
			type: "error",
		});
		return false;
	}
	return await req
		.post(`/watched/${watchedId}/tag/${tag.id}`)
		.then((resp) => {
			console.log("tagWatched: Success.", resp);
			notify({ id: nid, text: `Tagged!`, type: "success" });
			return true;
		})
		.catch((err) => {
			console.error("tagWatched: Request failed!", err);
			notify({ id: nid, text: "Failed To Tag!", type: "error" });
			return false;
		});
}

export async function untagWatched(
	watchedId: number,
	tag: Tag,
): Promise<boolean> {
	const nid = notify({ text: `Untagging`, type: "loading" });
	if (typeof watchedId !== "number") {
		notify({
			id: nid,
			text: "Failed To Untag! Watched entry not found.",
			type: "error",
		});
		return false;
	}
	return await req
		.delete(`/watched/${watchedId}/tag/${tag.id}`)
		.then((resp) => {
			console.log("untagWatched: Success.", resp);
			notify({ id: nid, text: `Untagged!`, type: "success" });
			return true;
		})
		.catch((err) => {
			console.error("untagWatched: Request failed!", err);
			notify({ id: nid, text: "Failed To Untag!", type: "error" });
			return false;
		});
}

export async function reorderTags(tagIds: number[]): Promise<boolean> {
	const nid = notify({ text: "Saving tag order", type: "loading" });
	try {
		await req.put("/tag/order", { tagIds });
		notify({ id: nid, text: "Tag order saved!", type: "success" });
		return true;
	} catch (err) {
		console.error("reorderTags: Request failed!", err);
		notify({ id: nid, text: "Failed To Save Tag Order!", type: "error" });
		return false;
	}
}

export async function bulkTagWatched(
	tagId: number,
	watchedIds: number[],
): Promise<TagBulkAddResponse> {
	return await req.post<TagBulkAddResponse>(
		`/tag/${tagId}/watched`,
		{
			watchedIds,
		},
		{ signal: slowRequestSignal() },
	);
}
