import type {
	Filters,
	Follow,
	ImportedList,
	PrivateUser,
	ServerFeatures,
	Tag,
	Theme,
	UserSettings,
	WLDetailedViewOption,
} from "./types";
import { notify, type Notification } from "./lib/util/notify";
import { browser } from "$app/environment";
import { toggleTheme } from "./lib/util/theme";

export const defaultSort = ["DATEADDED", "DOWN"];
export const defaultWLDetailedView: WLDetailedViewOption[] = [
	"statusRating",
	"progress",
];

export type WatchedListPresetId = "watchlist" | "recentlyWatched";
export type WatchedListMediaGroup = "moviesTv" | "games";

type WatchedListPreset = {
	filters: Filters;
	sort: string[];
};

const cloneFilters = (filters: Filters): Filters => ({
	type: [...(filters.type ?? [])],
	status: [...(filters.status ?? [])],
	// Filters saved by older versions have no `meta`.
	meta: { ...(filters.meta ?? {}) },
});

const hasMetaFilters = (filters: Filters) =>
	Object.values(filters.meta ?? {}).some((v) => v !== undefined);

const defaultWatchedListPresets: Record<
	WatchedListPresetId,
	WatchedListPreset
> = {
	watchlist: {
		filters: {
			type: ["tv", "movie"],
			status: ["planned", "watching"],
			meta: {},
		},
		sort: defaultSort,
	},
	recentlyWatched: {
		filters: { type: ["tv", "movie"], status: ["finished"], meta: {} },
		sort: ["LASTFIN", "DOWN"],
	},
};

interface Store {
	userInfo: PrivateUser | undefined;
	userSettings: UserSettings | undefined;
	notifications: Notification[];
	activeSort: string[];
	activeFilters: Filters;
	activeWatchedListPreset: WatchedListPresetId | undefined;
	sortAndFiltersForQueryParams: Record<string, string>;
	appTheme: Theme;
	importedList:
		| {
				data: string;
				type:
					| "text-list"
					| "tmdb"
					| "movary"
					| "watcharr"
					| "myanimelist"
					| "ryot"
					| "todomovies"
					| "imdb";
		  }
		| undefined;
	parsedImportedList: ImportedList[] | undefined;
	searchQuery: string;
	serverFeatures: ServerFeatures | undefined;
	follows: Follow[];
	wlDetailedView: WLDetailedViewOption[];
	/** If seen credits should stand out on person pages. */
	highlightSeen: boolean;
	/** Turns `highlightSeen` off without changing the saved preference. */
	highlightSeenPaused: boolean;
	tags: Tag[];
}

/**
 * This is our actual (private) store.
 */
const _store: Store = $state({
	notifications: [],
	activeSort: defaultSort,
	activeFilters: { type: [], status: [], meta: {} },
	activeWatchedListPreset: undefined,
	appTheme: "system",
	sortAndFiltersForQueryParams: {},
	importedList: undefined,
	parsedImportedList: undefined,
	searchQuery: "",
	userInfo: undefined,
	userSettings: undefined,
	serverFeatures: undefined,
	follows: [],
	wlDetailedView: [...defaultWLDetailedView],
	highlightSeen: true,
	highlightSeenPaused: false,
	tags: [],
});

export type WatchedListStateSnapshot = {
	sort: string[];
	filters: Filters;
	preset: WatchedListPresetId | undefined;
	detailedView: WLDetailedViewOption[];
};

let temporaryWatchedListState: WatchedListStateSnapshot | undefined;

export const captureWatchedListState = (): WatchedListStateSnapshot => ({
	sort: [..._store.activeSort],
	filters: cloneFilters(_store.activeFilters),
	preset: _store.activeWatchedListPreset,
	detailedView: [..._store.wlDetailedView],
});

export const applyWatchedListState = (state: WatchedListStateSnapshot) => {
	_store.activeSort = [...state.sort];
	_store.activeFilters = cloneFilters(state.filters);
	_store.activeWatchedListPreset = state.preset;
	_store.wlDetailedView = [...state.detailedView];
	updateSortAndFiltersForQueryParams();
};

const updateSortAndFiltersForQueryParams = () => {
	try {
		const qp: Record<string, string> = {};
		if (store.activeSort?.length === 2) {
			qp.sort = store.activeSort[0];
			qp.sortDir = store.activeSort[1] === "UP" ? "asc" : "desc";
		}
		if (store.activeFilters) {
			const t = store.activeFilters?.type?.join(",");
			if (t) {
				qp["type"] = t;
			}
			const s = store.activeFilters?.status?.join(",");
			if (s) {
				qp["status"] = s;
			}
			// Explicit checks, because `undefined` means the filter is not set.
			const meta = store.activeFilters.meta;
			if (meta?.thoughts !== undefined) {
				qp["thoughts"] = meta.thoughts ? "1" : "0";
			}
			if (meta?.rated !== undefined) {
				qp["rated"] = meta.rated ? "1" : "0";
			}
		}
		_store.sortAndFiltersForQueryParams = qp;
	} catch (err) {
		console.error("updateSortAndFiltersForQueryParams: Failed!", err);
		_store.sortAndFiltersForQueryParams = {};
	}
};

