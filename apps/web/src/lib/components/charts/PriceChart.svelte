<script lang="ts">
	import { AreaChart } from 'layerchart';
	import { scaleTime, scaleLinear } from 'd3-scale';
	import type { Price } from '#lib/gen/ntx/v1/common_pb.js';
	import type { EventMark } from '#lib/gen/ntx/v1/story_pb.js';
	import { pricesWithin } from '#lib/utils.js';
	import { ChartContainer, type ChartConfig } from '#lib/components/ui/chart/index.js';

	interface Props {
		prices: Price[];
		events?: EventMark[];
		days?: number; // calendar days back from the last close, 0 for all
		class?: string;
	}

	let { prices, events = [], days = 365, class: className = '' }: Props = $props();

	// Filter data based on selected days and transform for chart
	const chartData = $derived(
		pricesWithin(prices, days).map((p) => ({
			date: new Date(p.businessDate),
			price: p.ltp ?? p.close ?? 0,
			high: p.high ?? p.ltp ?? 0,
			low: p.low ?? p.ltp ?? 0,
			open: p.open ?? 0,
			close: p.close ?? 0,
			volume: Number(p.volume ?? 0)
		}))
	);

	// Calculate price change color
	const priceDirection = $derived.by(() => {
		if (chartData.length < 2) return 'neutral';
		const first = chartData[0].price;
		const last = chartData[chartData.length - 1].price;
		if (last > first) return 'up';
		if (last < first) return 'down';
		return 'neutral';
	});

	// Calculate Y-axis domain with padding for better visibility
	const yDomain = $derived.by(() => {
		if (chartData.length === 0) return [0, 100];
		const prices = chartData.map((d) => d.price);
		const minPrice = Math.min(...prices);
		const maxPrice = Math.max(...prices);
		const padding = (maxPrice - minPrice) * 0.1 || maxPrice * 0.05;
		return [Math.max(0, minPrice - padding), maxPrice + padding];
	});

	const CUT = { y: 16, line: 'stroke-foreground/60', label: 'fill-foreground' };
	const MARK: Record<string, { y: number; line: string; label: string }> = {
		result: { y: 2, line: 'stroke-chart-1/50', label: 'fill-muted-foreground' },
		ex: CUT,
		reset: CUT
	};
	const NOTICE = { y: -12, line: 'stroke-chart-4/60', label: 'fill-chart-4' };

	// Each kind labels on its own row, so marks in the same week do not collide.
	const annotations = $derived.by(() => {
		if (chartData.length === 0) return [];
		const first = chartData[0].date.getTime();
		const last = chartData[chartData.length - 1].date.getTime();
		return events
			.map((e) => ({ e, date: new Date(e.date) }))
			.filter(({ date }) => date.getTime() >= first && date.getTime() <= last)
			.map(({ e, date }) => ({ e, date, mark: MARK[e.kind] ?? NOTICE }))
			.map(({ e, date, mark }, i, all) => ({
				type: 'line' as const,
				x: date,
				// Filings seen within days of each other keep their lines; only the newest is labelled.
				label: all
					.slice(i + 1)
					.some((o) => o.mark === mark && +o.date - +date < (last - first) * 0.07)
					? ''
					: e.label,
				labelPlacement: 'top' as const,
				labelYOffset: mark.y,
				props: {
					line: {
						class: mark.line,
						'stroke-dasharray': '3 3'
					},
					label: {
						// Centred on its line, a label near the last close would run past the card.
						...((date.getTime() - first) / (last - first) > 0.8 && { textAnchor: 'end' as const }),
						class: `${mark.label} text-[11px]`
					}
				}
			}));
	});

	const chartConfig: ChartConfig = {
		price: {
			label: 'Price',
			color: 'var(--chart-1)'
		}
	};
</script>

{#if chartData.length > 0}
	<ChartContainer config={chartConfig} class="w-full {className || 'h-[350px]'}">
		<AreaChart
			data={chartData}
			x="date"
			y="price"
			xScale={scaleTime()}
			yScale={scaleLinear().domain(yDomain).nice()}
			yDomain={yDomain as [number, number]}
			yBaseline={undefined}
			padding={{ top: 18, bottom: 30, left: 45, right: 15 }}
			{annotations}
			series={[
				{
					key: 'price',
					label: 'Price',
					value: (d: (typeof chartData)[number]) => d.price,
					color:
						priceDirection === 'up'
							? 'var(--positive)'
							: priceDirection === 'down'
								? 'var(--negative)'
								: 'var(--chart-1)'
				}
			]}
			props={{
				area: {
					line: {
						class:
							priceDirection === 'up'
								? 'stroke-positive stroke-2'
								: priceDirection === 'down'
									? 'stroke-negative stroke-2'
									: 'stroke-chart-1 stroke-2'
					},
					class:
						priceDirection === 'up'
							? 'fill-positive/15'
							: priceDirection === 'down'
								? 'fill-negative/15'
								: 'fill-chart-1/20'
				},
				grid: { class: 'stroke-border/20' }
			}}
		/>
	</ChartContainer>
{:else}
	<div class="flex h-[350px] items-center justify-center rounded-xl bg-muted/50">
		<div class="text-center">
			<svg
				class="mx-auto h-10 w-10 text-muted-foreground/50"
				fill="none"
				stroke="currentColor"
				viewBox="0 0 24 24"
			>
				<path
					stroke-linecap="round"
					stroke-linejoin="round"
					stroke-width="1.5"
					d="M7 12l3-3 3 3 4-4M8 21l4-4 4 4M3 4h18M4 4h16v12a1 1 0 01-1 1H5a1 1 0 01-1-1V4z"
				/>
			</svg>
			<p class="mt-2 text-sm text-muted-foreground">No price data available</p>
		</div>
	</div>
{/if}
