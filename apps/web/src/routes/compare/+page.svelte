<script lang="ts">
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import X from '@lucide/svelte/icons/x';
	import SearchCommand from '#lib/components/SearchCommand.svelte';
	import { basis } from '#lib/as-of.js';
	import {
		closeNote,
		compareHref,
		MOST,
		peBasisNote,
		profits,
		sectorNote,
		sharedPeriod,
		type Figure
	} from '#lib/compare.js';
	import { qualityText } from '#lib/rating.js';
	import { crore, isLender, sectorNames } from '#lib/utils.js';

	let { data } = $props();

	let companies = $derived(data.companies);
	let rows = $derived(companies.map((c) => c.row));
	let symbols = $derived(rows.map((r) => r.symbol));
	let title = $derived(
		symbols.length > 1
			? `${symbols.slice(0, -1).join(', ')} and ${symbols.at(-1)}`
			: (symbols[0] ?? 'Companies')
	);
	let notes = $derived([peBasisNote(rows), closeNote(rows), sectorNote(rows)].filter(Boolean));

	const num = (v: number) => v.toLocaleString('en-NP', { maximumFractionDigits: 2 });
	const money = (v: number) =>
		v.toLocaleString('en-NP', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
	const figure = (v: number | undefined, print: (v: number) => string, period: string): Figure => ({
		text: v === undefined ? '' : print(v),
		period
	});

	type Company = (typeof companies)[number];

	function quality({ story }: Company): Figure {
		const r = story.rating;
		if (!r) return { text: '' };
		return {
			text: qualityText(r.letter, r.reason),
			note: r.reason || r.capReason
		};
	}
	function close({ row }: Company): Figure {
		const change = row.changePercent;
		return {
			...figure(row.close, (v) => `Rs ${money(v)}`, row.closeDate),
			note:
				change === undefined
					? 'no change recorded for the day'
					: `${change > 0 ? '+' : ''}${money(change)}% on the day`
		};
	}
	// A PE needs earnings above zero, so a loss is named and not called missing.
	function pe({ row }: Company): Figure {
		if (row.pe === undefined && row.eps !== undefined && row.eps <= 0)
			return { text: row.eps < 0 ? 'none, a loss' : 'none, no profit', period: basis(row.period) };
		return figure(row.pe, (v) => `${num(v)}x`, basis(row.period));
	}
	function dividendYield({ row, story }: Company): Figure {
		const paid = story.fiscalYears.find((y) => y.cash !== undefined);
		return figure(row.yield, (v) => `${num(v)}%`, paid ? `FY ${paid.year}` : 'year not recorded');
	}
	function lender({ row }: Company, value: number | undefined): Figure {
		if (!isLender(row.sector)) return { text: 'not a lender' };
		return figure(value, (v) => `${num(v)}%`, row.lenderMetricsPeriod);
	}
	function profit({ story }: Company): Figure {
		const { now, before } = profits(story.quarters);
		return {
			...figure(now?.profit, (v) => crore(v, 2), now?.period ?? ''),
			note:
				now &&
				(before
					? `${crore(before.profit, 2)} in ${before.period}`
					: 'the year before is not recorded')
		};
	}

	const filing = (period: string) => period.replace(/^4Q to /, '');
	let table = $derived<{ label: string; about?: string; cells: Figure[] }[]>([
		{ label: 'Quality', about: 'not a recommendation', cells: companies.map(quality) },
		{
			label: 'Price',
			about: 'against the sector and its own past',
			cells: companies.map(({ story }) => ({
				text: story.price ? story.price.label || 'no label' : ''
			}))
		},
		{
			label: 'Checked',
			about: 'checks that count towards Quality',
			cells: companies.map(({ story }) => ({ text: story.rating?.coverage ?? '' }))
		},
		{ label: 'Close', cells: companies.map(close) },
		{
			label: 'Market cap',
			cells: rows.map((r) => figure(r.marketCap, (v) => crore(v), r.closeDate))
		},
		{ label: 'PE', cells: companies.map(pe) },
		{ label: 'PB', cells: rows.map((r) => figure(r.pb, (v) => `${num(v)}x`, filing(r.period))) },
		{
			label: 'EPS',
			cells: rows.map((r) => figure(r.eps, (v) => `Rs ${num(v)}`, basis(r.period)))
		},
		{
			label: 'Return on equity',
			cells: rows.map((r) => figure(r.roe, (v) => `${num(v)}%`, basis(r.period)))
		},
		{ label: 'Dividend yield', about: 'cash', cells: companies.map(dividendYield) },
		...(rows.some((r) => isLender(r.sector))
			? [
					{ label: 'NPL', cells: companies.map((c) => lender(c, c.row.nplPercent)) },
					{ label: 'Capital ratio', cells: companies.map((c) => lender(c, c.row.carPercent)) }
				]
			: []),
		{ label: 'Net profit, quarter', cells: companies.map(profit) }
	]);

	const GRID = [
		'',
		'grid-cols-1 sm:grid-cols-[11rem_1fr]',
		'grid-cols-2 sm:grid-cols-[11rem_repeat(2,1fr)]',
		'grid-cols-3 sm:grid-cols-[11rem_repeat(3,1fr)]'
	];
	let grid = $derived(`grid gap-x-3 sm:gap-x-6 ${GRID[companies.length]}`);
</script>

<svelte:head>
	<title>{title} compared · NTX</title>
	<meta
		name="description"
		content={symbols.length > 1
			? `${title} side by side: quality, price, PE, PB, EPS, return on equity, dividend yield, latest quarter's profit and the checks each does not meet, with the period of every figure.`
			: 'Two or three NEPSE companies side by side: quality, price, ratios, latest quarter and the checks each does not meet, with the period of every figure.'}
	/>
</svelte:head>

<!-- Sentences do not fit three phone columns, so a phone stacks them under each symbol. -->
{#snippet sentences(label: string, body: Snippet<[Company['story']]>)}
	<div
		role="row"
		class="grid gap-x-6 gap-y-4 border-b border-border/50 py-3 text-sm last:border-0 {GRID[
			companies.length
		].replace(/^grid-cols-\d /, '')}"
	>
		<span role="rowheader" class="font-medium">{label}</span>
		{#each companies as { row, story } (row.symbol)}
			<div role="cell" class="min-w-0">
				<span class="font-medium sm:sr-only">{row.symbol}</span>
				{@render body(story)}
			</div>
		{/each}
	</div>
{/snippet}

{#snippet priceSentence(story: Company['story'])}
	<p>{story.price?.text || 'not recorded'}</p>
{/snippet}

{#snippet notMet(story: Company['story'])}
	{@const watch = story.checks.filter((c) => c.verdict === 'watch')}
	{#if watch.length > 0}
		<ul class="space-y-2">
			{#each watch as check (check.name)}
				<li>
					{check.finding || `Not met: ${check.rule}`}
					{#if !check.counts}
						<span class="text-xs text-muted-foreground">Not counted in Quality.</span>
					{/if}
				</li>
			{/each}
		</ul>
	{:else}
		<p class="text-muted-foreground">No check is on watch.</p>
	{/if}
{/snippet}

<div class="mx-auto max-w-7xl px-4 py-6">
	<header class="card-report">
		<h1 class="font-serif text-3xl font-medium tracking-tight sm:text-4xl">Compare</h1>
		<p class="mt-3 max-w-3xl font-serif text-xl leading-snug">
			{#if symbols.length === 0}
				Add two or three companies to see them side by side.
			{:else if symbols.length === 1}
				Add a second company to compare with {symbols[0]}.
			{:else}
				{title}, side by side.
			{/if}
		</p>
		{#if data.unknown.length > 0}
			<p class="mt-3 text-sm" role="status">
				No listed company has the symbol {data.unknown.join(', ')}.
			</p>
		{/if}
		{#if data.leftOut.length > 0}
			<p class="mt-3 text-sm" role="status">
				You can compare up to {MOST} companies, so {data.leftOut.join(', ')}
				{data.leftOut.length === 1 ? 'is' : 'are'} left out.
			</p>
		{/if}
		<div class="mt-5">
			{#if symbols.length < MOST}
				<SearchCommand
					companies={data.search.filter((c) => !symbols.includes(c.symbol))}
					placeholder="Add a company"
					focus={symbols.length < 2}
					shortcut={false}
					onSelect={(symbol) => goto(compareHref([...symbols, symbol]))}
				/>
			{:else}
				<p class="text-sm text-muted-foreground">Remove one to add another.</p>
			{/if}
		</div>
	</header>

	{#if companies.length > 0}
		<section class="mt-6 card-report" aria-label="Figures">
			{#each notes as note (note)}
				<p class="mb-3 max-w-3xl text-sm">{note}</p>
			{/each}
			<!-- Divs with table roles: a phone puts each row's label on a line of its own. -->
			<div role="table" aria-label="{title} compared">
				<div
					role="row"
					class="{grid} sticky top-12 z-10 border-b border-border bg-card py-2 lg:top-0"
				>
					<span role="columnheader" class="max-sm:sr-only">Company</span>
					{#each rows as r (r.symbol)}
						<div role="columnheader" class="flex min-w-0 items-center justify-between gap-1">
							<a href="/company/{r.symbol}" class="truncate font-medium hover:underline"
								>{r.symbol}</a
							>
							<a
								href={compareHref(symbols.filter((s) => s !== r.symbol))}
								aria-label="Remove {r.symbol}"
								class="-my-1 rounded p-2 text-muted-foreground hover:text-foreground"
								><X class="size-4" /></a
							>
						</div>
					{/each}
				</div>
				<div role="row" class="{grid} border-b border-border/50 py-3 text-sm">
					<span role="rowheader" class="max-sm:sr-only">Name</span>
					{#each rows as r (r.symbol)}
						<div role="cell" class="min-w-0 break-words">
							{r.name}
							<span class="block text-xs text-muted-foreground"
								>{sectorNames[r.sector] ?? 'Others'}</span
							>
						</div>
					{/each}
				</div>
				{#each table as line (line.label)}
					{@const shared = sharedPeriod(line.cells)}
					<div role="row" class="{grid} border-b border-border/50 py-3 text-sm">
						<div role="rowheader" class="max-sm:col-span-full max-sm:mb-1">
							<span class="font-medium">{line.label}</span>
							<span class="text-xs text-muted-foreground sm:block"
								>{[line.about, shared].filter(Boolean).join(' · ')}</span
							>
						</div>
						{#each line.cells as cell, i (symbols[i])}
							<div role="cell" class="min-w-0 tabular-nums">
								{#if cell.text}{cell.text}{:else}<span class="text-muted-foreground"
										>not recorded</span
									>{/if}
								{#if cell.text && cell.period && cell.period !== shared}
									<span class="block text-xs text-muted-foreground">{cell.period}</span>
								{/if}
								{#if cell.text && cell.note}
									<span class="block text-xs text-muted-foreground">{cell.note}</span>
								{/if}
							</div>
						{/each}
					</div>
				{/each}
				{@render sentences('Behind the price label', priceSentence)}
				{@render sentences('Checks not met', notMet)}
			</div>
			<p class="mt-6 text-xs text-muted-foreground">
				Ratios use the latest close and each company's latest filed quarter. NPL and capital ratio
				are Nepal Rastra Bank's provisional figures. Filing links are on each company's page. Not a
				recommendation.
			</p>
		</section>
	{/if}
</div>
