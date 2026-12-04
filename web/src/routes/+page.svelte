<script lang="ts">
	import * as Empty from '#lib/components/ui/empty/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import GhostIcon from '@lucide/svelte/icons/ghost';
	import LogOutIcon from '@lucide/svelte/icons/log-out';
	import StatusCard from '#lib/components/status-card.svelte';
	import SettingsCard from '#lib/components/settings-card.svelte';
	import StatsCard from '#lib/components/stats-card.svelte';
	import { api, SignedOut, type Settings, type Status } from '#lib/api.js';

	const POLL_MS = 5000;

	let signedOut = $state(false);
	let status = $state<Status | null>(null);
	let settings = $state<Settings | null>(null);

	async function refresh() {
		try {
			status = await api.status();
		} catch (e) {
			if (e instanceof SignedOut) signedOut = true;
			// Other failures keep the last status; the next poll retries.
		}
	}

	// Polls while the tab is visible, and refreshes right away when it comes back.
	$effect(() => {
		let timer: ReturnType<typeof setInterval> | undefined;
		const sync = () => {
			clearInterval(timer);
			if (document.visibilityState === 'visible') {
				refresh();
				timer = setInterval(refresh, POLL_MS);
			}
		};
		sync();
		document.addEventListener('visibilitychange', sync);
		return () => {
			clearInterval(timer);
			document.removeEventListener('visibilitychange', sync);
		};
	});

	$effect(() => {
		api.settings().then(
			(s) => (settings = s),
			(e) => e instanceof SignedOut && (signedOut = true)
		);
	});
</script>

<main class="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4 sm:py-8">
	<header class="flex items-center justify-between">
		<h1 class="flex items-center gap-2 text-lg font-semibold">
			<GhostIcon class="text-primary" /> ghostlistener
		</h1>
		{#if !signedOut}
			<Button variant="ghost" size="sm" href="/logout" data-sveltekit-reload>
				<LogOutIcon data-icon="inline-start" /> Sign out
			</Button>
		{/if}
	</header>

	{#if signedOut}
		<Empty.Root class="border">
			<Empty.Header>
				<Empty.Media variant="icon"><GhostIcon /></Empty.Media>
				<Empty.Title>Sign in to ghostlistener</Empty.Title>
				<Empty.Description>
					Use the Spotify account this server is set up for. Other accounts are turned away.
				</Empty.Description>
			</Empty.Header>
			<Empty.Content>
				<Button href="/login" data-sveltekit-reload>Sign in with Spotify</Button>
			</Empty.Content>
		</Empty.Root>
	{:else}
		{#if status}
			<StatusCard {status} />
		{:else}
			<Skeleton class="h-36 w-full rounded-xl" />
		{/if}
		{#if settings}
			<SettingsCard bind:settings />
		{:else}
			<Skeleton class="h-80 w-full rounded-xl" />
		{/if}
		<StatsCard />
	{/if}
</main>
