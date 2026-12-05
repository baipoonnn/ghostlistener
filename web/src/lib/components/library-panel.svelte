<script lang="ts">
	import MusicLink from './music-link.svelte';
	import Cover from './cover.svelte';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import SearchIcon from '@lucide/svelte/icons/search';
	import XIcon from '@lucide/svelte/icons/x';
	import Volume2Icon from '@lucide/svelte/icons/volume-2';
	import PinIcon from '@lucide/svelte/icons/pin';
	import QueueIcon from './queue-icon.svelte';
	import { app, LIKED_SONGS, toSource } from '#lib/app.svelte.js';
	import { pluralize } from '#lib/format.js';
	import type { Playlist } from '#lib/api.js';

	let searching = $state(false);
	let query = $state('');
	let input = $state<HTMLInputElement | null>(null);

	const shown = $derived(
		(app.playlists ?? []).filter((p) => p.name.toLowerCase().includes(query.trim().toLowerCase()))
	);

	function subtitle(p: Playlist) {
		if (p.name === LIKED_SONGS && !p.uri) return 'Playlist · your saved songs';
		const parts = ['Playlist', p.owner, p.track_count ? pluralize(p.track_count, 'song') : ''];
		return parts.filter(Boolean).join(' · ');
	}
</script>

<div class="flex min-h-0 flex-1 flex-col">
	<header class="flex flex-col gap-3 px-4 pt-4 pb-2">
		<div class="flex items-center justify-between gap-2">
			<h2 class="font-bold">Your Library</h2>
			<span class="text-sm text-muted-foreground">
				{app.playlists ? pluralize(app.playlists.length, 'playlist') : ''}
			</span>
		</div>
		<p class="text-sm text-muted-foreground">Pick what ghost plays while you're away.</p>
		<div class="flex items-center gap-1">
			{#if searching}
				<label class="flex h-9 flex-1 items-center gap-2 rounded-[4px] bg-highlight px-2">
					<SearchIcon class="size-4 shrink-0 text-muted-foreground" />
					<span class="sr-only">Search in Your Library</span>
					<input
						bind:this={input}
						bind:value={query}
						placeholder="Search in Your Library"
						class="min-w-0 flex-1 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
						onkeydown={(e) => e.key === 'Escape' && ((query = ''), (searching = false))}
					/>
				</label>
				<Button
					variant="ghost"
					size="icon"
					class="target rounded-full"
					aria-label="Close search"
					onclick={() => ((query = ''), (searching = false))}
				>
					<XIcon />
				</Button>
			{:else}
				<Button
					variant="ghost"
					size="icon"
					class="target rounded-full text-muted-foreground"
					aria-label="Search in Your Library"
					onclick={async () => {
						searching = true;
						await Promise.resolve();
						input?.focus();
					}}
				>
					<SearchIcon />
				</Button>
			{/if}
		</div>
	</header>

	<div class="px-2 pb-2 empty:hidden"><MusicLink /></div>
	<ul class="panel-scroll flex min-h-0 flex-1 flex-col px-2 pb-2">
		{#if app.playlists === null}
			{#if app.playlistsError}
				<li class="flex flex-col items-start gap-2 p-2 text-sm text-muted-foreground">
					Couldn't load your playlists. {app.playlistsError}
					<Button variant="secondary" size="sm" class="rounded-full" onclick={() => app.loadPlaylists()}>
						Try again
					</Button>
				</li>
			{:else}
				{#each { length: 8 } as _, i (i)}
					<li class="flex items-center gap-3 p-2">
						<Skeleton class="size-12 rounded-[4px]" />
						<div class="flex flex-1 flex-col gap-2"><Skeleton class="h-4 w-2/3" /><Skeleton class="h-3 w-1/2" /></div>
					</li>
				{/each}
			{/if}
		{:else if shown.length === 0}
			<li class="p-2 text-sm text-muted-foreground">No playlist matches “{query}”.</li>
		{/if}
		{#each shown as p, i (`${p.uri}:${i}`)}
			{@const chosen = app.isContext(p.uri)}
			<!-- Chosen rows next to each other join into one band, so no corners notch between them. -->
			{@const joinUp = chosen && i > 0 && app.isContext(shown[i - 1].uri)}
			{@const joinDown = chosen && i < shown.length - 1 && app.isContext(shown[i + 1].uri)}
			{@const queued = app.queued(p.uri)}
			<li class="group relative flex items-center">
				<button
					type="button"
					class="flex w-full items-center gap-3 rounded-md p-2 pr-12 text-left focus-visible:outline-2 {chosen
						? 'bg-primary/16 hover:bg-primary/24 focus-visible:bg-primary/24'
						: 'hover:bg-highlight focus-visible:bg-highlight'} {joinUp ? 'rounded-t-none' : ''} {joinDown
						? 'rounded-b-none'
						: ''}"
					aria-current={chosen ? 'true' : undefined}
					aria-label={p.uri && app.opensPlaylists ? `Open ${p.name}` : `Play ${p.name} with ghost`}
					onclick={() => (p.uri && app.opensPlaylists ? app.open('playlist', p.uri) : app.play(toSource(p)))}
				>
					<Cover src={p.image} name={p.name} class="size-12" />
					<span class="flex min-w-0 flex-1 flex-col gap-0.5">
						<span class="truncate {chosen ? 'font-bold' : ''}">{p.name}</span>
						<span class="flex min-w-0 items-center gap-1 text-sm text-muted-foreground">
							{#if !p.uri}<PinIcon class="size-3.5 shrink-0 rotate-45 text-foreground" fill="currentColor" />{/if}
							<span class="truncate">{subtitle(p)}</span>
						</span>
					</span>
				</button>
				<span class="absolute right-3 flex items-center">
					{#if app.playingUri === p.uri}
						<Volume2Icon class="size-4 shrink-0 text-primary-text" aria-label="Ghost is playing this" />
					{:else}
						<button
							type="button"
							class="group/queue target grid size-8 place-items-center rounded-full text-muted-foreground hover:text-foreground md:opacity-0 md:group-hover:opacity-100 md:focus-visible:opacity-100 {queued
								? 'text-foreground md:opacity-100'
								: ''}"
							aria-label={queued ? `Remove ${p.name} from ${app.queueName}` : `Add ${p.name} to ${app.queueName}`}
							onclick={() => app.toggleQueued(toSource(p))}
						>
							<QueueIcon {queued} />
						</button>
					{/if}
				</span>
			</li>
		{/each}
	</ul>
</div>
