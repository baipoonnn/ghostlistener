<script lang="ts">
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import QueueList from './queue-list.svelte';
	import RotateCwIcon from '@lucide/svelte/icons/rotate-cw';
	import { app } from '#lib/app.svelte.js';
	import { countdown } from '#lib/format.js';

	const WAITS = [1, 5, 15, 30];

	// The countdown ticks with app.now; nothing here is announced every second.
	const now = $derived(app.now);

	const status = $derived(app.status);
	const settings = $derived(app.settings);
	const left = $derived(
		status
			? Math.max(0, (Date.parse(status.updated_at) + (status.starts_in_seconds ?? 0) * 1000 - now) / 1000)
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
				return { title: 'Ghost is listening', line: `Playing ${app.chosen.name} while you're away.` };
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
					line: `Turn it on to play ${app.chosen.name} when your devices go quiet.`
				};
			case 'player_down':
				return ours.connected
					? { title: 'Pair the player', line: 'One time only. It remembers your account after this.' }
					: { title: 'Player offline', line: "The headless player isn't reachable. It reconnects by itself." };
			case 'not_linked':
				return { title: 'Link your Spotify account', line: 'Sign in so ghost can see what you play.' };
			default:
				return {
					title: "Can't see Spotify",
					line: "Spotify didn't answer. Ghost changes nothing until it can see again."
				};
		}
	});
</script>

<section class="flex flex-col gap-5" aria-labelledby="ghost-title">
	{#if !status || !copy}
		{#if app.statusError}
			<div class="flex flex-col items-start gap-3">
				<h2 id="ghost-title" class="text-2xl font-bold">Can't reach ghostlistener</h2>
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
			<h2 id="ghost-title" class="text-2xl font-bold tracking-tight">
				{#if status.mode === 'idle' && left > 0}
					Taking over in <time class="tabular-nums">{countdown(left)}</time>
				{:else}
					{copy.title}
				{/if}
			</h2>
			<p class="text-sm text-muted-foreground">{copy.line}</p>
		</div>

		{#if status.mode === 'not_linked'}
			<Button size="pill" class="self-start" href="/login" data-sveltekit-reload>
				Continue with Spotify
			</Button>
		{:else if settings}
			<div class="flex items-center justify-between gap-4 rounded-lg bg-black/30 p-4">
				<div class="flex min-w-0 flex-col">
					<label for="ghost-enabled" class="font-bold">Ghost {settings.enabled ? 'on' : 'off'}</label>
					<span class="truncate text-sm text-muted-foreground">
						{settings.enabled ? 'Plays' : 'Would play'}
						{#if app.queue.length > 1}
							<span class="font-medium text-foreground">{app.queue.length} things in turns</span>
						{:else}
							<button
								type="button"
								class="font-medium text-foreground underline-offset-4 hover:underline"
								onclick={() => (app.pickerOpen = true)}>{app.chosen.name}</button
							>
						{/if}
					</span>
				</div>
				<Switch
					id="ghost-enabled"
					class="scale-125"
					checked={settings.enabled}
					onCheckedChange={(on) => app.setEnabled(on)}
				/>
			</div>

			<QueueList {settings} />

			<div class="flex flex-col gap-2">
				<h3 id="wait-label" class="text-sm font-bold">Wait before taking over</h3>
				<ToggleGroup.Root
					type="single"
					variant="chip"
					size="chip"
					spacing={2}
					class="flex-wrap"
					aria-labelledby="wait-label"
					bind:value={
						() => String(settings.grace_minutes),
						(v) => v && v !== String(settings.grace_minutes) && app.save({ grace_minutes: Number(v) })
					}
				>
					{#each waits as m (m)}
						<ToggleGroup.Item value={String(m)}>{m} min</ToggleGroup.Item>
					{/each}
				</ToggleGroup.Root>
				<p class="text-xs text-muted-foreground">
					How long your devices stay quiet before ghost starts.
				</p>
			</div>
		{:else if app.settingsError}
			<div class="flex flex-col items-start gap-2">
				<p class="text-sm text-muted-foreground">Couldn't load your settings: {app.settingsError}</p>
				<Button variant="secondary" size="sm" onclick={() => app.loadSettings()}>Try again</Button>
			</div>
		{/if}

		{#if status.mode === 'player_down' && status.soloist.connected}
			<ol class="flex flex-col gap-3 rounded-lg bg-elevated p-4 text-sm">
				{#each ['Open Spotify on a phone or computer on the same network.', 'Tap the devices icon at the bottom of Now Playing.'] as step, i (i)}
					<li class="flex gap-3">
						<span class="grid size-6 shrink-0 place-items-center rounded-full bg-highlight font-bold">{i + 1}</span>
						{step}
					</li>
				{/each}
				<li class="flex gap-3">
					<span class="grid size-6 shrink-0 place-items-center rounded-full bg-highlight font-bold">3</span>
					<span>Pick <strong class="text-primary">{status.device_name}</strong>.</span>
				</li>
			</ol>
		{/if}

		{#if status.last_error && status.mode !== 'player_down'}
			<p class="text-xs text-destructive">Last attempt failed: {status.last_error}</p>
		{/if}
	{/if}
</section>
