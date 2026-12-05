<script lang="ts">
	import { onMount } from 'svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import logo from '#lib/assets/favicon.svg';
	import TopBar from '#lib/components/top-bar.svelte';
	import LibraryPanel from '#lib/components/library-panel.svelte';
	import HomeView from '#lib/components/home-view.svelte';
	import SearchView from '#lib/components/search-view.svelte';
	import ArtistView from '#lib/components/artist-view.svelte';
	import AlbumView from '#lib/components/album-view.svelte';
	import NowPlayingPanel from '#lib/components/now-playing-panel.svelte';
	import PlaylistPicker from '#lib/components/playlist-picker.svelte';
	import { app } from '#lib/app.svelte.js';

	let main = $state<HTMLElement | null>(null);
	// A new page (home, search, artist, album) starts at the top.
	$effect(() => {
		void app.page;
		void !app.query.trim();
		main?.scrollTo(0, 0);
	});

	// onMount, not $effect: start() reads state (the last status), and an effect
	// would rerun it on every change, reloading everything in a tight loop.
	onMount(() => app.start());

	// Spotify skips its consent screen for an app you already allowed, so the trip
	// through it shows nothing new for a few seconds. Say that it's on its way.
	let signingIn = $state(false);
	function startSignIn(e: MouseEvent) {
		// A click that opens a new tab leaves this page where it is.
		if (e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey) signingIn = true;
	}

	// The first time someone signs in, walk them through the dashboard once it has loaded.
	// While the player is unpaired or offline the controls are hidden, so wait for that too.
	let tourChecked = false;
	$effect(() => {
		const mode = app.status?.mode;
		if (tourChecked || app.auth !== 'in' || !app.settings || !mode || mode === 'not_linked' || mode === 'player_down')
			return;
		tourChecked = true;
		import('#lib/tour.js').then((t) => t.startTourOnce());
	});
</script>

<!-- Back from Spotify restores this page from the back/forward cache, mid-sign-in. -->
<svelte:window onpageshow={(e) => e.persisted && (signingIn = false)} />

{#if app.auth === 'out'}
	<main class="grid min-h-dvh place-items-center bg-linear-to-b from-[#2a2a2a] to-background p-6">
		<div
			class="flex w-full max-w-md flex-col items-center gap-8 rounded-lg bg-background px-8 py-12 text-center sm:px-12"
		>
			<img src={logo} alt="" class="size-16" />
			<div class="flex flex-col gap-3">
				<h1 class="text-3xl font-bold tracking-tight">Log in to ghostlistener</h1>
				<p class="text-muted-foreground">
					Use the Spotify account this server is set up for. Other accounts are turned away.
				</p>
			</div>
			<Button
				size="pill"
				class={['w-full', signingIn && 'pointer-events-none opacity-80']}
				href="/login"
				data-sveltekit-reload
				aria-disabled={signingIn}
				onclick={startSignIn}
			>
				{#if signingIn}
					<Spinner aria-hidden="true" role="presentation" />
					Opening Spotify…
				{:else}
					Continue with Spotify
				{/if}
			</Button>
		</div>
	</main>
{:else if app.auth === 'loading'}
	<main class="grid min-h-dvh place-items-center bg-background p-6">
		{#if app.statusError}
			<div
				class="flex w-full max-w-md flex-col items-center gap-4 rounded-lg bg-card px-8 py-10 text-center"
				role="alert"
			>
				<img src={logo} alt="" class="size-12" />
				<h1 class="text-xl font-bold tracking-tight">Can't reach ghostlistener</h1>
				<p class="text-sm text-muted-foreground">{app.statusError}</p>
				<Button variant="secondary" size="pill" onclick={() => app.refreshStatus()}>Try again</Button>
			</div>
		{:else}
			<img src={logo} alt="Loading ghostlistener" class="size-14 animate-pulse opacity-80" />
		{/if}
	</main>
{:else}
	<div class="grid h-dvh grid-cols-[minmax(0,1fr)] grid-rows-[auto_minmax(0,1fr)] pb-2 bg-background">
		<TopBar />
		<div class="flex min-h-0 gap-2 lg:px-2">
			<aside
				class="hidden w-[clamp(17rem,22vw,26rem)] flex-col rounded-lg bg-card lg:flex"
				aria-label="Your Library"
				data-tour="library"
			>
				<LibraryPanel />
			</aside>
			<main bind:this={main} class="panel-scroll min-w-0 flex-1 bg-card lg:rounded-lg">
				{#if app.page?.kind === 'artist'}
					<ArtistView id={app.page.id} />
				{:else if app.page}
					<AlbumView id={app.page.id} kind={app.page.kind} />
				{:else if app.query.trim()}
					<SearchView />
				{:else}
					<HomeView />
				{/if}
			</main>
			<aside
				class="panel-scroll hidden w-[clamp(18rem,22vw,26rem)] rounded-lg bg-card xl:block"
				aria-label="Now playing"
			>
				<NowPlayingPanel />
			</aside>
		</div>
	</div>
	<PlaylistPicker />
{/if}
