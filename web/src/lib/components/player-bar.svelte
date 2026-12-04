<script lang="ts">
	import Cover from './cover.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import PlayIcon from '@lucide/svelte/icons/play';
	import PauseIcon from '@lucide/svelte/icons/pause';
	import CircleCheckIcon from '@lucide/svelte/icons/circle-check';
	import GhostIcon from '@lucide/svelte/icons/ghost';
	import SpeakerIcon from '@lucide/svelte/icons/speaker';
	import HourglassIcon from '@lucide/svelte/icons/hourglass';
	import { app } from '#lib/app.svelte.js';
	import { nowPlaying, COUNTED_MS } from '#lib/track.js';
	import { countdown, trackTime } from '#lib/format.js';

	// Spotify's bottom bar: what's playing, the ghost on/off button and where it plays.
	const np = $derived(nowPlaying(app.status, app.now));
	const pct = $derived(np && np.durationMs ? (np.positionMs / np.durationMs) * 100 : 0);
	const enabled = $derived(app.settings?.enabled ?? false);
	const left = $derived(
		app.status?.mode === 'idle'
			? Math.max(
					0,
					(Date.parse(app.status.updated_at) + (app.status.starts_in_seconds ?? 0) * 1000 - app.now) /
						1000
				)
			: 0
	);
	const hint = $derived.by(() => {
		switch (app.status?.mode) {
			case 'afk':
				return 'Ghost is listening';
			case 'user':
				return 'Ghost waits for you';
			case 'idle':
				return left > 0 ? `Takes over in ${countdown(left)}` : 'Taking over now';
			case 'off':
				return 'Ghost is off';
			case 'player_down':
				return app.status.soloist.connected ? 'Pair the player' : 'Player offline';
			case 'not_linked':
				return 'Spotify not linked';
			case 'unknown':
				return "Can't see Spotify";
			default:
				return '';
		}
	});
</script>

{#snippet power()}
	<Button
		variant="inverse"
		size="play-sm"
		disabled={!app.settings}
		aria-pressed={enabled}
		aria-label={enabled ? 'Turn ghost off' : 'Turn ghost on'}
		onclick={() => app.setEnabled(!enabled)}
	>
		{#if enabled}<PauseIcon fill="currentColor" />{:else}<PlayIcon
				fill="currentColor"
				class="translate-x-px"
			/>{/if}
	</Button>
{/snippet}

<footer
	class="relative grid grid-cols-[1fr_auto] items-center gap-3 bg-elevated px-3 py-2 md:grid-cols-[minmax(0,3fr)_minmax(0,4fr)_minmax(0,3fr)] md:bg-background md:px-4 md:py-3"
>
	<!-- Now playing -->
	<div class="flex min-w-0 items-center gap-3">
		{#if np}
			<Cover src={np.art} name={np.album || np.title} class="size-10 md:size-14" />
			<div class="flex min-w-0 flex-col">
				<span class="truncate text-sm font-medium">{np.title}</span>
				<span class="truncate text-xs text-muted-foreground">
					<span class="md:hidden {np.ghost ? 'text-primary' : ''}">{np.device} · </span>{np.artists}
				</span>
			</div>
			{#if np.positionMs >= COUNTED_MS}
				<CircleCheckIcon class="hidden size-4 shrink-0 text-primary md:block" aria-label="Counts as a stream" />
			{/if}
		{:else}
			<span class="grid size-10 shrink-0 place-items-center rounded-[4px] bg-highlight text-subdued md:size-14">
				<GhostIcon class="size-1/2" />
			</span>
			<span class="truncate text-sm text-muted-foreground">{hint || 'Loading…'}</span>
		{/if}
	</div>

	<!-- Mobile: just the button -->
	<div class="md:hidden">{@render power()}</div>

	<!-- Desktop: button, state and progress -->
	<div class="hidden flex-col items-center gap-1.5 md:flex">
		<div class="flex items-center gap-3">
			{@render power()}
		</div>
		<div class="flex w-full max-w-[600px] items-center gap-2 text-xs text-muted-foreground tabular-nums">
			<span class="w-10 text-right">{np ? trackTime(np.positionMs) : '-:--'}</span>
			<div class="relative h-1 flex-1 overflow-hidden rounded-full bg-[#4d4d4d]">
				<div class="absolute inset-y-0 left-0 rounded-full bg-foreground" style:width="{pct}%"></div>
			</div>
			<span class="w-10">{np ? trackTime(np.durationMs) : '-:--'}</span>
		</div>
	</div>

	<div class="hidden min-w-0 items-center justify-end gap-2 text-sm md:flex">
		{#if app.status?.mode === 'idle'}<HourglassIcon class="size-4 shrink-0 text-muted-foreground" />{/if}
		<span class="truncate text-muted-foreground">{hint}</span>
		{#if np}
			<span
				class="ml-2 flex min-w-0 items-center gap-1.5 font-medium {np.ghost ? 'text-primary' : 'text-muted-foreground'}"
			>
				{#if np.ghost}<GhostIcon class="size-4 shrink-0" />{:else}<SpeakerIcon class="size-4 shrink-0" />{/if}
				<span class="truncate">{np.device}</span>
			</span>
		{/if}
	</div>

	<!-- Mobile progress line along the bottom, like Spotify's mini player -->
	<div class="absolute inset-x-3 bottom-0 h-0.5 overflow-hidden rounded-full bg-[#4d4d4d] md:hidden" aria-hidden="true">
		<div class="h-full bg-foreground" style:width="{pct}%"></div>
	</div>
</footer>
