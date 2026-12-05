<script lang="ts">
	import Cover from './cover.svelte';
	import PlayIcon from '@lucide/svelte/icons/play';
	import QueueIcon from './queue-icon.svelte';
	import Volume2Icon from '@lucide/svelte/icons/volume-2';
	import { app, kindOf, toSource } from '#lib/app.svelte.js';
	import type { SearchItem } from '#lib/api.js';

	// A playlist, album or artist card. Tapping opens its page when it has one
	// (artists, albums) and plays it otherwise; the round buttons play it now or
	// add it to ghost's queue.
	let { item }: { item: SearchItem } = $props();

	const kind = $derived(kindOf(item.uri));
	const queued = $derived(app.queued(item.uri));
	const playing = $derived(app.playingUri === item.uri);
	const opens = $derived(kind === 'artist' || kind === 'album' || (kind === 'playlist' && app.opensPlaylists));
</script>

<li
	class="group relative flex flex-col gap-2 rounded-md p-3 transition-colors hover:bg-white/10 has-[button:focus-visible]:bg-white/10"
>
	<button
		type="button"
		class="absolute inset-0 rounded-md outline-none focus-visible:outline-2 focus-visible:outline-foreground"
		aria-label={opens ? `Open ${item.name}` : `Play ${item.name} with ghost`}
		onclick={() => (opens ? app.open(kind as 'artist' | 'album' | 'playlist', item.uri) : app.play(toSource(item)))}
	></button>
	<!-- The art sits above the card's button: let clicks through except on its own buttons. -->
	<span class="pointer-events-none relative">
		<Cover src={item.image} name={item.name} round={kind === 'artist'} class="w-full shadow-lg shadow-black/40" />
		<button
			type="button"
			class="group/queue pointer-events-auto absolute top-2 right-2 z-10 grid size-9 place-items-center rounded-full bg-black/70 text-foreground transition-opacity hover:scale-105 md:opacity-0 md:group-hover:opacity-100 md:focus-visible:opacity-100 {queued
				? 'text-foreground md:opacity-100'
				: ''}"
			aria-label={queued ? `Remove ${item.name} from ${app.queueName}` : `Add ${item.name} to ${app.queueName}`}
			onclick={() => app.toggleQueued(toSource(item))}
		>
			<QueueIcon {queued} />
		</button>
		{#if playing}
			<span
				class="absolute right-2 bottom-2 grid size-12 place-items-center rounded-full bg-primary text-primary-foreground shadow-lg shadow-black/40"
			>
				<Volume2Icon class="size-5" aria-label="Ghost is playing this" />
			</span>
		{:else}
			<button
				type="button"
				class="pointer-events-auto absolute right-2 bottom-2 z-10 grid size-12 translate-y-2 place-items-center rounded-full bg-primary text-primary-foreground opacity-0 shadow-lg shadow-black/40 transition-all group-hover:translate-y-0 group-hover:opacity-100 hover:scale-105 focus-visible:translate-y-0 focus-visible:opacity-100 max-md:hidden"
				aria-label="Play {item.name} with ghost"
				onclick={() => app.play(toSource(item))}
			>
				<PlayIcon class="size-5 translate-x-px" fill="currentColor" />
			</button>
		{/if}
	</span>
	<span class="flex min-w-0 flex-col">
		<span class="truncate {app.isContext(item.uri) || playing ? 'font-bold' : 'font-medium'}">{item.name}</span>
		<span class="line-clamp-2 text-sm text-muted-foreground">{item.detail}</span>
	</span>
</li>
