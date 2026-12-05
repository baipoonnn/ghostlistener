<script lang="ts">
	import Cover from './cover.svelte';
	import PlayIcon from '@lucide/svelte/icons/play';
	import QueueIcon from './queue-icon.svelte';
	import Volume2Icon from '@lucide/svelte/icons/volume-2';
	import { app, toSource } from '#lib/app.svelte.js';
	import { trackTime } from '#lib/format.js';
	import type { SearchItem } from '#lib/api.js';

	// One song: tapping plays its album (ghost plays whole sources); the + button
	// adds just this song to ghost's queue.
	let {
		t,
		index,
		album = false,
		cover = false
	}: { t: SearchItem; index?: number; album?: boolean; cover?: boolean } = $props();

	const queued = $derived(app.queued(t.uri));
	const playing = $derived(app.playingUri === t.uri);

	const albumName = $derived(t.album_name ?? t.name);

	function playAlbum() {
		if (!t.album_uri) return;
		app.play(
			{ uri: t.album_uri, name: albumName, image: t.album_image },
			`Ghost will play ${albumName}, the album with ${t.name}`
		);
	}
</script>

<li
	class="group relative grid items-center gap-3 rounded-md px-2 py-1.5 hover:bg-white/10 has-[button:focus-visible]:bg-white/10 {index !==
	undefined
		? 'grid-cols-[1.5rem_minmax(0,1fr)_auto_auto]'
		: 'grid-cols-[2.5rem_minmax(0,1fr)_auto_auto]'} {album
		? 'sm:grid-cols-[2.5rem_minmax(0,1fr)_minmax(0,14rem)_auto_3rem]'
		: ''}"
>
	<button
		type="button"
		class="absolute inset-0 rounded-md outline-none focus-visible:outline-2 focus-visible:outline-foreground"
		aria-label="Play {albumName}, the album with {t.name}, with ghost"
		onclick={playAlbum}
	></button>
	{#if index !== undefined}
		<span class="text-right text-muted-foreground tabular-nums group-hover:hidden">{index}</span>
		<PlayIcon class="hidden size-4 justify-self-end group-hover:block" fill="currentColor" aria-hidden="true" />
	{:else}
		<span class="pointer-events-none relative">
			<Cover src={t.image} name={t.name} class="size-10" />
			<span
				class="absolute inset-0 hidden place-items-center rounded-[4px] bg-black/60 group-hover:grid"
				aria-hidden="true"
			>
				<PlayIcon class="size-4" fill="currentColor" />
			</span>
		</span>
	{/if}
	<span class="flex min-w-0 items-center gap-3">
		{#if cover && index !== undefined}<Cover src={t.image} name={t.name} class="size-10" />{/if}
		<span class="flex min-w-0 flex-col">
			<span class="truncate {playing ? 'font-bold' : ''}">{t.name}</span>
			<span class="truncate text-sm text-muted-foreground">{t.detail}</span>
		</span>
	</span>
	{#if album}
		<span class="hidden truncate text-sm text-muted-foreground sm:block">{t.album_name}</span>
	{/if}
	<span class="relative z-10 flex items-center">
		{#if playing}
			<Volume2Icon class="size-4 text-primary-text" aria-label="Ghost is playing this" />
		{:else}
			<button
				type="button"
				class="group/queue target grid size-8 place-items-center rounded-full text-muted-foreground hover:text-foreground md:opacity-0 md:group-hover:opacity-100 md:focus-visible:opacity-100 {queued
					? 'text-foreground md:opacity-100'
					: ''}"
				aria-label={queued ? `Remove ${t.name} from ${app.queueName}` : `Add ${t.name} to ${app.queueName}`}
				onclick={() => app.toggleQueued(toSource(t))}
			>
				<QueueIcon {queued} />
			</button>
		{/if}
	</span>
	<span class="text-right text-sm text-muted-foreground tabular-nums">{trackTime(t.duration_ms ?? 0)}</span>
</li>
