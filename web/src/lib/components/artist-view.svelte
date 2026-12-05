<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import PageHeader from './page-header.svelte';
	import SongRow from './song-row.svelte';
	import MediaCard from './media-card.svelte';
	import { app } from '#lib/app.svelte.js';
	import { api, SignedOut, type ArtistPage } from '#lib/api.js';

	let { id }: { id: string } = $props();

	let data = $state<ArtistPage | null>(null);
	let error = $state('');
	let more = $state(false);
	let controller: AbortController | undefined;

	async function load(targetId: string) {
		controller?.abort();
		const ac = new AbortController();
		controller = ac;
		data = null;
		error = '';
		more = false;
		try {
			const d = await api.artist(targetId, ac.signal);
			if (ac.signal.aborted || targetId !== app.page?.id) return;
			data = d;
		} catch (e) {
			if (ac.signal.aborted || targetId !== app.page?.id) return;
			if (e instanceof SignedOut) app.signOut();
			else error = e instanceof Error ? e.message : String(e);
		}
	}
	$effect(() => {
		load(id);
		return () => controller?.abort();
	});
</script>

{#snippet shelf(id: string, title: string, items: ArtistPage['albums'])}
	{#if items.length}
		<section class="flex flex-col gap-2" aria-labelledby={id}>
			<h2 {id} class="text-2xl font-bold tracking-tight">{title}</h2>
			<ul class="-mx-3 grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 2xl:grid-cols-6">
				{#each items as item, i (item.uri + i)}<MediaCard {item} />{/each}
			</ul>
		</section>
	{/if}
{/snippet}

<div class="flex flex-col gap-8 px-4 pt-4 pb-8 sm:px-6">
	{#if error}
		<div class="flex flex-col items-start gap-3">
			<Button variant="secondary" size="pill" onclick={() => (app.page = null)}>Back</Button>
			<p class="text-muted-foreground">Couldn't open this artist. {error}</p>
			<Button variant="secondary" size="pill" onclick={() => load(id)}>Try again</Button>
		</div>
	{:else if !data}
		<Skeleton class="size-48 rounded-full" />
		<Skeleton class="h-12 w-1/2" />
		<Skeleton class="h-64 w-full rounded-lg" />
	{:else}
		<PageHeader item={data.artist} label="Artist" round />
		{#if data.popular.length}
			<section class="flex flex-col gap-2" aria-labelledby="popular-title">
				<h2 id="popular-title" class="text-2xl font-bold tracking-tight">Popular</h2>
				<ul class="flex flex-col">
					{#each more ? data.popular : data.popular.slice(0, 5) as t, i (t.uri + i)}
						<SongRow {t} index={i + 1} album />
					{/each}
				</ul>
				{#if data.popular.length > 5}
					<Button
						variant="link"
						class="h-auto self-start p-0 px-2 font-bold text-muted-foreground hover:text-foreground"
						onclick={() => (more = !more)}
					>
						{more ? 'Show less' : 'See more'}
					</Button>
				{/if}
				<p class="px-2 text-xs text-muted-foreground">
					Ranked by Spotify search, since apps no longer get an artist's top tracks.
				</p>
			</section>
		{/if}
		{@render shelf('albums-title', 'Albums', data.albums)}
		{@render shelf('singles-title', 'Singles and EPs', data.singles)}
	{/if}
</div>
