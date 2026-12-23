<script lang="ts">
	import type { PageData } from './$types';
	import type { ScreenerRow } from '#lib/gen/ntx/v1/company_pb.js';
	import { Sector } from '#lib/gen/ntx/v1/common_pb.js';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { untrack } from 'svelte';
	import { SvelteSet, SvelteURLSearchParams } from 'svelte/reactivity';
	import { basis, differs, usual, usualDates } from '#lib/as-of.js';
	import Figure from '#lib/components/Figure.svelte';
	import { compareHref, MOST } from '#lib/compare.js';
	import {
		LETTERS,
		missingReasons,
		NO_LETTER,
		passes,
		PRICE_LABELS,
		qualityText,
		readingOrder
	} from '#lib/rating.js';
	import { isLender, sectorNames, symbolList } from '#lib/utils.js';

	let { data }: { data: PageData } = $props();

	// A mutual fund is not a company here, so it has no chip.
	const sectors = Object.entries(sectorNames)
		.map(([value, label]) => ({ value: Number(value), label }))
		.filter((s) => s.value !== Sector.MUTUAL_FUND);

	const lenders = sectors.map((s) => s.value).filter(isLender);

	// Range filters, read from `<key>_min` and `<key>_max`; `value` is the row's figure in the input's unit.
	type Range = {
		key: string;
		label: string;
		unit: string;
		step: string;
		value: (r: ScreenerRow) => number | undefined;
	};
	const ratioRanges: Range[] = [
		{ key: 'pe', label: 'PE', unit: 'x', step: '1', value: (r) => r.pe },
		{ key: 'pb', label: 'PB', unit: 'x', step: '0.1', value: (r) => r.pb },
		{ key: 'eps', label: 'EPS', unit: 'Rs', step: '1', value: (r) => r.eps },
		{ key: 'roe', label: 'ROE', unit: '%', step: '1', value: (r) => r.roe },
		{ key: 'yield', label: 'Dividend yield', unit: '%', step: '0.5', value: (r) => r.yield },
		{
			key: 'cap',
			label: 'Market cap',
			unit: 'Rs cr',
			step: '100',
			value: (r) => (r.marketCap === undefined ? undefined : r.marketCap / 1e7)
		}
	];
	const nplRange: Range = {
		key: 'npl',
		label: 'NPL',
		unit: '%',
		step: '0.5',
		value: (r) => r.nplPercent
	};

	type NumericKey =
		| 'close'
		| 'changePercent'
		| 'pe'
		| 'pb'
		| 'eps'
		| 'roe'
		| 'yield'
		| 'marketCap'
		| 'nplPercent'
		| 'turnover';
	type SortKey = 'symbol' | keyof typeof readingOrder | NumericKey;

	// Column order; `param` is the URL spelling, `desc` the direction a first click sorts by.
	const allColumns: { key: SortKey; param: string; label: string; desc: boolean }[] = [
		{ key: 'symbol', param: 'symbol', label: 'Symbol', desc: false },
		{ key: 'rating', param: 'rating', label: 'Quality', desc: false },
		{ key: 'price', param: 'price', label: 'Price', desc: false },
		{ key: 'checked', param: 'checked', label: 'Checked', desc: true },
		{ key: 'nplPercent', param: 'npl', label: 'NPL', desc: false },
		{ key: 'close', param: 'close', label: 'Close', desc: true },
		{ key: 'changePercent', param: 'change', label: 'Today', desc: true },
		{ key: 'pe', param: 'pe', label: 'PE', desc: false },
		{ key: 'pb', param: 'pb', label: 'PB', desc: false },
		{ key: 'eps', param: 'eps', label: 'EPS', desc: true },
		{ key: 'roe', param: 'roe', label: 'ROE', desc: true },
		{ key: 'yield', param: 'yield', label: 'Yield', desc: true },
		{ key: 'marketCap', param: 'market_cap', label: 'Mkt cap, Rs cr', desc: true },
		{ key: 'turnover', param: 'turnover', label: 'Turnover, Rs cr', desc: true }
	];

	// The URL is the only filter state, so a filter set is a link and back works.
	// A shallow goto leaves page.url on the loaded URL and puts the target in page.shallow.
	let url = $derived(page.shallow?.url ?? page.url);
	let params = $derived(url.searchParams);
	let q = $derived(params.get('q') ?? '');
	let sectorFilter = $derived(
		new SvelteSet((params.get('sector') ?? '').split(',').filter(Boolean).map(Number))
	);
	let allLenders = $derived(lenders.every((v) => sectorFilter.has(v)));
	// The Lenders chip picks four sectors but is one filter.
	let sectorCount = $derived(sectorFilter.size - (allLenders ? lenders.length - 1 : 0));
	let ratingFilter = $derived(params.get('rating') ?? '');
	let priceFilter = $derived(params.get('price') ?? '');
	let sortCol = $derived(
		allColumns.find((c) => c.param === params.get('sort')) ??
			allColumns.find((c) => c.key === 'marketCap')!
	);
	// NPL exists for lenders only, so it shows when every picked sector lends; a URL that filters
	// or sorts by it shows it too, or the list would be narrowed by something out of sight.
	let showNpl = $derived(
		(sectorFilter.size > 0 && [...sectorFilter].every(isLender)) ||
			sortCol.key === 'nplPercent' ||
			!!(bound(nplRange, 'min') || bound(nplRange, 'max'))
	);
	let ranges = $derived(showNpl ? [...ratioRanges, nplRange] : ratioRanges);
	let activeRanges = $derived(ranges.filter((f) => bound(f, 'min') || bound(f, 'max')));
	let columns = $derived(
		allColumns.filter(
			(c) =>
				(c.key !== 'nplPercent' || showNpl) && (c.key !== 'turnover' || sortCol.key === 'turnover')
		)
	);
	let sortDesc = $derived(params.has('dir') ? params.get('dir') === 'desc' : sortCol.desc);
	let hasFilters = $derived(
		!!(q || sectorFilter.size || ratingFilter || priceFilter || activeRanges.length)
	);
	// A link that carries a range opens on it.
	let showFilters = $state(untrack(() => activeRanges.length > 0));
	let filtersButton = $state<HTMLButtonElement>();

	// The button that closes the panel goes away with it, so focus returns to the one that opened it.
	function closeFilters() {
		showFilters = false;
		filtersButton?.focus();
	}

	function bound(f: Range, side: 'min' | 'max'): string {
		return params.get(`${f.key}_${side}`) ?? '';
	}

	function setParams(changes: Record<string, string>) {
		const next = new SvelteURLSearchParams(url.searchParams.toString());
		for (const [k, v] of Object.entries(changes)) {
			if (v) next.set(k, v);
			if (!v) next.delete(k);
		}
		goto(`?${next}`, { replace: true, shallow: true });
	}

	function toggleSector(value: number) {
		const next = new SvelteSet(sectorFilter);
		if (next.has(value)) next.delete(value);
		if (!next.has(value) && !sectorFilter.has(value)) next.add(value);
		setParams({ sector: [...next].join(',') });
	}

	function toggleLenders() {
		const rest = [...sectorFilter].filter((v) => !isLender(v));
		setParams({ sector: (allLenders ? rest : [...lenders, ...rest]).join(',') });
	}

	function sortBy(col: (typeof allColumns)[number]) {
		const desc = col.key === sortCol.key ? !sortDesc : col.desc;
		setParams({ sort: col.param, dir: desc ? 'desc' : 'asc' });
	}

	function clear() {
		goto('?', { replace: true, shallow: true });
	}

	function inRange(value: number | undefined, min: string, max: string): boolean {
		if (!min && !max) return true;
		if (value === undefined) return false;
		if (min && value < Number(min)) return false;
		if (max && value > Number(max)) return false;
		return true;
	}

	let picked = $derived(symbolList(q, data.rows));
	let rows = $derived.by(() => {
		const needle = q.trim().toLowerCase();
		const out = data.rows.filter((r) => {
			if (picked && !picked.found.includes(r.symbol)) return false;
			if (
				!picked &&
				needle &&
				!r.symbol.toLowerCase().includes(needle) &&
				!r.name.toLowerCase().includes(needle)
			)
				return false;
			if (sectorFilter.size && !sectorFilter.has(r.sector)) return false;
			for (const f of ranges)
				if (!inRange(f.value(r), bound(f, 'min'), bound(f, 'max'))) return false;
			return passes(r, ratingFilter, priceFilter);
		});
		const key = sortCol.key;
		const dir = sortDesc ? -1 : 1;
		return out.sort((a, b) => {
			if (key === 'symbol') return dir * a.symbol.localeCompare(b.symbol);
			// Missing values sort last whichever way the column points.
			const av = sortValue(a, key);
			const bv = sortValue(b, key);
			if (av === undefined || bv === undefined)
				return Number(av === undefined) - Number(bv === undefined);
			return dir * (av - bv);
		});
	});

	// Taken from every row, not the filtered ones, so the line above the table stays put while filtering.
	let common = $derived(usualDates(data.rows));
	// Every row, like the line it stands in: a close from an earlier day than the common one.
	let older = $derived(
		data.rows.filter((r) => r.closeDate && r.closeDate < common.closeDate).map((r) => r.symbol)
	);
	// Banks and microfinance get their NPL at different quarters, so this one follows the picked sectors.
	let nplPeriod = $derived(
		usual(
			data.rows
				.filter((r) => !sectorFilter.size || sectorFilter.has(r.sector))
				.map((r) => r.lenderMetricsPeriod)
		)
	);
	function exception(r: ScreenerRow): string {
		const npl = showNpl && r.nplPercent !== undefined && r.lenderMetricsPeriod !== nplPeriod;
		return [
			differs(r, common, r.eps !== undefined),
			npl ? `NPL ${r.lenderMetricsPeriod || 'period not recorded'}` : ''
		]
			.filter(Boolean)
			.join(' · ');
	}

	// The filters in words: "Microfinance, Quality B, PE at most 15x".
	let filterText = $derived(
		[
			picked ? pickedText(picked) : q.trim() && `matching “${q.trim()}”`,
			[
				...(allLenders ? ['Lenders'] : []),
				...[...sectorFilter]
					.filter((v) => !allLenders || !isLender(v))
					.map((v) => sectorNames[v] ?? 'Others')
			].join(' or '),
			ratingFilter &&
				(ratingFilter === NO_LETTER ? 'not enough data for Quality' : `Quality ${ratingFilter}`),
			priceFilter && `price ${priceFilter}`,
			...activeRanges.map(rangeText)
		]
			.filter(Boolean)
			.join(', ')
	);
	function pickedText(p: { found: string[]; unknown: string[] }): string {
		return p.found.join(', ') + (p.unknown.length ? ` (no symbol ${p.unknown.join(', ')})` : '');
	}
	function rangeText(f: Range): string {
		const amount = (v: string) => {
			if (f.unit === 'Rs') return `Rs ${v}`;
			return f.unit === 'Rs cr' ? `Rs ${v} crore` : `${v}${f.unit}`;
		};
		const [min, max] = [bound(f, 'min'), bound(f, 'max')];
		if (min && max) return `${f.label} ${amount(min)} to ${amount(max)}`;
		return min ? `${f.label} at least ${amount(min)}` : `${f.label} at most ${amount(max)}`;
	}

	// A phone row always has these four; NPL and the sorted or filtered figure join when shown.
	const phoneKeys: SortKey[] = ['pe', 'pb', 'roe', 'yield'];
	const onFirstLine: SortKey[] = ['symbol', 'rating', 'price', 'checked', 'close', 'changePercent'];
	const rangeColumn: Record<string, SortKey> = { cap: 'marketCap', npl: 'nplPercent' };
	let phoneColumns = $derived.by(() => {
		const wanted = [
			sortCol.key,
			...(showNpl ? (['nplPercent'] as const) : []),
			...activeRanges.map((f) => rangeColumn[f.key] ?? f.key)
		];
		return allColumns.filter(
			(c) => phoneKeys.includes(c.key) || (wanted.includes(c.key) && !onFirstLine.includes(c.key))
		);
	});
	// A figure from outside the four that sorts the list shares the name's line, which saves a line.
	let besideName = $derived(
		phoneColumns.find((c) => c.key === sortCol.key && !phoneKeys.includes(c.key))
	);

	function sortValue(r: ScreenerRow, key: Exclude<SortKey, 'symbol'>): number | undefined {
		return key in readingOrder
			? readingOrder[key as keyof typeof readingOrder](r)
			: r[key as NumericKey];
	}

	const MISSING = 'not recorded';

	function num(value: number | undefined, digits = 2): string {
		if (value === undefined) return MISSING;
		return value.toLocaleString('en-NP', {
			minimumFractionDigits: digits,
			maximumFractionDigits: digits
		});
	}

	// Green and red carry direction only; a missing or flat change stays muted.
	function tone(value: number | undefined): string {
		if (value === undefined || value === 0) return 'text-muted-foreground';
		return value > 0 ? 'text-positive' : 'text-negative';
	}

	function crore(value: number | undefined, digits = 0): string {
		return value === undefined ? MISSING : num(value / 1e7, digits);
	}

	function cell(r: ScreenerRow, key: SortKey): string {
		if (key === 'symbol') return r.symbol;
		if (key === 'rating') return qualityText(r.rating, r.ratingReason);
		if (key === 'price') return r.priceLabel || (r.priceText ? 'no label' : MISSING);
		if (key === 'checked') return r.ratingCoverage || MISSING;
		if (key === 'close') return num(r.close);
		if (key === 'changePercent')
			return r.changePercent === undefined
				? MISSING
				: `${r.changePercent > 0 ? '+' : ''}${num(r.changePercent)}%`;
		if (key === 'pe' && r.pe === undefined && r.eps !== undefined && r.eps <= 0)
			return r.eps < 0 ? 'none, a loss' : 'none, no profit';
		if (key === 'pe' || key === 'pb') return r[key] === undefined ? MISSING : `${num(r[key], 1)}x`;
		if (key === 'eps') return num(r.eps);
		if (key === 'nplPercent') {
			if (r.nplPercent !== undefined) return `${num(r.nplPercent)}%`;
			return isLender(r.sector) ? MISSING : 'not a lender';
		}
		if (key === 'yield' || key === 'roe')
			return r[key] === undefined ? MISSING : `${num(r[key], 1)}%`;
		if (key === 'marketCap') return crore(r.marketCap);
		return crore(r.turnover, 2);
	}

	const words: SortKey[] = ['rating', 'price', 'checked']; // centred, not lined up as figures

	const inputClass =
		'h-8 rounded-md border border-input bg-background px-2 text-sm tabular-nums placeholder:text-muted-foreground';
	const buttonClass =
		'h-8 rounded-md border border-input bg-background px-3 hover:bg-accent max-sm:px-2';
