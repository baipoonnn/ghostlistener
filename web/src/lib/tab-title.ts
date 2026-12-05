import type { Status } from './api.js';
import type { NowPlaying } from './track.js';
import { countdown } from './format.js';

/**
 * What ghost is doing, short enough to read in a narrow browser tab. The tag in
 * brackets says who is playing; only ghost's own songs are named.
 */
function state(status: Status, np: NowPlaying | null, takeoverIn: number): string {
	switch (status.mode) {
		case 'afk':
			if (np?.ghost) return np.playing ? `[ghost] ${np.title}` : '[ghost] Paused';
			return '[ghost] Playing';
		case 'user':
			return '[you] Ghost is waiting';
		case 'idle':
			return takeoverIn > 0 ? `[idle] Ghost starts in ${countdown(takeoverIn)}` : '[idle] Ghost is starting';
		case 'off':
			return '[off] Ghost is off';
		case 'player_down':
			return status.soloist.connected ? '[!] Pair the player' : '[!] Player is offline';
		case 'not_linked':
			return '[!] Sign in to Spotify';
		default:
			return "[!] Can't reach Spotify";
	}
}

/** The browser tab's title. The favicon marks the tab, so the app name only shows before the first status. */
export function tabTitle(
	status: Status | null,
	np: NowPlaying | null,
	takeoverIn: number,
	lostConnection: boolean
): string {
	// A stale status would claim something that may no longer be true.
	if (lostConnection) return '[!] Connection lost';
	return status ? state(status, np, takeoverIn) : 'ghostlistener';
}
