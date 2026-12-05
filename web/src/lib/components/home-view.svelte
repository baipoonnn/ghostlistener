<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import GhostControls from './ghost-controls.svelte';
	import NowPlayingPanel from './now-playing-panel.svelte';
	import MusicLink from './music-link.svelte';
	import WifiOffIcon from '@lucide/svelte/icons/wifi-off';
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

	<!-- Below xl the right panel is hidden, so its controls and now playing live here. -->
	<div class="lg:hidden"><MusicLink /></div>

	<div class="flex flex-col gap-4 xl:hidden">
		<div class="rounded-lg bg-black/30 p-4">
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
				<Button variant="secondary" size="sm" class="rounded-full" onclick={() => statsAttempt++}>
					Try again
				</Button>
				<Button variant="secondary" size="sm" class="rounded-full" onclick={() => location.reload()}>
					Reload page
				</Button>
			</div>
		</div>
	{/await}
	</div>
</div>
