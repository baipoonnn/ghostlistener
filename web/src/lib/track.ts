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

function parseTimestamp(iso?: string): number | null {
	if (!iso) return null;
	const ms = Date.parse(iso);
	return Number.isFinite(ms) && ms > 0 ? ms : null;
}

/** What is playing right now, on any device, with the position estimated to `now`. */
export function nowPlaying(status: Status | null, now: number, receivedAt?: number): NowPlaying | null {
	if (!status) return null;
	const ours = status.soloist;
	const updatedAt = parseTimestamp(status.updated_at);
	const hasReceivedAt = receivedAt !== undefined && Number.isFinite(receivedAt);
	const elapsedSinceReceipt = hasReceivedAt
		? Math.max(0, now - receivedAt)
		: updatedAt !== null
			? Math.max(0, now - updatedAt)
			: 0;

	if (status.remote_track_name) {
		const ghost = status.remote_device === status.device_name;
		const duration = Math.max(0, status.remote_duration_ms ?? 0);
		const base = Math.max(0, status.remote_progress_ms ?? 0);
		const pos = base + (status.remote_playing ? elapsedSinceReceipt : 0);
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
		const posAt = parseTimestamp(ours.position_at);
		const speed = ours.speed && Number.isFinite(ours.speed) && ours.speed > 0 ? ours.speed : 1;
		let elapsed = 0;
		if (playing && posAt !== null) {
			if (hasReceivedAt) {
				const serverElapsed = updatedAt !== null ? Math.max(0, updatedAt - posAt) : 0;
				elapsed = serverElapsed + elapsedSinceReceipt;
			} else {
				elapsed = Math.max(0, now - posAt);
			}
		}
		const base = Math.max(0, Number.isFinite(ours.position_ms) ? ours.position_ms : 0);
		const pos = base + elapsed * speed;
		const duration = Math.max(0, Number.isFinite(ours.duration_ms) ? ours.duration_ms : 0);
		return {
			title: ours.track_name,
			artists: ours.artists,
			album: '',
			art: '',
			device: status.device_name,
			ghost: true,
			playing,
			positionMs: duration ? Math.min(pos, duration) : pos,
			durationMs: duration
		};
	}
	return null;
}

/** Spotify counts a stream once a track has played for 30 seconds. */
export const COUNTED_MS = 30_000;
