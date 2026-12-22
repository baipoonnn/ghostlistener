// Types and calls for the Go server's JSON API.

export type Mode = 'not_linked' | 'player_down' | 'unknown' | 'off' | 'afk' | 'user' | 'idle';

export interface SoloistState {
	connected: boolean;
	logged_in: boolean;
	active: boolean;
	status: string;
	track_uri?: string;
	track_name: string;
	artists: string;
	duration_ms: number;
	position_ms: number;
	position_at?: string;
	speed?: number;
}

export interface Status {
	mode: Mode;
	starts_in_seconds?: number;
	remote_device?: string;
	remote_device_type?: string;
	remote_track?: string;
	remote_track_name?: string;
	remote_artists?: string;
	remote_album?: string;
	remote_album_art?: string;
	remote_progress_ms?: number;
	remote_duration_ms?: number;
	remote_playing: boolean;
	soloist: SoloistState;
	device_name: string;
	account_id?: string;
	poll_seconds?: number;
	last_error?: string;
	/** Ghost's place in its queue: the source and how far into its turn. */
	settings_rev: number;
	plays_rev: number;
	/** The private connection that reads any playlist. */
	music: MusicStatus;
	turn?: { uri: string; queued: boolean; pool: boolean; song: number; songs?: number };
	/** A newer ghostlistener release than the one running. */
	update?: { version: string; url: string };
	/** The running build, such as v1.2.3, or "dev" for a build from source. */
	version: string;
	/** Release notes for the running version; missing for a dev build. */
	version_url?: string;
	updated_at: string;
}

/** Something ghost can play. uri "" means Liked Songs. */
export interface Source {
	uri: string;
	name: string;
	image?: string;
	tracks?: number;
}

export interface Settings {
	enabled: boolean;
	grace_minutes: number;
	/** What ghost plays from, on repeat, like Spotify's "Playing from". */
	context: Source;
	/** Plays first, in order; each entry leaves once played, like Spotify's queue. */
	queue: Source[];
	shuffle: boolean;
	/** "pool" mixes every song of the pool's sources; classic is context + queue. */
	mode: '' | 'classic' | 'pool';
	pool: Source[];
}

/** One hit from Spotify search. Songs carry the album ghost plays for them. */
export interface SearchItem {
	uri: string;
	name: string;
	detail?: string;
	image?: string;
	album_uri?: string;
	album_name?: string;
	album_image?: string;
	duration_ms?: number;
	tracks?: number;
}

export interface ArtistPage {
	artist: SearchItem;
	popular: SearchItem[];
	albums: SearchItem[];
	singles: SearchItem[];
}

export interface MusicStatus {
	linked: boolean;
	pairing?: { url: string; code: string; expires_at: string };
	error?: string;
}

export interface PlaylistPage {
	playlist: SearchItem;
	tracks: SearchItem[];
}

export interface AlbumPage {
	album: SearchItem;
	tracks: SearchItem[];
}

export interface SearchResults {
	tracks: SearchItem[];
	artists: SearchItem[];
	albums: SearchItem[];
	playlists: SearchItem[];
}

export interface Playlist {
	uri: string;
	name: string;
	image?: string;
	track_count?: number;
	owner?: string;
}

export interface DayStat {
	date: string;
	afk_ms: number;
	user_ms: number;
	afk_streams: number;
	user_streams: number;
}

export interface CountItem {
	uri?: string;
	image?: string;
	name: string;
	detail?: string;
	plays: number;
	afk_plays: number;
	total_ms: number;
	afk_ms: number;
}

export interface HourStat {
	hour: number;
	afk_ms: number;
	user_ms: number;
	streams: number;
}

export interface DeviceStat {
	name: string;
	streams: number;
	afk_streams: number;
	total_ms: number;
	afk_ms: number;
}

export interface RecentPlay {
	started_at: string;
	name: string;
	artists: string;
	duration_ms: number;
	played_ms: number;
	device: string;
	afk_ms: number;
	afk: boolean;
}

/** Stats cover the last few days, or the calendar year so far. */
export type StatsRange = number | 'year';

export interface Stats {
	days: DayStat[];
	streams: number;
	afk_streams: number;
	afk_ms: number;
	user_ms: number;
	unique_tracks: number;
	unique_artists: number;
	active_days: number;
	current_streak_days: number;
	longest_streak_days: number;
	/** Listening time in the period before this one: the days just before, or the same dates last year. */
	previous_ms: number;
	/** null when the log has nothing older to compare with. */
	new_artists: number | null;
	top_tracks: CountItem[];
	top_artists: CountItem[];
	top_albums: CountItem[];
	hours: HourStat[];
	devices: DeviceStat[];
	recent: RecentPlay[];
}

