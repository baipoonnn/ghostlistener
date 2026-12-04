<script lang="ts">
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import Cover from './cover.svelte';
	import PlayIcon from '@lucide/svelte/icons/play';
	import Volume2Icon from '@lucide/svelte/icons/volume-2';
	import SearchXIcon from '@lucide/svelte/icons/search-x';
	import { app } from '#lib/app.svelte.js';
	import { countdown } from '#lib/format.js';
	import type { SearchItem } from '#lib/api.js';

	type Filter = 'all' | 'tracks' | 'artists' | 'albums' | 'playlists';
	const FILTERS: { value: Filter; label: string }[] = [
		{ value: 'all', label: 'All' },
		{ value: 'tracks', label: 'Songs' },
		{ value: 'artists', label: 'Artists' },
		{ value: 'albums', label: 'Albums' },
		{ value: 'playlists', label: 'Playlists' }
	];
	const KIND: Record<string, string> = { track: 'Song', artist: 'Artist', album: 'Album', playlist: 'Playlist' };

	let filter = $state<Filter>('all');

	const r = $derived(app.results);
	const total = $derived(r ? r.tracks.length + r.artists.length + r.albums.length + r.playlists.length : 0);
	// Spotify's API has no "top result", so prefer an artist named exactly like the query.
	const top = $derived.by(() => {
		if (!r) return undefined;
		const q = app.query.trim().toLowerCase();
		return (
			r.artists.find((a) => a.name.toLowerCase() === q) ??
			r.tracks[0] ??
			r.artists[0] ??
			r.albums[0] ??
			r.playlists[0]
		);
	});

	const kind = (item: SearchItem) => item.uri.split(':')[1] ?? '';
	// Ghost plays whole contexts, so a song stands for its album.
	const target = (item: SearchItem) =>
		kind(item) === 'track'
			? { uri: item.album_uri ?? '', name: item.album_name ?? item.name, image: item.album_image }
			: { uri: item.uri, name: item.name, image: item.image };
	const isChosen = (item: SearchItem) => target(item).uri === app.chosen.uri;
	const label = (item: SearchItem) =>
		kind(item) === 'track'
			? `Play ${item.album_name}, the album with ${item.name}, with ghost`
			: `Play ${item.name} with ghost`;

	function pick(item: SearchItem) {
		const t = target(item);
		if (!t.uri) return;
		app.choose(t, kind(item) === 'track' ? `Ghost will play ${t.name}, the album with ${item.name}` : undefined);
	}
</script>

