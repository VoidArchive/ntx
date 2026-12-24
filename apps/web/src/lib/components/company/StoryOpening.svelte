<script lang="ts">
	import type { Company, Price } from '#lib/gen/ntx/v1/common_pb.js';
	import type { GetCompanyStoryResponse } from '#lib/gen/ntx/v1/story_pb.js';
	import { qualityText } from '#lib/rating.js';
	import { crore, sectorNames, yearChange } from '#lib/utils.js';
	import { PriceChart } from '#lib/components/charts/index.js';
	import { buttonVariants } from '#lib/components/ui/button/index.js';
	import { compareHref } from '#lib/compare.js';
	import Columns3 from '@lucide/svelte/icons/columns-3';
	import AIResearchButton from './AIResearchButton.svelte';
	import TimeRangeSelector from './TimeRangeSelector.svelte';

	interface Props {
		company: Company;
		story?: GetCompanyStoryResponse;
		prices?: Price[]; // the last year of closes, any order
	}

	let { company, story, prices = [] }: Props = $props();

	let quote = $derived(story?.quote);
	let rating = $derived(story?.rating);
	let quality = $derived(qualityText(rating?.letter ?? '', rating?.reason ?? ''));
	let sector = $derived(sectorNames[company.sector] ?? 'Others');
	// Close times listed shares, the same arithmetic the screener uses.
	let marketCap = $derived(
		quote && company.listedShares ? Number(company.listedShares) * quote.close : undefined
	);
	let initials = $derived(
		company.name
			.split(/\s+/)
			.filter((w) => /^[A-Za-z]/.test(w))
			.slice(0, 2)
			.map((w) => w[0])
			.join('')
			.toUpperCase()
	);

	let year = $derived(yearChange(prices));
	let chartDays = $state(365);
	// A bonus issue cuts the price without costing a holder anything, so the year says it counts price alone.
	let cuts = $derived(
		(story?.events ?? []).filter(
			(e) =>
				(e.kind === 'ex' || e.kind === 'reset') && year && e.date > year.from && e.date <= year.to
		)
	);

	function fmt(value: number): string {
		return value.toLocaleString('en-NP', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
	}
	function signed(value: number): string {
		return `${value > 0 ? '+' : ''}${fmt(value)}`;
	}
	function tone(value: number): string {
		return value > 0 ? 'text-positive' : value < 0 ? 'text-negative' : 'text-primary';
	}
</script>

<header class="rounded-lg bg-card p-6 shadow-card sm:p-8">
	<div class="grid gap-6 xl:grid-cols-[1fr_minmax(0,480px)] xl:grid-rows-[auto_1fr] xl:gap-x-8">
		<div class="min-w-0">
			<p class="text-sm text-muted-foreground">
				<a href="/company" class="hover:text-foreground">Stocks</a>
				<span aria-hidden="true" class="mx-1">/</span>
				<a href="/company?sector={company.sector}" class="hover:text-foreground">{sector}</a>
			</p>
			<div class="mt-4 flex items-start gap-5">
				<div
					class="flex size-20 shrink-0 items-center justify-center rounded-lg bg-primary/15 font-serif text-3xl font-medium text-primary max-sm:hidden"
					aria-hidden="true"
				>
					{initials}
				</div>
				<div class="min-w-0">
					<h1 class="font-serif text-3xl font-medium tracking-tight sm:text-4xl">{company.name}</h1>
					<p class="mt-1 text-sm text-muted-foreground">NEPSE:{company.symbol} Stock Report</p>
					<p class="mt-1 text-sm text-muted-foreground">
						{#if marketCap}<span title="Latest close times listed shares"
								>Market Cap {crore(marketCap)}</span
							>{:else}Market Cap not recorded{/if}
					</p>
					{#if rating}
						<p class="mt-1 text-sm text-muted-foreground">
							<span title="A to D, from the company's own results. Not a recommendation."
								>Quality <a
									href="#rating-scale"
									aria-label="{quality}, how it is worked out"
									class="font-medium text-foreground underline decoration-dotted underline-offset-4"
									>{quality}</a
								></span
							>
							{#if story?.price?.label}
								· Price <a
									href="#price-label"
									aria-label="{story.price.label}, the figures behind it"
									class="font-medium text-foreground underline decoration-dotted underline-offset-4"
									>{story.price.label}</a
								>
							{/if}
							{#if rating.coverage}· {rating.coverage}{/if}
						</p>
						{#each [rating.reason, rating.capReason, story?.price?.label ? '' : story?.price?.text].filter(Boolean) as why (why)}
							<p class="mt-1 text-sm">{why}</p>
						{/each}
					{/if}
				</div>
			</div>
		</div>

		{#if quote}
			<div class="flex min-w-0 flex-col xl:col-start-2 xl:row-span-2 xl:row-start-1 xl:pt-1">
				<p class="flex items-center gap-2 text-sm text-muted-foreground">
					<span class="size-2 rounded-full bg-primary" aria-hidden="true"></span> Share price
				</p>
				<p class="mt-1 font-serif text-3xl font-medium tabular-nums">
					Rs {fmt(quote.close)}
					{#if quote.old}
						<span class="font-sans text-sm font-normal text-muted-foreground"
							>close of {quote.businessDate}</span
						>
					{/if}
				</p>
				{#if prices.length > 0}
					<div class="mt-3 h-44">
						<PriceChart {prices} events={story?.events ?? []} days={chartDays} class="h-44" />
					</div>
				{/if}
				<div class="mt-2 flex flex-wrap items-center justify-between gap-3">
					{#if prices.length > 0}
						<TimeRangeSelector selected={chartDays} onSelect={(days) => (chartDays = days)} />
					{/if}
					<p class="flex gap-5 text-sm tabular-nums">
						{#if quote.changePercent !== undefined}
							<span
								><span class="text-muted-foreground">1D</span>
								<span class={tone(quote.changePercent)}>{signed(quote.changePercent)}%</span></span
							>
						{/if}
						{#if year}
							<span
								title="Close of {year.from} to close of {year.to}, not adjusted for bonus or rights shares"
								><span class="text-muted-foreground">1Y</span>
								<span class={tone(year.percent)}>{signed(year.percent)}%</span></span
							>
						{/if}
					</p>
				</div>
				{#if cuts.length > 0}
					<p class="mt-1 text-xs text-muted-foreground sm:text-right">
						1Y is price only{cuts.some((e) => e.kind === 'ex')
							? ', not adjusted for bonus shares'
							: ''}.
						{cuts
							.map((e) => e.note)
							.filter(Boolean)
							.join(' ')}
					</p>
				{/if}
			</div>
		{/if}

		<!-- After the price in the source, so a phone shows the price first. -->
		<div class="min-w-0 xl:col-start-1 xl:row-start-2">
			<div class="flex flex-wrap items-center gap-2">
				<AIResearchButton {company} {story} />
				<a
					href={compareHref([company.symbol])}
					class={buttonVariants({ variant: 'outline', size: 'sm' })}
				>
					<Columns3 class="size-4" aria-hidden="true" />
					Compare
				</a>
			</div>
			<p class="mt-6 text-xs text-muted-foreground">
				{#if quote}
					Close of {quote.businessDate}{#if quote.businessDateBs}
						&nbsp;({quote.businessDateBs}){/if} ·
				{/if}
				{story?.lastFiling ? `Last filing ${story.lastFiling}` : 'No filings recorded'} · Data from NEPSE
				closes and company filings
			</p>
		</div>
	</div>
</header>
