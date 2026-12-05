<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import PageHeader from './page-header.svelte';
	import SongRow from './song-row.svelte';
	import { app } from '#lib/app.svelte.js';
	import { pluralize } from '#lib/format.js';
	import { api, SignedOut, type SearchItem } from '#lib/api.js';

	// An album or a playlist page: a header and its songs.
	let { id, kind = 'album' }: { id: string; kind?: 'album' | 'playlist' } = $props();

	let data = $state<{ head: SearchItem; tracks: SearchItem[] } | null>(null);
	let error = $state('');
	let controller: AbortController | undefined;
	const label = $derived(kind === 'playlist' ? 'Playlist' : 'Album');

	async function load(targetId: string, targetKind: 'album' | 'playlist') {
		controller?.abort();
		const ac = new AbortController();
		controller = ac;
		data = null;
		error = '';
		try {
			const d =
				targetKind === 'playlist'
					? await api.playlist(targetId, ac.signal).then((p) => ({ head: p.playlist, tracks: p.tracks }))
					: await api.album(targetId, ac.signal).then((a) => ({ head: a.album, tracks: a.tracks }));
			if (ac.signal.aborted || targetId !== app.page?.id || targetKind !== app.page?.kind) return;
			data = d;
		} catch (e) {
			if (ac.signal.aborted || targetId !== app.page?.id || targetKind !== app.page?.kind) return;
			if (e instanceof SignedOut) app.signOut();
			else error = e instanceof Error ? e.message : String(e);
		}
	}
	$effect(() => {
		load(id, kind);
		return () => controller?.abort();
	});
</script>

<div class="flex flex-col gap-8 px-4 pt-4 pb-8 sm:px-6">
	{#if error}
		<div class="flex flex-col items-start gap-3">
			<Button variant="secondary" size="pill" onclick={() => (app.page = null)}>Back</Button>
			<p class="text-muted-foreground">Couldn't open this {label.toLowerCase()}. {error}</p>
			<Button variant="secondary" size="pill" onclick={() => load(id, kind)}>Try again</Button>
		</div>
	{:else if !data}
		<Skeleton class="size-48 rounded-[4px]" />
		<Skeleton class="h-12 w-1/2" />
		<Skeleton class="h-64 w-full rounded-lg" />
	{:else}
		<PageHeader
			item={{
				...data.head,
				detail: [data.head.detail, data.head.tracks ? pluralize(data.head.tracks, 'song') : '']
					.filter(Boolean)
					.join(' · ')
			}}
			{label}
		/>
		<section aria-label="Songs">
			<ul class="flex flex-col">
				{#each data.tracks as t, i (t.uri + i)}<SongRow
						{t}
						index={i + 1}
						album={kind === 'playlist'}
						cover={kind === 'playlist'}
					/>{/each}
			</ul>
		</section>
	{/if}
</div>