</script>

<svelte:head>
	<title>Screener · NTX</title>
</svelte:head>

{#snippet figureOf(r: ScreenerRow, col: (typeof allColumns)[number])}
	<span><span class="text-muted-foreground">{col.label}</span> {cell(r, col.key)}</span>
{/snippet}

{#snippet chip(label: string, on: boolean, toggle: () => void, title?: string)}
	<button
		onclick={toggle}
		aria-pressed={on}
		{title}
		class="rounded-full px-2.5 py-1 text-xs transition-colors min-[1360px]:px-1.5 {on
			? 'bg-foreground text-background'
			: 'bg-muted text-muted-foreground hover:bg-accent hover:text-foreground'}"
	>
		{label}
	</button>
{/snippet}

<div class="mx-auto min-h-screen max-w-7xl px-4 py-6">
	<header class="card-report">
		<h1 class="font-serif text-3xl font-medium tracking-tight">Screener</h1>
		<p class="mt-2 max-w-3xl font-serif text-xl leading-snug" aria-live="polite">
			{#if hasFilters}
				{rows.length} of {data.rows.length} companies: {filterText}.
				{#if picked && picked.found.length > 1 && picked.found.length <= MOST}
					<a href={compareHref(picked.found)} class="underline underline-offset-2"
						>Compare side by side</a
					>
				{/if}
			{:else}
				{data.rows.length} companies listed on NEPSE.
			{/if}
		</p>

		<!-- Filters: every control writes the URL -->
		<div class="mt-4 flex flex-col gap-3 text-sm">
			<div class="flex flex-wrap items-center gap-2">
				<input
					type="search"
					placeholder="Name, or NABIL, GBIME"
					aria-label="Search by name or symbol. Separate several symbols with commas or spaces."
					value={q}
					oninput={(e) => setParams({ q: e.currentTarget.value })}
					class="{inputClass} w-full sm:w-56"
				/>
				<select
					value={ratingFilter}
					onchange={(e) => setParams({ rating: e.currentTarget.value })}
					aria-label="Quality"
					class="{inputClass} max-sm:w-36 max-sm:px-1"
				>
					<option value="">Any quality</option>
					{#each LETTERS as letter (letter)}
						<option value={letter}>Quality {letter}</option>
					{/each}
					<option value={NO_LETTER}>Not enough data</option>
				</select>
				<select
					value={priceFilter}
					onchange={(e) => setParams({ price: e.currentTarget.value })}
					aria-label="Price"
					class="{inputClass} max-sm:w-28 max-sm:px-1"
				>
					<option value="">Any price</option>
					{#each PRICE_LABELS as label (label)}
						<option value={label}>Price {label}</option>
					{/each}
				</select>
				<!-- Below 1360px the list has no column heads to sort by. -->
				<span class="flex items-center gap-1 min-[1360px]:hidden">
					<select
						value={sortCol.param}
						onchange={(e) => setParams({ sort: e.currentTarget.value, dir: '' })}
						aria-label="Sort by"
						class="{inputClass} max-sm:w-22 max-sm:px-1"
					>
						{#each allColumns.filter((c) => c.key !== 'nplPercent' || showNpl) as col (col.key)}
							<option value={col.param}>{col.label.split(',')[0]}</option>
						{/each}
					</select>
					<button
						onclick={() => sortBy(sortCol)}
						aria-label={sortDesc
							? 'Descending, switch to ascending'
							: 'Ascending, switch to descending'}
						class="size-8 rounded-md border border-input bg-background hover:bg-accent"
						>{sortDesc ? '▼' : '▲'}</button
					>
				</span>
				<button
					bind:this={filtersButton}
					onclick={() => (showFilters = !showFilters)}
					aria-expanded={showFilters}
					aria-controls="screener-sectors screener-ranges"
					class={buttonClass}
				>
					<span class="min-[1360px]:hidden"
						>Filters{sectorCount + activeRanges.length
							? ` (${sectorCount + activeRanges.length})`
							: ''}</span
					>
					<span class="max-[1360px]:hidden"
						>More filters{activeRanges.length ? ` (${activeRanges.length})` : ''}</span
					>
				</button>
				{#if hasFilters}
					<button
						onclick={clear}
						class="h-8 text-muted-foreground underline underline-offset-2 hover:text-foreground"
					>
						Clear
					</button>
				{/if}
			</div>
			<div
				id="screener-sectors"
				role="group"
				aria-label="Sectors"
				class="flex-wrap gap-1.5 min-[1360px]:flex min-[1360px]:gap-1 {showFilters
					? 'flex'
					: 'hidden'}"
			>
				{@render chip(
					'Lenders',
					allLenders,
					toggleLenders,
					'All four lender sectors. Also shows NPL, their non-performing loans.'
				)}
				{#each sectors as s (s.value)}
					{@render chip(s.label, sectorFilter.has(s.value), () => toggleSector(s.value))}
				{/each}
			</div>
			<div
				id="screener-ranges"
				hidden={!showFilters}
				class="grid grid-cols-2 gap-x-6 gap-y-3 sm:grid-cols-3 lg:grid-cols-6"
			>
				{#each ranges as f (f.key)}
					<fieldset>
						<legend class="mb-1 text-muted-foreground">{f.label}, {f.unit}</legend>
						<div class="flex items-center gap-1">
							<input
								type="number"
								step={f.step}
								placeholder="min"
								aria-label="{f.label} minimum"
								value={bound(f, 'min')}
								oninput={(e) => setParams({ [`${f.key}_min`]: e.currentTarget.value })}
								class="{inputClass} w-full min-w-0"
							/>
							<span class="text-muted-foreground" aria-hidden="true">–</span>
							<input
								type="number"
								step={f.step}
								placeholder="max"
								aria-label="{f.label} maximum"
								value={bound(f, 'max')}
								oninput={(e) => setParams({ [`${f.key}_max`]: e.currentTarget.value })}
								class="{inputClass} w-full min-w-0"
							/>
						</div>
					</fieldset>
				{/each}
			</div>
			{#if showFilters}
				<button onclick={closeFilters} class="{buttonClass} self-start min-[1360px]:hidden">
					Show {rows.length}
					{rows.length === 1 ? 'company' : 'companies'}
				</button>
			{/if}
		</div>
	</header>

	<section class="mt-6 card-report" aria-label="Companies">
		<div class="text-xs text-muted-foreground tabular-nums">
			Close of {common.closeDate || 'not recorded'}. PE, EPS and ROE: {basis(common.period)}, unless
			the row says otherwise.
			{#if older.length}
				{older.length === 1 ? '1 company has' : `${older.length} companies have`} an older close:
				{#each older.slice(0, 3) as symbol, i (symbol)}{i ? ', ' : ''}<a
						href="/company/{symbol}"
						class="underline underline-offset-2 hover:text-foreground">{symbol}</a
					>{/each}{older.length > 3 ? ` and ${older.length - 3} more` : ''}.
			{/if}
			{#if showNpl}
				NPL: {nplPeriod || 'quarter not recorded'}, from Nepal Rastra Bank.
			{/if}
			<details class="inline">
				<summary
					class="inline cursor-pointer underline underline-offset-2 hover:text-foreground [&::-webkit-details-marker]:hidden"
					>How these are worked out</summary
				>
				<p class="mt-2 mb-1 max-w-3xl text-sm">
					PE, EPS and ROE use the last four quarters when all four are filed, otherwise the latest
					filing, annualized. Book value and yield use the latest filing. A row says so when its
					period or close differs from the ones above. {data.ratingScale}
					Checked counts the checks behind the letter that could be judged. Price compares PE and PB with
					the sector's medians and the company's own; each company's page gives the figures.
				</p>
			</details>
		</div>

		<ul class="mt-2 text-sm tabular-nums min-[1360px]:hidden" aria-label="Companies">
			{#each rows as r (r.symbol)}
				{@const own = exception(r)}
				<li class="border-b border-border/50">
					<a
						href="/company/{r.symbol}"
						class="-mx-2 block rounded px-2 py-2 transition-colors hover:bg-accent/40"
					>
						<span class="flex items-baseline gap-2">
							<span class="font-medium">{r.symbol}</span>
							<span class="text-xs"
								><span class={r.rating ? 'text-muted-foreground' : 'sr-only'}>Quality</span>
								{cell(r, 'rating')}</span
							>
							<span class="ml-auto">{cell(r, 'close')}</span>
							<span class="w-16 text-right {tone(r.changePercent)}">{cell(r, 'changePercent')}</span
							>
						</span>
						<span class="flex gap-3 text-xs">
							<span class="min-w-0 flex-1 truncate text-muted-foreground">{r.name}</span>
							{#if besideName}{@render figureOf(r, besideName)}{/if}
						</span>
						<span class="flex flex-wrap gap-x-3 text-xs">
							<span><span class="text-muted-foreground">Price</span> {cell(r, 'price')}</span>
							<span>{cell(r, 'checked')}</span>
							{#each phoneColumns.filter((c) => c !== besideName) as col (col.key)}
								{@render figureOf(r, col)}
							{/each}
							{#if own}<span class="text-muted-foreground">{own}</span>{/if}
						</span>
						{#if missingReasons(r)}
							<span class="block text-xs text-muted-foreground">{missingReasons(r)}</span>
						{/if}
					</a>
				</li>
			{:else}
				<li class="py-12 text-center text-muted-foreground">
					No company matches. <button onclick={clear} class="underline">Clear filters</button>
				</li>
			{/each}
		</ul>

		<!-- Shown only where every column fits, so the head can stick to the window. -->
		<div class="mt-3 hidden min-[1360px]:block">
			<table
				class="w-full text-sm whitespace-nowrap tabular-nums [&_td+td]:pl-2 min-[1440px]:[&_td+td]:pl-3 [&_th+th]:pl-2 min-[1440px]:[&_th+th]:pl-3"
			>
				<thead class="sticky top-0 bg-card text-xs text-muted-foreground">
					<tr class="border-b border-border">
						{#each columns as col (col.key)}
							<th
								class="py-2 align-bottom font-normal whitespace-normal {col.label.includes(',')
									? 'min-w-18'
									: ''} {col.key === 'symbol'
									? 'text-left'
									: words.includes(col.key)
										? 'text-center'
										: 'text-right'}"
								aria-sort={col.key === sortCol.key
									? sortDesc
										? 'descending'
										: 'ascending'
									: undefined}
							>
								<button
									onclick={() => sortBy(col)}
									class="-my-2 -ml-3 py-2 pl-3 hover:text-foreground {col.key === sortCol.key
										? 'text-foreground'
										: ''}"
								>
									{col.label}{#if col.key === sortCol.key}<span aria-hidden="true"
											>&nbsp;{sortDesc ? '▼' : '▲'}</span
										>{/if}
								</button>
							</th>
							{#if col.key === 'symbol'}
								<th class="min-w-28 py-2 text-left align-bottom font-normal">Name</th>
							{/if}
						{/each}
						{#if sectorFilter.size !== 1}
							<th class="py-2 text-left align-bottom font-normal">Sector</th>
						{/if}
					</tr>
				</thead>
				<tbody>
					{#each rows as r (r.symbol)}
						{@const own = exception(r)}
						{@const note = [missingReasons(r), own && `Period or date: ${own}.`]
							.filter(Boolean)
							.join(' ')}
						<tr class="hover:bg-accent/40 {note ? '' : 'border-b border-border/50'}">
							{#each columns as col (col.key)}
								<td
									class="py-1.5 {col.key === 'symbol'
										? 'text-left'
										: words.includes(col.key)
											? 'text-center'
											: 'text-right'} {col.key === 'changePercent' ? tone(r.changePercent) : ''}"
									title={(col.key === 'rating' && r.ratingCapReason) ||
										(col.key === 'price' && r.priceText) ||
										undefined}
								>
									{#if col.key === 'symbol'}
										<a href="/company/{r.symbol}" class="font-medium hover:underline">{r.symbol}</a>
									{:else if (col.key === 'rating' && r.rating) || (col.key === 'price' && r.priceLabel)}
										{cell(r, col.key)}
									{:else if col.key === 'checked' && r.ratingTotal}
										{r.ratingEvaluated} of {r.ratingTotal}
									{:else}
										<Figure text={cell(r, col.key)} />
									{/if}
								</td>
								{#if col.key === 'symbol'}
									<!-- Takes the width the other columns leave, so an added column shortens names first. -->
									<td
										class="w-full max-w-0 min-w-28 truncate py-1.5 text-muted-foreground"
										title={r.name}>{r.name}</td
									>
								{/if}
							{/each}
							{#if sectorFilter.size !== 1}
								<td class="py-1.5 text-muted-foreground">{sectorNames[r.sector] ?? 'Others'}</td>
							{/if}
						</tr>
						{#if note}
							<!-- The reason for a missing letter or price label, and a period or close unlike the rest. -->
							<tr class="border-b border-border/50 text-xs text-muted-foreground">
								<td></td>
								<td colspan={columns.length + 1} class="pb-1.5 whitespace-normal">{note}</td>
							</tr>
						{/if}
					{:else}
						<tr
							><td colspan={columns.length + 2} class="py-12 text-center text-muted-foreground"
								>No company matches. <button onclick={clear} class="underline">Clear filters</button
								></td
							></tr
						>
					{/each}
				</tbody>
			</table>
		</div>
	</section>
</div>
