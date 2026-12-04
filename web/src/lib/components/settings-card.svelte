<script lang="ts">
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import * as Command from '#lib/components/ui/command/index.js';
	import * as Avatar from '#lib/components/ui/avatar/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { Slider } from '#lib/components/ui/slider/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import ChevronsUpDownIcon from '@lucide/svelte/icons/chevrons-up-down';
	import HeartIcon from '@lucide/svelte/icons/heart';
	import { toast } from 'svelte-sonner';
	import { api, type Playlist, type Settings } from '#lib/api.js';

	let { settings = $bindable() }: { settings: Settings } = $props();

	let playlists = $state<Playlist[] | null>(null);
	let pickerOpen = $state(false);
	let grace = $state(settings.grace_minutes);

	$effect(() => {
		api.playlists().then(
			(p) => (playlists = p),
			(e) => toast.error("Couldn't load your playlists", { description: e.message })
		);
	});

	const chosen = $derived(
		playlists?.find((p) => p.uri === settings.context_uri) ??
			(settings.context_uri ? { uri: settings.context_uri, name: 'Loading…' } : { uri: '', name: 'Liked Songs' })
	);

	// Saves a change, and puts the old settings back if the server refuses it.
	async function save(change: Partial<Settings>) {
		const before = settings;
		settings = { ...settings, ...change };
		try {
			settings = await api.saveSettings(settings);
		} catch (e) {
			settings = before;
			grace = before.grace_minutes;
			toast.error("Couldn't save", { description: (e as Error).message });
		}
	}
</script>

{#snippet cover(p: { name: string; image?: string })}
	<Avatar.Root class="rounded-md">
		{#if p.image}
			<Avatar.Image src={p.image} alt="" loading="lazy" />
		{/if}
		<Avatar.Fallback class="rounded-md">
			{#if p.name === 'Liked Songs'}<HeartIcon />{:else}{p.name.slice(0, 1)}{/if}
		</Avatar.Fallback>
	</Avatar.Root>
{/snippet}

<Card.Root>
	<Card.Header>
		<Card.Title>Settings</Card.Title>
		<Card.Description>Saved as soon as you change them.</Card.Description>
	</Card.Header>
	<Card.Content>
		<Field.FieldGroup>
			<Field.Field orientation="horizontal">
				<Field.Content>
					<Field.Label for="enabled">Play while I'm away</Field.Label>
					<Field.Description>
						Stops as soon as you play on another device, and comes back when you stop.
					</Field.Description>
				</Field.Content>
				<Switch id="enabled" checked={settings.enabled} onCheckedChange={(v) => save({ enabled: v })} />
			</Field.Field>

			<Field.Field>
				<Field.Label for="playlist">Playlist</Field.Label>
				<Button
					id="playlist"
					variant="outline"
					class="h-auto justify-between py-2"
					onclick={() => (pickerOpen = true)}
				>
					<span class="flex min-w-0 items-center gap-3">
						{@render cover(chosen)}
						<span class="truncate">{chosen.name}</span>
					</span>
					<ChevronsUpDownIcon data-icon="inline-end" />
				</Button>
				<Field.Description>Played on shuffle and repeat.</Field.Description>
			</Field.Field>

			<Field.Field>
				<Field.Label for="grace">
					Wait {grace} minute{grace === 1 ? '' : 's'} before taking over
				</Field.Label>
				<Slider
					id="grace"
					type="single"
					bind:value={grace}
					min={1}
					max={30}
					step={1}
					onValueCommit={(v) => save({ grace_minutes: v })}
				/>
				<Field.Description>
					How long nothing has to be playing on your devices first. Gives you time to pause and
					come back.
				</Field.Description>
			</Field.Field>
		</Field.FieldGroup>
	</Card.Content>
</Card.Root>

<Command.Dialog bind:open={pickerOpen} title="Choose a playlist" description="Search your playlists">
	<Command.Input placeholder="Search playlists…" />
	<Command.List>
		{#if playlists === null}
			<Command.Loading>Loading playlists…</Command.Loading>
		{:else}
			<Command.Empty>No playlist with that name.</Command.Empty>
			<Command.Group>
				{#each playlists as p (p.uri)}
					<Command.Item
						value={`${p.name} ${p.uri}`}
						onSelect={() => {
							pickerOpen = false;
							save({ context_uri: p.uri });
						}}
					>
						{@render cover(p)}
						<span class="truncate">{p.name}</span>
					</Command.Item>
				{/each}
			</Command.Group>
		{/if}
	</Command.List>
</Command.Dialog>
