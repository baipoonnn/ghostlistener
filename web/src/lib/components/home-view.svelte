<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import GhostControls from './ghost-controls.svelte';
	import NowPlayingPanel from './now-playing-panel.svelte';
	import MusicLink from './music-link.svelte';
	import WifiOffIcon from '@lucide/svelte/icons/wifi-off';
	import CirclePlayIcon from '@lucide/svelte/icons/circle-play';
	import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';
	import { app } from '#lib/app.svelte.js';

	// The header tint follows the state, like Spotify tints pages by their artwork.
	const tint = $derived(
		app.status?.mode === 'afk'
			? 'from-[#4f2a85]'
			: app.status?.mode === 'user'
				? 'from-[#3a3f6b]'
				: app.status?.mode === 'idle'
					? 'from-[#6b5a1e]'
					: 'from-[#3a3a3a]'
	);
	let statsAttempt = $state(0);
	const statsModule = $derived.by(() => {
		void statsAttempt;
		return import('./stats-sections.svelte');
	});
</script>

<div class="relative isolate flex flex-col gap-8 px-4 pt-4 pb-8 sm:px-6">
	<div
		class="absolute inset-x-0 top-0 -z-10 h-80 bg-linear-to-b {tint} to-transparent opacity-60 transition-colors duration-700"
		aria-hidden="true"
	></div>

	{#if app.statusError && app.status}
		<p class="flex items-center gap-2 self-start rounded-full bg-black/60 px-3 py-1.5 text-sm" role="status">
			<WifiOffIcon class="size-4 text-destructive" /> Lost connection to ghostlistener. Retrying…
		</p>
	{/if}

	<h1 class="sr-only">Home</h1>

	<!-- On wide screens the setup card sits in the side panel; this banner makes sure it's seen. -->
	{#if app.status?.mode === 'player_down'}
		{@const offline = !app.status.soloist.connected}
		<section
			class="hidden items-center gap-4 rounded-lg p-5 xl:flex {offline
				? 'bg-destructive/15 ring-1 ring-destructive/60'
				: 'bg-primary/15 ring-1 ring-primary/60'}"
			aria-labelledby="setup-banner-title"
		>
			{#if offline}
				<TriangleAlertIcon class="size-8 shrink-0 text-destructive" />
			{:else}
				<CirclePlayIcon class="size-8 shrink-0 text-primary-text" />
			{/if}
			<div class="flex min-w-0 flex-1 flex-col gap-1">
				<h2 id="setup-banner-title" class="text-xl font-bold">
					{offline ? "Ghost can't reach its player" : 'Finish setup: pair the player'}
				</h2>
				<p class="text-sm text-muted-foreground">
					{#if offline}
						Nothing plays until Soloist is back. The panel on the right lists what to check.
					{:else}
						Ghost can't play anything until you pick <strong class="text-foreground">{app.status.device_name}</strong> in
						Spotify once. The steps are in the panel on the right.
					{/if}
				</p>
			</div>
			<Button href="#setup-card" size="pill" variant={offline ? 'secondary' : 'default'} class="shrink-0">
				Show me
			</Button>
		</section>
	{/if}

	<!-- Below xl the right panel is hidden, so its controls and now playing live here. -->
	<div class="lg:hidden"><MusicLink /></div>

	<div class="flex flex-col gap-4 xl:hidden">
		<div
			class="rounded-lg p-4 {app.status?.mode !== 'player_down'
				? 'bg-black/30'
				: app.status.soloist.connected
					? 'bg-primary/12 ring-1 ring-primary/50'
					: 'bg-destructive/12 ring-1 ring-destructive/50'}"
		>
			<GhostControls />
		</div>
		<NowPlayingPanel compact />
	</div>

	<div class="flex flex-col gap-8" data-tour="stats">
		{#await statsModule}
			<Skeleton class="h-64 w-full rounded-lg" />
		{:then { default: StatsSections }}
			<StatsSections />
		{:catch}
			<div class="flex flex-col items-start gap-3 rounded-lg bg-white/5 p-4" role="alert">
				<p class="text-sm text-muted-foreground">
					Couldn't load listening stats. If ghostlistener was updated, reload the page.
				</p>
				<div class="flex flex-wrap gap-2">
					<Button variant="secondary" size="sm" class="rounded-full" onclick={() => statsAttempt++}>Try again</Button>
					<Button variant="secondary" size="sm" class="rounded-full" onclick={() => location.reload()}>
						Reload page
					</Button>
				</div>
			</div>
		{/await}
	</div>
</div>
