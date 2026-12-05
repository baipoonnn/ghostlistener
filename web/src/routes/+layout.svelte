<script lang="ts">
	import './layout.css';
	import favicon from '#lib/assets/favicon.svg';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import { app } from '#lib/app.svelte.js';
	import { nowPlaying } from '#lib/track.js';
	import { tabTitle } from '#lib/tab-title.js';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const title = $derived(
		app.auth === 'in'
			? tabTitle(
					app.status,
					nowPlaying(app.status, app.now, app.statusReceivedAt),
					app.takeoverIn,
					!!app.statusError
				)
			: 'ghostlistener'
	);
</script>

<svelte:head>
	<link rel="icon" href={favicon} />
	<title>{title}</title>
</svelte:head>

<Toaster theme="dark" position="bottom-center" />
{@render children()}
