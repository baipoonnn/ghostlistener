<script lang="ts">
	import HeartIcon from '@lucide/svelte/icons/heart';
	import MusicIcon from '@lucide/svelte/icons/music';
	import { cn } from '#lib/utils.js';
	import { LIKED_SONGS } from '#lib/app.svelte.js';

	// Square artwork with Spotify's fallbacks: the Liked Songs gradient, or a
	// dark tile with a note when there is no image.
	let {
		src,
		name,
		round = false,
		class: className
	}: { src?: string; name: string; round?: boolean; class?: string } = $props();

	let failedSrc = $state<string | undefined>();
	const liked = $derived(name === LIKED_SONGS && !src);
</script>

<span
	class={cn(
		'relative grid aspect-square shrink-0 place-items-center overflow-hidden bg-highlight text-subdued',
		round ? 'rounded-full' : 'rounded-[4px]',
		liked && 'bg-linear-135 from-[#2e1a52] via-primary to-primary-text text-white',
		className
	)}
>
	{#if src && failedSrc !== src}
		<img {src} alt="" loading="lazy" class="size-full object-cover" onerror={() => (failedSrc = src)} />
	{:else if liked}
		<HeartIcon class="size-[40%]" fill="currentColor" />
	{:else}
		<MusicIcon class="size-[40%]" />
	{/if}
</span>
