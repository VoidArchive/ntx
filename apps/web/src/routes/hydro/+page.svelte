<script lang="ts">
	import type { PageData } from './$types';
	import type { Plant } from '#lib/gen/ntx/v1/hydro_pb.js';
	import { PlantState } from '#lib/gen/ntx/v1/hydro_pb.js';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { tick } from 'svelte';
	import { SvelteMap, SvelteSet, SvelteURLSearchParams } from 'svelte/reactivity';
	import Figure from '#lib/components/Figure.svelte';
	import HydroMap from '#lib/components/hydro/HydroMap.svelte';
	import PlantCard from '#lib/components/hydro/PlantCard.svelte';
	import StateMark from '#lib/components/hydro/StateMark.svelte';
	import { basis, differs, usualDates } from '#lib/as-of.js';
	import { qualityText } from '#lib/rating.js';
	import {
		STATE,
		STATES,
		STATUS_LABEL,
		dayText,
		discharge,
		num,
		peText,
		rain,
		stateFromKey
	} from '#lib/hydro.js';

	let { data }: { data: PageData } = $props();

	type Reading = {
		day: string;
		rainMm?: number;
		dischargeM3s?: number;
		rainSource: string;
		dischargeSource: string;
		state: PlantState;
	};

	type SortKey = 'basin' | 'mw' | 'state' | 'pe';
	const columns: { key: SortKey; label: string; desc: boolean }[] = [
		{ key: 'basin', label: 'Basin', desc: false },
		{ key: 'mw', label: 'MW', desc: true },
		{ key: 'state', label: 'River today', desc: true },
		{ key: 'pe', label: 'PE', desc: false }
	];

	// The URL is the only filter state, as on the screener, so a basin and a PE sort are a link.
	// A shallow goto leaves page.url on the loaded URL and puts the target in page.shallow.
	let url = $derived(page.shallow?.url ?? page.url);
	let params = $derived(url.searchParams);
	let basinFilter = $derived(params.get('basin') ?? '');
	let statusFilter = $derived(params.get('status') ?? '');
	let stateFilter = $derived(stateFromKey(params.get('state') ?? ''));
	let sortCol = $derived(columns.find((c) => c.key === params.get('sort')) ?? columns[0]);
	let sortDesc = $derived(params.has('dir') ? params.get('dir') === 'desc' : sortCol.desc);
	let hasFilters = $derived(!!(basinFilter || statusFilter || stateFilter !== undefined));

	function setParams(changes: Record<string, string>) {
		const next = new SvelteURLSearchParams(url.searchParams.toString());
		for (const [k, v] of Object.entries(changes)) {
			if (v) next.set(k, v);
			if (!v) next.delete(k);
		}
		goto(`?${next}`, { replace: true, shallow: true });
	}

	function sortBy(col: (typeof columns)[number]) {
		const desc = col.key === sortCol.key ? !sortDesc : col.desc;
		setParams({ sort: col.key, dir: desc ? 'desc' : 'asc' });
	}

	let rows = $derived.by(() => {
		const out = data.plants.filter((p) => {
			if (basinFilter && p.basin !== basinFilter) return false;
			if (statusFilter && p.status !== statusFilter) return false;
			if (stateFilter !== undefined && p.state !== stateFilter) return false;
			return true;
		});
		const dir = sortDesc ? -1 : 1;
		return out.sort((a, b) => {
			if (sortCol.key === 'basin')
				return dir * (a.basin.localeCompare(b.basin) || a.river.localeCompare(b.river));
			if (sortCol.key === 'mw') return dir * (a.mw - b.mw);
			if (sortCol.key === 'state') return dir * (a.state - b.state) || b.mw - a.mw;
			// Missing PE sorts last whichever way the column points.
			if (a.pe === undefined || b.pe === undefined)
				return Number(a.pe === undefined) - Number(b.pe === undefined);
			return dir * (a.pe - b.pe);
		});
	});

	let hovered = $state<Plant | undefined>();
	// The pinned plant is in the URL like every other state here, so a plant is a link.
	let selected = $derived(data.plants.find((p) => String(p.id) === params.get('plant')));
	let active = $derived(selected ?? hovered);
	// Readings by plant, shared by the card and the ▸ rows.
	const readings = new SvelteMap<bigint, Reading[] | 'loading' | 'failed'>();

	async function load(p: Plant) {
		if (readings.has(p.id)) return;
		readings.set(p.id, 'loading');
		try {
			const res = await fetch(`/hydro/readings/${p.id}`);
			if (!res.ok) throw new Error(res.statusText);
			readings.set(p.id, (await res.json()) as Reading[]);
		} catch {
			readings.set(p.id, 'failed');
		}
	}

	// A sweep across the map should not fetch for every dot it crosses.
	$effect(() => {
		const p = active;
		if (!p || readings.has(p.id)) return;
		const t = setTimeout(() => load(p), 250);
		return () => clearTimeout(t);
	});

	// The list row the open card came from; closing the card goes back to it.
	let fromRow = $state<bigint | undefined>();
	// On a phone that row holds the card, until "Show on map" moves it under the map.
	let inRow = $state(false);

	function select(p: Plant | undefined) {
		inRow = false;
		fromRow = undefined;
		setParams({ plant: p ? String(p.id) : '' });
	}
	function openRow(p: Plant, here: boolean) {
		if (selected?.id === p.id && inRow === here) return closeCard();
		select(p);
		fromRow = p.id;
		inRow = here;
	}
	async function showOnMap() {
		inRow = false;
		await tick();
		document.getElementById('hydro-map')?.scrollIntoView({ block: 'start' });
	}
	async function closeCard() {
		const row = fromRow;
		select(undefined);
		if (row === undefined) return;
		await tick();
		// The row is in the phone list and in the table; focus the one on screen.
		const el = [...document.querySelectorAll<HTMLElement>(`[data-plant="${row}"]`)].find(
			(e) => e.offsetParent
		);
		el?.focus({ preventScroll: true });
		el?.scrollIntoView({ block: 'nearest' });
	}

	const open = new SvelteSet<bigint>();
	function toggle(p: Plant) {
		if (open.has(p.id)) open.delete(p.id);
		else {
			open.add(p.id);
			load(p);
		}
	}

	let basinsWithPlants = $derived(data.basins.filter((b) => b.plantCount > 0));
	// The worker reads every plant on one morning, so the day belongs in the header, not in each row.
	let readingDay = $derived.by(() => {
		const days = new Set(data.plants.map((p) => p.latest?.day).filter(Boolean));
		return days.size === 1 ? [...days][0] : '';
	});
	// The filters answered in words. No match is an answer too, not a count of zero.
	let answer = $derived.by(() => {
		if (rows.length) return `${rows.length} of ${data.plants.length} plants.`;
		const plant =
			(statusFilter === 'operating' ? 'operating plant' : 'plant') +
			(statusFilter === 'under_construction' ? ' under construction' : '') +
			(basinFilter ? ` in ${basinFilter}` : '');
		if (stateFilter === undefined) return `No ${plant} is on this list.`;
		const day = readingDay ? `on ${dayText(readingDay)}` : 'in the latest reading';
		if (stateFilter === PlantState.HEAVY_RAIN)
			return `No ${plant} had 50 mm of rain or more ${day}.`;
		if (stateFilter === PlantState.HIGH_DISCHARGE)
			return `No ${plant} is above its high-discharge line ${day}.`;
		return `No ${plant} is ${STATE[stateFilter].label} ${day}.`;
	});
	// Likewise the close and the filing behind PE: said once above the list, then only where a row differs.
	let common = $derived(usualDates(data.plants));
	const exception = (p: Plant) => differs(p, common, p.pe !== undefined);
	let lastRun = $derived(data.lastRun ? `${data.lastRun} UTC` : 'not yet');
	const thClass = 'py-2 font-normal';
