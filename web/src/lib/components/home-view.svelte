<script lang="ts">
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import Cover from './cover.svelte';
	import GhostControls from './ghost-controls.svelte';
	import PlayIcon from '@lucide/svelte/icons/play';
	import Volume2Icon from '@lucide/svelte/icons/volume-2';
	import WifiOffIcon from '@lucide/svelte/icons/wifi-off';
	import { app } from '#lib/app.svelte.js';

	const RANGES = [
		{ days: 7, label: '7 days' },
		{ days: 30, label: '30 days' },
		{ days: 365, label: 'This year' }
	];

	// Chosen playlist first, then the library in Spotify's order.
	const quick = $derived.by(() => {
		const all = app.playlists ?? [];
		const chosen = all.find((p) => p.uri === app.chosen.uri);
		return [...(chosen ? [chosen] : []), ...all.filter((p) => p !== chosen)].slice(0, 8);
	});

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

	const hour = new Date().getHours();
	const greeting = hour < 12 ? 'Good morning' : hour < 18 ? 'Good afternoon' : 'Good evening';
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

	<div class="flex flex-col gap-4">
		<ToggleGroup.Root
			type="single"
			variant="chip"
			size="chip"
			spacing={2}
			aria-label="Stats period"
			bind:value={() => String(app.range), (v) => v && (app.range = Number(v))}
		>
			{#each RANGES as r (r.days)}
				<ToggleGroup.Item value={String(r.days)}>{r.label}</ToggleGroup.Item>
			{/each}
		</ToggleGroup.Root>
		<h1 class="text-2xl font-bold tracking-tight sm:text-3xl">{greeting}</h1>
	</div>

	<!-- Below xl the right panel is hidden, so its controls live here. -->
	<div class="rounded-lg bg-black/30 p-4 xl:hidden">
		<GhostControls />
	</div>

	<section class="flex flex-col gap-3" aria-labelledby="quick-title">
		<div class="flex items-end justify-between gap-2">
			<h2 id="quick-title" class="text-sm font-bold text-muted-foreground">Tap one for ghost to play</h2>
			<Button variant="link" class="h-auto p-0 font-bold text-muted-foreground hover:text-foreground" onclick={() => (app.pickerOpen = true)}>
				Show all
			</Button>
		</div>
		<ul class="grid grid-cols-2 gap-2 md:grid-cols-4">
			{#if app.playlists === null}
				{#each { length: 8 } as _, i (i)}<li><Skeleton class="h-14 rounded-[4px] md:h-16" /></li>{/each}
			{/if}
			{#each quick as p (p.uri)}
				{@const chosen = p.uri === app.chosen.uri}
				<li>
					<button
						type="button"
						class="group relative flex h-14 w-full items-center gap-3 overflow-hidden rounded-[4px] bg-white/7 pr-2 text-left transition-colors hover:bg-white/20 focus-visible:bg-white/20 focus-visible:outline-2 md:h-16"
						aria-current={chosen ? 'true' : undefined}
						aria-label={chosen ? `${p.name}, ghost plays this` : `Play ${p.name} with ghost`}
						onclick={() => app.choose(p)}
					>
						<Cover src={p.image} name={p.name} class="h-full w-auto rounded-none shadow-lg shadow-black/50" />
						<span class="line-clamp-2 min-w-0 flex-1 text-sm font-bold {chosen ? 'text-primary' : ''}">{p.name}</span>
						{#if chosen && app.status?.mode === 'afk'}
							<Volume2Icon class="size-5 shrink-0 text-primary" />
						{:else if !chosen}
							<span
								class="hidden size-8 shrink-0 place-items-center rounded-full bg-primary text-primary-foreground opacity-0 shadow-lg shadow-black/40 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100 md:grid"
								aria-hidden="true"
							>
								<PlayIcon class="size-4 translate-x-px" fill="currentColor" />
							</span>
						{/if}
					</button>
				</li>
			{/each}
		</ul>
	</section>

	{#await import('./stats-sections.svelte')}
		<Skeleton class="h-64 w-full rounded-lg" />
	{:then { default: StatsSections }}
		<StatsSections />
	{/await}
</div>
