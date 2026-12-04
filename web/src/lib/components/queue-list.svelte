<script lang="ts">
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import Cover from './cover.svelte';
	import ShuffleIcon from '@lucide/svelte/icons/shuffle';
	import ChevronUpIcon from '@lucide/svelte/icons/chevron-up';
	import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
	import XIcon from '@lucide/svelte/icons/x';
	import Volume2Icon from '@lucide/svelte/icons/volume-2';
	import { app, kindOf, KIND_LABEL } from '#lib/app.svelte.js';
	import { pluralize } from '#lib/format.js';
	import type { Settings } from '#lib/api.js';

	// Ghost's queue: what it plays in turns, the shuffle switch, and how many
	// songs each source gets per turn while shuffling.
	let { settings }: { settings: Settings } = $props();

	const TURNS = [
		{ songs: 5, label: '5 songs' },
		{ songs: 10, label: '10 songs' },
		{ songs: 20, label: '20 songs' },
		{ songs: 0, label: 'Whole thing' }
	];

	const turn = $derived(app.status?.turn);
	const many = $derived(app.queue.length > 1);

	function subtitle(uri: string, tracks?: number) {
		if (turn && turn.uri === uri && app.status?.mode === 'afk') {
			return `Playing · song ${Math.max(turn.song, 1)} of ${turn.songs}`;
		}
		const kind = KIND_LABEL[kindOf(uri)];
		return [uri ? kind : 'Your saved songs', tracks ? pluralize(tracks, 'song') : ''].filter(Boolean).join(' · ');
	}
</script>

<section class="flex flex-col gap-3" aria-labelledby="queue-title">
	<div class="flex items-center justify-between gap-2">
		<h3 id="queue-title" class="text-sm font-bold">Ghost's queue</h3>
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

	<ol class="flex flex-col">
		{#each app.queue as src, i (src.uri)}
			{@const playing = app.playingUri === src.uri}
			<li class="group flex items-center gap-3 rounded-md p-1.5 hover:bg-white/10">
				<Cover src={src.image} name={src.name} round={kindOf(src.uri) === 'artist'} class="size-10" />
				<span class="flex min-w-0 flex-1 flex-col">
					<span class="truncate text-sm {playing ? 'text-primary' : ''}">{src.name}</span>
					<span class="truncate text-xs text-muted-foreground">{subtitle(src.uri, src.tracks)}</span>
				</span>
				{#if playing}<Volume2Icon class="size-4 shrink-0 text-primary" aria-label="Playing now" />{/if}
				{#if many}
					<span class="flex shrink-0 items-center md:opacity-0 md:group-hover:opacity-100 md:group-focus-within:opacity-100">
						<button type="button" class="target grid size-7 place-items-center rounded-full text-muted-foreground hover:text-foreground disabled:opacity-30" aria-label="Move {src.name} up" disabled={i === 0} onclick={() => app.move(src.uri, -1)}>
							<ChevronUpIcon class="size-4" />
						</button>
						<button type="button" class="target grid size-7 place-items-center rounded-full text-muted-foreground hover:text-foreground disabled:opacity-30" aria-label="Move {src.name} down" disabled={i === app.queue.length - 1} onclick={() => app.move(src.uri, 1)}>
							<ChevronDownIcon class="size-4" />
						</button>
						<button type="button" class="target grid size-7 place-items-center rounded-full text-muted-foreground hover:text-foreground" aria-label="Remove {src.name} from the queue" onclick={() => app.dequeue(src.uri)}>
							<XIcon class="size-4" />
						</button>
					</span>
				{/if}
			</li>
		{/each}
	</ol>

	{#if many && settings.shuffle}
		<div class="flex flex-col gap-2">
			<h4 id="turn-label" class="text-xs font-bold text-muted-foreground">Before switching, play</h4>
			<ToggleGroup.Root
				type="single"
				variant="chip"
				size="chip"
				spacing={2}
				class="flex-wrap"
				aria-labelledby="turn-label"
				bind:value={() => String(settings.turn_songs), (v) => v && v !== String(settings.turn_songs) && app.save({ turn_songs: Number(v) })}
			>
				{#each TURNS as t (t.songs)}
					<ToggleGroup.Item value={String(t.songs)}>{t.label}</ToggleGroup.Item>
				{/each}
			</ToggleGroup.Root>
		</div>
	{/if}
	<p class="text-xs text-muted-foreground">
		{#if !many}
			Add playlists, albums, artists or songs with + to mix them.
		{:else if settings.shuffle}
			Ghost shuffles songs and picks the next entry at random.
		{:else}
			Ghost plays each entry through, in this order.
		{/if}
	</p>
</section>
