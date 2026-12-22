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
	import MediaCard from './media-card.svelte';
	import { app } from '#lib/app.svelte.js';
	import {
		formatHour,
		formatMonth,
		formatNumber,
		formatPercent,
		formatShortDay,
		formatWeekday,
		listened,
		listenedNarrow,
		pluralize,
		timeAgo
	} from '#lib/format.js';
	import type { CountItem, StatsRange } from '#lib/api.js';
	import type { Snippet } from 'svelte';

	$effect(() => {
		void app.range; // reload when the period changes
		app.loadStats();
	});

	const stats = $derived(app.stats);
	const period = $derived(app.range === 7 ? 'Last 7 days' : app.range === 30 ? 'Last 30 days' : 'This year so far');

	const RANGES: { days: StatsRange; label: string }[] = [
		{ days: 7, label: '7 days' },
		{ days: 30, label: '30 days' },
		{ days: 'year', label: 'This year' }
	];

	let more = $state({ tracks: false, artists: false, albums: false, recent: false });
	let failedArtistImages = $state<Record<string, boolean>>({});

	type Split = { afk_ms: number; user_ms: number };
	const total = (s: Split) => s.afk_ms + s.user_ms;

	/** Chart rows in minutes, or in hours once a bar passes two hours, so short bars still show. */
	function chart<T extends Split>(rows: T[], x: (row: T) => string | number) {
		const unit =
			Math.max(0, ...rows.map(total)) < 7_200_000
				? { label: 'Minutes', short: 'min', ms: 60_000 }
				: { label: 'Hours', short: 'hr', ms: 3_600_000 };
		const round = (ms: number) => Math.round((ms / unit.ms) * 10) / 10;
		return { unit, data: rows.map((r) => ({ x: x(r), ghost: round(r.afk_ms), you: round(r.user_ms) })) };
	}

	// A bar per day is too thin to read past two months, so longer periods get one per month.
	const monthly = $derived((stats?.days.length ?? 0) > 62);
	const months = $derived.by(() => {
		const rows: Record<string, Split & { date: string }> = {};
		for (const d of stats?.days ?? []) {
			const date = `${d.date.slice(0, 7)}-01`;
			const row = (rows[date] ??= { date, afk_ms: 0, user_ms: 0 });
			row.afk_ms += d.afk_ms;
			row.user_ms += d.user_ms;
		}
		return Object.values(rows);
	});

	const weekdays = $derived.by(() => {
		const rows = Array.from({ length: 7 }, (_, day) => ({ day, afk_ms: 0, user_ms: 0 }));
		for (const d of stats?.days ?? []) {
			const row = rows[new Date(`${d.date}T00:00:00`).getDay()];
			row.afk_ms += d.afk_ms;
			row.user_ms += d.user_ms;
		}
		return rows;
	});

	const busiest = <T extends Split>(rows: T[]) => rows.reduce((a, b) => (total(b) > total(a) ? b : a));

	const highlights = $derived.by(() => {
		if (!stats?.streams) return [];
		const ms = total(stats);
		const change = stats.previous_ms ? Math.round((ms / stats.previous_ms - 1) * 100) : null;
		const before = app.range === 'year' ? 'this time last year' : `the ${app.range} days before`;
		const day = busiest(stats.days);
		const hour = busiest(stats.hours);
		const weekday = busiest(weekdays);
		return [
			{
				k: 'Minutes listened',
				v: formatNumber(Math.round(ms / 60_000)),
				note:
					change === null
						? ''
						: change === 0
							? `Same as ${before}`
							: `${formatNumber(Math.abs(change))}% ${change > 0 ? 'more' : 'less'} than ${before}`
			},
			{ k: 'Biggest day', v: formatShortDay(day.date), note: listened(total(day)) },
			{ k: 'Favorite weekday', v: formatWeekday(weekday.day), note: listened(total(weekday)) },
			{ k: 'Peak hour', v: formatHour(hour.hour), note: listened(total(hour)) },
			{ k: 'Different songs', v: formatNumber(stats.unique_tracks), note: '' },
			{
				k: 'Different artists',
				v: formatNumber(stats.unique_artists),
				note: stats.new_artists === null ? '' : `${formatNumber(stats.new_artists)} for the first time`
			},
			{ k: 'Longest streak', v: pluralize(stats.longest_streak_days, 'day'), note: '' },
			{
				k: 'Active days',
				v: formatNumber(stats.active_days),
				note: `Out of ${formatNumber(stats.days.length)}`
			}
		];
	});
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

