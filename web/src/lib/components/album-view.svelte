<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import PageHeader from './page-header.svelte';
	import SongRow from './song-row.svelte';
	import { app } from '#lib/app.svelte.js';
	import { pluralize } from '#lib/format.js';
	import { api, SignedOut, type AlbumPage } from '#lib/api.js';

	let { id }: { id: string } = $props();

	let data = $state<AlbumPage | null>(null);
	let error = $state('');

	async function load(id: string) {
		data = null;
		error = '';
		try {
			const d = await api.album(id);
			if (id === app.page?.id) data = d;
		} catch (e) {
			if (e instanceof SignedOut) app.signedOut = true;
			else error = e instanceof Error ? e.message : String(e);
		}
	}
	$effect(() => {
		load(id);
	});
</script>

<div class="flex flex-col gap-8 px-4 pt-4 pb-8 sm:px-6">
	{#if error}
		<div class="flex flex-col items-start gap-3">
			<Button variant="secondary" size="pill" onclick={() => (app.page = null)}>Back</Button>
			<p class="text-muted-foreground">Couldn't open this album: {error}</p>
			<Button variant="secondary" size="pill" onclick={() => load(id)}>Try again</Button>
		</div>
	{:else if !data}
		<Skeleton class="size-48 rounded-[4px]" />
		<Skeleton class="h-12 w-1/2" />
		<Skeleton class="h-64 w-full rounded-lg" />
	{:else}
		<PageHeader
			item={{ ...data.album, detail: [data.album.detail, data.album.tracks ? pluralize(data.album.tracks, 'song') : ''].filter(Boolean).join(' · ') }}
			label="Album"
		/>
		<section aria-label="Songs">
			<ul class="flex flex-col">
				{#each data.tracks as t, i (t.uri + i)}<SongRow {t} index={i + 1} />{/each}
			</ul>
		</section>
	{/if}
</div>
