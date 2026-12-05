<script lang="ts">
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import Cover from './cover.svelte';
	import ShuffleIcon from '@lucide/svelte/icons/shuffle';
	import ChevronUpIcon from '@lucide/svelte/icons/chevron-up';
	import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
	import XIcon from '@lucide/svelte/icons/x';
	import Volume2Icon from '@lucide/svelte/icons/volume-2';
	import { app, kindOf, KIND_LABEL } from '#lib/app.svelte.js';
	import { formatNumber, pluralize } from '#lib/format.js';
	import type { Settings, Source } from '#lib/api.js';

	// What ghost plays, in one place. Classic: "Now playing from", "Next in
	// queue" (each entry once), then back to the context on repeat. Pool: every
	// song of the pool's sources, one random song at a time.
	let { settings }: { settings: Settings } = $props();
	const uid = $props.id();

	const turn = $derived(app.playingUri !== null ? app.status?.turn : undefined);
	const nowQueued = $derived(turn?.queued ? app.queue.find((s) => s.uri === turn.uri) : undefined);
	const upNext = $derived(app.queue.filter((s) => s !== nowQueued));
	const poolSongs = $derived(app.pool.reduce((n, s) => n + (kindOf(s.uri) === 'track' ? 1 : (s.tracks ?? 0)), 0));
	const mode = $derived(app.pooled ? 'pool' : 'classic');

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
			<span class="truncate {playing ? 'font-bold' : ''}">{src.name}</span>
			<span class="truncate text-sm text-muted-foreground">{line}</span>
		</span>
		{#if playing}<Volume2Icon class="size-4 shrink-0 text-primary-text" aria-label="Playing now" />{/if}
	</span>
{/snippet}

{#snippet iconButton(label: string, onclick: () => void, Icon: typeof XIcon, disabled = false)}
	<button
		type="button"
		class="target grid size-7 place-items-center rounded-full text-muted-foreground hover:text-foreground disabled:opacity-30"
		aria-label={label}
		{disabled}
		{onclick}
	>
		<Icon class="size-4" />
	</button>
{/snippet}

{#snippet heading(title: string, clear?: string)}
	<div class="flex items-center justify-between gap-2">
		<h4 class="min-w-0 text-sm font-bold text-muted-foreground">{title}</h4>
		{#if clear}
			<button
				type="button"
				class="target shrink-0 text-sm font-bold text-muted-foreground hover:text-foreground hover:underline"
				onclick={() => app.clearQueue()}
			>
				{clear}
			</button>
		{/if}
	</div>
{/snippet}

<section class="flex flex-col gap-4" aria-labelledby="{uid}-queue-title">
	<div class="flex flex-wrap items-center justify-between gap-2" data-tour="modes">
		<h3 id="{uid}-queue-title" class="text-sm font-bold">What ghost plays</h3>
		<ToggleGroup.Root
			type="single"
			variant="chip"
			size="chip"
			spacing={2}
			aria-label="Play mode"
			bind:value={() => mode, (v) => v && v !== mode && app.setMode(v as 'classic' | 'pool')}
		>
			<ToggleGroup.Item value="classic">Classic</ToggleGroup.Item>
			<ToggleGroup.Item value="pool">Pool</ToggleGroup.Item>
		</ToggleGroup.Root>
	</div>

	{#if app.pooled}
		<div class="flex flex-col gap-1">
			{@render heading(
				app.pool.length
					? `Pool · ${pluralize(app.pool.length, 'source')}${poolSongs ? ` · about ${formatNumber(poolSongs)} songs` : ''}`
					: 'Pool',
				app.pool.length ? 'Clear pool' : undefined
			)}
			{#if app.pool.length}
				<ul class="flex flex-col">
					{#each app.pool as src (src.uri)}
						{@const playing = !!turn?.pool && turn.uri === src.uri}
						<li class="group flex items-center gap-1 rounded-md p-1.5 hover:bg-white/10">
							{@render row(src, playing ? 'Playing a song from this' : subtitle(src), playing)}
							<span class="flex shrink-0 md:opacity-0 md:group-focus-within:opacity-100 md:group-hover:opacity-100">
								{@render iconButton(`Remove ${src.name} from the pool`, () => app.dequeue(src.uri), XIcon)}
							</span>
						</li>
					{/each}
				</ul>
			{:else}
				<div class="flex items-center rounded-md p-1.5">
					{@render row({ uri: '', name: 'Liked Songs' }, 'Empty pool, so ghost mixes your Liked Songs', !!turn?.pool)}
				</div>
			{/if}
		</div>
		<p class="text-sm text-muted-foreground">
			{#if app.opensPlaylists}
				Tap or + a playlist, album, artist or song to add it. Ghost shuffles every song in the pool as one list and
				plays each once before any repeats. An artist adds their top songs.
			{:else}
				Tap or + a playlist, album, artist or song to add it. Each song comes from a source picked at random, so bigger
				playlists come up more often. Link the music connection to shuffle every song as one list.
			{/if}
		</p>
	{:else}
		<div class="flex justify-end">
			<button
				type="button"
				class="target flex h-8 items-center gap-1.5 rounded-full px-3 text-sm font-bold transition-colors {settings.shuffle
					? 'bg-foreground text-background'
					: 'text-muted-foreground hover:text-foreground'}"
				aria-pressed={settings.shuffle}
				onclick={() => app.save({ shuffle: !settings.shuffle }, settings.shuffle ? 'Shuffle off' : 'Shuffle on')}
			>
				<ShuffleIcon class="size-4" />
				Shuffle {settings.shuffle ? 'on' : 'off'}
			</button>
		</div>

		{#if turn}
			<div class="flex flex-col gap-1">
				{@render heading('Now playing from')}
				<div class="flex items-center rounded-md p-1.5">
					{#if nowQueued}
						{@render row(
							nowQueued,
							turn.songs ? `Your queue · song ${Math.max(turn.song, 1)} of ${turn.songs}` : 'Your queue',
							true
						)}
					{:else}
						{@render row(app.context, `${subtitle(app.context)} · on repeat`, true)}
					{/if}
				</div>
			</div>
		{/if}

		<div class="flex flex-col gap-1">
			{@render heading('Next in queue', app.queue.length ? 'Clear queue' : undefined)}
			{#if upNext.length}
				<ol class="flex flex-col">
					{#each upNext as src, upNextIdx (src.uri)}
						<li class="group flex items-center gap-1 rounded-md p-1.5 hover:bg-white/10">
							{@render row(src, subtitle(src), false)}
							<span
								class="flex shrink-0 items-center md:opacity-0 md:group-focus-within:opacity-100 md:group-hover:opacity-100"
							>
								{#if upNext.length > 1}
									{@render iconButton(
										`Move ${src.name} up`,
										() => app.move(src.uri, -1),
										ChevronUpIcon,
										upNextIdx === 0
									)}
									{@render iconButton(
										`Move ${src.name} down`,
										() => app.move(src.uri, 1),
										ChevronDownIcon,
										upNextIdx === upNext.length - 1
									)}
								{/if}
								{@render iconButton(`Remove ${src.name} from the queue`, () => app.dequeue(src.uri), XIcon)}
							</span>
						</li>
					{/each}
				</ol>
			{:else}
				<p class="px-1.5 py-1 text-sm text-muted-foreground">
					Nothing queued. Add things with + to play them next, once each.
				</p>
			{/if}
		</div>

		{#if nowQueued || !turn}
			<div class="flex flex-col gap-1">
				{@render heading(nowQueued || app.queue.length ? 'Then back to' : 'Plays from')}
				<div class="flex items-center rounded-md p-1.5">
					{@render row(app.context, `${subtitle(app.context)} · on repeat`, false)}
				</div>
			</div>
		{/if}
		<p class="text-sm text-muted-foreground">Tap a playlist, album or artist to play from it. The queue stays.</p>
	{/if}
</section>
