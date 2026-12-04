<script lang="ts">
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Chart from '#lib/components/ui/chart/index.js';
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import * as Item from '#lib/components/ui/item/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import { Separator } from '#lib/components/ui/separator/index.js';
	import ChartNoAxesColumnIcon from '@lucide/svelte/icons/chart-no-axes-column';
	import { BarChart } from 'layerchart';
	import { api, type CountItem, type Stats } from '#lib/api.js';
	import { listened } from '#lib/format.js';

	let range = $state('30');
	let stats = $state<Stats | null>(null);
	let error = $state('');

	$effect(() => {
		const days = Number(range);
		error = '';
		api.stats(days).then(
			(s) => days === Number(range) && (stats = s),
			(e) => (error = e.message)
		);
	});

	const chartConfig = {
		ghost: { label: 'Ghost', color: 'var(--chart-1)' },
		you: { label: 'You', color: 'var(--chart-2)' }
	} satisfies Chart.ChartConfig;

	// Minutes until a day passes two hours, so short days still show a bar.
	const unit = $derived(
		Math.max(0, ...(stats?.days ?? []).map((d) => d.afk_ms + d.user_ms)) < 7_200_000
			? { label: 'minutes', ms: 60_000 }
			: { label: 'hours', ms: 3_600_000 }
	);
	const data = $derived(
		(stats?.days ?? []).map((d) => ({
			date: d.date,
			ghost: Math.round((d.afk_ms / unit.ms) * 10) / 10,
			you: Math.round((d.user_ms / unit.ms) * 10) / 10
		}))
	);
	const dayLabel = new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric' });
</script>

{#snippet top(title: string, items: CountItem[])}
	<section class="flex min-w-0 flex-col gap-2" aria-label={title}>
		<h3 class="text-sm font-medium">{title}</h3>
		<Item.Group>
			{#each items as it, i (it.name + i)}
				<Item.Root size="sm" class="px-0">
					<Item.Media class="w-5 justify-end text-muted-foreground tabular-nums">{i + 1}</Item.Media>
					<Item.Content class="min-w-0">
						<Item.Title class="w-full truncate">{it.name}</Item.Title>
						{#if it.detail}<Item.Description class="truncate">{it.detail}</Item.Description>{/if}
					</Item.Content>
					<Item.Actions>
						<Badge variant="secondary" title="{it.afk_plays} by ghost">{it.plays}</Badge>
					</Item.Actions>
				</Item.Root>
			{/each}
		</Item.Group>
	</section>
{/snippet}

<Card.Root>
	<Card.Header>
		<Card.Title>Stats</Card.Title>
		<Card.Description>Plays of 30 seconds or more, the ones Spotify counts.</Card.Description>
		<Card.Action>
			<ToggleGroup.Root type="single" variant="outline" size="sm" bind:value={() => range, (v) => v && (range = v)}>
				<ToggleGroup.Item value="7">7d</ToggleGroup.Item>
				<ToggleGroup.Item value="30">30d</ToggleGroup.Item>
				<ToggleGroup.Item value="365">1y</ToggleGroup.Item>
			</ToggleGroup.Root>
		</Card.Action>
	</Card.Header>

	<Card.Content class="flex flex-col gap-6">
		{#if error}
			<p class="text-sm text-destructive">Couldn't load stats: {error}</p>
		{:else if !stats}
			<Skeleton class="h-48 w-full" />
		{:else if stats.streams === 0}
			<Empty.Root>
				<Empty.Header>
					<Empty.Media variant="icon"><ChartNoAxesColumnIcon /></Empty.Media>
					<Empty.Title>No plays yet</Empty.Title>
					<Empty.Description>
						Plays show up here once a track has played for 30 seconds.
					</Empty.Description>
				</Empty.Header>
			</Empty.Root>
		{:else}
			<dl class="grid grid-cols-3 gap-4">
				<div class="flex flex-col gap-1">
					<dt class="text-xs text-muted-foreground">Streams</dt>
					<dd class="text-2xl font-semibold tabular-nums">{stats.streams}</dd>
				</div>
				<div class="flex flex-col gap-1">
					<dt class="text-xs text-muted-foreground">By ghost</dt>
					<dd class="text-2xl font-semibold tabular-nums text-primary">{listened(stats.afk_ms)}</dd>
				</div>
				<div class="flex flex-col gap-1">
					<dt class="text-xs text-muted-foreground">By you</dt>
					<dd class="text-2xl font-semibold tabular-nums">{listened(stats.user_ms)}</dd>
				</div>
			</dl>

			<figure class="flex flex-col gap-2">
				<Chart.Container config={chartConfig} class="aspect-auto h-48 w-full">
					<BarChart
						{data}
						x="date"
						axis
						seriesLayout="stack"
						series={[
							{ key: 'ghost', label: chartConfig.ghost.label, color: chartConfig.ghost.color },
							{ key: 'you', label: chartConfig.you.label, color: chartConfig.you.color }
						]}
						props={{
							xAxis: { format: (d: string) => dayLabel.format(new Date(d + 'T00:00')), ticks: 6 }
						}}
					>
						{#snippet tooltip()}
							<Chart.Tooltip />
						{/snippet}
					</BarChart>
				</Chart.Container>
				<figcaption class="text-xs text-muted-foreground">
					{unit.label[0].toUpperCase() + unit.label.slice(1)} listened per day: ghost {listened(stats.afk_ms)}, you {listened(stats.user_ms)}
					({stats.afk_streams} of {stats.streams} streams by ghost).
				</figcaption>
			</figure>

			<Separator />
			<div class="grid gap-6 sm:grid-cols-2">
				{@render top('Top tracks', stats.top_tracks)}
				{@render top('Top artists', stats.top_artists)}
			</div>
		{/if}
	</Card.Content>
</Card.Root>
