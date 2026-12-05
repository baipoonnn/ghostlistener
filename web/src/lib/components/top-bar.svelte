<script lang="ts">
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import logo from '#lib/assets/favicon.svg';
	import SearchIcon from '@lucide/svelte/icons/search';
	import LibraryIcon from '@lucide/svelte/icons/library';
	import LogOutIcon from '@lucide/svelte/icons/log-out';
	import XIcon from '@lucide/svelte/icons/x';
	import UnlinkIcon from '@lucide/svelte/icons/unlink';
	import CircleArrowUpIcon from '@lucide/svelte/icons/circle-arrow-up';
	import MapIcon from '@lucide/svelte/icons/map';
	import TagIcon from '@lucide/svelte/icons/tag';
	import { toast } from 'svelte-sonner';
	import { app } from '#lib/app.svelte.js';
	import { api, SignedOut } from '#lib/api.js';

	const account = $derived(app.status?.account_id ?? '');
	// The server only sends GitHub release links; check again before rendering one.
	const update = $derived(app.status?.update?.url.startsWith('https://github.com/') ? app.status.update : undefined);
	const version = $derived(app.status?.version ?? '');
	const versionUrl = $derived(
		app.status?.version_url?.startsWith('https://github.com/') ? app.status.version_url : undefined
	);

	async function unlinkMusic() {
		try {
			await api.musicUnlink();
			await app.refreshStatus();
		} catch (e) {
			if (e instanceof SignedOut) app.signOut();
			else toast.error("Couldn't unlink music connection", { description: e instanceof Error ? e.message : String(e) });
		}
	}

	async function logOut() {
		try {
			await api.logout();
			location.assign('/');
		} catch (e) {
			if (e instanceof SignedOut) location.assign('/');
			else toast.error("Couldn't log out", { description: e instanceof Error ? e.message : String(e) });
		}
	}
</script>

<header class="flex items-center gap-2 px-2 py-2 sm:px-4">
	<button
		type="button"
		class="target grid size-12 shrink-0 place-items-center rounded-full hover:scale-105 focus-visible:outline-2 focus-visible:outline-foreground"
		aria-label="ghostlistener home"
		onclick={() => app.setQuery('')}
	>
		<img src={logo} alt="" class="size-10" />
	</button>

	<div class="flex min-w-0 flex-1 items-center justify-center gap-2">
		<button
			type="button"
			class="target grid size-12 shrink-0 place-items-center rounded-full bg-elevated text-muted-foreground hover:scale-[1.04] hover:text-foreground focus-visible:outline-2 focus-visible:outline-foreground lg:hidden"
			aria-label="Your Library"
			title="Your Library"
			data-tour="library-button"
			onclick={() => (app.pickerOpen = true)}
		>
			<LibraryIcon class="size-5" />
		</button>
		<search class="w-full max-w-[474px] min-w-0" data-tour="search">
			<label
				class="group flex h-12 items-center gap-3 rounded-full bg-elevated px-3 text-muted-foreground hover:bg-highlight hover:ring-1 hover:ring-[#3e3e3e] focus-within:ring-2 focus-within:ring-foreground"
			>
				<SearchIcon class="size-6 shrink-0 group-focus-within:text-foreground group-hover:text-foreground" />
				<span class="sr-only">Search Spotify for something ghost should play</span>
				<input
					type="search"
					maxlength={200}
					placeholder="What should ghost play?"
					autocomplete="off"
					spellcheck="false"
					enterkeyhint="search"
					class="h-full min-w-0 flex-1 bg-transparent text-foreground outline-none placeholder:text-muted-foreground [&::-webkit-search-cancel-button]:appearance-none"
					value={app.query}
					oninput={(e) => app.setQuery(e.currentTarget.value)}
					onkeydown={(e) => e.key === 'Escape' && app.setQuery('')}
				/>
				{#if app.query}
					<button
						type="button"
						class="grid size-8 shrink-0 place-items-center rounded-full hover:text-foreground"
						aria-label="Clear search"
						onclick={() => app.setQuery('')}
					>
						<XIcon class="size-5" />
					</button>
				{/if}
			</label>
		</search>
	</div>

	{#if update}
		<a
			href={update.url}
			target="_blank"
			rel="noreferrer"
			class="target flex h-12 shrink-0 items-center gap-2 rounded-full bg-elevated px-3 text-sm font-bold text-foreground hover:scale-[1.04] focus-visible:outline-2 focus-visible:outline-foreground"
			title="See what's new in {update.version}"
		>
			<CircleArrowUpIcon class="size-5 shrink-0 text-primary-text" />
			<span class="sr-only sm:not-sr-only">Update to {update.version}</span>
			<span class="sr-only">(opens in a new tab)</span>
		</a>
	{/if}

	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<button
					{...props}
					type="button"
					class="grid size-12 shrink-0 place-items-center rounded-full bg-elevated hover:scale-[1.04]"
					aria-label="Account"
					data-tour="account"
				>
					<span
						class="grid size-8 place-items-center rounded-full bg-primary-text text-sm font-bold text-black uppercase"
					>
						{account.slice(0, 1) || '?'}
					</span>
				</button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" class="w-64">
			<DropdownMenu.Label class="flex flex-col gap-0.5">
				<span class="text-xs text-muted-foreground">Signed in as</span>
				<span class="truncate">{account || 'your Spotify account'}</span>
			</DropdownMenu.Label>
			<DropdownMenu.Separator />
			{#if app.status?.music?.linked}
				<DropdownMenu.Item onclick={unlinkMusic}>
					<UnlinkIcon /> Unlink music connection
				</DropdownMenu.Item>
			{/if}
			<DropdownMenu.Item onclick={() => setTimeout(() => import('#lib/tour.js').then((t) => t.startTour()), 150)}>
				<MapIcon /> Take the tour
			</DropdownMenu.Item>
			<DropdownMenu.Item onclick={logOut}>
				<LogOutIcon /> Log out
			</DropdownMenu.Item>
			<p class="px-2 pb-1.5 text-sm text-muted-foreground">
				Logging out signs out every browser. Ghost keeps playing on the server.
			</p>
			{#if version}
				<DropdownMenu.Separator />
				{#if versionUrl}
					<DropdownMenu.Item>
						{#snippet child({ props })}
							<a
								{...props}
								href={versionUrl}
								target="_blank"
								rel="noopener noreferrer"
								class="{props.class} text-muted-foreground"
							>
								<TagIcon /> ghostlistener {version}
								<span class="sr-only">release notes (opens in a new tab)</span>
							</a>
						{/snippet}
					</DropdownMenu.Item>
				{:else}
					<p class="flex items-center gap-1.5 px-1.5 py-1 text-sm text-muted-foreground">
						<TagIcon class="size-4" /> ghostlistener {version} build
					</p>
				{/if}
			{/if}
		</DropdownMenu.Content>
	</DropdownMenu.Root>
</header>
