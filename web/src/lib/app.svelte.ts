// Shared dashboard state: one place that talks to the Go API.
import { toast } from 'svelte-sonner';
import {
	api,
	SignedOut,
	type Playlist,
	type SearchItem,
	type SearchResults,
	type Settings,
	type Source,
	type Stats,
	type Status
} from './api.js';

const POLL_MS = 5000;
const SEARCH_DELAY_MS = 300;
const MAX_NAME_RUNES = 200;
const MAX_IMAGE_LEN = 500;
export const LIKED_SONGS = 'Liked Songs';

function sanitizeSource(s: Source): Source {
	const name = Array.from(s.name).slice(0, MAX_NAME_RUNES).join('');
	const image =
		s.image && s.image.length <= MAX_IMAGE_LEN && s.image.startsWith('https://') ? s.image : undefined;
	const tracks = s.tracks && s.tracks > 0 ? s.tracks : undefined;
	return { uri: s.uri, name, image, tracks };
}

/** "track", "album", "artist", "playlist", or "" for Liked Songs. */
export function kindOf(uri: string) {
	return uri.split(':')[1] === 'user' ? '' : (uri.split(':')[1] ?? '');
}

export const KIND_LABEL: Record<string, string> = {
	track: 'Song',
	album: 'Album',
	artist: 'Artist',
	playlist: 'Playlist',
	'': 'Playlist'
};

/** A queue entry for a playlist from the library or a search hit. */
export function toSource(x: Playlist | SearchItem): Source {
	const tracks = 'track_count' in x ? x.track_count : 'tracks' in x ? x.tracks : undefined;
	const image = kindOf(x.uri) === 'track' ? ((x as SearchItem).album_image ?? x.image) : x.image;
	return sanitizeSource({ uri: x.uri, name: x.name, image, tracks });
}

function message(e: unknown) {
	return e instanceof Error ? e.message : String(e);
}

class App {
	auth = $state<'loading' | 'in' | 'out'>('loading');
	get signedOut() {
		return this.auth === 'out';
	}
	set signedOut(v: boolean) {
		if (v) this.signOut();
	}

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

	/** An artist or album page open over home or search. */
	page = $state<{ kind: 'artist' | 'album' | 'playlist'; id: string } | null>(null);

	/** Text in the top bar's search box; non-empty shows the search page. */
	query = $state('');
	results = $state<SearchResults | null>(null);
	searchError = $state('');
	searching = $state(false);
	#searchTimer: ReturnType<typeof setTimeout> | undefined;
	#searchAbort: AbortController | undefined;

	/** Ticks every second for countdowns and track progress between polls. */
	now = $state(Date.now());
	#pollTimer: ReturnType<typeof setInterval> | undefined;
	#tickTimer: ReturnType<typeof setInterval> | undefined;
	#mounted = false;