/**
 * Lets a route reuse the watched-list controls without persisting its changes
 * over the user's own list preferences. The returned cleanup restores the
 * original in-memory state when that route group is left.
 */
export const beginTemporaryWatchedListState = () => {
	if (!browser) {
		return () => {};
	}
	if (temporaryWatchedListState) {
		return () => {};
	}
	temporaryWatchedListState = captureWatchedListState();
	const originalHighlightSeen = _store.highlightSeen;

	return () => {
		if (!temporaryWatchedListState) return;
		const original = temporaryWatchedListState;
		temporaryWatchedListState = undefined;
		applyWatchedListState(original);
		_store.highlightSeen = originalHighlightSeen;
	};
};

/**
 * Expose store to app through getters/setters
 * to control what can and can't be accessed.
 * With setters we can easily and more reliably
 * save certain properties to localStorage when
 * they are updated.
 */
export const store = {
	get notifications() {
		return _store.notifications;
	},
	set notifications(v) {
		_store.notifications = v;
	},
	get activeSort() {
		return _store.activeSort;
	},
	set activeSort(v) {
		_store.activeSort = v;
		if (!temporaryWatchedListState) {
			localStorage.setItem("activeFilter", JSON.stringify(v));
		}
		// A preset remains active when only its sort is customized. Filter
		// changes still clear it through the activeFilters setter below.
		console.debug("Store: Saved activeSort:", v);
		updateSortAndFiltersForQueryParams();
	},
	get activeFilters() {
		return _store.activeFilters;
	},
	get hasActiveFilters(): boolean {
		return (
			this.activeFilters &&
			(this.activeFilters.status?.length > 0 ||
				this.activeFilters.type?.length > 0 ||
				hasMetaFilters(this.activeFilters))
		);
	},
	get hasActiveMetaFilters(): boolean {
		return hasMetaFilters(this.activeFilters);
	},
	set activeFilters(v) {
		_store.activeFilters = v;
		if (!temporaryWatchedListState) {
			localStorage.setItem("activeFilterReal", JSON.stringify(v));
		}
		clearActiveWatchedListPreset();
		console.debug("Store: Saved activeFilters:", v);
		updateSortAndFiltersForQueryParams();
	},
	get activeWatchedListPreset() {
		return _store.activeWatchedListPreset;
	},
	/**
	 * Return our `activeSort` and `activeFilters` in an object
	 * that is in the correct format for our get watched page
	 * requests (object that is given to axios for query params).
	 */
	get sortAndFiltersForQueryParams() {
		return _store.sortAndFiltersForQueryParams;
	},
	get appTheme() {
		return _store.appTheme;
	},
	/**
	 * Only set appTheme through toggleTheme() helper.
	 */
	set appTheme(v) {
		_store.appTheme = v;
		localStorage.setItem("theme", v);
		console.debug("Store: Saved appTheme:", v);
	},
	get importedList() {
		return _store.importedList;
	},
	set importedList(v) {
		_store.importedList = v;
	},
	get parsedImportedList() {
		return _store.parsedImportedList;
	},
	set parsedImportedList(v) {
		_store.parsedImportedList = v;
	},
	get searchQuery() {
		return _store.searchQuery;
	},
	set searchQuery(v) {
		_store.searchQuery = v;
	},
	get userInfo() {
		return _store.userInfo;
	},
	set userInfo(v) {
		_store.userInfo = v;
	},
	get userSettings() {
		return _store.userSettings;
	},
	set userSettings(v) {
		_store.userSettings = v;
	},
	get serverFeatures() {
		return _store.serverFeatures;
	},
	set serverFeatures(v) {
		_store.serverFeatures = v;
	},
	get follows() {
		return _store.follows;
	},
	set follows(v) {
		_store.follows = v;
	},
	get wlDetailedView() {
		return _store.wlDetailedView;
	},
	set wlDetailedView(v) {
		_store.wlDetailedView = v;
		if (v && !temporaryWatchedListState) {
			localStorage.setItem(
				"wlDetailedView",
				JSON.stringify(store.wlDetailedView),
			);
			console.debug("Store: Saved wlDetailedView:", v);
		} else if (!v && !temporaryWatchedListState) {
			localStorage.removeItem("wlDetailedView");
			console.debug("Store: Removed wlDetailedView");
		}
	},
	get highlightSeen() {
		return _store.highlightSeen && !_store.highlightSeenPaused;
	},
	set highlightSeen(v) {
		_store.highlightSeen = v;
		_store.highlightSeenPaused = false;
		if (!temporaryWatchedListState) {
			localStorage.setItem("highlightSeen", JSON.stringify(v));
			console.debug("Store: Saved highlightSeen:", v);
		}
	},
	get highlightSeenPaused() {
		return _store.highlightSeenPaused;
	},
	set highlightSeenPaused(v) {
		_store.highlightSeenPaused = v;
	},
	get tags() {
		return _store.tags;
	},
	set tags(v) {
		_store.tags = v;
	},
};

