import type { Status } from './api.js';
import type { NowPlaying } from './track.js';
import { countdown } from './format.js';

const APP = 'ghostlistener';

function song(np: NowPlaying) {
	return np.artists ? `${np.title} – ${np.artists}` : np.title;
}

/** What ghost is doing, short enough to read in a narrow browser tab. */
function state(status: Status, np: NowPlaying | null, takeoverIn: number): string {
	switch (status.mode) {
		case 'afk':
			if (np?.ghost) return np.playing ? `Ghost: ${song(np)}` : 'Ghost paused';
			return 'Ghost is listening';
		case 'user':
			return np && !np.ghost && np.playing ? `You: ${song(np)}` : "You're listening";
		case 'idle':
			return takeoverIn > 0 ? `Ghost in ${countdown(takeoverIn)}` : 'Ghost taking over';
		case 'off':
			return 'Ghost is off';
		case 'player_down':
			return status.soloist.connected ? 'Pair the player' : 'Player offline';
		case 'not_linked':
			return 'Sign in to Spotify';
		default:
			return "Can't reach Spotify";
	}
}

/**
 * The browser tab's title. The state comes first so it still reads when the tab
 * is narrow; the app name stays last so the tab can be found.
 */
export function tabTitle(
	status: Status | null,
	np: NowPlaying | null,
	takeoverIn: number,
	lostConnection: boolean
): string {
	// A stale status would claim something that may no longer be true.
	if (lostConnection) return `Connection lost · ${APP}`;
	return status ? `${state(status, np, takeoverIn)} · ${APP}` : APP;
}
