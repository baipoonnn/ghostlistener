// Types and calls for the Go server's JSON API.

export type Mode = 'not_linked' | 'player_down' | 'unknown' | 'off' | 'afk' | 'user' | 'idle';

export interface SoloistState {
	connected: boolean;
	logged_in: boolean;
	active: boolean;
	status: string;
	track_name: string;
	artists: string;
	duration_ms: number;
	position_ms: number;
}

export interface Status {
	mode: Mode;
	starts_in_seconds?: number;
	remote_device?: string;
	remote_track?: string;
	remote_playing: boolean;
	soloist: SoloistState;
	device_name: string;
	last_error?: string;
	updated_at: string;
}

export interface Settings {
	enabled: boolean;
	context_uri: string; // "" means Liked Songs
	grace_minutes: number;
}

export interface Playlist {
	uri: string;
	name: string;
	image?: string;
}

export interface CountItem {
	name: string;
	detail?: string;
	plays: number;
	afk_plays: number;
}

export interface Stats {
	days: { date: string; afk_ms: number; user_ms: number }[];
	streams: number;
	afk_streams: number;
	afk_ms: number;
	user_ms: number;
	top_tracks: CountItem[];
	top_artists: CountItem[];
}

/** Thrown when the session cookie is missing or expired. */
export class SignedOut extends Error {}

async function call<T>(path: string, init: RequestInit = {}): Promise<T> {
	const res = await fetch(path, {
		...init,
		headers: init.body ? { 'Content-Type': 'application/json' } : undefined
	});
	if (res.status === 401) throw new SignedOut();
	const body = await res.json().catch(() => null);
	if (!res.ok) throw new Error(body?.error ?? `${res.status} ${res.statusText}`);
	return body as T;
}

export const api = {
	status: () => call<Status>('/api/status'),
	settings: () => call<Settings>('/api/settings'),
	saveSettings: (s: Settings) =>
		call<Settings>('/api/settings', { method: 'PUT', body: JSON.stringify(s) }),
	playlists: () => call<Playlist[]>('/api/playlists'),
	stats: (days: number) => call<Stats>(`/api/stats?days=${days}`)
};