/**
 * Reset everything in `store` back to default values.
 */
export const clearAllStores = () => {
	store.notifications = [];
	store.activeSort = defaultSort;
	store.appTheme = "system";
	store.importedList = undefined;
	store.parsedImportedList = undefined;
	store.searchQuery = "";
	store.userInfo = undefined;
	store.userSettings = undefined;
	store.serverFeatures = undefined;
	store.follows = [];
	store.wlDetailedView = [...defaultWLDetailedView];
	store.highlightSeen = true;
	store.tags = [];
	clearActiveFilters();
};

export const clearActiveFilters = () => {
	store.activeFilters = { type: [], status: [], meta: {} };
};

export const setWatchedListMediaGroup = (mediaGroup: WatchedListMediaGroup) => {
	const activePreset = store.activeWatchedListPreset;
	store.activeFilters = {
		...store.activeFilters,
		type: mediaGroup === "games" ? ["game"] : ["tv", "movie"],
		status: [...store.activeFilters.status],
	};
	if (activePreset) {
		_store.activeWatchedListPreset = activePreset;
		if (!temporaryWatchedListState) {
			localStorage.setItem("activeWatchedListPreset", activePreset);
		}
	}
};

const clearActiveWatchedListPreset = () => {
	_store.activeWatchedListPreset = undefined;
	if (!temporaryWatchedListState) {
		localStorage.removeItem("activeWatchedListPreset");
	}
};

export const setWatchedListPreset = (
	presetId: WatchedListPresetId,
	preserveType = true,
) => {
	const preset = defaultWatchedListPresets[presetId];
	const currentTypes = [...store.activeFilters.type];
	store.activeFilters = {
		...cloneFilters(preset.filters),
		type:
			preserveType && currentTypes.length > 0
				? currentTypes
				: [...preset.filters.type],
	};
	store.activeSort = [...preset.sort];
	_store.activeWatchedListPreset = presetId;
	if (!temporaryWatchedListState) {
		localStorage.setItem("activeWatchedListPreset", presetId);
	}
};

if (browser) {
	rehydrateStore();
}

/**
 * Restore state from localStorage and apply values into
 * our `store`.
 * Rehydrates directly into `_store` (the real store)
 * to avoid the setters that would trigger a save right
 * after rehydrate.
 */
function rehydrateStore() {
	console.info("rehydrateStore: Running..");
	restoreSaved("sorting", () => {
		const saved = readSavedJson("activeFilter");
		if (saved === undefined) return;
		_store.activeSort = asStringArray(saved);
	});
	restoreSaved("filters", () => {
		const saved = readSavedJson("activeFilterReal");
		if (saved === undefined) return;
		const { type, status, meta } = saved as Partial<Filters>;
		_store.activeFilters = cloneFilters({
			type: asStringArray(type ?? []),
			status: asStringArray(status ?? []),
			// Filters saved by older versions have no `meta`.
			meta: meta && typeof meta === "object" ? meta : {},
		});
	});
	restoreSaved("list preset", () => {
		const preset = localStorage.getItem("activeWatchedListPreset");
		if (preset && preset in defaultWatchedListPresets) {
			_store.activeWatchedListPreset = preset as WatchedListPresetId;
		}
		// Presets are fixed defaults now; discard preferences saved by older versions.
		localStorage.removeItem("watchedListPresets");
	});
	// After restoring activeSort and activeFilter, set
	// an initial value for our related query param state.
	updateSortAndFiltersForQueryParams();
	restoreSaved("theme", () => {
		// The system default isn't saved.
		const theme = (localStorage.getItem("theme") as Theme) || "system";
		_store.appTheme = theme;
		toggleTheme(theme, false);
	});
	restoreSaved("shown details", () => {
		const saved = readSavedJson("wlDetailedView");
		if (saved === undefined) return;
		_store.wlDetailedView = asStringArray(saved).map((option) =>
			option === "lastWatched" ? "progress" : option,
		) as WLDetailedViewOption[];
	});
	// On unless it was turned off.
	_store.highlightSeen = localStorage.getItem("highlightSeen") !== "false";
	console.info("rehydrateStore: Done.");
}

/** Keeps the default when a saved value is broken, instead of crashing. */
function restoreSaved(name: string, restore: () => void) {
	try {
		restore();
	} catch (err) {
		console.error(`rehydrateStore: Failed to restore ${name}!`, err);
		notify({
			type: "error",
			text: `Failed to restore your saved ${name}!`,
			time: 10000,
		});
	}
}

function readSavedJson(key: string): unknown {
	const saved = localStorage.getItem(key);
	return saved ? JSON.parse(saved) : undefined;
}

function asStringArray(value: unknown): string[] {
	if (!Array.isArray(value) || value.some((v) => typeof v !== "string")) {
		throw new TypeError("saved value is not a list of strings");
	}
	return value;
}
