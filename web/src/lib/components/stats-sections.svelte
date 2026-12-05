<script lang="ts">
	import * as Chart from '#lib/components/ui/chart/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import ClockIcon from '@lucide/svelte/icons/clock-3';
	import GhostIcon from '@lucide/svelte/icons/ghost';
	import SpeakerIcon from '@lucide/svelte/icons/speaker';
	import ChartNoAxesColumnIcon from '@lucide/svelte/icons/chart-no-axes-column';
	import { BarChart } from 'layerchart';
	import Cover from './cover.svelte';
	import { app } from '#lib/app.svelte.js';
	import { formatNumber, formatShortDay, listened, listenedNarrow, pluralize, timeAgo } from '#lib/format.js';
	import type { CountItem } from '#lib/api.js';

	$effect(() => {
		void app.range; // reload when the period changes
		app.loadStats();
	});

	const stats = $derived(app.stats);
	const period = $derived(app.range === 7 ? 'Last 7 days' : app.range === 30 ? 'Last 30 days' : 'This year');

	const RANGES = [
		{ days: 7, label: '7 days' },
		{ days: 30, label: '30 days' },
		{ days: 365, label: 'This year' }
	];

	let more = $state({ tracks: false, artists: false, recent: false });
	let failedArtistImages = $state<Record<string, boolean>>({});

	// Minutes until a day passes two hours, so short days still show a bar.
	const unit = $derived(
		Math.max(0, ...(stats?.days ?? []).map((d) => d.afk_ms + d.user_ms)) < 7_200_000
			? { label: 'minutes', short: 'min', ms: 60_000 }
			: { label: 'hours', short: 'hr', ms: 3_600_000 }
	);
	const data = $derived(
		(stats?.days ?? []).map((d) => ({
			date: d.date,
			ghost: Math.round((d.afk_ms / unit.ms) * 10) / 10,
			you: Math.round((d.user_ms / unit.ms) * 10) / 10
		}))
	);
	const chartConfig = {
		ghost: { label: 'Ghost', color: 'var(--chart-1)' },
		you: { label: 'You', color: 'var(--chart-2)' }
	} satisfies Chart.ChartConfig;

	// Stable colour per artist for the initials avatars, from Spotify-like hues.
	const HUES = ['#e13300', '#1e3264', '#8d67ab', '#148a08', '#bc5900', '#e8115b', '#509bf5', '#477d95'];
	const hue = (name: string) => HUES[[...name].reduce((a, c) => a + c.charCodeAt(0), 0) % HUES.length];
	const initials = (name: string) =>
		name
			.split(/\s+/)
			.slice(0, 2)
			.map((w) => w[0])
			.join('')
			.toUpperCase();
</script>

