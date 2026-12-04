// Shared dashboard state: one place that talks to the Go API.
import { toast } from 'svelte-sonner';
import { api, SignedOut, type Playlist, type Settings, type Stats, type Status } from './api.js';

const POLL_MS = 5000;
export const LIKED_SONGS = 'Liked Songs';

function message(e: unknown) {
	return e instanceof Error ? e.message : String(e);
}

class App {
	signedOut = $state(false);

	status = $state<Status | null>(null);
	/** Last failed status poll; the old status stays on screen marked as stale. */
	statusError = $state('');

	settings = $state<Settings | null>(null);
	settingsError = $state('');
	saving = $state(false);

	playlists = $state<Playlist[] | null>(null);
	playlistsError = $state('');

	range = $state(30); // stats window in days
	stats = $state<Stats | null>(null);
	statsError = $state('');

	pickerOpen = $state(false);

	/** Ticks every second for countdowns and track progress between polls. */
	now = $state(Date.now());

	/** The playlist ghost plays; Liked Songs when none is chosen. */
	chosen = $derived.by((): Playlist => {
		const uri = this.settings?.context_uri ?? '';
		return (
			this.playlists?.find((p) => p.uri === uri) ??
			(uri ? { uri, name: 'Your playlist' } : { uri: '', name: LIKED_SONGS })
		);
	});

	#guard(e: unknown, set: (msg: string) => void) {
		if (e instanceof SignedOut) this.signedOut = true;
		else set(message(e));
	}

	async refreshStatus() {
		try {
			this.status = await api.status();
			this.statusError = '';
		} catch (e) {
			this.#guard(e, (m) => (this.statusError = m));
		}
	}

	async loadSettings() {
		this.settingsError = '';
		try {
			this.settings = await api.settings();
		} catch (e) {
			this.#guard(e, (m) => (this.settingsError = m));
		}
	}

	async loadPlaylists() {
		this.playlistsError = '';
		try {
			this.playlists = await api.playlists();
		} catch (e) {
			this.#guard(e, (m) => (this.playlistsError = m));
		}
	}

	async loadStats() {
		const days = this.range;
		this.statsError = '';
		try {
			const s = await api.stats(days);
			if (days === this.range) this.stats = s;
		} catch (e) {
			this.#guard(e, (m) => (this.statsError = m));
		}
	}

	/** Polls status while the tab is visible. Returns a cleanup function. */
	start() {
		let timer: ReturnType<typeof setInterval> | undefined;
		const sync = () => {
			clearInterval(timer);
			if (document.visibilityState === 'visible') {
				this.refreshStatus();
				timer = setInterval(() => this.refreshStatus(), POLL_MS);
			}
		};
		sync();
		const tick = setInterval(() => (this.now = Date.now()), 1000);
		this.loadSettings();
		this.loadPlaylists();
		document.addEventListener('visibilitychange', sync);
		return () => {
			clearInterval(timer);
			clearInterval(tick);
			document.removeEventListener('visibilitychange', sync);
		};
	}

	#queue: Promise<unknown> = Promise.resolve();

	/**
	 * Applies a settings change at once and saves it. Saves run one at a time, so
	 * quick taps can't land out of order; a refused save reloads the server's copy.
	 */
	save(change: Partial<Settings>, done?: string) {
		if (!this.settings) return;
		this.settings = { ...this.settings, ...change };
		const next = this.settings;
		this.saving = true;
		this.#queue = this.#queue.then(async () => {
			try {
				await api.saveSettings(next);
				if (done) toast.success(done);
			} catch (e) {
				if (e instanceof SignedOut) this.signedOut = true;
				else toast.error("Couldn't save that", { description: message(e) });
				await this.loadSettings();
			} finally {
				this.saving = false;
			}
		});
		// Status reflects the change on the server's next check; ask for it now.
		this.#queue.then(() => this.refreshStatus());
	}

	choose(p: Playlist) {
		if (p.uri === (this.settings?.context_uri ?? '')) return;
		this.save({ context_uri: p.uri }, `Ghost will play ${p.name}`);
	}

	setEnabled(on: boolean) {
		const down = this.status?.mode === 'player_down';
		this.save(
			{ enabled: on },
			on
				? down
					? 'Turned on. It starts once the player is back.'
					: 'Turned on. Ghost plays when your devices go quiet.'
				: 'Turned off. Ghost won’t play.'
		);
	}
}

export const app = new App();