/** Thrown when the session cookie is missing or expired. */
export class SignedOut extends Error {}

function isAbortError(err: unknown): boolean {
	return err instanceof DOMException && err.name === 'AbortError';
}

function httpFallbackError(status: number, statusText: string): string {
	switch (status) {
		case 403:
			return "This request was blocked because the browser origin didn't match this site. Reload ghostlistener from your normal address and try again.";
		case 429:
			return 'Too many requests right now. Wait a moment and try again.';
		case 502:
		case 503:
		case 504:
			return `Your reverse proxy couldn't reach ghostlistener (HTTP ${status}). Check that the ghostlistener container is running and listening on the port your proxy forwards to.`;
		default:
			return statusText
				? `Server error (${status} ${statusText}). Try again in a moment.`
				: `Server error (HTTP ${status}). Try again in a moment.`;
	}
}

async function request(path: string, init: RequestInit = {}): Promise<Response> {
	try {
		return await fetch(path, init);
	} catch (err) {
		if (isAbortError(err)) throw err;
		throw new Error(
			"Can't reach the ghostlistener server. Check that the container is running and your network or reverse proxy can connect to it."
		);
	}
}

async function call<T>(path: string, init: RequestInit = {}): Promise<T> {
	const res = await request(path, {
		...init,
		headers: init.body ? { 'Content-Type': 'application/json' } : undefined
	});
	if (res.status === 401) throw new SignedOut();
	const text = await res.text();
	const trimmed = text.trim();
	let body: unknown = null;
	let parsed = false;
	if (trimmed) {
		try {
			body = JSON.parse(trimmed);
			parsed = true;
		} catch {
			parsed = false;
		}
	}
	if (!res.ok) {
		const jsonErr =
			parsed &&
			body &&
			typeof body === 'object' &&
			'error' in body &&
			typeof (body as { error: unknown }).error === 'string'
				? (body as { error: string }).error
				: '';
		const looksHtml = /^<!doctype\s|^<html[\s>]/i.test(trimmed);
		const useFallback = !jsonErr && (looksHtml || res.status === 403 || res.status === 429 || res.status >= 502);
		const textErr = !looksHtml && !useFallback && trimmed ? trimmed.slice(0, 200) : '';
		throw new Error(jsonErr || textErr || httpFallbackError(res.status, res.statusText));
	}
	if (!parsed || body === null) {
		throw new Error(
			`Received an unexpected response from the server (HTTP ${res.status}). Reload the page and try again.`
		);
	}
	return body as T;
}

export const api = {
	status: () => call<Status>('/api/status'),
	settings: () => call<Settings>('/api/settings'),
	saveSettings: (s: Settings) => call<Settings>('/api/settings', { method: 'PUT', body: JSON.stringify(s) }),
	playlists: () => call<Playlist[]>('/api/playlists'),
	stats: (days: StatsRange, signal?: AbortSignal) => call<Stats>(`/api/stats?days=${days}`, { signal }),
	search: (q: string, signal?: AbortSignal) =>
		call<SearchResults>(`/api/search?q=${encodeURIComponent(q)}`, { signal }),
	artist: (id: string, signal?: AbortSignal) => call<ArtistPage>(`/api/artists/${encodeURIComponent(id)}`, { signal }),
	album: (id: string, signal?: AbortSignal) => call<AlbumPage>(`/api/albums/${encodeURIComponent(id)}`, { signal }),
	playlist: (id: string, signal?: AbortSignal) =>
		call<PlaylistPage>(`/api/playlists/${encodeURIComponent(id)}`, { signal }),
	musicPair: () => call<MusicStatus>('/api/music/pair', { method: 'POST' }),
	musicUnlink: () => call<MusicStatus>('/api/music', { method: 'DELETE' }),
	logout: async () => {
		const res = await request('/logout', { method: 'POST' });
		if (res.status === 401) throw new SignedOut();
		if (!res.ok) {
			const trimmed = (await res.text().catch(() => '')).trim();
			const looksHtml = /^<!doctype\s|^<html[\s>]/i.test(trimmed);
			const useFallback = looksHtml || res.status === 403 || res.status === 429 || res.status >= 502;
			const textErr = !looksHtml && !useFallback && trimmed ? trimmed.slice(0, 200) : '';
			throw new Error(textErr || httpFallbackError(res.status, res.statusText));
		}
	}
};
