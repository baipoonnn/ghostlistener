import { tick } from 'svelte';
import { driver, type DriveStep } from 'driver.js';
import 'driver.js/dist/driver.css';
import { app } from '#lib/app.svelte.js';

const SEEN = 'ghostlistener-tour-seen';

/** Most controls are rendered twice, once per layout; take the copy on screen. */
function onScreen(name: string) {
	return [...document.querySelectorAll(`[data-tour="${name}"]`)].find((el) => el.checkVisibility());
}

type Step = { target?: string; title: string; text: string };

function steps(): Step[] {
	const libraryAction = app.opensPlaylists
		? 'Tap a playlist to browse it.'
		: 'Tap a playlist and ghost plays it, or adds it to the pool in Pool mode.';
	const libraryToggle = 'The button on the right adds or removes it from your queue or pool.';
	return [
		{
			title: 'Welcome to ghostlistener',
			text: "Keeps Spotify playing silently when you're not listening. Play anything on another device and it gets out of your way."
		},
		{
			target: 'switch',
			title: 'On / off',
			text: "Turn this off to stop ghost from taking over. Leave it on and it starts automatically when you're idle."
		},
		{
			target: 'modes',
			title: 'Classic vs. Pool',
			text: 'Classic plays your queue first, then loops whatever you pick. Pool shuffles everything you add together.'
		},
		{
			target: 'wait',
			title: 'Wait time',
			text: 'How long ghost waits after you stop listening before it takes over.'
		},
		{ target: 'library', title: 'Your Library', text: `${libraryAction} ${libraryToggle}` },
		{
			target: 'library-button',
			title: 'Your Library',
			text: 'Open your playlists here to pick what ghost plays or add them to your queue or pool.'
		},
		{
			target: 'search',
			title: 'Search',
			text: 'Find any song, album, artist, or playlist to play or add.'
		},
		{
			target: 'now-playing',
			title: 'Now playing',
			text: "Shows what's playing on your account right now, and whether it's you or ghost."
		},
		{
			target: 'stats',
			title: 'Your listening',
			text: 'Your plays, listening time, and top music, split between you and ghost.'
		},
		{
			target: 'account',
			title: 'Account',
			text: 'Log out here, or replay this tour anytime.'
		}
	];
}

export async function startTour() {
	// The tour points at the home page's controls.
	app.pickerOpen = false;
	app.setQuery('');
	await tick();

	const drive: DriveStep[] = steps()
		// Drop the layout that is hidden, such as the library button on a wide screen.
		// A target that isn't rendered yet (the stats load late) stays.
		.filter((s) => !s.target || onScreen(s.target) || !document.querySelector(`[data-tour="${s.target}"]`))
		.map((s, i) => ({
			element: s.target ? () => onScreen(s.target!) ?? document.body : undefined,
			popover: {
				title: s.title,
				description: s.text,
				// Nothing to go back to from the welcome step.
				showButtons: i === 0 ? ['next', 'close'] : undefined
			}
		}));

	driver({
		steps: drive,
		showProgress: true,
		progressText: '{{current}} of {{total}}',
		prevBtnText: 'Back',
		nextBtnText: 'Next',
		doneBtnText: 'Done',
		closeBtnLabel: 'Close the tour',
		popoverClass: 'ghost-tour',
		overlayOpacity: 0.7,
		stagePadding: 6,
		stageRadius: 10,
		onDestroyed: () => {
			try {
				localStorage.setItem(SEEN, '1');
			} catch {
				// Private browsing can refuse storage; the tour then shows again next visit.
			}
		}
	}).drive();
}

/** Shows the tour on the first visit only. */
export function startTourOnce() {
	try {
		if (localStorage.getItem(SEEN)) return;
	} catch {
		return;
	}
	void startTour();
}
