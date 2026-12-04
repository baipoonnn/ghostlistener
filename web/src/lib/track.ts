import type { Status } from './api.js';

export interface NowPlaying {
	title: string;
	artists: string;
	album: string;
	art: string;
	device: string;
	ghost: boolean; // playing on ghost's own device
	playing: boolean;
	positionMs: number;
	durationMs: number;
}

/** What is playing right now, on any device, with the position estimated to `now`. */
export function nowPlaying(status: Status | null, now: number): NowPlaying | null {
	if (!status) return null;
	const ours = status.soloist;
	const updated = Date.parse(status.updated_at) || now;

	if (status.remote_track_name) {
		const ghost = status.remote_device === status.device_name;
		const duration = status.remote_duration_ms ?? 0;
		const base = status.remote_progress_ms ?? 0;
		const pos = base + (status.remote_playing ? Math.max(0, now - updated) : 0);
		return {
			title: status.remote_track_name,
			artists: status.remote_artists ?? '',
			album: status.remote_album ?? '',
			art: status.remote_album_art ?? '',
			device: status.remote_device ?? '',
			ghost,
			playing: status.remote_playing,
			positionMs: duration ? Math.min(pos, duration) : pos,
			durationMs: duration
		};
	}

	// The Web API can lag behind Soloist; fall back to what the player itself reports.
	if (ours.track_name && ours.active) {
		const playing = ours.status === 'playing';
		const anchor = ours.position_at ? Date.parse(ours.position_at) : updated;
		const pos = ours.position_ms + (playing ? Math.max(0, now - anchor) * (ours.speed || 1) : 0);
		return {
			title: ours.track_name,
			artists: ours.artists,
			album: '',
			art: '',
			device: status.device_name,
			ghost: true,
			playing,
			positionMs: ours.duration_ms ? Math.min(pos, ours.duration_ms) : pos,
			durationMs: ours.duration_ms
		};
	}
	return null;
}

/** Spotify counts a stream once a track has played for 30 seconds. */
export const COUNTED_MS = 30_000;
