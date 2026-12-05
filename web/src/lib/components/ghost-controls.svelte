<script lang="ts">
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import QueueList from './queue-list.svelte';
	import RotateCwIcon from '@lucide/svelte/icons/rotate-cw';
	import CirclePlayIcon from '@lucide/svelte/icons/circle-play';
	import TriangleAlertIcon from '@lucide/svelte/icons/triangle-alert';
	import { app } from '#lib/app.svelte.js';
	import { countdown } from '#lib/format.js';

	const uid = $props.id();
	const WAITS = [1, 5, 15, 30];

	// The countdown ticks with app.now; nothing here is announced every second.
	const now = $derived(app.now);

	const status = $derived(app.status);
	const settings = $derived(app.settings);
	const left = $derived(
		status
			? Math.max(0, (status.starts_in_seconds ?? 0) - Math.max(0, now - app.statusReceivedAt) / 1000)
			: 0
	);
	const waits = $derived(
		settings && !WAITS.includes(settings.grace_minutes)
			? [...WAITS, settings.grace_minutes].sort((a, b) => a - b)
			: WAITS
	);

	// Headline and one line of explanation for each state of the controller.
	const copy = $derived.by(() => {
		if (!status) return null;
		const ours = status.soloist;
		switch (status.mode) {
			case 'afk':
				return { title: 'Ghost is listening', line: "Playing while you're away." };
			case 'user':
				return {
					title: "You're listening",
					line: `On ${status.remote_device ?? 'another device'}. Ghost waits until you stop.`
				};
			case 'idle':
				return {
					title: left > 0 ? `Taking over in ${countdown(left)}` : 'Taking over now',
					line: 'Nothing is playing on your devices.'
				};
			case 'off':
				return {
					title: 'Ghost is off',
					line: 'Turn it on and ghost plays when your devices go quiet.'
				};
			case 'player_down':
				return ours.connected
					? { title: 'Pair the player', line: 'One time only. It remembers your account after this.' }
					: {
							title: "Can't reach the player",
							line: "Soloist isn't answering right now. Ghost reconnects on its own once the player is back."
						};
			case 'not_linked':
				return { title: 'Link your Spotify account', line: 'Sign in so ghost can see what you play.' };
			default:
				return {
					title: "Can't reach Spotify",
					line: "Spotify didn't respond. Ghost won't change playback until it can check again."
				};
		}
	});
</script>