{#snippet badge(item: SearchItem, cls: string)}
	{#if isChosen(item) && app.status?.mode === 'afk'}
		<span class="absolute {cls} grid size-12 place-items-center rounded-full bg-primary text-primary-foreground shadow-lg shadow-black/40">
			<Volume2Icon class="size-5" />
		</span>
	{:else if !isChosen(item)}
		<span
			class="absolute {cls} hidden size-12 translate-y-2 place-items-center rounded-full bg-primary text-primary-foreground opacity-0 shadow-lg shadow-black/40 transition-all group-hover:translate-y-0 group-hover:opacity-100 group-focus-visible:translate-y-0 group-focus-visible:opacity-100 md:grid"
			aria-hidden="true"
		>
			<PlayIcon class="size-5 translate-x-px" fill="currentColor" />
		</span>
	{/if}
{/snippet}

{#snippet song(t: SearchItem, wide: boolean)}
	{@const chosen = isChosen(t)}
	<li>
		<button
			type="button"
			class="group grid w-full items-center gap-3 rounded-md px-2 py-1.5 text-left hover:bg-white/10 focus-visible:bg-white/10 focus-visible:outline-2 {wide
				? 'grid-cols-[2.5rem_minmax(0,1fr)_auto] sm:grid-cols-[2.5rem_minmax(0,1fr)_minmax(0,14rem)_3rem]'
				: 'grid-cols-[2.5rem_minmax(0,1fr)_auto]'}"
			aria-current={chosen ? 'true' : undefined}
			aria-label={label(t)}
			onclick={() => pick(t)}
		>
			<span class="relative">
				<Cover src={t.image} name={t.name} class="size-10" />
				<span class="absolute inset-0 hidden place-items-center rounded-[4px] bg-black/60 group-hover:grid" aria-hidden="true">
					<PlayIcon class="size-4" fill="currentColor" />
				</span>
			</span>
			<span class="flex min-w-0 flex-col">
				<span class="truncate {chosen ? 'text-primary' : ''}">{t.name}</span>
				<span class="truncate text-sm text-muted-foreground">{t.detail}</span>
			</span>
			{#if wide}
				<span class="hidden truncate text-sm text-muted-foreground sm:block">{t.album_name}</span>
			{/if}
			<span class="flex items-center justify-end gap-2 text-sm text-muted-foreground tabular-nums">
				{#if chosen}<Volume2Icon class="size-4 text-primary" />{/if}
				{countdown((t.duration_ms ?? 0) / 1000)}
			</span>
		</button>
	</li>
{/snippet}

{#snippet card(item: SearchItem)}
	{@const chosen = isChosen(item)}
	<li>
		<button
			type="button"
			class="group flex w-full flex-col gap-2 rounded-md p-3 text-left transition-colors hover:bg-white/10 focus-visible:bg-white/10 focus-visible:outline-2"
			aria-current={chosen ? 'true' : undefined}
			aria-label={label(item)}
			onclick={() => pick(item)}
		>
			<span class="relative">
				<Cover src={item.image} name={item.name} round={kind(item) === 'artist'} class="w-full shadow-lg shadow-black/40" />
				{@render badge(item, 'right-2 bottom-2')}
			</span>
			<span class="flex min-w-0 flex-col">
				<span class="truncate font-medium {chosen ? 'text-primary' : ''}">{item.name}</span>
				<span class="line-clamp-2 text-sm text-muted-foreground">{item.detail}</span>
			</span>
		</button>
	</li>
{/snippet}

{#snippet grid(id: string, title: string, items: SearchItem[], f: Filter)}
	{#if items.length}
		<section class="flex flex-col gap-2" aria-labelledby={id}>
			<div class="flex items-end justify-between gap-2">
				<h2 {id} class="text-2xl font-bold tracking-tight">{title}</h2>
				{#if filter === 'all' && items.length > 6}
					<Button variant="link" class="h-auto p-0 font-bold text-muted-foreground hover:text-foreground" onclick={() => (filter = f)}>
						Show all
					</Button>
				{/if}
			</div>
			<ul class="-mx-3 grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 2xl:grid-cols-6">
				{#each filter === 'all' ? items.slice(0, 6) : items as item, i (item.uri + i)}
					{@render card(item)}
				{/each}
			</ul>
		</section>
	{/if}
{/snippet}

<div class="flex flex-col gap-8 px-4 pt-4 pb-8 sm:px-6">
	<ToggleGroup.Root
		type="single"
		variant="chip"
		size="chip"
		spacing={2}
		class="flex-wrap"
		aria-label="Show results for"
		bind:value={() => filter, (v) => v && (filter = v as Filter)}
	>
		{#each FILTERS as f (f.value)}
			<ToggleGroup.Item value={f.value}>{f.label}</ToggleGroup.Item>
		{/each}
	</ToggleGroup.Root>

	{#if app.searchError && !r}
		<div class="flex flex-col items-start gap-3">
			<p class="text-muted-foreground">Search didn't work: {app.searchError}</p>
			<Button variant="secondary" size="pill" onclick={() => app.setQuery(app.query)}>Try again</Button>
		</div>
	{:else if !r}
		<div class="grid gap-6 lg:grid-cols-[2fr_3fr]">
			<Skeleton class="h-56 rounded-lg" />
			<div class="flex flex-col gap-2">
				{#each { length: 4 } as _, i (i)}<Skeleton class="h-12 rounded-md" />{/each}
			</div>
		</div>
	{:else if total === 0}
		<Empty.Root class="rounded-lg bg-white/5">
			<Empty.Header>
				<Empty.Media variant="icon"><SearchXIcon /></Empty.Media>
				<Empty.Title>No results found for “{app.query.trim()}”</Empty.Title>
				<Empty.Description>Check the spelling, or try fewer or different words.</Empty.Description>
			</Empty.Header>
		</Empty.Root>
	{:else}
		<div class="flex flex-col gap-8 transition-opacity {app.searching ? 'opacity-60' : ''}" aria-busy={app.searching}>
			{#if filter === 'all'}
				<div class="grid gap-6 lg:grid-cols-[2fr_3fr]">
					{#if top}
						<section class="flex flex-col gap-2" aria-labelledby="top-title">
							<h2 id="top-title" class="text-2xl font-bold tracking-tight">Top result</h2>
							<button
								type="button"
								class="group relative flex flex-1 flex-col gap-5 rounded-lg bg-white/7 p-5 text-left transition-colors hover:bg-white/12 focus-visible:bg-white/12 focus-visible:outline-2"
								aria-current={isChosen(top) ? 'true' : undefined}
								aria-label={label(top)}
								onclick={() => pick(top)}
							>
								<Cover src={top.image} name={top.name} round={kind(top) === 'artist'} class="size-24 shadow-lg shadow-black/50" />
								<span class="flex min-w-0 flex-col gap-1">
									<span class="line-clamp-2 text-3xl font-bold tracking-tight {isChosen(top) ? 'text-primary' : ''}">{top.name}</span>
									<span class="flex min-w-0 items-center gap-2 text-sm text-muted-foreground">
										<span class="font-bold text-foreground">{KIND[kind(top)]}</span>
										{#if top.detail !== KIND[kind(top)]}<span class="truncate">{top.detail}</span>{/if}
									</span>
								</span>
								{@render badge(top, 'right-5 bottom-5')}
							</button>
						</section>
					{/if}
					{#if r.tracks.length}
						<section class="flex min-w-0 flex-col gap-2" aria-labelledby="songs-title">
							<div class="flex items-end justify-between gap-2">
								<h2 id="songs-title" class="text-2xl font-bold tracking-tight">Songs</h2>
								{#if r.tracks.length > 4}
									<Button variant="link" class="h-auto p-0 font-bold text-muted-foreground hover:text-foreground" onclick={() => (filter = 'tracks')}>
										Show all
									</Button>
								{/if}
							</div>
							<ul class="flex flex-col">
								{#each r.tracks.slice(0, 4) as t, i (t.uri + i)}{@render song(t, false)}{/each}
							</ul>
							<p class="px-2 text-xs text-muted-foreground">Picking a song makes ghost play its whole album.</p>
						</section>
					{/if}
				</div>
				{@render grid('artists-title', 'Artists', r.artists, 'artists')}
				{@render grid('albums-title', 'Albums', r.albums, 'albums')}
				{@render grid('playlists-title', 'Playlists', r.playlists, 'playlists')}
			{:else if filter === 'tracks'}
				<section class="flex flex-col gap-2" aria-labelledby="songs-title">
					<h2 id="songs-title" class="sr-only">Songs</h2>
					<p class="px-2 text-sm text-muted-foreground">Picking a song makes ghost play its whole album.</p>
					{#if r.tracks.length}
						<ul class="flex flex-col">
							{#each r.tracks as t, i (t.uri + i)}{@render song(t, true)}{/each}
						</ul>
					{:else}
						<p class="px-2 text-muted-foreground">No songs for this search.</p>
					{/if}
				</section>
			{:else}
				{@const items = r[filter]}
				{#if items.length}
					{@render grid(`${filter}-title`, FILTERS.find((f) => f.value === filter)?.label ?? '', items, filter)}
				{:else}
					<p class="text-muted-foreground">No {filter} for this search.</p>
				{/if}
			{/if}
			<p class="text-xs text-muted-foreground">Spotify gives apps like this one up to 10 results of each kind.</p>
		</div>
	{/if}
</div>
