<script lang="ts">
	import * as Command from '#lib/components/ui/command/index.js';
	import Cover from './cover.svelte';
	import Volume2Icon from '@lucide/svelte/icons/volume-2';
	import { app, toSource } from '#lib/app.svelte.js';
	import { pluralize } from '#lib/format.js';
</script>

<Command.Dialog
	bind:open={app.pickerOpen}
	title="What should ghost play?"
	description="Search your playlists and pick one for ghost to play while you're away."
	showCloseButton
	class="top-[8vh] bg-popover sm:max-w-lg"
>
	<Command.Input placeholder="What should ghost play?" />
	<Command.List class="max-h-[60vh]">
		{#if app.playlists === null}
			<Command.Loading>
				{app.playlistsError ? `Couldn't load playlists: ${app.playlistsError}` : 'Loading playlists…'}
			</Command.Loading>
		{:else}
			<Command.Empty>No playlist with that name.</Command.Empty>
			<Command.Group heading="Your playlists">
				{#each app.playlists as p, i (`${p.uri}:${i}`)}
					<Command.Item
						value={`${p.name} ${p.owner ?? ''} ${p.uri}`}
						class="gap-3 py-2"
						onSelect={() => {
							app.pickerOpen = false;
							app.play(toSource(p));
						}}
					>
						<Cover src={p.image} name={p.name} class="size-10" />
						<span class="flex min-w-0 flex-1 flex-col">
							<span class="truncate {app.isContext(p.uri) ? 'font-bold' : ''}">{p.name}</span>
							<span class="truncate text-xs text-muted-foreground">
								{[p.owner, p.track_count ? pluralize(p.track_count, 'song') : ''].filter(Boolean).join(' · ') ||
									'Playlist'}
							</span>
						</span>
						{#if app.isContext(p.uri)}<Volume2Icon class="text-primary-text" aria-label="Ghost plays this" />{/if}
					</Command.Item>
				{/each}
			</Command.Group>
		{/if}
	</Command.List>
</Command.Dialog>