</script>

<svelte:head>
	<title>Hydro · NTX</title>
</svelte:head>

{#snippet card(p: Plant, pinned: boolean)}
	<PlantCard plant={p} readings={readings.get(p.id)} {pinned} onClose={closeCard} />
{/snippet}

<div class="mx-auto min-h-screen max-w-7xl px-4 py-6">
	<header class="card-report">
		<h1 class="font-serif text-3xl font-medium tracking-tight">Hydro</h1>
		<!-- 1. The sentence first, as on every page. -->
		<p class="mt-3 max-w-3xl font-serif text-xl leading-snug">{data.opening}</p>

		<!-- Basin states double as the basin filter; on a phone they stand in for the map. -->
		<ul class="mt-5 flex flex-wrap gap-1.5 text-xs" aria-label="Basins">
			{#each basinsWithPlants as b (b.name)}
				{@const s = STATE[b.state]}
				<li>
					<button
						onclick={() => setParams({ basin: basinFilter === b.name ? '' : b.name })}
						aria-pressed={basinFilter === b.name}
						class="rounded-full px-2.5 py-1 transition-colors {basinFilter === b.name
							? 'bg-foreground text-background'
							: 'bg-muted text-muted-foreground hover:bg-accent hover:text-foreground'}"
					>
						<span aria-hidden="true" style={basinFilter === b.name ? '' : `color: ${s.color}`}
							>{s.glyph}</span
						>
						{b.name} · {s.label} · {b.plantCount}
					</button>
				</li>
			{/each}
		</ul>
		<div class="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
			<label class="flex items-center gap-1">
				Status
				<select
					value={statusFilter}
					onchange={(e) => setParams({ status: e.currentTarget.value })}
					class="h-8 rounded-md border border-input bg-background px-2 text-sm"
				>
					<option value="">any</option>
					<option value="operating">operating</option>
					<option value="under_construction">under construction</option>
				</select>
			</label>
			<label class="flex items-center gap-1">
				River today
				<select
					value={stateFilter === undefined ? '' : STATE[stateFilter].key}
					onchange={(e) => setParams({ state: e.currentTarget.value })}
					class="h-8 rounded-md border border-input bg-background px-2 text-sm"
				>
					<option value="">any</option>
					{#each STATES as s (s)}
						<option value={STATE[s].key}>{STATE[s].label}</option>
					{/each}
				</select>
			</label>
			{#if hasFilters}
				<button
					onclick={() => goto('?', { replace: true, shallow: true })}
					class="text-muted-foreground underline underline-offset-2 hover:text-foreground"
					>Clear</button
				>
			{/if}
		</div>
		{#if hasFilters}<p class="mt-3 text-sm" aria-live="polite">{answer}</p>{/if}
	</header>

	<div class="mt-6 flex flex-col gap-6">
		<!-- 2. Map: above the list; hover on a desktop, tap on a phone, where a basin pick is also the zoom. -->
		<section class="card-report" aria-label="Map">
			<HydroMap
				plants={data.plants}
				basins={data.basins}
				{basinFilter}
				shown={hasFilters ? new Set(rows.map((p) => p.id)) : undefined}
				{selected}
				{hovered}
				onBasin={(name) => setParams({ basin: name })}
				onHover={(p) => (hovered = p)}
				onSelect={(p) => (p ? select(p) : closeCard())}
				cardBelow={!inRow}
				{card}
			/>
			<p class="mt-2 hidden text-sm text-muted-foreground lg:block">
				Hover a dot for the plant and its weather. Click it, or a plant in the list, to keep the
				card open. Click a river to filter the list by its basin.
			</p>
			<p class="mt-2 text-sm text-muted-foreground lg:hidden">
				Tap a dot for the plant and its weather. Tap a river, or a basin above, to zoom to it and
				filter the list. Tap it again to zoom out.
			</p>
		</section>

		<!-- 3. Plant list: the keyboard surface. -->
		<section class="card-report" aria-label="Plants">
			<div class="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
				<label class="flex items-center gap-1 lg:hidden">
					Sort
					<select
						value={sortCol.key}
						onchange={(e) =>
							sortBy(columns.find((c) => c.key === e.currentTarget.value) ?? columns[0])}
						class="h-8 rounded-md border border-input bg-background px-2 text-sm"
					>
						{#each columns as col (col.key)}
							<option value={col.key}>{col.label}</option>
						{/each}
					</select>
				</label>
				{#if rows.length}
					<span class="text-xs text-muted-foreground tabular-nums"
						>{rows.length} of {data.plants.length} plants</span
					>
				{/if}
			</div>

			<p class="mt-3 text-xs text-muted-foreground tabular-nums">
				Close of {common.closeDate || 'not recorded'}. PE: {basis(common.period)}, unless the row
				says otherwise.
			</p>

			<ul class="mt-3 text-sm lg:hidden" aria-label="Plants">
				{#each rows as p, i (p.id)}
					{#if sortCol.key === 'basin' && rows[i - 1]?.basin !== p.basin}
						{@const b = data.basins.find((x) => x.name === p.basin)}
						<li class="-mx-2 rounded bg-muted/30 px-2 py-1.5 text-xs font-medium">
							{p.basin}
							{#if b}
								<span class="font-normal text-muted-foreground">
									· {b.plantCount}
									{b.plantCount === 1 ? 'plant' : 'plants'}
									<span class="ml-3"><StateMark state={b.state} /></span>
								</span>
							{/if}
						</li>
					{/if}
					<li class="border-b border-border/50">
						<button
							onclick={() => openRow(p, true)}
							data-plant={p.id}
							aria-expanded={selected?.id === p.id && inRow}
							class="-mx-2 flex w-[calc(100%+1rem)] items-start justify-between gap-3 rounded px-2 py-2.5 text-left {selected?.id ===
							p.id
								? 'bg-muted/50'
								: ''}"
						>
							<span class="min-w-0">
								<span class="block font-medium">
									{p.plant}
									{#if p.status !== 'operating'}
										<span class="text-xs font-normal text-muted-foreground">
											({STATUS_LABEL[p.status]})</span
										>{/if}
								</span>
								<span class="block truncate text-xs text-muted-foreground">
									<span class="font-serif font-medium text-foreground">{p.symbol}</span>
									· {p.river} · {num(p.mw, 2)} MW
								</span>
								<span class="block text-xs">
									<StateMark state={p.state} stale={p.stale} />
									{#if p.latest}
										<span class="text-muted-foreground">
											· {rain(p.latest.rainMm)} · {discharge(p, p.latest.dischargeM3s)}</span
										>
									{:else}
										<span class="text-muted-foreground">· not recorded</span>
									{/if}
								</span>
								{#if exception(p)}
									<span class="block text-xs text-muted-foreground">{exception(p)}</span>
								{/if}
								<span class="block text-xs text-muted-foreground">
									Quality: {qualityText(p.rating, p.ratingReason)} · Price: {p.priceLabel ||
										'no label'}{#if p.ratingReason}<span class="block">{p.ratingReason}</span>{/if}
								</span>
							</span>
							<span class="shrink-0 text-right text-xs text-muted-foreground tabular-nums">
								<span class="block text-sm text-foreground">{num(p.close, 2)}</span>
								PE {peText(p)}
							</span>
						</button>
						{#if inRow && selected?.id === p.id}
							<div class="pb-3">
								<PlantCard
									plant={p}
									readings={readings.get(p.id)}
									pinned
									onClose={closeCard}
									onShowOnMap={showOnMap}
								/>
							</div>
						{/if}
					</li>
				{:else}
					<li class="py-12 text-center text-muted-foreground">
						{answer}
						<button onclick={() => goto('?', { replace: true, shallow: true })} class="underline"
							>Clear filters</button
						>
					</li>
				{/each}
			</ul>

			<div class="table-scroll mt-3 hidden lg:block">
				<table class="w-full text-sm whitespace-nowrap tabular-nums [&_td+td]:pl-3 [&_th+th]:pl-3">
					<!-- The header stays while 141 rows scroll; the plant stays while a phone scrolls sideways. -->
					<!-- Sticky against the scrolling wrapper, so top is 0 on every screen. -->
					<thead class="sticky top-0 z-10 bg-card text-xs text-muted-foreground">
						<tr class="border-b border-border">
							<th class="{thClass} sticky left-0 bg-card text-left">Plant</th>
							<th class="{thClass} text-left">Symbol</th>
							<th class="{thClass} text-left">River</th>
							{#each columns as col (col.key)}
								<th
									class="{thClass} {col.key === 'mw' || col.key === 'pe'
										? 'text-right'
										: 'text-left'}"
									aria-sort={col.key === sortCol.key
										? sortDesc
											? 'descending'
											: 'ascending'
										: undefined}
								>
									<button
										onclick={() => sortBy(col)}
										class="hover:text-foreground {col.key === sortCol.key ? 'text-foreground' : ''}"
									>
										{col.key === 'state'
											? `River today${readingDay ? ` (${dayText(readingDay)})` : ''}`
											: col.label}{#if col.key === sortCol.key}
											<span aria-hidden="true">{sortDesc ? ' ▼' : ' ▲'}</span>{/if}
									</button>
								</th>
								{#if col.key === 'state'}
									<th class="{thClass} text-right">Close</th>
								{/if}
								{#if col.key === 'pe'}
									<th class="{thClass} text-left">Quality</th>
									<th class="{thClass} text-left">Price</th>
								{/if}
							{/each}
						</tr>
					</thead>
					<tbody>
						{#each rows as p, i (p.id)}
							{@const own = exception(p)}
							{@const note = [p.ratingReason, own && `Period or date: ${own}.`]
								.filter(Boolean)
								.join(' ')}
							{@const days = open.has(p.id) ? readings.get(p.id) : undefined}
							{#if sortCol.key === 'basin' && rows[i - 1]?.basin !== p.basin}
								{@const b = data.basins.find((x) => x.name === p.basin)}
								<!-- Sorted by basin, each basin opens with its state and count, the same line as its chip. -->
								<tr class="border-b border-border bg-muted/30">
									<!-- A full-width cell cannot stick, so its label does, at the Plant column's edge. -->
									<th colspan="10" class="py-1.5 text-left text-xs font-medium">
										<span class="sticky left-6 inline-block sm:left-0">
											{p.basin}
											{#if b}
												<span class="font-normal text-muted-foreground">
													· {b.plantCount}
													{b.plantCount === 1 ? 'plant' : 'plants'}
													<span class="ml-3"><StateMark state={b.state} /></span>
												</span>
											{/if}
										</span>
									</th>
								</tr>
							{/if}
							<tr
								class="hover:bg-accent/40 {note ? '' : 'border-b border-border/50'} {active?.id ===
								p.id
									? 'bg-muted/50'
									: ''}"
								onmouseenter={() => (hovered = p)}
								onmouseleave={() => (hovered = undefined)}
							>
								<td
									class="sticky left-0 py-1.5 font-medium {active?.id === p.id
										? 'bg-muted'
										: 'bg-card'}"
								>
									<button
										onclick={() => toggle(p)}
										aria-expanded={open.has(p.id)}
										aria-label="Last seven days for {p.plant}"
										class="w-4 text-muted-foreground hover:text-foreground"
										>{open.has(p.id) ? '▾' : '▸'}</button
									>
									<!-- The name is the way to the map: it pins the plant and scrolls to it. -->
									<button
										onclick={() => {
											openRow(p, false);
											document.getElementById('hydro-map')?.scrollIntoView({ block: 'nearest' });
										}}
										data-plant={p.id}
										aria-pressed={selected?.id === p.id}
										title={p.plant}
										class="inline-block max-w-40 truncate align-bottom hover:underline"
										>{p.plant}</button
									>{#if p.status !== 'operating'}
										<span class="text-xs font-normal text-muted-foreground">
											({STATUS_LABEL[p.status]})</span
										>{/if}
								</td>
								<td class="py-1.5">
									<a
										href="/company/{p.symbol}"
										class="font-serif font-medium hover:underline"
										title={p.companyName}>{p.symbol}</a
									>
								</td>
								<td class="max-w-28 truncate py-1.5 text-muted-foreground" title={p.river}
									>{p.river}</td
								>
								<td class="py-1.5">{p.basin}</td>
								<td class="py-1.5 text-right">{num(p.mw, 2)}</td>
								<!-- State, then the day's figures; the day only when it is not the shared one. -->
								<td class="py-1.5 {p.dischargeNote ? 'whitespace-normal' : ''}">
									<StateMark state={p.state} stale={p.stale} />
									{#if p.latest}
										<span class="text-xs text-muted-foreground">
											· {rain(p.latest.rainMm)} · {discharge(
												p,
												p.latest.dischargeM3s
											)}{#if p.latest.day !== readingDay}
												· {p.latest.day}{/if}
										</span>
									{:else}
										<span class="text-xs text-muted-foreground">· not recorded</span>
									{/if}
								</td>
								<td class="py-1.5 text-right"><Figure text={num(p.close, 2)} /></td>
								<td class="py-1.5 text-right"><Figure text={peText(p)} /></td>
								<td class="py-1.5"
									>{#if p.rating}{p.rating}{:else}<Figure
											text={qualityText(p.rating, p.ratingReason)}
										/>{/if}</td
								>
								<td class="py-1.5"
									>{#if p.priceLabel}{p.priceLabel}{:else}<Figure text="no label" />{/if}</td
								>
							</tr>
							{#if note}
								<tr class="border-b border-border/50 text-xs text-muted-foreground">
									<td colspan="10" class="pb-1.5 pl-5 whitespace-normal">{note}</td>
								</tr>
							{/if}
							{#if days}
								<tr class="border-b border-border/50 bg-muted/20">
									<td colspan="10" class="py-2 pr-3 pl-7">
										{#if days === 'loading'}
											<span class="text-xs text-muted-foreground">Loading…</span>
										{:else if days === 'failed'}
											<span class="text-xs text-muted-foreground"
												>Readings could not be loaded.</span
											>
										{:else if days.length === 0}
											<span class="text-xs text-muted-foreground"
												>No readings recorded for this plant.</span
											>
										{:else}
											<!-- 4. Seven days, newest first, a source beside each figure. -->
											<table class="text-xs [&_td+td]:pl-4 [&_th+th]:pl-4">
												<thead class="text-muted-foreground">
													<tr>
														<th class="text-left font-normal">Day</th>
														<th class="text-right font-normal">Rain, mm</th>
														<th class="text-left font-normal">Source</th>
														<th class="text-right font-normal">Modelled discharge, m³/s</th>
														<th class="text-left font-normal">Source</th>
														<th class="text-left font-normal">River</th>
													</tr>
												</thead>
												<tbody>
													{#each days as r (r.day)}
														<tr>
															<td>{r.day}</td>
															<td class="text-right"><Figure text={num(r.rainMm)} /></td>
															<td class="text-muted-foreground">{r.rainSource || 'not recorded'}</td
															>
															<td class="text-right"
																><Figure
																	text={p.dischargeNote ? 'not usable' : num(r.dischargeM3s)}
																/></td
															>
															<td class="text-muted-foreground"
																>{r.dischargeSource ||
																	(p.dischargeNote ? 'see below' : 'not recorded')}</td
															>
															<td><StateMark state={r.state} /></td>
														</tr>
													{/each}
												</tbody>
											</table>
											{#if p.threshold}
												<p class="mt-1 text-xs text-muted-foreground">{p.threshold}</p>
											{/if}
										{/if}
									</td>
								</tr>
							{/if}
						{:else}
							<tr>
								<td colspan="10" class="py-12 text-center text-muted-foreground">
									{answer}
									<button
										onclick={() => goto('?', { replace: true, shallow: true })}
										class="underline">Clear filters</button
									>
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		</section>
	</div>

	<!-- 5. The rules, as the API states them, and where every figure comes from. -->
	<footer class="mt-6 card-report text-xs text-muted-foreground">
		<h2 class="font-serif text-lg font-medium text-foreground">Rules and data</h2>
		<ul class="mt-2 space-y-1">
			{#each data.rules as rule (rule.name)}
				<li><span class="font-medium text-foreground">{rule.name}.</span> {rule.text}</li>
			{/each}
		</ul>
		<p class="mt-3 tabular-nums">
			Last weather run {lastRun} · plants from the
			<a
				href="https://www.doed.gov.np/pages/powerplantsmorethan1"
				class="underline underline-offset-2">DoED licence tables</a
			>, reviewed by hand, one source URL per row · weather by
			<a href="https://open-meteo.com/" class="underline underline-offset-2">Open-Meteo</a>
			(CC BY 4.0) · outline by
			<a href="https://www.geoboundaries.org" class="underline underline-offset-2">geoBoundaries</a>
			(CC BY 4.0) · rivers from
			<a href="https://www.hydrosheds.org" class="underline underline-offset-2"
				>HydroRIVERS, HydroSHEDS</a
			>
			· rain threshold from the
			<a href="https://www.dhm.gov.np" class="underline underline-offset-2"
				>Department of Hydrology and Meteorology</a
			>.
		</p>
	</footer>
</div>
