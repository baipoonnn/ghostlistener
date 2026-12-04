<script lang="ts">
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import GhostIcon from '@lucide/svelte/icons/ghost';
	import HouseIcon from '@lucide/svelte/icons/house';
	import SearchIcon from '@lucide/svelte/icons/search';
	import LogOutIcon from '@lucide/svelte/icons/log-out';
	import { app } from '#lib/app.svelte.js';

	let { onHome }: { onHome: () => void } = $props();

	const account = $derived(app.status?.account_id ?? '');
</script>

<header class="flex items-center gap-2 px-2 py-2 sm:px-4">
	<span class="hidden size-12 shrink-0 place-items-center sm:grid" aria-hidden="true">
		<GhostIcon class="size-8" />
	</span>
	<span class="sr-only">ghostlistener</span>

	<div class="flex min-w-0 flex-1 items-center justify-center gap-2">
		<Button
			variant="secondary"
			size="icon"
			class="size-12 shrink-0 rounded-full bg-elevated hover:scale-[1.04] hover:bg-highlight"
			aria-label="Home"
			onclick={onHome}
		>
			<HouseIcon class="size-6" fill="currentColor" />
		</Button>
		<button
			type="button"
			class="group flex h-12 w-full max-w-[474px] min-w-0 items-center gap-3 rounded-full bg-elevated px-3 text-left text-muted-foreground outline-none hover:bg-highlight hover:ring-1 hover:ring-[#3e3e3e] focus-visible:ring-2 focus-visible:ring-foreground"
			onclick={() => (app.pickerOpen = true)}
		>
			<SearchIcon class="size-6 shrink-0 group-hover:text-foreground" />
			<span class="truncate">What should ghost play?</span>
		</button>
	</div>

	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<button
					{...props}
					type="button"
					class="grid size-12 shrink-0 place-items-center rounded-full bg-elevated hover:scale-[1.04]"
					aria-label="Account"
				>
					<span class="grid size-8 place-items-center rounded-full bg-[#ff6437] text-sm font-bold text-black uppercase">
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
			<DropdownMenu.Item>
				{#snippet child({ props })}
					<a {...props} href="/logout" data-sveltekit-reload>
						<LogOutIcon /> Log out
					</a>
				{/snippet}
			</DropdownMenu.Item>
			<p class="px-2 pb-1.5 text-xs text-muted-foreground">
				Logging out only closes this dashboard. Ghost keeps running on the server.
			</p>
		</DropdownMenu.Content>
	</DropdownMenu.Root>
</header>
