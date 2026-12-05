<script lang="ts">
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import GhostControls from './ghost-controls.svelte';
	import NowPlayingPanel from './now-playing-panel.svelte';
	import MusicLink from './music-link.svelte';
	import WifiOffIcon from '@lucide/svelte/icons/wifi-off';
	import { app } from '#lib/app.svelte.js';

	// The header tint follows the state, like Spotify tints pages by their artwork.
	const tint = $derived(
		app.status?.mode === 'afk'
			? 'from-[#1e6b3a]'
			: app.status?.mode === 'user'
				? 'from-[#3a3f6b]'
				: app.status?.mode === 'idle'
					? 'from-[#6b5a1e]'
					: 'from-[#3a3a3a]'
	);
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

	{#await import('./stats-sections.svelte')}
		<Skeleton class="h-64 w-full rounded-lg" />
	{:then { default: StatsSections }}
		<StatsSections />
	{/await}
</div>
