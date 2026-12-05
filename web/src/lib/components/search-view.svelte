<script lang="ts">
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import Cover from './cover.svelte';
	import SongRow from './song-row.svelte';
	import MediaCard from './media-card.svelte';
	import PlayIcon from '@lucide/svelte/icons/play';
	import QueueIcon from './queue-icon.svelte';
	import SearchXIcon from '@lucide/svelte/icons/search-x';
	import { app, kindOf, KIND_LABEL, toSource } from '#lib/app.svelte.js';
	import type { SearchItem } from '#lib/api.js';

	type Filter = 'all' | 'tracks' | 'artists' | 'albums' | 'playlists';
	const FILTERS: { value: Filter; label: string }[] = [
		{ value: 'all', label: 'All' },
		{ value: 'tracks', label: 'Songs' },
		{ value: 'artists', label: 'Artists' },
		{ value: 'albums', label: 'Albums' },
		{ value: 'playlists', label: 'Playlists' }
	];

	let filter = $state<Filter>('all');

	const r = $derived(app.results);
	const total = $derived(r ? r.tracks.length + r.artists.length + r.albums.length + r.playlists.length : 0);
	// Spotify's API has no "top result", so prefer an artist named exactly like the query.
	const top = $derived.by(() => {
		if (!r) return undefined;
		const q = app.query.trim().toLowerCase();
		return (
			r.artists.find((a) => a.name.toLowerCase() === q) ?? r.tracks[0] ?? r.artists[0] ?? r.albums[0] ?? r.playlists[0]
		);
	});

	// The top result opens artists and albums, plays a playlist, and plays a song's album.
	function openTop(item: SearchItem) {
		const kind = kindOf(item.uri);
		if (kind === 'artist' || kind === 'album') app.open(kind, item.uri);
		else if (kind === 'track' && item.album_uri) app.open('album', item.album_uri);
		else app.play(toSource(item));
	}
</script>

{#snippet grid(id: string, title: string, items: SearchItem[], f: Filter)}
	{#if items.length}
		<section class="flex flex-col gap-2" aria-labelledby={id}>
			<div class="flex items-end justify-between gap-2">
				<h2 {id} class="text-2xl font-bold tracking-tight">{title}</h2>
				{#if filter === 'all' && items.length > 6}
					<Button
						variant="link"
						class="h-auto p-0 font-bold text-muted-foreground hover:text-foreground"
						onclick={() => (filter = f)}
					>
						Show all
					</Button>
				{/if}
			</div>
			<ul class="-mx-3 grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 2xl:grid-cols-6">
				{#each filter === 'all' ? items.slice(0, 6) : items as item, i (item.uri + i)}
					<MediaCard {item} />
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

	{#if app.searchError && r}
		<div
			class="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-destructive/15 px-4 py-3 text-sm"
			role="alert"
		>
			<p class="text-foreground">Couldn't search Spotify. {app.searchError}</p>
			<Button variant="secondary" size="sm" class="rounded-full" onclick={() => app.setQuery(app.query)}>
				Try again
			</Button>
		</div>
	{/if}

	{#if app.searchError && !r}
		<div class="flex flex-col items-start gap-3">
			<p class="text-muted-foreground">Couldn't search Spotify. {app.searchError}</p>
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
						{@const kind = kindOf(top.uri)}
						<section class="flex flex-col gap-2" aria-labelledby="top-title">
							<h2 id="top-title" class="text-2xl font-bold tracking-tight">Top result</h2>
							<div
								class="group relative flex flex-1 flex-col gap-5 rounded-lg bg-white/7 p-5 transition-colors hover:bg-white/12 has-[button:focus-visible]:bg-white/12"
							>
								<button
									type="button"
									class="absolute inset-0 rounded-lg outline-none focus-visible:outline-2 focus-visible:outline-foreground"
									aria-label="Open {top.name}"
									onclick={() => openTop(top)}
								></button>
								<Cover
									src={top.image}
									name={top.name}
									round={kind === 'artist'}
									class="pointer-events-none size-24 shadow-lg shadow-black/50"
								/>
								<span class="flex min-w-0 flex-col gap-1">
									<span class="line-clamp-2 text-3xl font-bold tracking-tight">{top.name}</span>
									<span class="flex min-w-0 items-center gap-2 text-sm text-muted-foreground">
										<span class="font-bold text-foreground">{KIND_LABEL[kind]}</span>
										{#if top.detail !== KIND_LABEL[kind]}<span class="truncate">{top.detail}</span>{/if}
									</span>
								</span>
								<span class="absolute right-5 bottom-5 z-10 flex items-center gap-2">
									<button
										type="button"
										class="group/queue grid size-10 place-items-center rounded-full bg-black/60 hover:scale-105"
										aria-label={app.queued(top.uri)
											? `Remove ${top.name} from ${app.queueName}`
											: `Add ${top.name} to ${app.queueName}`}
										onclick={() => app.toggleQueued(toSource(top))}
									>
										<QueueIcon queued={app.queued(top.uri)} />
									</button>
									{#if kind !== 'track'}
										<button
											type="button"
											class="grid size-12 place-items-center rounded-full bg-primary text-primary-foreground shadow-lg shadow-black/40 hover:scale-105"
											aria-label="Play {top.name} with ghost"
											onclick={() => app.play(toSource(top))}
										>
											<PlayIcon class="size-5 translate-x-px" fill="currentColor" />
										</button>
									{/if}
								</span>
							</div>
						</section>
					{/if}
					{#if r.tracks.length}
						<section class="flex min-w-0 flex-col gap-2" aria-labelledby="songs-title">
							<div class="flex items-end justify-between gap-2">
								<h2 id="songs-title" class="text-2xl font-bold tracking-tight">Songs</h2>
								{#if r.tracks.length > 4}
									<Button
										variant="link"
										class="h-auto p-0 font-bold text-muted-foreground hover:text-foreground"
										onclick={() => (filter = 'tracks')}
									>
										Show all
									</Button>
								{/if}
							</div>
							<ul class="flex flex-col">
								{#each r.tracks.slice(0, 4) as t, i (t.uri + i)}<SongRow {t} />{/each}
							</ul>
							<p class="px-2 text-xs text-muted-foreground">
								Tap a song to play its album, or + to queue just the song.
							</p>
						</section>
					{/if}
				</div>
				{@render grid('artists-title', 'Artists', r.artists, 'artists')}
				{@render grid('albums-title', 'Albums', r.albums, 'albums')}
				{@render grid('playlists-title', 'Playlists', r.playlists, 'playlists')}
			{:else if filter === 'tracks'}
				<section class="flex flex-col gap-2" aria-labelledby="songs-title">
					<h2 id="songs-title" class="sr-only">Songs</h2>
					<p class="px-2 text-sm text-muted-foreground">Tap a song to play its album, or + to queue just the song.</p>
					{#if r.tracks.length}
						<ul class="flex flex-col">
							{#each r.tracks as t, i (t.uri + i)}<SongRow {t} album />{/each}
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
