<script lang="ts">
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import GhostIcon from '@lucide/svelte/icons/ghost';
	import HeadphonesIcon from '@lucide/svelte/icons/headphones';
	import HourglassIcon from '@lucide/svelte/icons/hourglass';
	import PowerOffIcon from '@lucide/svelte/icons/power-off';
	import UnplugIcon from '@lucide/svelte/icons/unplug';
	import CloudOffIcon from '@lucide/svelte/icons/cloud-off';
	import type { Status } from '#lib/api.js';
	import { countdown } from '#lib/format.js';

	let { status }: { status: Status } = $props();

	// Ticks once a second so the countdown moves between status polls.
	let now = $state(Date.now());
	$effect(() => {
		const t = setInterval(() => (now = Date.now()), 1000);
		return () => clearInterval(t);
	});

	const startsAt = $derived(
		Date.parse(status.updated_at) + (status.starts_in_seconds ?? 0) * 1000
	);
	const ours = $derived(status.soloist);
</script>

<Card.Root>
	<Card.Header>
		<Card.Description>Right now</Card.Description>
		{#if status.mode === 'afk'}
			<Card.Title class="flex items-center gap-2 text-xl">
				<GhostIcon class="text-primary" /> Ghost is playing
			</Card.Title>
		{:else if status.mode === 'user'}
			<Card.Title class="flex items-center gap-2 text-xl">
				<HeadphonesIcon /> You're listening on {status.remote_device}
			</Card.Title>
		{:else if status.mode === 'idle'}
			<Card.Title class="flex items-center gap-2 text-xl">
				<HourglassIcon />
				{#if startsAt > now}
					Taking over in <time class="tabular-nums">{countdown((startsAt - now) / 1000)}</time>
				{:else}
					Taking over now
				{/if}
			</Card.Title>
		{:else if status.mode === 'off'}
			<Card.Title class="flex items-center gap-2 text-xl"><PowerOffIcon /> Ghost is off</Card.Title>
		{:else if status.mode === 'player_down'}
			<Card.Title class="flex items-center gap-2 text-xl"><UnplugIcon /> Player not ready</Card.Title>
		{:else}
			<Card.Title class="flex items-center gap-2 text-xl">
				<CloudOffIcon /> Can't see Spotify right now
			</Card.Title>
		{/if}
		<Card.Action>
			<Badge variant={status.mode === 'afk' ? 'default' : 'secondary'}>
				{ours.connected ? (ours.logged_in ? 'Player paired' : 'Not paired') : 'Player offline'}
			</Badge>
		</Card.Action>
	</Card.Header>

	<Card.Content class="flex flex-col gap-3">
		{#if status.mode === 'afk' && ours.track_name}
			<p class="truncate text-muted-foreground">{ours.track_name} · {ours.artists}</p>
		{:else if status.mode === 'user' && status.remote_track}
			<p class="truncate text-muted-foreground">{status.remote_track}</p>
		{:else if status.mode === 'idle'}
			<p class="text-muted-foreground">Nothing is playing on your devices.</p>
		{:else if status.mode === 'off'}
			<p class="text-muted-foreground">Turn it on below to play while you're away.</p>
		{/if}

		{#if status.mode === 'player_down'}
			<Alert.Root>
				<UnplugIcon />
				{#if !ours.connected}
					<Alert.Title>Can't reach Soloist</Alert.Title>
					<Alert.Description>
						The player isn't running or its local connection is down. It reconnects by itself
						once it's back.
					</Alert.Description>
				{:else}
					<Alert.Title>Pair the player once</Alert.Title>
					<Alert.Description>
						On a phone or computer on the same network, open Spotify, tap the devices button and
						pick <strong>{status.device_name}</strong>.
					</Alert.Description>
				{/if}
			</Alert.Root>
		{:else if status.last_error}
			<Alert.Root variant="destructive">
				<CloudOffIcon />
				<Alert.Title>Last attempt failed</Alert.Title>
				<Alert.Description>{status.last_error}</Alert.Description>
			</Alert.Root>
		{/if}
	</Card.Content>
</Card.Root>
