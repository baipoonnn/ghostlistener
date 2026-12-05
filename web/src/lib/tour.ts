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
	const tap = app.opensPlaylists
		? 'Tap a playlist to open it.'
		: 'Tap a playlist and ghost plays it (in Pool mode it joins the pool).';
	const queue =
		'The button on the right adds it to the queue or pool. A purple check means it is already in, and clicking the check takes it out.';
	return [
		{
			title: 'Welcome to ghostlistener',
			text: "Ghost plays Spotify on a silent player on your server while you're away. When you press play on your phone or computer, it stops and lets you listen."
		},
		{
			target: 'switch',
			title: 'Ghost on or off',
			text: 'While it is on, ghost starts once your devices have been quiet for the wait you pick below. Turn it off and ghost never plays.'
		},
		{
			target: 'modes',
			title: 'What ghost plays',
			text: 'Classic plays one playlist on repeat, after any songs you queue. Pool mixes playlists, albums, artists and Liked Songs into one shuffled list.'
		},
		{
			target: 'wait',
			title: 'How long ghost waits',
			text: 'Ghost takes over after all your devices have been quiet this long.'
		},
		{ target: 'library', title: 'Your library', text: `${tap} ${queue}` },
		{ target: 'library-button', title: 'Your library', text: `Your playlists open here. ${tap} ${queue}` },
		{
			target: 'search',
			title: 'Search',
			text: 'Find albums, artists and songs. Open one to have ghost play it or to add it to the queue.'
		},
		{
			target: 'now-playing',
			title: 'Now playing',
			text: 'The song playing on your account right now. "Playing on ghostlistener" under it means ghost is the one playing.'
		},
		{
			target: 'stats',
			title: 'Your listening',
			text: 'Plays and hours for the last 7 days, 30 days or this year, split between you and ghost.'
		},
		{
			target: 'account',
			title: 'Your account',
			text: 'Log out from here, or open this tour again with Take the tour.'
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