<section class="flex flex-col gap-5" aria-labelledby="{uid}-ghost-title">
	{#if !status || !copy}
		{#if app.statusError}
			<div class="flex flex-col items-start gap-3">
				<h2 id="{uid}-ghost-title" class="text-2xl font-bold">Can't reach ghostlistener</h2>
				<p class="text-sm text-muted-foreground">{app.statusError}</p>
				<Button variant="secondary" size="pill" onclick={() => app.refreshStatus()}>
					<RotateCwIcon data-icon="inline-start" /> Try again
				</Button>
			</div>
		{:else}
			<Skeleton class="h-8 w-2/3" />
			<Skeleton class="h-4 w-full" />
			<Skeleton class="size-12 rounded-full" />
		{/if}
	{:else}
		<div class="flex flex-col gap-1">
			{#if status.mode === 'player_down'}
				<p class="flex items-center gap-1.5 text-sm font-bold {status.soloist.connected ? 'text-primary-text' : 'text-destructive'}">
					{#if status.soloist.connected}
						<CirclePlayIcon class="size-4" /> One step left before ghost can play
					{:else}
						<TriangleAlertIcon class="size-4" /> Ghost can't play until the player is back
					{/if}
				</p>
			{/if}
			<h2 id="{uid}-ghost-title" class="text-2xl font-bold tracking-tight">
				{#if status.mode === 'idle' && left > 0}
					Taking over in <time class="tabular-nums">{countdown(left)}</time>
				{:else}
					{copy.title}
				{/if}
			</h2>
			<p class="text-sm text-muted-foreground">{copy.line}</p>
		</div>

		{#if status.mode === 'player_down' && status.soloist.connected}
			<div class="flex flex-col gap-4 rounded-lg bg-elevated p-4 text-sm">
				<ol class="flex flex-col gap-3">
					{#each ['Open Spotify on a phone or computer on the same Wi-Fi as the server.', 'Start any song, then tap the devices icon at the bottom of Now Playing.'] as step, i (i)}
						<li class="flex gap-3">
							<span class="grid size-6 shrink-0 place-items-center rounded-full bg-highlight font-bold">{i + 1}</span>
							{step}
						</li>
					{/each}
					<li class="flex gap-3">
						<span class="grid size-6 shrink-0 place-items-center rounded-full bg-highlight font-bold">3</span>
						<span>Pick <strong>{status.device_name}</strong>. This page moves on by itself once it's paired.</span>
					</li>
				</ol>
				<div class="flex flex-col gap-2 border-t border-white/10 pt-3">
					<h3 class="font-bold">{status.device_name} isn't in the list?</h3>
					<ul class="flex list-disc flex-col gap-1.5 pl-5 text-muted-foreground">
						<li>Use the same Wi-Fi as the server. Guest networks usually hide other devices.</li>
						<li>The soloist container needs host networking (<code>network_mode: host</code>).</li>
						<li>Docker Desktop on Windows or macOS keeps the player off your network, so phones never see it. Run it on Linux.</li>
						<li>A firewall on the server can block discovery. Allow mDNS (UDP port 5353).</li>
					</ul>
				</div>
			</div>
		{:else if status.mode === 'player_down'}
			<div class="flex flex-col gap-2.5 rounded-lg bg-elevated p-4 text-sm">
				<h3 class="font-bold">If it stays offline, check your setup</h3>
				<ol class="flex flex-col gap-2.5 text-muted-foreground">
					{#each [
						'Check that the soloist container is running. Its log says what went wrong: docker compose logs soloist',
						'SOLOIST_API_KEY must be set on the soloist service.',
						'Run both containers with host networking, or set SOLOIST_WS to the address of the Soloist WebSocket.',
						'The host must be Linux x86_64, since Spotify only publishes Soloist for x86_64.'
					] as step, i (i)}
						<li class="flex gap-3">
							<span class="grid size-6 shrink-0 place-items-center rounded-full bg-highlight text-foreground font-bold">{i + 1}</span>
							<span>{step}</span>
						</li>
					{/each}
				</ol>
			</div>
		{:else if status.mode === 'not_linked'}
			<Button size="pill" class="self-start" href="/login" data-sveltekit-reload>
				Continue with Spotify
			</Button>
		{:else if settings}
			<div class="flex items-center justify-between gap-4 rounded-lg bg-black/30 p-4" data-tour="switch">
				<div class="flex min-w-0 flex-col">
					<label for="{uid}-ghost-enabled" class="target flex items-center font-bold">Ghost {settings.enabled ? 'on' : 'off'}</label>
					<span class="text-sm text-muted-foreground">
						Plays after {settings.grace_minutes} min of quiet
					</span>
				</div>
				<Switch
					id="{uid}-ghost-enabled"
					class="scale-125"
					checked={settings.enabled}
					onCheckedChange={(on) => app.setEnabled(on)}
				/>
			</div>

			<QueueList {settings} />

			<div class="flex flex-col gap-2" data-tour="wait">
				<h3 id="{uid}-wait-label" class="text-sm font-bold">Wait before taking over</h3>
				<ToggleGroup.Root
					type="single"
					variant="chip"
					size="chip"
					spacing={2}
					class="flex-wrap"
					aria-labelledby="{uid}-wait-label"
					bind:value={
						() => String(settings.grace_minutes),
						(v) => v && v !== String(settings.grace_minutes) && app.save({ grace_minutes: Number(v) })
					}
				>
					{#each waits as m (m)}
						<ToggleGroup.Item value={String(m)}>{m} min</ToggleGroup.Item>
					{/each}
				</ToggleGroup.Root>
				<p class="text-sm text-muted-foreground">
					How long your devices stay quiet before ghost starts.
				</p>
			</div>
		{:else if app.settingsError}
			<div class="flex flex-col items-start gap-2">
				<p class="text-sm text-muted-foreground">Couldn't load your settings. {app.settingsError}</p>
				<Button variant="secondary" size="sm" onclick={() => app.loadSettings()}>Try again</Button>
			</div>
		{/if}

		{#if status.last_error && status.mode !== 'player_down'}
			<p class="rounded-lg bg-destructive/15 px-3.5 py-2.5 text-sm text-foreground" role="alert">
				{status.last_error}
			</p>
		{/if}
	{/if}
</section>