	// Entries saved by older versions may lack a name or cover.
	#fill = (s: Source): Source => {
		const p = this.playlists?.find((p) => p.uri === s.uri);
		return { ...s, name: s.name || p?.name || (s.uri ? 'Untitled' : LIKED_SONGS), image: s.image || p?.image };
	};

	// Keep saved settings compact: clamp/validate fields and drop covers #fill can supply from the library.
	#compact = (s: Source): Source => {
		const clean = sanitizeSource(s);
		const p = this.playlists?.find((pl) => pl.uri === clean.uri);
		if (p?.image && (!clean.image || clean.image === p.image)) {
			return { ...clean, image: undefined };
		}
		return clean;
	};

	/** What ghost plays from, on repeat: Spotify's "Playing from". */
	context = $derived(this.#fill(this.settings?.context ?? { uri: '', name: LIKED_SONGS }));

	/** Spotify's "Next in queue": plays before the context, each entry once. */
	queue = $derived((this.settings?.queue ?? []).map(this.#fill));

	/** Pool mode: every song of these sources, drawn at random one song at a time. */
	pooled = $derived(this.settings?.mode === 'pool');
	pool = $derived((this.settings?.pool ?? []).map(this.#fill));

	/** What ghost plays from now (or will start with). */
	chosen = $derived.by(() => {
		const t = this.status?.turn;
		if (t?.pool) return this.pool.find((s) => s.uri === t.uri) ?? this.#fill({ uri: t.uri, name: '' });
		if (t?.queued) return this.queue.find((s) => s.uri === t.uri) ?? this.context;
		return this.context;
	});

	/** What is playing on ghost's device right now, if anything. */
	playingUri = $derived(this.status?.mode === 'afk' ? (this.status.turn?.uri ?? null) : null);

	/** In the queue (classic) or the pool. */
	queued(uri: string) {
		return (this.pooled ? this.pool : this.queue).some((s) => s.uri === uri);
	}

	/** What ghost plays from: the context, or anything in the pool. */
	isContext(uri: string) {
		return this.pooled ? this.queued(uri) : this.context.uri === uri;
	}

	setMode(mode: 'classic' | 'pool') {
		if (mode === 'classic') return this.save({ mode }, 'Classic mode');
		// What you picked in classic mode moves into the pool without duplicating the queue.
		const pool = (this.settings?.pool ?? []).map(this.#compact);
		const classic = [
			...(this.settings?.context ? [this.settings.context] : []),
			...(this.settings?.queue ?? [])
		];
		for (const src of classic) {
			if (src.uri && !pool.some((p) => p.uri === src.uri)) pool.push(this.#compact(src));
		}
		this.save({ mode, pool: pool.slice(0, 50), queue: [] }, 'Pool mode: ghost mixes every song in the pool');
	}

	#stopTimers() {
		clearInterval(this.#pollTimer);
		this.#pollTimer = undefined;
		clearInterval(this.#tickTimer);
		this.#tickTimer = undefined;
	}

	#syncTimers() {
		this.#stopTimers();
		if (!this.#mounted || this.auth !== 'in') return;
		this.now = Date.now();
		this.#tickTimer = setInterval(() => (this.now = Date.now()), 1000);
		if (document.visibilityState === 'visible') {
			this.#pollTimer = setInterval(() => this.refreshStatus(), POLL_MS);
		}
	}

	signOut() {
		if (this.auth === 'out') return;
		this.auth = 'out';
		this.#stopTimers();
		clearTimeout(this.#searchTimer);
		this.#searchAbort?.abort();
	}

	#guard(e: unknown, set: (msg: string) => void) {
		if (e instanceof SignedOut) this.signOut();
		else set(message(e));
	}

	async refreshStatus() {
		if (this.auth === 'out') return;
		try {
			const prev = this.status;
			const prevAuth = this.auth;
			this.status = await api.status();
			this.statusError = '';
			if (prevAuth !== 'in') {
				this.auth = 'in';
				this.#syncTimers();
				this.loadSettings();
				this.loadPlaylists();
				return;
			}
			// Ghost edits settings too (a played queue entry leaves), and logs
			// plays: reload what changed so every open tab stays current.
			if (prev && prev.settings_rev !== this.status.settings_rev && !this.saving) this.loadSettings();
			if (prev && prev.plays_rev !== this.status.plays_rev) this.loadStats();
			if (prev && prev.music?.linked !== this.status.music?.linked) this.loadPlaylists();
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

	/** Polls status while the tab is visible and signed in. Returns a cleanup function. */
	start() {
		this.#mounted = true;
		const onVisibility = () => {
			if (this.auth !== 'in') {
				this.#stopTimers();
				return;
			}
			if (document.visibilityState === 'visible') {
				this.refreshStatus();
				this.#syncTimers();
			} else {
				this.#stopTimers();
			}
		};
		this.refreshStatus();
		document.addEventListener('visibilitychange', onVisibility);
		return () => {
			this.#mounted = false;
			this.#stopTimers();
			document.removeEventListener('visibilitychange', onVisibility);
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

	/** Classic: plays from a new context and keeps the queue, as in Spotify. Pool: adds to the pool. */
	play(src: Source, done = `Ghost will play ${src.name}`) {
		const clean = this.#compact(src);
		if (this.pooled) return this.enqueue(clean);
		if (this.isContext(clean.uri)) return;
		this.save({ context: clean }, done);
	}

	enqueue(src: Source) {
		const clean = this.#compact(src);
		const raw = (this.pooled ? this.settings?.pool : this.settings?.queue) ?? [];
		const where = this.pooled ? 'the pool' : "ghost's queue";
		if (raw.some((s) => s.uri === clean.uri)) {
			toast.info(`${clean.name} is already in ${where}`);
			return;
		}
		if (raw.length >= 50) {
			toast.error(`${this.pooled ? 'The pool' : 'The queue'} is full`, { description: 'It holds up to 50 entries.' });
			return;
		}
		const next = [...raw.map(this.#compact), clean];
		this.save(this.pooled ? { pool: next } : { queue: next }, `Added ${clean.name} to ${where}`);
	}

	dequeue(uri: string) {
		if (this.pooled) this.save({ pool: (this.settings?.pool ?? []).filter((s) => s.uri !== uri).map(this.#compact) });
		else this.save({ queue: (this.settings?.queue ?? []).filter((s) => s.uri !== uri).map(this.#compact) });
	}

	clearQueue() {
		if (this.pooled) this.save({ pool: [] }, 'Cleared the pool');
		else this.save({ queue: [] }, 'Cleared the queue');
	}

	/** Moves a queue entry up (-1) or down (+1). */
	move(uri: string, by: number) {
		const q = (this.settings?.queue ?? []).map(this.#compact);
		const i = q.findIndex((s) => s.uri === uri);
		const j = i + by;
		if (i < 0 || j < 0 || j >= q.length) return;
		[q[i], q[j]] = [q[j], q[i]];
		this.save({ queue: q });
	}

	/** Playlists open only through the music connection; elsewhere tapping one plays it. */
	get opensPlaylists() {
		return !!this.status?.music?.linked;
	}

	open(kind: 'artist' | 'album' | 'playlist', uri: string) {
		const id = uri.split(':')[2];
		if (id) this.page = { kind, id };
	}

	/** Searches Spotify once typing pauses; a newer query cancels the older one. */
	setQuery(q: string) {
		this.query = q;
		this.page = null;
		clearTimeout(this.#searchTimer);
		this.#searchAbort?.abort();
		const text = q.trim();
		if (!text) {
			this.results = null;
			this.searchError = '';
			this.searching = false;
			return;
		}
		this.searching = true;
		this.#searchTimer = setTimeout(async () => {
			const ac = new AbortController();
			this.#searchAbort = ac;
			try {
				const r = await api.search(text, ac.signal);
				if (ac.signal.aborted) return;
				this.results = r;
				this.searchError = '';
			} catch (e) {
				if (!ac.signal.aborted) this.#guard(e, (m) => (this.searchError = m));
			} finally {
				if (!ac.signal.aborted) this.searching = false;
			}
		}, SEARCH_DELAY_MS);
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
