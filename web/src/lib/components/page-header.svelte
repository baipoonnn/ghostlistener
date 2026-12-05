<script lang="ts">
	import Cover from './cover.svelte';
	import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left';
	import PlayIcon from '@lucide/svelte/icons/play';
	import QueueIcon from './queue-icon.svelte';
	import Volume2Icon from '@lucide/svelte/icons/volume-2';
	import { app, toSource } from '#lib/app.svelte.js';
	import type { SearchItem } from '#lib/api.js';

	// Spotify-style header for artist and album pages: back, big art and name,
	// then play-with-ghost and add-to-queue.
	let { item, label, round = false }: { item: SearchItem; label: string; round?: boolean } = $props();

	const queued = $derived(app.queued(item.uri));
	const playing = $derived(app.playingUri === item.uri);
</script>

<div class="flex flex-col gap-6">
	<button
		type="button"
		class="target grid size-8 place-items-center rounded-full bg-black/60 hover:bg-black/80"
		aria-label="Back"
		onclick={() => (app.page = null)}
	>
		<ChevronLeftIcon class="size-5" />
	</button>
	<div class="flex flex-col items-start gap-5 sm:flex-row sm:items-end">
		<Cover src={item.image} name={item.name} {round} class="size-40 shadow-2xl shadow-black/60 sm:size-48" />
		<div class="flex min-w-0 flex-col gap-2">
			<span class="text-sm font-medium">{label}</span>
			<h1 class="line-clamp-2 text-4xl font-extrabold tracking-tight sm:text-6xl">{item.name}</h1>
			{#if item.detail && item.detail !== label}
				<p class="text-sm text-muted-foreground">{item.detail}</p>
			{/if}
		</div>
	</div>
	<div class="flex items-center gap-4">
		{#if playing}
			<span class="grid size-14 place-items-center rounded-full bg-primary text-primary-foreground">
				<Volume2Icon class="size-6" aria-label="Ghost is playing this" />
			</span>
		{:else}
			<button
				type="button"
				class="grid size-14 place-items-center rounded-full bg-primary text-primary-foreground shadow-lg shadow-black/40 hover:scale-105"
				aria-label="Play {item.name} with ghost"
				onclick={() => app.play(toSource(item))}
			>
				<PlayIcon class="size-6 translate-x-px" fill="currentColor" />
			</button>
		{/if}
		<button
			type="button"
			class="group/queue flex h-9 items-center gap-2 rounded-full border border-[#7c7c7c] px-4 text-sm font-bold hover:scale-[1.04] hover:border-foreground {queued
				? 'border-foreground text-foreground'
				: ''}"
			aria-label={queued ? `Remove ${item.name} from ${app.queueName}` : undefined}
			onclick={() => app.toggleQueued(toSource(item))}
		>
			<QueueIcon {queued} class="size-4" />
			{queued ? 'In queue' : 'Add to queue'}
		</button>
	</div>
</div>