{#snippet heading(id: string, title: string, key?: 'tracks' | 'artists' | 'recent', canMore = false)}
	<div class="flex items-end justify-between gap-2">
		<h2 {id} class="text-2xl font-bold tracking-tight">{title}</h2>
		{#if key && canMore}
			<Button
				variant="link"
				class="target h-auto p-0 font-bold text-muted-foreground hover:text-foreground"
				onclick={() => (more[key] = !more[key])}
			>
				{more[key] ? 'Show less' : 'Show all'}
			</Button>
		{/if}
	</div>
{/snippet}

{#snippet ranges()}
	<ToggleGroup.Root
		type="single"
		variant="chip"
		size="chip"
		spacing={2}
		aria-label="Stats period"
		bind:value={() => String(app.range), (v) => v && (app.range = Number(v))}
	>
		{#each RANGES as r (r.days)}
			<ToggleGroup.Item value={String(r.days)}>{r.label}</ToggleGroup.Item>
		{/each}
	</ToggleGroup.Root>
{/snippet}

{#snippet trackRows(items: CountItem[])}
	<div role="table" aria-label="Top tracks" class="flex flex-col">
		<div
			role="row"
			class="grid grid-cols-[1.5rem_minmax(0,1fr)_auto] items-center gap-4 border-b px-4 pb-2 text-sm text-muted-foreground sm:grid-cols-[1.5rem_minmax(0,1fr)_5rem_5rem]"
		>
			<span role="columnheader" class="text-right">#</span>
			<span role="columnheader">Title</span>
			<span role="columnheader" class="text-right">Plays</span>
			<span role="columnheader" class="hidden justify-end sm:flex">
				<ClockIcon class="size-4" /><span class="sr-only">Time listened</span>
			</span>
		</div>
		<div class="h-2"></div>
		{#each items as t, i (t.name + i)}
			<div
				role="row"
				class="grid grid-cols-[1.5rem_minmax(0,1fr)_auto] items-center gap-4 rounded-md px-4 py-2 hover:bg-white/10 sm:grid-cols-[1.5rem_minmax(0,1fr)_5rem_5rem]"
			>
				<span role="cell" class="text-right text-muted-foreground tabular-nums">{i + 1}</span>
				<span role="cell" class="flex min-w-0 items-center gap-3">
					<Cover src={t.image} name={t.name} class="size-10" />
					<span class="flex min-w-0 flex-col">
						<span class="truncate">{t.name}</span>
						<span class="truncate text-sm text-muted-foreground">{t.detail}</span>
					</span>
				</span>
				<span role="cell" class="flex flex-col items-end text-sm text-muted-foreground tabular-nums">
					{formatNumber(t.plays)}
					{#if t.afk_plays}
						<span class="flex items-center gap-1 text-xs text-primary-text">
							<GhostIcon class="size-3.5" aria-hidden="true" />{formatNumber(t.afk_plays)}<span class="sr-only">
								by ghost
							</span>
						</span>
					{/if}
				</span>
				<span role="cell" class="hidden text-right text-sm text-muted-foreground tabular-nums sm:block">
					{listened(t.total_ms)}
				</span>
			</div>
		{/each}
	</div>
{/snippet}

{#if app.statsError && stats}
	<div
		class="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-destructive/15 px-4 py-3 text-sm"
		role="alert"
	>
		<p class="text-foreground">Couldn't load your stats. {app.statsError}</p>
		<Button variant="secondary" size="sm" class="rounded-full" onclick={() => app.loadStats()}>Try again</Button>
	</div>
{/if}

{#if app.statsError && !stats}
	<div class="flex flex-col items-start gap-3">
		<p class="text-muted-foreground">Couldn't load your stats. {app.statsError}</p>
		<Button variant="secondary" size="pill" onclick={() => app.loadStats()}>Try again</Button>
	</div>
{:else if !stats}
	<Skeleton class="h-64 w-full rounded-lg" />
{:else if stats.streams === 0}
	{@render ranges()}
	<Empty.Root class="rounded-lg bg-white/5">
		<Empty.Header>
			<Empty.Media variant="icon"><ChartNoAxesColumnIcon /></Empty.Media>
			<Empty.Title>No plays yet</Empty.Title>
			<Empty.Description>
				A track shows up here once it has played for 30 seconds, the point where Spotify counts it.
			</Empty.Description>
		</Empty.Header>
	</Empty.Root>
{:else}
	<section class="flex flex-col gap-4" aria-labelledby="listening-title">
		<div class="flex flex-wrap items-end justify-between gap-3">
			{@render heading('listening-title', 'Your listening')}
			{@render ranges()}
		</div>
		<dl class="grid grid-cols-2 gap-2 lg:grid-cols-4">
			{#each [{ k: 'Plays', v: formatNumber(stats.streams), accent: false }, { k: 'By ghost', v: listenedNarrow(stats.afk_ms), accent: true }, { k: 'By you', v: listenedNarrow(stats.user_ms), accent: false }, { k: 'Day streak', v: pluralize(stats.current_streak_days, 'day'), accent: false }] as tile (tile.k)}
				<div class="flex flex-col gap-1 rounded-lg bg-white/7 p-4">
					<dt class="text-sm text-muted-foreground">{tile.k}</dt>
					<dd class="text-2xl font-bold tracking-tight tabular-nums {tile.accent ? 'text-primary-text' : ''}">
						{tile.v}
					</dd>
				</div>
			{/each}
		</dl>

		<figure class="flex flex-col gap-3 rounded-lg bg-white/5 p-4">
			<figcaption class="flex flex-wrap items-center justify-between gap-2 text-sm">
				<span class="font-bold">{unit.label[0].toUpperCase() + unit.label.slice(1)} per day</span>
				<span class="flex items-center gap-4 text-muted-foreground">
					<span class="flex items-center gap-1.5"><span class="size-2.5 rounded-full bg-chart-1"></span>Ghost</span>
					<span class="flex items-center gap-1.5"><span class="size-2.5 rounded-full bg-chart-2"></span>You</span>
				</span>
			</figcaption>
			<Chart.Container config={chartConfig} class="aspect-auto h-52 w-full">
				<BarChart
					{data}
					x="date"
					axis
					seriesLayout="stack"
					padding={{ top: 8, right: 4, bottom: 'auto', left: 'auto' }}
					series={[
						{ key: 'ghost', label: chartConfig.ghost.label, color: chartConfig.ghost.color },
						{ key: 'you', label: chartConfig.you.label, color: chartConfig.you.color }
					]}
					props={{
						xAxis: { format: (d: string) => formatShortDay(d), ticks: 5 },
						yAxis: { format: (v: number) => `${v} ${unit.short}` },
						bars: { radius: 2 }
					}}
				>
					{#snippet tooltip()}
						<Chart.Tooltip labelFormatter={(d: string) => formatShortDay(d)}>
							{#snippet formatter({ value, name })}
								<span class="text-muted-foreground">{name}</span>
								<span class="ml-auto font-medium tabular-nums">{value} {unit.short}</span>
							{/snippet}
						</Chart.Tooltip>
					{/snippet}
				</BarChart>
			</Chart.Container>
			<p class="sr-only">
				{period}: ghost listened {listened(stats.afk_ms)}, you listened {listened(stats.user_ms)}, over
				{pluralize(stats.active_days, 'active day')}.
			</p>
		</figure>
	</section>

	<section class="flex flex-col gap-4" aria-labelledby="tracks-title">
		{@render heading('tracks-title', 'Top tracks', 'tracks', stats.top_tracks.length > 5)}
		{@render trackRows(more.tracks ? stats.top_tracks : stats.top_tracks.slice(0, 5))}
	</section>

	<section class="flex flex-col gap-4" aria-labelledby="artists-title">
		{@render heading('artists-title', 'Top artists', 'artists', stats.top_artists.length > 6)}
		<ul class="grid grid-cols-[repeat(auto-fill,minmax(9rem,1fr))] gap-2">
			{#each more.artists ? stats.top_artists : stats.top_artists.slice(0, 6) as a (a.name)}
				<li class="relative flex flex-col gap-3 rounded-md p-3 hover:bg-white/10">
					{#if a.image && !failedArtistImages[a.image]}
						<img
							src={a.image}
							alt=""
							loading="lazy"
							class="aspect-square w-full rounded-full object-cover shadow-lg shadow-black/40"
							onerror={() => {
								if (a.image) failedArtistImages[a.image] = true;
							}}
						/>
					{:else}
						<span
							class="grid aspect-square w-full place-items-center rounded-full text-3xl font-bold text-white shadow-lg shadow-black/40"
							style:background-color={hue(a.name)}
							aria-hidden="true"
						>
							{initials(a.name)}
						</span>
					{/if}
					<span class="flex min-w-0 flex-col">
						{#if a.uri}
							<button
								type="button"
								class="truncate text-left font-medium after:absolute after:inset-0 after:rounded-md focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:outline-foreground"
								onclick={() => app.open('artist', a.uri!)}
							>
								{a.name}
							</button>
						{:else}
							<span class="truncate font-medium">{a.name}</span>
						{/if}
						<span class="text-sm text-muted-foreground">Artist · {pluralize(a.plays, 'play')}</span>
					</span>
				</li>
			{/each}
		</ul>
	</section>

	{#if stats.recent.length}
		<section class="flex flex-col gap-4" aria-labelledby="recent-title">
			{@render heading('recent-title', 'Recently played', 'recent', stats.recent.length > 5)}
			<ul class="flex flex-col">
				{#each more.recent ? stats.recent : stats.recent.slice(0, 5) as r, i (r.started_at + i)}
					<li
						class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-4 rounded-md px-4 py-2 hover:bg-white/10 sm:grid-cols-[minmax(0,1fr)_minmax(0,12rem)_7rem]"
					>
						<span class="flex min-w-0 flex-col">
							<span class="truncate">{r.name}</span>
							<span class="truncate text-sm text-muted-foreground">{r.artists}</span>
						</span>
						<span
							class="hidden min-w-0 items-center gap-1.5 text-sm sm:flex {r.afk
								? 'text-primary-text'
								: 'text-muted-foreground'}"
						>
							{#if r.afk}<GhostIcon class="size-4 shrink-0" />{:else}<SpeakerIcon class="size-4 shrink-0" />{/if}
							<span class="truncate">{r.device}</span>
						</span>
						<time class="text-right text-sm text-muted-foreground" datetime={r.started_at}>
							{timeAgo(r.started_at, app.now)}
						</time>
					</li>
				{/each}
			</ul>
		</section>
	{/if}
{/if}
