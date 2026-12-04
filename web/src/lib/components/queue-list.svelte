<script lang="ts">
	import Cover from './cover.svelte';
	import ShuffleIcon from '@lucide/svelte/icons/shuffle';
	import ChevronUpIcon from '@lucide/svelte/icons/chevron-up';
	import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
	import XIcon from '@lucide/svelte/icons/x';
	import Volume2Icon from '@lucide/svelte/icons/volume-2';
	import { app, kindOf, KIND_LABEL } from '#lib/app.svelte.js';
	import { pluralize } from '#lib/format.js';
	import type { Settings, Source } from '#lib/api.js';

	// Spotify's queue panel: "Next in queue" (each entry plays once, then
	// leaves) and "Next from" the context ghost goes back to, on repeat.
	let { settings }: { settings: Settings } = $props();

	const turn = $derived(app.status?.turn);
	const playingQueued = $derived(app.playingUri !== null && !!turn?.queued);

	function subtitle(src: Source) {
		const kind = src.uri ? KIND_LABEL[kindOf(src.uri)] : 'Your saved songs';
		const size = src.tracks && kindOf(src.uri) !== 'track' ? pluralize(src.tracks, 'song') : '';
		return [kind, size].filter(Boolean).join(' · ');
	}
</script>

{#snippet row(src: Source, line: string, playing: boolean)}
	<span class="flex min-w-0 flex-1 items-center gap-3">
		<Cover src={src.image} name={src.name} round={kindOf(src.uri) === 'artist'} class="size-10" />
		<span class="flex min-w-0 flex-1 flex-col">
			<span class="truncate text-sm {playing ? 'text-primary' : ''}">{src.name}</span>
			<span class="truncate text-xs text-muted-foreground">{line}</span>
		</span>
		{#if playing}<Volume2Icon class="size-4 shrink-0 text-primary" aria-label="Playing now" />{/if}
	</span>
{/snippet}

<section class="flex flex-col gap-3" aria-labelledby="queue-title">
	<div class="flex items-center justify-between gap-2">
		<h3 id="queue-title" class="text-sm font-bold">Queue</h3>
		<button
			type="button"
			class="target flex h-8 items-center gap-1.5 rounded-full px-3 text-sm font-bold transition-colors {settings.shuffle
				? 'bg-primary/15 text-primary'
				: 'text-muted-foreground hover:text-foreground'}"
			aria-pressed={settings.shuffle}
			onclick={() => app.save({ shuffle: !settings.shuffle }, settings.shuffle ? 'Shuffle off' : 'Shuffle on')}
		>
			<ShuffleIcon class="size-4" />
			Shuffle {settings.shuffle ? 'on' : 'off'}
		</button>
	</div>

	<div class="flex flex-col gap-1">
		<div class="flex items-center justify-between gap-2">
			<h4 class="text-xs font-bold text-muted-foreground">Next in queue</h4>
			{#if app.queue.length}
				<button
					type="button"
					class="text-xs font-bold text-muted-foreground hover:text-foreground hover:underline"
					onclick={() => app.clearQueue()}
				>
					Clear queue
				</button>
			{/if}
		</div>
		{#if app.queue.length}
			<ol class="flex flex-col">
				{#each app.queue as src, i (src.uri)}
					{@const playing = playingQueued && turn?.uri === src.uri}
					<li class="group flex items-center gap-1 rounded-md p-1.5 hover:bg-white/10">
						{@render row(
							src,
							playing && turn?.songs ? `Playing · song ${Math.max(turn.song, 1)} of ${turn.songs}` : subtitle(src),
							playing
						)}
						<span class="flex shrink-0 items-center md:opacity-0 md:group-focus-within:opacity-100 md:group-hover:opacity-100">
							{#if app.queue.length > 1}
								<button
									type="button"
									class="target grid size-7 place-items-center rounded-full text-muted-foreground hover:text-foreground disabled:opacity-30"
									aria-label="Move {src.name} up"
									disabled={i === 0}
									onclick={() => app.move(src.uri, -1)}
								>
									<ChevronUpIcon class="size-4" />
								</button>
								<button
									type="button"
									class="target grid size-7 place-items-center rounded-full text-muted-foreground hover:text-foreground disabled:opacity-30"
									aria-label="Move {src.name} down"
									disabled={i === app.queue.length - 1}
									onclick={() => app.move(src.uri, 1)}
								>
									<ChevronDownIcon class="size-4" />
								</button>
							{/if}
							<button
								type="button"
								class="target grid size-7 place-items-center rounded-full text-muted-foreground hover:text-foreground"
								aria-label="Remove {src.name} from the queue"
								onclick={() => app.dequeue(src.uri)}
							>
								<XIcon class="size-4" />
							</button>
						</span>
					</li>
				{/each}
			</ol>
		{:else}
			<p class="py-1 text-xs text-muted-foreground">Add songs, albums, artists or playlists with + to play them next.</p>
		{/if}
	</div>

	<div class="flex flex-col gap-1">
		<h4 class="truncate text-xs font-bold text-muted-foreground">Next from: {app.context.name}</h4>
		<div class="flex items-center rounded-md p-1.5">
			{@render row(app.context, `${subtitle(app.context)} · on repeat`, app.playingUri !== null && !turn?.queued)}
		</div>
	</div>
	<p class="text-xs text-muted-foreground">
		Queued entries play once each, then ghost goes back to {app.context.name}.
		{settings.shuffle ? 'Shuffle mixes the songs inside each one.' : ''}
	</p>
</section>
