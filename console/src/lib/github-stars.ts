import { browserStorage, type StorageLike } from '$lib/filter-panel';

export const REPO = 'jonaskahn/relo';

export const STAR_URL = `https://github.com/${REPO}?ref=relo-console`;

const API_URL = `https://api.github.com/repos/${REPO}`;
const CACHE_KEY = 'relo.githubStars';
const MAX_AGE_MS = 60 * 60 * 1000;

interface Cached {
	count: number;
	at: number;
}

function readCache(storage: StorageLike | undefined): Cached | null {
	if (!storage) return null;
	try {
		const raw = storage.getItem(CACHE_KEY);
		if (!raw) return null;
		const value: unknown = JSON.parse(raw);
		if (
			value &&
			typeof value === 'object' &&
			typeof (value as Cached).count === 'number' &&
			typeof (value as Cached).at === 'number'
		) {
			return value as Cached;
		}
	} catch {}
	return null;
}

function writeCache(storage: StorageLike | undefined, entry: Cached) {
	try {
		storage?.setItem(CACHE_KEY, JSON.stringify(entry));
	} catch {}
}

/** The star count, or null when it cannot be told.
 *  A recent cached count is returned without a request; when the request fails the last
 *  count seen is returned, however old, because a slightly stale number beats none. */
export async function loadStars(
	fetcher: typeof fetch = fetch,
	storage: StorageLike | undefined = browserStorage(),
	now: number = Date.now()
): Promise<number | null> {
	const cached = readCache(storage);
	if (cached && now - cached.at >= 0 && now - cached.at < MAX_AGE_MS) return cached.count;
	try {
		const response = await fetcher(API_URL, { headers: { Accept: 'application/vnd.github+json' } });
		if (!response.ok) return cached?.count ?? null;
		const body: unknown = await response.json();
		const count = (body as { stargazers_count?: unknown })?.stargazers_count;
		if (typeof count !== 'number' || !Number.isFinite(count) || count < 0) {
			return cached?.count ?? null;
		}
		writeCache(storage, { count, at: now });
		return count;
	} catch {
		return cached?.count ?? null;
	}
}

/** A count as a short label for the current language: 1,234 reads 1.2K. */
export function formatStars(count: number, locale: string): string {
	try {
		return new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 }).format(
			count
		);
	} catch {
		return String(count);
	}
}