{#snippet heading(id: string, title: string, key?: keyof typeof more, canMore = false)}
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
		bind:value={() => String(app.range), (v) => v && (app.range = v === 'year' ? v : Number(v))}
	>
		{#each RANGES as r (r.days)}
			<ToggleGroup.Item value={String(r.days)}>{r.label}</ToggleGroup.Item>
		{/each}
	</ToggleGroup.Root>
{/snippet}

{#snippet bars(
	title: string,
	{ unit, data }: ReturnType<typeof chart>,
	format: (x: string | number) => string,
	summary?: Snippet,
	ticks = 5
)}
	<figure class="flex min-w-0 flex-col gap-3 rounded-lg bg-white/5 p-4">
		<figcaption class="flex flex-wrap items-center justify-between gap-2 text-sm">
			<span class="font-bold">{unit.label} {title}</span>
			<span class="flex items-center gap-4 text-muted-foreground">
				<span class="flex items-center gap-1.5"><span class="size-2.5 rounded-full bg-chart-1"></span>Ghost</span>
				<span class="flex items-center gap-1.5"><span class="size-2.5 rounded-full bg-chart-2"></span>You</span>
			</span>
		</figcaption>
		<Chart.Container config={chartConfig} class="aspect-auto h-52 w-full">
			<BarChart
				{data}
				x="x"
				axis
				seriesLayout="stack"
				padding={{ top: 8, right: 4, bottom: 'auto', left: 'auto' }}
				series={[
					{ key: 'ghost', label: chartConfig.ghost.label, color: chartConfig.ghost.color },
					{ key: 'you', label: chartConfig.you.label, color: chartConfig.you.color }
				]}
				props={{
					xAxis: { format, ticks },
					yAxis: { format: (v: number) => `${v} ${unit.short}` },
					bars: { radius: 2 }
				}}
			>
				{#snippet tooltip()}
					<Chart.Tooltip labelFormatter={format}>
						{#snippet formatter({ value, name })}
							<span class="text-muted-foreground">{name}</span>
							<span class="ml-auto font-medium tabular-nums">{value} {unit.short}</span>
						{/snippet}
					</Chart.Tooltip>
				{/snippet}
			</BarChart>
		</Chart.Container>
		{@render summary?.()}
	</figure>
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

		{#snippet summary()}
			<p class="sr-only">
				{period}: ghost listened {listened(stats.afk_ms)}, you listened {listened(stats.user_ms)}, over
				{pluralize(stats.active_days, 'active day')}.
			</p>
		{/snippet}
		{#if monthly}
			{@render bars(
				'per month',
				chart(months, (m) => m.date),
				(x) => formatMonth(String(x)),
				summary,
				12
			)}
		{:else}
			{@render bars(
				'per day',
				chart(stats.days, (d) => d.date),
				(x) => formatShortDay(String(x)),
				summary
			)}
		{/if}
	</section>

	<section class="flex flex-col gap-4" aria-labelledby="highlights-title">
		{@render heading('highlights-title', app.range === 'year' ? 'Your year so far' : 'Highlights')}
		<dl class="grid grid-cols-2 gap-2 lg:grid-cols-4">
			{#each highlights as tile (tile.k)}
				<div class="flex flex-col gap-1 rounded-lg bg-white/7 p-4">
					<dt class="text-sm text-muted-foreground">{tile.k}</dt>
					<dd class="text-2xl font-bold tracking-tight tabular-nums">{tile.v}</dd>
					{#if tile.note}<dd class="text-sm text-muted-foreground">{tile.note}</dd>{/if}
				</div>
			{/each}
		</dl>
	</section>

	<section class="flex flex-col gap-4" aria-labelledby="when-title">
		{@render heading('when-title', 'When you listen')}
		<div class="grid gap-2 lg:grid-cols-2">
			{@render bars(
				'by time of day',
				chart(stats.hours, (h) => h.hour),
				(x) => formatHour(Number(x))
			)}
			{@render bars(
				'by weekday',
				chart(weekdays, (w) => w.day),
				(x) => formatWeekday(Number(x), true),
				undefined,
				7
			)}
		</div>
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

	{#if stats.top_albums.length}
		<section class="flex flex-col gap-4" aria-labelledby="albums-title">
			{@render heading('albums-title', 'Top albums', 'albums', stats.top_albums.length > 6)}
			<ul class="grid grid-cols-[repeat(auto-fill,minmax(9rem,1fr))] gap-2">
				{#each more.albums ? stats.top_albums : stats.top_albums.slice(0, 6) as a (a.uri)}
					<MediaCard
						item={{ uri: a.uri!, name: a.name, image: a.image, detail: `${pluralize(a.plays, 'play')} · ${a.detail}` }}
					/>
				{/each}
			</ul>
		</section>
	{/if}

	<section class="flex flex-col gap-4" aria-labelledby="devices-title">
		{@render heading('devices-title', 'Devices')}
		<ul class="flex flex-col">
			{#each stats.devices as d (d.name)}
				<li class="grid grid-cols-[minmax(0,1fr)_auto_3rem] items-center gap-4 px-4 py-2">
					<span class="flex min-w-0 items-center gap-1.5">
						{#if d.afk_ms * 2 > d.total_ms}
							<GhostIcon class="size-4 shrink-0 text-primary-text" aria-hidden="true" />
						{:else}
							<SpeakerIcon class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
						{/if}
						<span class="truncate">{d.name}</span>
					</span>
					<span class="text-sm text-muted-foreground tabular-nums">{listened(d.total_ms)}</span>
					<span class="text-right text-sm tabular-nums">{formatPercent(d.total_ms, total(stats))}</span>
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
