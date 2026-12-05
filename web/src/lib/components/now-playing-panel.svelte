<script lang="ts">
	import Cover from './cover.svelte';
	import GhostControls from './ghost-controls.svelte';
	import CircleCheckIcon from '@lucide/svelte/icons/circle-check';
	import SpeakerIcon from '@lucide/svelte/icons/speaker';
	import GhostIcon from '@lucide/svelte/icons/ghost';
	import { app } from '#lib/app.svelte.js';
	import { nowPlaying, COUNTED_MS } from '#lib/track.js';
	import { trackTime } from '#lib/format.js';

	let { compact = false }: { compact?: boolean } = $props();

	const np = $derived(nowPlaying(app.status, app.now, app.statusReceivedAt));
	const pct = $derived(np && np.durationMs ? (np.positionMs / np.durationMs) * 100 : 0);
	// Until the player is paired and online, the controls hold the only thing to do: put them first.
	const needsSetup = $derived(app.status?.mode === 'player_down');
	const setupTint = $derived(
		app.status?.soloist.connected
			? 'bg-primary/12 ring-1 ring-primary/50'
			: 'bg-destructive/12 ring-1 ring-destructive/50'
	);
</script>

{#snippet controls()}
	<div
		id={needsSetup ? 'setup-card' : undefined}
		class="scroll-mt-4 rounded-lg p-4 {needsSetup ? setupTint : 'bg-elevated'}"
	>
		<GhostControls />
	</div>
{/snippet}

{#if compact}
	<section class="flex flex-col gap-3 rounded-lg bg-black/30 p-4" aria-label="Now playing" data-tour="now-playing">
		<div class="flex items-center justify-between gap-2">
			<h2 class="truncate text-sm font-bold text-muted-foreground">
				{np ? `Now playing · ${np.ghost ? app.chosen.name : np.device}` : 'Now playing'}
			</h2>
			{#if np && np.positionMs >= COUNTED_MS}
				<span class="shrink-0 text-primary-text" title="Played 30 s: counts as a stream">
					<CircleCheckIcon class="size-5" />
					<span class="sr-only">Counts as a stream</span>
				</span>
			{/if}
		</div>
		{#if np}
			<div class="flex items-center gap-3">
				<Cover src={np.art} name={np.album || np.title} class="size-16 rounded-md shadow-lg shadow-black/40" />
				<div class="flex min-w-0 flex-1 flex-col gap-0.5">
					<p class="truncate font-bold tracking-tight" title={np.title}>{np.title}</p>
					<p class="truncate text-sm text-muted-foreground">{np.artists}</p>
					<p
						class="flex items-center gap-1.5 text-sm font-medium {np.ghost
							? 'text-primary-text'
							: 'text-muted-foreground'}"
					>
						{#if np.ghost}<GhostIcon class="size-3.5 shrink-0" />{:else}<SpeakerIcon class="size-3.5 shrink-0" />{/if}
						<span class="truncate">{np.playing ? 'Playing on' : 'Paused on'} {np.device}</span>
					</p>
				</div>
			</div>
			<div class="flex flex-col gap-1">
				<div
					class="relative h-1 overflow-hidden rounded-full bg-[#757575]"
					role="progressbar"
					aria-label="Track position"
					aria-valuemin={0}
					aria-valuemax={Math.round(np.durationMs / 1000)}
					aria-valuenow={Math.round(np.positionMs / 1000)}
				>
					<div class="absolute inset-y-0 left-0 rounded-full bg-foreground" style:width="{pct}%"></div>
				</div>
				<div class="flex justify-between text-xs text-muted-foreground tabular-nums">
					<span>{trackTime(np.positionMs)}</span><span>{trackTime(np.durationMs)}</span>
				</div>
			</div>
		{:else}
			<p class="text-sm text-muted-foreground">Nothing is playing on your Spotify devices.</p>
		{/if}
	</section>
{:else}
	<div class="flex flex-col gap-4 p-4">
		{#if needsSetup}{@render controls()}{/if}
		<div class="flex flex-col gap-4" data-tour="now-playing">
			<h2 class="truncate font-bold">{np?.ghost ? app.chosen.name : np ? np.device : 'Now playing'}</h2>

			{#if np}
				<Cover src={np.art} name={np.album || np.title} class="w-full rounded-lg shadow-2xl shadow-black/50" />
				<div class="flex items-start gap-3">
					<div class="flex min-w-0 flex-1 flex-col">
						<p class="truncate text-2xl font-bold tracking-tight" title={np.title}>{np.title}</p>
						<p class="truncate text-sm text-muted-foreground">{np.artists}</p>
					</div>
					{#if np.positionMs >= COUNTED_MS}
						<span class="mt-1.5 text-primary-text" title="Played 30 s: counts as a stream">
							<CircleCheckIcon class="size-6" />
							<span class="sr-only">Counts as a stream</span>
						</span>
					{/if}
				</div>
				<div class="flex flex-col gap-1">
					<div
						class="relative h-1 overflow-hidden rounded-full bg-[#757575]"
						role="progressbar"
						aria-label="Track position"
						aria-valuemin={0}
						aria-valuemax={Math.round(np.durationMs / 1000)}
						aria-valuenow={Math.round(np.positionMs / 1000)}
					>
						<div class="absolute inset-y-0 left-0 rounded-full bg-foreground" style:width="{pct}%"></div>
					</div>
					<div class="flex justify-between text-xs text-muted-foreground tabular-nums">
						<span>{trackTime(np.positionMs)}</span><span>{trackTime(np.durationMs)}</span>
					</div>
				</div>
				<p
					class="flex items-center gap-2 text-sm font-medium {np.ghost ? 'text-primary-text' : 'text-muted-foreground'}"
				>
					{#if np.ghost}<GhostIcon class="size-4" />{:else}<SpeakerIcon class="size-4" />{/if}
					{np.playing ? 'Playing on' : 'Paused on'}
					{np.device}
				</p>
			{:else}
				<div
					class="grid aspect-square w-full place-items-center rounded-lg bg-linear-160 from-[#2a2a2a] to-[#121212] text-subdued"
				>
					<GhostIcon class="size-1/3" strokeWidth={1.25} />
				</div>
				<p class="text-sm text-muted-foreground">Nothing is playing on your Spotify devices.</p>
			{/if}
		</div>

		{#if !needsSetup}{@render controls()}{/if}
	</div>
{/if}
