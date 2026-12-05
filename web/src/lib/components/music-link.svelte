<script lang="ts">
	import { Button } from '#lib/components/ui/button/index.js';
	import ExternalLinkIcon from '@lucide/svelte/icons/external-link';
	import { app } from '#lib/app.svelte.js';
	import { api, SignedOut } from '#lib/api.js';

	// Links the music connection: Spotify shows a code, the user approves it on
	// any device signed in to the same account. Status polling shows the result.
	const music = $derived(app.status?.music);
	const pairingUrl = $derived.by(() => {
		const raw = music?.pairing?.url;
		if (!raw) return null;
		try {
			const u = new URL(raw);
			if (u.protocol !== 'https:') return null;
			if (u.hostname !== 'spotify.com' && !u.hostname.endsWith('.spotify.com')) return null;
			return u.toString();
		} catch {
			return null;
		}
	});
	let busy = $state(false);
	let error = $state('');

	async function pair() {
		busy = true;
		error = '';
		try {
			await api.musicPair();
			await app.refreshStatus();
		} catch (e) {
			if (e instanceof SignedOut) app.signedOut = true;
			else error = e instanceof Error ? e.message : String(e);
		} finally {
			busy = false;
		}
	}
</script>

{#if music && !music.linked}
	<div class="flex flex-col gap-2 rounded-lg bg-elevated p-3 text-sm">
		{#if music.pairing}
			<p class="font-bold">Approve ghost on Spotify</p>
			<p class="text-muted-foreground">
				Open the link while signed in to this Spotify account. If it asks, enter
				<strong class="font-mono text-base tracking-widest text-foreground">{music.pairing.code}</strong>.
			</p>
			{#if pairingUrl}
				<Button href={pairingUrl} target="_blank" rel="noreferrer" size="sm" class="self-start rounded-full">
					Open Spotify <ExternalLinkIcon />
				</Button>
			{:else}
				<p class="text-destructive" role="alert">
					Spotify returned an unexpected pairing link. Click Link again or check the server logs.
				</p>
			{/if}
			<p class="text-sm text-muted-foreground" role="status">Waiting for approval…</p>
		{:else}
			<p class="font-bold">See every playlist</p>
			<p class="text-muted-foreground">
				Link the music connection to open playlists, including other people's, and to mix every song in pool mode. It
				reads through Spotify's own app connection, so it doesn't use up the dashboard's allowance.
			</p>
			{#if error || music.error}<p class="text-destructive" role="alert">{error || music.error}</p>{/if}
			<Button size="sm" class="self-start rounded-full" disabled={busy} onclick={pair}>Link</Button>
		{/if}
	</div>
{/if}
