<script lang="ts">
	import { tick } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { enhance, type SubmitFunction } from '$app/forms';
	import { usual } from '#lib/as-of.js';
	import { Button, buttonVariants } from '#lib/components/ui/button/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import type { Candidate, Gate, Holding } from '#lib/gen/ntx/v1/portfolio_pb.js';
	import { HoldingStatus, TransactionKind } from '#lib/gen/ntx/v1/portfolio_pb.js';
	import Figure from '#lib/components/Figure.svelte';
	import ActionForm from '#lib/components/portfolio/ActionForm.svelte';
	import GoalChart from '#lib/components/charts/GoalChart.svelte';
	import BankMetricForm from '#lib/components/portfolio/BankMetricForm.svelte';
	import CapBars from '#lib/components/portfolio/CapBars.svelte';
	import ConfirmRemove from '#lib/components/portfolio/ConfirmRemove.svelte';
	import GatePeriod from '#lib/components/portfolio/GatePeriod.svelte';
	import Gates from '#lib/components/portfolio/Gates.svelte';
	import {
		VERDICT,
		bySource,
		byVerdict,
		figure,
		isEvent,
		verdictOf
	} from '#lib/components/portfolio/gates.js';
	import type { ActionData, PageData } from './$types';

	let { data, form }: { data: PageData; form: ActionData } = $props();

	const statuses = [
		{ value: HoldingStatus.BUILD, label: 'Build' },
		{ value: HoldingStatus.HOLD, label: 'Hold' },
		{ value: HoldingStatus.FROZEN, label: 'Frozen' }
	];
	const statusLabel = new Map(statuses.map((s) => [s.value, s.label]));

	// Past-tense labels: the words that recommend have no place on the page.
	const kinds = [
		{ value: TransactionKind.BUY, label: 'Bought' },
		{ value: TransactionKind.SELL, label: 'Sold' },
		{ value: TransactionKind.BONUS, label: 'Bonus' },
		{ value: TransactionKind.RIGHTS, label: 'Rights' },
		{ value: TransactionKind.IPO, label: 'IPO' }
	];
	const kindLabel = new Map(kinds.map((k) => [k.value, k.label]));
	const kindNoun = new Map([
		[TransactionKind.BUY, 'purchase'],
		[TransactionKind.SELL, 'sale'],
		[TransactionKind.BONUS, 'bonus'],
		[TransactionKind.RIGHTS, 'rights purchase'],
		[TransactionKind.IPO, 'IPO allotment']
	]);

	const field = 'h-8 rounded-md border border-input bg-background px-2 text-sm';
	const button = 'h-8 rounded-md border border-input bg-background px-3 text-sm hover:bg-accent';
	const table = 'w-full text-sm whitespace-nowrap tabular-nums sm:[&_td+td]:pl-3 [&_th+th]:pl-3';
	const th = 'py-2 font-normal';
	const summary =
		'cursor-pointer font-serif text-xl marker:text-muted-foreground [&::-webkit-details-marker]:hidden';

	const today = new Date().toISOString().slice(0, 10);
	const rs = (v: number, digits = 2) =>
		v.toLocaleString('en-NP', { minimumFractionDigits: digits, maximumFractionDigits: digits });
	const n = (v: bigint | number) => Number(v).toLocaleString('en-NP');
	const lakh = (v: number) => (v >= 1e5 ? `${(v / 1e5).toFixed(2)} lakh` : rs(v, 0));
	// "+Rs 5,300" or "-Rs 5,300": the sign as well as the colour says which way it went.
	const signed = (v: number) => {
		const whole = Math.round(v);
		return `${whole > 0 ? '+' : whole < 0 ? '-' : ''}Rs ${rs(Math.abs(whole), 0)}`;
	};
	const percent = (v: number) => `${v >= 0.05 ? '+' : ''}${rs(v, 1)}%`;
	const tone = (v: number) =>
		Math.round(v) > 0 ? 'text-positive' : Math.round(v) < 0 ? 'text-negative' : '';

	function href(h: Holding) {
		return h.isFund ? `/mutual-funds/${h.symbol}` : `/company/${h.symbol}`;
	}
	// The date a row must print itself: a fund's NAV month, or a close from another day than the line above.
	function ownDate(h: Holding | undefined) {
		if (!h || h.close === undefined) return '';
		if (h.isFund)
			return data.navDates?.[h.symbol] ? `NAV, ${data.navDates[h.symbol]}` : 'date not recorded';
		return h.closeDay === closeDay ? '' : h.closeDay || 'date not recorded';
	}
	const frozenWhy = (h: Holding) =>
		h.status === HoldingStatus.FROZEN && h.frozenReason
			? `${h.frozenReason}${h.reviewDate ? `, review ${h.reviewDate}` : ''}`
			: '';
	// The quarter the lender rules speak of, to prefill the form.
	function wanted(c: Candidate) {
		const [quarter, fiscalYear] = c.metricsPeriod.split(' ');
		return fiscalYear ? { quarter, fiscalYear } : {};
	}

	let editing = $state<string | undefined>();
	let entering = $state<string | undefined>();
	let lookup = $state('');
	let selected = $derived(data.portfolio?.holdings.find((h) => h.symbol === editing));
	let detailHeading = $state<HTMLElement | undefined>();
	function open(symbol: string) {
		if (unsaved()) leaving = { to: symbol };
		else show(symbol);
	}
	function close() {
		if (unsaved()) leaving = {};
		else hide();
	}
	async function show(symbol: string) {
		editing = symbol;
		await tick();
		detailHeading?.focus({ preventScroll: true });
		detailHeading?.closest('section')?.scrollIntoView();
	}
	async function hide() {
		const symbol = editing;
		editing = undefined;
		await tick();
		// The row is in the phone list and in the table; focus the one on screen.
		[...document.querySelectorAll<HTMLElement>(`[data-open="${symbol}"]`)]
			.find((el) => el.offsetParent)
			?.focus();
	}

	// The open card's forms with typed text not yet stored; opening another holding would drop it.
	const edited = new SvelteSet<HTMLFormElement>();
	const unsaved = () => [...edited].some((f) => f.isConnected);
	const markEdited = (e: Event) => {
		const f = (e.target as HTMLInputElement).form;
		if (f) edited.add(f);
	};
	let leaving = $state<{ to?: string } | undefined>();
	function discard() {
		const to = leaving?.to;
		leaving = undefined;
		edited.clear();
		if (to) show(to);
		else hide();
	}

	// A form that shows stored values keeps them after a save: a reset would empty it, and the next
	// save would then write the blanks.
	let saved = $state('');
	const stored = (name: string) => (_: FormData, form: HTMLFormElement) => {
		edited.delete(form);
		saved = name;
	};
	let adding = $state(false);
	function added(data: FormData) {
		adding = false;
		open(String(data.get('symbol')).trim().toUpperCase());
	}

	// Both steps below destroy rows, so each names them first.
	let removing = $state(false);
	let importing = $state(false);
	let lossError = $state('');
	const submitLoss: SubmitFunction = () => {
		lossError = '';
		return async ({ result, update }) => {
			if (result.type === 'failure') {
				lossError = String(result.data?.message ?? 'Not saved.');
				return;
			}
			if (result.type === 'success') removing = importing = false;
			await update();
		};
	};
	let importForm = $state<HTMLFormElement | undefined>();
	let files = $state<FileList | undefined>();
	const count = (v: number, noun: string) => (v ? [`${v} ${noun}${v === 1 ? '' : 's'}`] : []);
	const rowsOf = (list: Holding[]) => [
		...count(list.flatMap((h) => h.transactions).length, 'transaction'),
		...count(list.flatMap((h) => h.notes).length, 'note'),
		...count(list.flatMap((h) => h.gates).length, 'gate')
	];
	const sentenceList = new Intl.ListFormat('en-GB', { type: 'conjunction' });
	// Every gate across holdings, Triggered and Needs data first; event gates last with their tick date.
	let gates = $derived(
		(data.portfolio?.holdings ?? []).flatMap((h) => h.gates).sort(byVerdict) as Gate[]
	);
	let triggered = $derived(gates.filter((g) => g.verdict === 'triggered'));
	let gatesNeeding = $derived(gates.filter((g) => g.verdict === 'needs data'));
	let caps = $derived([...(data.portfolio?.caps ?? [])].sort(byVerdict));
	let capsOver = $derived(caps.filter((c) => c.verdict === 'triggered'));
	let rules = $derived(data.portfolio?.rules);
	let sheet = $derived(data.portfolio?.orderSheet);
	let goal = $derived(data.portfolio?.goal);
	let calendar = $derived(data.portfolio?.calendar ?? []);
	let nextDate = $derived(calendar.find((e) => !e.overdue));
	let candidates = $derived(data.portfolio?.candidates ?? []);
	// Every listed company is among the candidates, so this is the market's last close.
	let closeDay = $derived(
		usual([...candidates, ...(data.portfolio?.holdings ?? [])].map((x) => x.closeDay))
	);
	let passes = $derived(candidates.filter((c) => c.verdict === 'passes'));
	let needing = $derived(candidates.filter((c) => c.verdict === 'needs data'));
	let away = $derived(
		candidates.filter(
			(c) => c.verdict === 'turned away' && c.symbol.includes(lookup.trim().toUpperCase())
		)
	);
	let numberRules = $derived<[string, string, number][][]>(
		rules
			? [
					[
						['soft_cap_percent', 'Soft cap %', rules.softCapPercent],
						['hard_cap_percent', 'Hard cap %', rules.hardCapPercent],
						['sector_cap_percent', 'Sector cap %', rules.sectorCapPercent],
						['max_positions', 'Max positions', rules.maxPositions]
					],
					[
						['min_entry_rs', 'Minimum entry (Rs)', rules.minEntryRs],
						[
							'max_pe_to_sector_median',
							'PE at most, times the sector median',
							rules.maxPeToSectorMedian
						]
					],
					[
						['npl_ceiling_percent', 'NPL ceiling %', rules.nplCeilingPercent],
						['car_floor_percent', 'CAR floor %', rules.carFloorPercent]
					],
					[
						['goal_rs', 'Goal (Rs)', rules.goalRs],
						['monthly_budget_rs', 'Monthly budget (Rs)', rules.monthlyBudgetRs],
						['fund_sip_rs', 'Fund SIP (Rs)', rules.fundSipRs],
						['multiplier_below_median', 'Multiplier below the median', rules.multiplierBelowMedian],
						[
							'multiplier_bottom_quarter',
							'Multiplier in the bottom quarter',
							rules.multiplierBottomQuarter
						]
					]
				]
			: []
	);
	const ruleGroups = ['Caps', 'Candidates', 'Lenders', 'Goal and budget'];
</script>

<svelte:head>
	<title>Portfolio · NTX</title>
</svelte:head>

{#snippet closeLine(more = '')}
	<p class="mt-3 text-xs text-muted-foreground tabular-nums">
		Close of {closeDay || 'not recorded'}, unless the row says otherwise.{more}
	</p>
{/snippet}

{#snippet savedNote(name: string)}
	<span role="status" class="text-sm text-muted-foreground">{saved === name ? 'Saved' : ''}</span>
{/snippet}

<!-- Below sm the order sheet has no head, so each figure carries its column's name. -->
{#snippet phoneLabel(text: string)}<span class="text-muted-foreground sm:hidden">{text}&nbsp;</span
	>{/snippet}

{#snippet openButton(symbol: string)}
	<button
		type="button"
		data-open={symbol}
		aria-expanded={editing === symbol}
		aria-label="{editing === symbol ? 'Close' : 'Open'} {symbol}"
		class="rounded-md border border-input bg-background px-2 py-1 text-xs hover:bg-accent"
		onclick={() => (editing === symbol ? close() : open(symbol))}
		>{editing === symbol ? 'Close' : 'Open'}</button
	>
{/snippet}

{#snippet holdingForm(h: Holding | undefined)}
	<ActionForm
		action="?/holding"
		reset={!h}
		onSaved={h ? stored('holding') : added}
		onHeld={open}
		oninput={() => (saved = '')}
		class="mt-3 grid gap-3 text-sm sm:grid-cols-2 lg:grid-cols-4"
	>
		{#if !h}<input type="hidden" name="create" value="1" />{/if}
		<label class="flex flex-col gap-1">
			Symbol
			<input
				name="symbol"
				required
				value={h?.symbol ?? ''}
				readonly={!!h}
				class="{field} uppercase"
			/>
		</label>
		<label class="flex flex-col gap-1">
			Status
			<select name="status" value={h?.status ?? HoldingStatus.HOLD} class={field}>
				{#each statuses as s (s.value)}<option value={s.value}>{s.label}</option>{/each}
			</select>
		</label>
		<label class="flex flex-col gap-1">
			Shares to build to
			<input
				type="number"
				name="target_shares"
				min="0"
				step="1"
				required
				value={Number(h?.targetShares ?? 0)}
				class={field}
			/>
		</label>
		<label class="flex flex-col gap-1">
			Monthly allocation %
			<input
				type="number"
				name="allocation_percent"
				min="0"
				max="100"
				step="1"
				required
				value={h?.allocationPercent ?? 0}
				class={field}
			/>
		</label>
		<label class="flex flex-col gap-1">
			Carry (Rs)
			<input
				type="number"
				name="carry_rs"
				min="0"
				step="1"
				required
				value={h?.carryRs ?? 0}
				class={field}
			/>
		</label>
		<label class="flex flex-col gap-1">
			Review date
			<input type="date" name="review_date" value={h?.reviewDate ?? ''} class={field} />
		</label>
		<label class="flex flex-col gap-1 sm:col-span-2">
			Frozen because
			<input name="frozen_reason" value={h?.frozenReason ?? ''} class={field} />
		</label>
		<label class="flex flex-col gap-1 sm:col-span-2 lg:col-span-4">
			Thesis
			<textarea
				name="thesis"
				rows="2"
				class="rounded-md border border-input bg-background px-2 py-1 text-sm"
				>{h?.thesis ?? ''}</textarea
			>
		</label>
		{#if h}
			<label class="flex items-center gap-2">
				<input type="hidden" name="drawdown_gate_known" value="1" />
				<input type="checkbox" name="drawdown_gate" checked={h.drawdownGate} />
				Drawdown gate applies
			</label>
		{:else}
			<p class="self-center text-xs text-muted-foreground">
				The drawdown gate starts on for hydropower and off for the rest. You can change it after
				adding.
			</p>
		{/if}
		<div class="flex items-center gap-3 self-end">
			<button type="submit" class={button}>{h ? 'Save' : 'Add'}</button>
			{#if h}{@render savedNote('holding')}{/if}
		</div>
	</ActionForm>
{/snippet}

{#snippet lenderFigures(c: Candidate)}
	{#if c.figures.length}
		{#each bySource(c.figures) as f (f.source)}
			<span class="block {f.period === c.metricsPeriod ? 'text-foreground' : ''}">{f.text}</span>
			<a href={f.url} rel="noreferrer" class="block underline max-sm:py-1">{f.source}</a>
		{/each}
		{#if c.reason}<span class="block">{c.reason}</span>{/if}
	{:else}
		{#if !c.reason && c.basin}{@render phoneLabel('Basin')}{/if}{c.reason || c.basin || c.note}
	{/if}
{/snippet}

<!-- The profit or loss of one holding, or why there is none. -->
{#snippet profitOf(h: Holding)}
	{#if h.profitRs !== undefined && h.profitPercent !== undefined}
		<span class={tone(h.profitRs)}>{signed(h.profitRs)}</span>
		<span class="text-xs sm:block {tone(h.profitRs)}">({percent(h.profitPercent)})</span>
	{:else}
		<span class="text-xs text-muted-foreground">{h.profitNote || 'not held'}</span>
	{/if}
{/snippet}

{#snippet enterFigures(c: Candidate)}
	<button
		type="button"
		class="text-xs text-muted-foreground underline underline-offset-2 max-sm:py-1"
		onclick={() => (entering = entering === c.symbol ? undefined : c.symbol)}
		>{entering === c.symbol
			? 'Close'
			: `Enter ${wanted(c).quarter ?? ''} ${wanted(c).fiscalYear ?? ''} for ${c.symbol}`}</button
	>
	{#if entering === c.symbol}
		<BankMetricForm symbol={c.symbol} {...wanted(c)} known={[...c.figures, ...c.typedFigures]} />
	{/if}
{/snippet}

{#snippet gateValue(g: Gate)}
	{#if !isEvent(g)}
		{figure(g.value, g.unit)}{#if g.prior !== undefined}
			<span class="text-xs text-muted-foreground"> vs {figure(g.prior, g.unit)}</span>{/if}
	{/if}
{/snippet}

{#snippet gatePeriod(g: Gate)}
	{#if isEvent(g)}
		checked {g.checkedOn || 'never'}
	{:else}
		<GatePeriod gate={g} />
	{/if}
{/snippet}

<!-- A candidate on a phone: the entry first, then every other column with its label. -->
{#snippet candidateItem(c: Candidate)}
	<div class="flex flex-wrap items-center gap-x-3">
		<a href="/company/{c.symbol}" class="py-1 font-medium hover:underline">{c.symbol}</a>
		<span class="ml-auto"><span class="text-muted-foreground">Entry</span> {n(c.shares)}</span>
		<span><span class="text-muted-foreground">Cost</span> {rs(c.costRs, 0)}</span>
	</div>
	<p class="truncate text-xs text-muted-foreground">{c.name}</p>
	<p class="mt-1 flex flex-wrap gap-x-3 text-xs">
		<span><span class="text-muted-foreground">Quality</span> {c.rating}</span>
		<span
			><span class="text-muted-foreground">Close</span>
			{rs(c.close)}{#if c.closeDay !== closeDay}<span class="text-muted-foreground"
					>, {c.closeDay || 'date not recorded'}</span
				>{/if}</span
		>
		<span><span class="text-muted-foreground">Months</span> {rs(c.months, 1)}</span>
		<span class="text-muted-foreground">{c.sector}</span>
		<span
			><span class="text-muted-foreground">PE</span>
			{#if c.pe === undefined}not recorded{:else}{rs(c.pe, 1)}x
				<span class="text-muted-foreground">{c.pePeriod}</span>{/if}</span
		>
		{#if c.annualizedPe !== undefined}
			<span
				><span class="text-muted-foreground">Latest PE</span>
				{rs(c.annualizedPe, 1)}x
				<span class="text-muted-foreground">on {c.annualizedPeriod}</span></span
			>
		{/if}
		<span
			><span class="text-muted-foreground">Sector median</span>
			{c.sectorPeMedian === undefined ? 'not recorded' : `${rs(c.sectorPeMedian, 1)}x`}</span
		>
		{#if c.behind}<span class="text-muted-foreground">{c.behind}</span>{/if}
	</p>
	<div class="text-xs text-muted-foreground">{@render lenderFigures(c)}</div>
{/snippet}

{#snippet candidateRows(list: Candidate[])}
	{#each list as c (c.symbol)}
		<tr class="border-b border-border/50 hover:bg-accent/40">
			<td class="py-1.5">
				<a href="/company/{c.symbol}" class="font-medium hover:underline">{c.symbol}</a>
				<span
					class="ml-2 inline-block max-w-32 truncate align-bottom text-muted-foreground"
					title={c.name}>{c.name}</span
				>
				{#if c.behind}<span class="block max-w-52 text-xs whitespace-normal text-muted-foreground"
						>{c.behind}</span
					>{/if}
			</td>
			<td class="py-1.5 text-muted-foreground">{c.sector}</td>
			<td class="py-1.5">{c.rating}</td>
			<td class="py-1.5 text-right">
				{rs(c.close)}
				{#if c.closeDay !== closeDay}
					<span class="block text-xs text-muted-foreground">{c.closeDay || 'not recorded'}</span>
				{/if}
			</td>
			<td class="py-1.5 text-right">
				{#if c.pe === undefined}not recorded{:else}{rs(c.pe, 1)}x
					<span class="block text-xs text-muted-foreground">{c.pePeriod}</span>{/if}
				{#if c.annualizedPe !== undefined}
					<span class="block">{rs(c.annualizedPe, 1)}x</span>
					<span class="block text-xs text-muted-foreground">on {c.annualizedPeriod}</span>
				{/if}
			</td>
			<td class="py-1.5 text-right text-muted-foreground"
				>{c.sectorPeMedian === undefined ? 'not recorded' : `${rs(c.sectorPeMedian, 1)}x`}</td
			>
			<td class="max-w-xs py-1.5 text-xs whitespace-normal text-muted-foreground">
				{@render lenderFigures(c)}
			</td>
			<td class="py-1.5 text-right">{n(c.shares)}</td>
			<td class="py-1.5 text-right">{rs(c.costRs, 0)}</td>
			<td class="py-1.5 text-right">{rs(c.months, 1)}</td>
		</tr>
	{/each}
{/snippet}

<div class="mx-auto min-h-screen max-w-7xl px-4 py-6">
	{#if data.needsToken}
		<header class="max-w-xl card-report">
			<h1 class="font-serif text-3xl font-medium tracking-tight">Portfolio</h1>
			<p class="mt-3 font-serif text-xl leading-snug">
				This page is private. Enter your owner token once. This browser keeps it as a cookie and
				sends it only to NTX.
			</p>
			<ActionForm action="?/token" class="mt-6 flex gap-2">
				<input
					type="password"
					name="token"
					required
					autocomplete="off"
					aria-label="Owner token"
					class="{field} flex-1"
				/>
				<button type="submit" class={button}>Open</button>
			</ActionForm>
			{#if form?.message}<p class="mt-2 text-sm text-destructive">{form.message}</p>{/if}
		</header>
	{:else if data.portfolio}
		{@const p = data.portfolio}
		<header class="card-report">
			<div class="flex items-baseline justify-between gap-4">
				<h1 class="font-serif text-3xl font-medium tracking-tight">Portfolio</h1>
				<form method="POST" action="?/forget" use:enhance>
					<button
						type="submit"
						class="py-1 text-xs text-muted-foreground underline underline-offset-2"
						>Forget token</button
					>
				</form>
			</div>
			<p class="mt-3 max-w-3xl font-serif text-xl leading-snug">{p.opening}</p>
			{#if form?.message}<p class="mt-2 text-sm text-destructive">{form.message}</p>{/if}
		</header>

		<!-- The monthly read: what to buy, what waits on the owner, the next date, the goal. -->
		<section class="mt-6 card-report" aria-label="This month">
			<div class="grid gap-8 xl:grid-cols-[1fr_20rem]">
				<!-- min-w-0: a grid item will not shrink below its table without it, so nothing scrolls -->
				<div class="min-w-0">
					<h2 class="font-serif text-xl">This month</h2>
					{#if sheet}
						<p class="mt-3 max-w-3xl font-serif text-xl leading-snug">{sheet.opening}</p>
						{@render closeLine()}
						<ActionForm
							action="?/executed"
							reset={false}
							onSaved={stored('executed')}
							oninput={() => (saved = '')}
							class="mt-1"
						>
							<!-- One table at every width: a hidden second copy would submit its carry fields too. -->
							<div class="@container sm:table-scroll">
								<table class="{table} max-sm:block">
									<thead class="text-xs text-muted-foreground max-sm:hidden">
										<tr class="border-b border-border">
											<th class="{th} text-left">Symbol</th>
											<th class="{th} text-right">Available</th>
											<th class="{th} text-right">Close</th>
											<th class="{th} text-right">Shares</th>
											<th class="{th} text-right">Cost</th>
											<th class="{th} text-right">Carry out</th>
										</tr>
									</thead>
									{#each sheet.lines as l (l.symbol)}
										{@const date = ownDate(p.holdings.find((h) => h.symbol === l.symbol))}
										<tbody class="border-b border-border/50 max-sm:block max-sm:py-2">
											<tr class="max-sm:grid max-sm:grid-cols-[1fr_auto_auto] max-sm:gap-x-3">
												<td class="font-medium sm:py-1.5">{l.symbol}</td>
												<td
													class="max-sm:col-start-1 max-sm:row-start-2 max-sm:text-xs sm:py-1.5 sm:text-right"
													>{@render phoneLabel('Available')}<Figure
														text={l.availableRs ? rs(l.availableRs, 0) : 'none'}
													/></td
												>
												<td
													class="max-sm:col-start-1 max-sm:row-start-3 max-sm:text-xs max-sm:whitespace-normal sm:py-1.5 sm:text-right"
												>
													{@render phoneLabel('Close')}{l.close === undefined
														? 'not recorded'
														: rs(l.close)}
													{#if date}
														<span class="text-xs text-muted-foreground sm:block">{date}</span>
													{/if}
												</td>
												<td class="text-right sm:py-1.5"
													>{@render phoneLabel('Shares')}<Figure
														text={l.shares ? n(l.shares) : 'none'}
													/></td
												>
												<td class="text-right sm:py-1.5"
													>{@render phoneLabel('Cost')}<Figure
														text={l.costRs ? rs(l.costRs, 0) : 'none'}
													/></td
												>
												<td
													class="text-right max-sm:col-span-2 max-sm:col-start-2 max-sm:row-span-2 max-sm:row-start-2 max-sm:text-xs sm:py-1.5"
												>
													{@render phoneLabel('Carry out')}<input
														type="number"
														name="carry:{l.symbol}"
														min="0"
														step="1"
														value={Math.round(l.newCarryRs)}
														aria-label="{l.symbol} carry out"
														class="{field} w-24 text-right"
													/>
												</td>
											</tr>
											{#if l.note}
												<tr class="max-sm:block">
													<td
														colspan="6"
														class="text-xs whitespace-normal text-muted-foreground max-sm:block max-sm:pt-1 sm:pb-1.5"
													>
														<!-- Pinned to the scroll box and capped at its width, so the note reads whole while the figures scroll -->
														<p class="sm:sticky sm:left-0 sm:max-w-[calc(100cqw-3rem)]">
															{l.note}
														</p>
													</td>
												</tr>
											{/if}
										</tbody>
									{:else}
										<tbody>
											<tr
												><td colspan="6" class="py-3 whitespace-normal text-muted-foreground"
													>You have no Build or Frozen holdings, so there is nothing to propose this
													month.</td
												></tr
											>
										</tbody>
									{/each}
								</table>
							</div>
							<p class="mt-2 text-xs text-muted-foreground">
								NTX does not place orders. This proposes whole lots of ten at the latest close and
								carries the rest to next month. Edit a carry before you mark the month executed.
							</p>
							{#if sheet.lines.length > 0}
								<div class="mt-3 flex items-center gap-3">
									<button type="submit" class={button}>Mark {sheet.month} executed</button>
									{@render savedNote('executed')}
								</div>
							{/if}
						</ActionForm>
					{/if}
				</div>
				<dl class="grid gap-5 text-sm sm:grid-cols-3 xl:grid-cols-1">
					<div>
						<dt class="text-xs text-muted-foreground">Triggered or waiting on you</dt>
						<dd class="mt-1 font-serif text-3xl font-medium tabular-nums">
							{capsOver.length + triggered.length + gatesNeeding.length + needing.length}
						</dd>
						<dd class="mt-1 text-muted-foreground">
							{#each capsOver as c (c.rule + c.detail)}
								<a href="#holdings" class="block text-foreground">{c.rule}: {c.detail}</a>
							{/each}
							{#each triggered as g (g.id)}
								<a href="#gates" class="block text-foreground">{g.symbol} {g.label}</a>
							{/each}
							{#if gatesNeeding.length}
								<a href="#gates" class="block"
									>{gatesNeeding.length === 1
										? '1 gate needs'
										: `${gatesNeeding.length} gates need`} data</a
								>
							{/if}
							{#if needing.length}
								<a href="#candidates" class="block"
									>{needing.length === 1
										? '1 candidate needs'
										: `${needing.length} candidates need`} data</a
								>
							{/if}
						</dd>
					</div>
					<div>
						<dt class="text-xs text-muted-foreground">Next date</dt>
						<dd class="mt-1 font-serif text-3xl font-medium tabular-nums">
							{nextDate?.day ?? 'none'}
						</dd>
						<dd class="mt-1 text-muted-foreground">
							{#if nextDate}<a href="#calendar">{nextDate.symbol} {nextDate.what}</a
								>{:else}{p.calendarOpening}{/if}
						</dd>
					</div>
					{#if goal}
						<div>
							<dt class="text-xs text-muted-foreground">Goal</dt>
							<dd class="mt-1 font-serif text-3xl font-medium tabular-nums">
								Rs {lakh(goal.valueRs)}
							</dd>
							<dd class="mt-1 text-muted-foreground">
								<a href="#goal" class="block">of Rs {lakh(goal.goalRs)}</a>
								{#if goal.flatMonth}<span class="block">{goal.flatMonth} at today's prices</span
									>{/if}
								{#if goal.returnMonth}<span class="block"
										>{goal.returnMonth} at your return so far</span
									>{/if}
							</dd>
						</div>
					{/if}
				</dl>
			</div>
		</section>

		{#if goal}
			<section id="goal" class="mt-6 card-report" aria-label="Goal">
				<h2 class="font-serif text-xl">Goal</h2>
				<p class="mt-3 max-w-3xl font-serif text-xl leading-snug">{goal.opening}</p>
				{#if goal.series.length > 1}
					<GoalChart {goal} class="mt-4 h-56" />
					<p class="mt-2 text-xs text-muted-foreground">
						The line is your value at each month's last close. The thinner line is what you paid in.
						Fund units count at cost until the latest month, because past NAVs are not stored. {#if goal.band.length}The
							band runs from today's prices to the return you have had so far.{/if}
					</p>
				{/if}
			</section>
		{/if}

		<section id="holdings" class="mt-6 card-report" aria-label="Holdings">
			<div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
				<h2 class="font-serif text-xl">Holdings</h2>
				<button
					type="button"
					class={button}
					aria-expanded={adding}
					aria-controls="add-holding"
					onclick={() => (adding = !adding)}>{adding ? 'Cancel' : 'Add a holding'}</button
				>
			</div>
			<div id="add-holding">
				{#if adding}
					<p class="mt-3 text-sm text-muted-foreground">
						Until you record shares, it is a company you watch. A fund takes its price from the NAV
						report.
					</p>
					{@render holdingForm(undefined)}
				{/if}
			</div>
			{#if rules}
				<div class="mt-4"><CapBars holdings={p.holdings} {rules} /></div>
			{/if}
			{#if p.profitOpening}
				<p class="mt-4 max-w-3xl font-serif text-lg leading-snug">
					{p.profitOpening}
				</p>
				<p class="mt-1 max-w-3xl text-xs text-muted-foreground">
					This counts the shares you still hold. Past sales, cash dividends, and the broker fee and
					tax on a future sale are left out. Record bonus shares when you get them, or the result
					looks too low.
				</p>
			{/if}
			{@render closeLine(' A fund is priced at its NAV.')}
			<ul class="mt-2 text-sm tabular-nums sm:hidden" aria-label="Holdings">
				{#each p.holdings as h (h.symbol)}
					<li class="border-b border-border/50 py-2">
						<div class="flex items-center gap-2">
							<a href={href(h)} class="py-1 font-medium hover:underline">{h.symbol}</a>
							{@render openButton(h.symbol)}
							<span class="text-muted-foreground">{statusLabel.get(h.status)}</span>
							<span class="ml-auto"
								><Figure text={h.close === undefined ? 'no price' : `Rs ${rs(h.value, 0)}`} /></span
							>
							{#if h.close !== undefined}
								<span class="w-12 text-right">{rs(h.weightPercent, 1)}%</span>
							{/if}
						</div>
						<p class="mt-1 flex flex-wrap gap-x-3 text-xs">
							<span
								>{#if h.quantity}{n(h.quantity)}
									<span class="text-muted-foreground">shares at</span>
									{rs(h.wac)}{:else}watched{/if}</span
							>
							<span
								><span class="text-muted-foreground">{h.isFund ? 'NAV' : 'Close'}</span>
								{h.close === undefined ? 'not recorded' : rs(h.close)}{#if ownDate(h)}<span
										class="text-muted-foreground">, {ownDate(h).replace('NAV, ', '')}</span
									>{/if}</span
							>
							{#if h.quantity}
								<span
									><span class="text-muted-foreground">Profit or loss</span>
									{@render profitOf(h)}</span
								>
							{/if}
							{#if h.targetShares > 0n}
								<span><span class="text-muted-foreground">To build</span> {n(h.targetShares)}</span>
							{/if}
							{#if VERDICT[h.capVerdict]}
								<span><span class="text-muted-foreground">Cap</span> {VERDICT[h.capVerdict]}</span>
							{/if}
							<span class="text-muted-foreground">{h.sector}</span>
							{#if frozenWhy(h)}<span class="text-muted-foreground">{frozenWhy(h)}</span>{/if}
						</p>
					</li>
				{:else}
					<li class="py-12 text-center text-muted-foreground">No holdings yet.</li>
				{/each}
			</ul>
			<div class="table-scroll mt-1 max-sm:hidden">
				<table class={table}>
					<thead class="text-xs text-muted-foreground">
						<tr class="border-b border-border">
							<th class="{th} text-left">Symbol</th>
							<th class="{th} text-left">Status</th>
							<th class="{th} text-right">Shares</th>
							<th class="{th} text-right">Average cost</th>
							<th class="{th} text-right">Close</th>
							<th class="{th} text-right">Value</th>
							<th class="{th} text-right">Profit or loss</th>
							<th class="{th} text-right">Weight</th>
						</tr>
					</thead>
					<tbody>
						{#each p.holdings as h (h.symbol)}
							<!-- Two lines a row, so every figure fits beside the sidebar at 1024px. -->
							<tr
								class="align-baseline hover:bg-accent/40 {frozenWhy(h)
									? ''
									: 'border-b border-border/50'}"
							>
								<td class="py-1.5">
									<a href={href(h)} class="font-medium hover:underline">{h.symbol}</a>
									<span class="ml-1">{@render openButton(h.symbol)}</span>
									<span
										class="block max-w-36 truncate text-xs text-muted-foreground xl:max-w-72"
										title="{h.name}, {h.sector}"
										>{h.isFund ? h.sector : `${h.sector} · ${h.name}`}</span
									>
								</td>
								<td class="py-1.5">{statusLabel.get(h.status)}</td>
								<td class="py-1.5 text-right">
									{h.quantity ? n(h.quantity) : 'watched'}
									{#if h.targetShares > 0n}
										<span class="block text-xs text-muted-foreground"
											>to build {n(h.targetShares)}</span
										>
									{/if}
								</td>
								<td class="py-1.5 text-right"
									><Figure text={h.quantity ? rs(h.wac) : 'not held'} /></td
								>
								<td class="py-1.5 text-right">
									{h.close === undefined ? 'not recorded' : rs(h.close)}
									{#if ownDate(h)}
										<span class="block text-xs text-muted-foreground">{ownDate(h)}</span>
									{/if}
								</td>
								<td class="py-1.5 text-right"
									><Figure text={h.close === undefined ? 'no price' : rs(h.value, 0)} /></td
								>
								<td class="py-1.5 text-right">{@render profitOf(h)}</td>
								<td class="py-1.5 text-right">
									<Figure
										text={h.close === undefined ? 'no price' : `${rs(h.weightPercent, 1)}%`}
									/>
									{#if VERDICT[h.capVerdict]}
										<span class="block text-xs text-muted-foreground"
											>cap: {VERDICT[h.capVerdict].toLowerCase()}</span
										>
									{/if}
								</td>
							</tr>
							{#if frozenWhy(h)}
								<tr class="border-b border-border/50">
									<td colspan="8" class="pb-1.5 text-xs whitespace-normal text-muted-foreground"
										>Frozen: {frozenWhy(h)}</td
									>
								</tr>
							{/if}
						{:else}
							<tr
								><td colspan="8" class="py-12 text-center text-muted-foreground"
									>No holdings yet.</td
								></tr
							>
						{/each}
					</tbody>
				</table>
			</div>
			<ul class="mt-3 space-y-1 text-sm">
				{#each caps as c (c.rule + c.detail)}
					<li>
						<span class="font-medium">{VERDICT[c.verdict] ?? c.verdict}</span>
						<span class="text-muted-foreground"> · {c.rule}: {c.detail}</span>
					</li>
				{/each}
			</ul>
		</section>

		{#if selected}
			{#key selected.symbol}
				<!-- A stored transaction, note or gate resets its own form, so a reset is a save. -->
				<section
					class="mt-6 card-report"
					aria-label="{selected.symbol} details"
					oninput={markEdited}
					onreset={(e) => edited.delete(e.target as HTMLFormElement)}
				>
					<div class="flex items-baseline justify-between gap-4">
						<h2 bind:this={detailHeading} tabindex="-1" class="font-serif text-xl">
							{selected.symbol} · {selected.name}
						</h2>
						<button type="button" class={button} onclick={close}>Close</button>
					</div>
					{#if selected.thesis}<p class="mt-2 max-w-3xl font-serif leading-snug">
							{selected.thesis}
						</p>{/if}

					<div class="mt-4 grid gap-6 lg:grid-cols-2">
						<div>
							<h3 class="text-xs text-muted-foreground">Transactions</h3>
							<table class="mt-1 w-full text-sm tabular-nums [&_td+td]:pl-3">
								<tbody>
									{#each selected.transactions as tx (tx.id)}
										<tr class="border-b border-border/50">
											<td class="py-1">{tx.day}</td>
											<td class="py-1">{kindLabel.get(tx.kind)}</td>
											<td class="py-1 text-right">{n(tx.quantity)}</td>
											<td class="py-1 text-right">{rs(tx.price)}</td>
											<td class="py-1 text-right">
												<ConfirmRemove
													action="?/deleteTransaction"
													id={tx.id}
													what={`the ${kindNoun.get(tx.kind)} of ${n(tx.quantity)} ${selected.symbol} on ${tx.day}`}
												/>
											</td>
										</tr>
									{:else}
										<tr
											><td class="py-1 text-muted-foreground"
												>No transactions yet. You watch it but hold no shares.</td
											></tr
										>
									{/each}
								</tbody>
							</table>
							<ActionForm
								action="?/transaction"
								class="mt-3 flex flex-wrap items-center gap-2 text-sm"
							>
								<input type="hidden" name="symbol" value={selected.symbol} />
								<input type="date" name="day" defaultValue={today} required class={field} />
								<select name="kind" class={field}>
									{#each kinds as k (k.value)}<option value={k.value}>{k.label}</option>{/each}
								</select>
								<input
									type="number"
									name="quantity"
									min="1"
									step="1"
									required
									aria-label="Quantity"
									placeholder="Shares"
									class="{field} w-24"
								/>
								<input
									type="number"
									name="price"
									min="0"
									step="0.01"
									required
									aria-label="Price per share"
									placeholder="Rs a share"
									class="{field} w-28"
								/>
								<button type="submit" class={button}>Record</button>
							</ActionForm>
						</div>

						<div>
							<h3 class="text-xs text-muted-foreground">Notes</h3>
							<ul class="mt-1 space-y-1 text-sm">
								{#each selected.notes as note (note.id)}
									<li>
										<span class="text-muted-foreground tabular-nums">{note.day}</span>
										{note.text}
									</li>
								{:else}
									<li class="text-muted-foreground">No notes yet.</li>
								{/each}
							</ul>
							<ActionForm action="?/note" class="mt-3 flex flex-wrap gap-2 text-sm">
								<input type="hidden" name="symbol" value={selected.symbol} />
								<input type="date" name="day" defaultValue={today} required class={field} />
								<input
									type="text"
									name="text"
									required
									aria-label="Note"
									placeholder="Note"
									class="{field} min-w-64 flex-1"
								/>
								<button type="submit" class={button}>Add</button>
							</ActionForm>
						</div>
					</div>

					{#if !selected.isFund}
						<div class="mt-6">
							<Gates symbol={selected.symbol} gates={selected.gates} />
						</div>
					{/if}

					<h3 class="mt-6 font-serif text-lg">Edit {selected.symbol}</h3>
					{@render holdingForm(selected)}

					<button
						type="button"
						class="mt-6 py-1 text-xs text-destructive underline underline-offset-2"
						onclick={() => {
							lossError = '';
							removing = true;
						}}>Remove {selected.symbol} and its rows</button
					>
				</section>
			{/key}
		{/if}

		<section id="gates" class="mt-6 card-report" aria-label="Gates">
			<h2 class="font-serif text-xl">Gates</h2>
			<p class="mt-1 text-sm text-muted-foreground">
				Your written conditions, checked against the latest filings. Each verdict names the period
				it used.
			</p>
			<ul class="mt-2 text-sm tabular-nums sm:hidden" aria-label="Gates">
				{#each gates as g (g.id)}
					<li class="border-b border-border/50 py-2">
						<div class="flex flex-wrap items-baseline gap-x-3">
							<span class="font-medium">{g.symbol}</span>
							<span class="font-medium">{verdictOf(g)}</span>
							<span class="ml-auto">{@render gateValue(g)}</span>
						</div>
						<div class="flex flex-wrap items-baseline gap-x-3 text-xs">
							<span>{g.label}</span>
							<span class="text-muted-foreground">{@render gatePeriod(g)}</span>
						</div>
					</li>
				{:else}
					<li class="py-3 text-muted-foreground">
						No gates written. Open a holding above to write one.
					</li>
				{/each}
			</ul>
			<div class="table-scroll mt-3 max-sm:hidden">
				<table class={table}>
					<thead class="text-xs text-muted-foreground">
						<tr class="border-b border-border">
							<th class="{th} text-left">Holding</th>
							<th class="{th} text-left">Gate</th>
							<th class="{th} text-right">Value</th>
							<th class="{th} text-left">Period</th>
							<th class="{th} text-left">Verdict</th>
						</tr>
					</thead>
					<tbody>
						{#each gates as g (g.id)}
							<tr class="border-b border-border/50">
								<td class="py-1.5 font-medium">{g.symbol}</td>
								<td class="py-1.5">{g.label}</td>
								<td class="py-1.5 text-right">
									{@render gateValue(g)}
								</td>
								<td class="py-1.5 text-xs text-muted-foreground">
									{@render gatePeriod(g)}
								</td>
								<td class="py-1.5 font-medium">{verdictOf(g)}</td>
							</tr>
						{:else}
							<tr
								><td colspan="5" class="py-3 text-muted-foreground"
									>No gates written. Open a holding above to write one.</td
								></tr
							>
						{/each}
					</tbody>
				</table>
			</div>
		</section>

		<section id="candidates" class="mt-6 card-report" aria-label="Candidates">
			<h2 class="font-serif text-xl">Candidates</h2>
			<p class="mt-3 max-w-3xl font-serif text-xl leading-snug">{p.candidatesOpening}</p>
			<p class="mt-1 text-sm text-muted-foreground">
				Companies in the screener that pass your rules, sorted by Quality and then by PE against the
				sector median, lowest first. You do not hold or watch them, their Quality meets your
				minimum, and their dividend record holds. A minimum entry keeps the sector under its cap, PE
				is within your sector rule, and no hydro shares a basin with one you hold. Lenders also pass
				your NPL, CAR and distributable-profit rules. Those use the figures you typed, and Nepal
				Rastra Bank's NPL and CAR where you typed none. Entry is the smallest whole lot that reaches
				your minimum.
			</p>
			{@render closeLine()}
			<ul class="mt-1 text-sm tabular-nums sm:hidden" aria-label="Candidates">
				{#each passes as c (c.symbol)}
					<li class="border-b border-border/50 py-2">{@render candidateItem(c)}</li>
				{:else}
					<li class="py-3 text-muted-foreground">
						No company passes your rules at the latest close.
					</li>
				{/each}
			</ul>
			<div class="table-scroll mt-1 max-sm:hidden">
				<table class={table}>
					<thead class="text-xs text-muted-foreground">
						<tr class="border-b border-border">
							<th class="{th} text-left">Symbol</th>
							<th class="{th} text-left">Sector</th>
							<th class="{th} text-left">Quality</th>
							<th class="{th} text-right">Close</th>
							<th class="{th} text-right">PE, trailing and latest</th>
							<th class="{th} text-right">Sector median</th>
							<th class="{th} text-left">Basin · lender figures</th>
							<th class="{th} text-right">Entry</th>
							<th class="{th} text-right">Cost</th>
							<th class="{th} text-right">Months</th>
						</tr>
					</thead>
					<tbody>
						{@render candidateRows(passes)}
						{#if passes.length === 0}
							<tr
								><td colspan="10" class="py-3 text-muted-foreground"
									>No company passes your rules at the latest close.</td
								></tr
							>
						{/if}
					</tbody>
				</table>
			</div>

			{#if needing.length}
				<h3 class="mt-6 font-serif text-lg">Needs data</h3>
				<p class="mt-1 text-sm text-muted-foreground">
					These lenders pass every other rule but lack a figure for their latest quarter. Each row
					names what is missing. NPL and CAR come from Nepal Rastra Bank once it publishes that
					quarter. Type the rest from the filing, with its date and link.
				</p>
				{@render closeLine()}
				<ul class="mt-1 text-sm tabular-nums sm:hidden" aria-label="Candidates that need data">
					{#each needing as c (c.symbol)}
						<li class="border-b border-border/50 py-2">
							{@render candidateItem(c)}
							{@render enterFigures(c)}
						</li>
					{/each}
				</ul>
				<div class="table-scroll mt-1 max-sm:hidden">
					<table class={table}>
						<thead class="text-xs text-muted-foreground">
							<tr class="border-b border-border">
								<th class="{th} text-left">Symbol</th>
								<th class="{th} text-left">Sector</th>
								<th class="{th} text-left">Quality</th>
								<th class="{th} text-right">Close</th>
								<th class="{th} text-right">PE, trailing and latest</th>
								<th class="{th} text-right">Sector median</th>
								<th class="{th} text-left">Missing</th>
								<th class="{th} text-right">Entry</th>
								<th class="{th} text-right">Cost</th>
								<th class="{th} text-right">Months</th>
							</tr>
						</thead>
						<tbody>
							{#each needing as c (c.symbol)}
								{@render candidateRows([c])}
								<tr class="border-b border-border/50">
									<td colspan="10" class="py-1">
										{@render enterFigures(c)}
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
			{/if}

			<details class="mt-6">
				<summary class="cursor-pointer text-sm text-muted-foreground"
					>Turned away: {candidates.filter((c) => c.verdict === 'turned away').length} companies, each
					with the rule that turned it away</summary
				>
				<input
					type="search"
					bind:value={lookup}
					placeholder="Symbol"
					aria-label="Find a symbol"
					class="{field} mt-3 w-40 uppercase"
				/>
				<ul class="mt-3 space-y-1 text-sm">
					{#each away as c (c.symbol)}
						<li class="grid grid-cols-[4.5rem_1fr] gap-2 sm:grid-cols-[4.5rem_10rem_2rem_1fr]">
							<a href="/company/{c.symbol}" class="font-medium hover:underline">{c.symbol}</a>
							<span class="hidden text-muted-foreground sm:block">{c.sector}</span>
							<span class="hidden sm:block">{c.rating}</span>
							<span class="text-muted-foreground">{c.reason}</span>
						</li>
					{:else}
						<li class="text-muted-foreground">That symbol was not turned away.</li>
					{/each}
				</ul>
			</details>
		</section>

		<section id="calendar" class="mt-6 card-report" aria-label="Calendar">
			<h2 class="font-serif text-xl">Calendar</h2>
			<p class="mt-3 max-w-3xl font-serif text-xl leading-snug">{p.calendarOpening}</p>
			<p class="mt-1 text-sm text-muted-foreground">
				Filings due (thirty days after the quarter ends), your review dates, and event gates to
				check again. Company notices are not included.
			</p>
			<ul class="mt-3 space-y-1 text-sm tabular-nums">
				{#each calendar as e (e.day + e.symbol + e.what)}
					<li class="flex gap-3 {e.overdue ? 'text-destructive' : ''}">
						<span class="w-24 shrink-0">{e.day}</span>
						<span class="w-16 shrink-0 font-medium">{e.symbol}</span>
						<span class="text-muted-foreground">{e.what}</span>
					</li>
				{:else}
					<li class="text-muted-foreground">No dates to show.</li>
				{/each}
			</ul>
		</section>

		<!-- The forms sit below the monthly read, closed until needed. -->
		{#if rules}
			<details class="mt-6 card-report">
				<summary class={summary}>Rules</summary>
				<p class="mt-1 text-sm text-muted-foreground">
					Your caps, candidate and lender rules, goal and monthly budget. The sections above use
					them. Set a ceiling, floor or multiple to zero to switch that rule off.
				</p>
				<ActionForm
					action="?/rules"
					reset={false}
					onSaved={stored('rules')}
					oninput={() => (saved = '')}
					class="mt-3 grid gap-6 text-sm sm:grid-cols-2 lg:grid-cols-4"
				>
					{#each numberRules as group, i (ruleGroups[i])}
						<div class="flex flex-col gap-3">
							<h3 class="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
								{ruleGroups[i]}
							</h3>
							{#each group as [name, text, value] (name)}
								<label class="flex flex-col gap-1">
									{text}
									<input type="number" {name} step="any" min="0" required {value} class={field} />
								</label>
							{/each}
							{#if ruleGroups[i] === 'Candidates'}
								<label class="flex flex-col gap-1">
									Quality at least
									<select
										name="candidate_min_rating"
										value={rules.candidateMinRating}
										class={field}
									>
										{#each ['A', 'B', 'C', 'D'] as letter (letter)}<option value={letter}
												>{letter}</option
											>{/each}
									</select>
								</label>
								<label class="flex items-center gap-2">
									<input
										type="checkbox"
										name="one_hydro_per_basin"
										checked={rules.oneHydroPerBasin}
									/>
									One hydro per basin
								</label>
								<label class="flex items-center gap-2">
									<input
										type="checkbox"
										name="candidate_dividend_record"
										checked={rules.candidateDividendRecord}
									/>
									The dividend record must hold
								</label>
							{:else if ruleGroups[i] === 'Lenders'}
								<label class="flex items-center gap-2">
									<input
										type="checkbox"
										name="distributable_above_zero"
										checked={rules.distributableAboveZero}
									/>
									Distributable profit above zero
								</label>
							{/if}
						</div>
					{/each}
					<div class="flex items-center gap-3 self-end">
						<button type="submit" class={button}>Save rules</button>
						{@render savedNote('rules')}
					</div>
				</ActionForm>
			</details>
		{/if}

		<details class="mt-6 card-report">
			<summary class={summary}>Export and import</summary>
			<p class="mt-1 text-sm text-muted-foreground">
				One JSON file with every holding, transaction, note, gate, rule and bank figure. Importing a
				file replaces everything stored now. NTX makes no scheduled backup, so download one when you
				change something.
			</p>
			<div class="mt-3 flex flex-wrap items-center gap-3 text-sm">
				<a href="/portfolio/export" download class="{button} inline-flex items-center"
					>Download the file</a
				>
				<form
					method="POST"
					action="?/import"
					enctype="multipart/form-data"
					id="import-form"
					bind:this={importForm}
					use:enhance={submitLoss}
					class="flex max-w-full min-w-0 flex-wrap items-center gap-2"
				>
					<input
						type="file"
						name="file"
						accept="application/json,.json"
						required
						bind:files
						aria-label="NTX personal file"
						class="{field} max-w-full"
					/>
					<button
						type="button"
						class={button}
						onclick={() => {
							lossError = '';
							importing = !!importForm?.reportValidity();
						}}>Replace with this file</button
					>
				</form>
			</div>
		</details>

		<Dialog.Root bind:open={() => !!leaving, (o) => !o && (leaving = undefined)}>
			<Dialog.Content>
				<Dialog.Header>
					<Dialog.Title>Discard your edits to {editing}?</Dialog.Title>
					<Dialog.Description>
						You have not saved what you typed for {editing}. {leaving?.to
							? `Opening ${leaving.to} discards it.`
							: 'Closing the card discards it.'}
					</Dialog.Description>
				</Dialog.Header>
				<Dialog.Footer class="gap-2 sm:space-x-0">
					<Button variant="outline" onclick={() => (leaving = undefined)}>Keep editing</Button>
					<Button variant="destructive" class="text-negative-foreground" onclick={discard}
						>Discard the edits</Button
					>
				</Dialog.Footer>
			</Dialog.Content>
		</Dialog.Root>

		<Dialog.Root bind:open={removing}>
			<Dialog.Content>
				{#if selected}
					<Dialog.Header>
						<Dialog.Title>Remove {selected.symbol}?</Dialog.Title>
						<Dialog.Description>
							This deletes the holding{selected.thesis ? ', its thesis' : ''} and {rowsOf([
								selected
							]).length
								? `its ${sentenceList.format(rowsOf([selected]))}`
								: 'its settings'}. You cannot undo this.
						</Dialog.Description>
					</Dialog.Header>
					{#if lossError}
						<p class="text-sm text-destructive" role="alert">{lossError}</p>
					{/if}
					<Dialog.Footer class="gap-2 sm:space-x-0">
						<Button variant="outline" onclick={() => (removing = false)}>Keep it</Button>
						<form method="POST" action="?/delete" use:enhance={submitLoss}>
							<input type="hidden" name="symbol" value={selected.symbol} />
							<Button type="submit" variant="destructive" class="w-full text-negative-foreground"
								>Remove {selected.symbol}</Button
							>
						</form>
					</Dialog.Footer>
				{/if}
			</Dialog.Content>
		</Dialog.Root>

		<Dialog.Root bind:open={importing}>
			<Dialog.Content>
				<Dialog.Header>
					<Dialog.Title>Replace everything with this file?</Dialog.Title>
					<Dialog.Description>
						{files?.[0]?.name ?? 'The file'} will replace {sentenceList.format([
							...count(p.holdings.length, 'holding'),
							...rowsOf(p.holdings),
							'your rules',
							'every bank figure'
						])}. You cannot undo this.
					</Dialog.Description>
				</Dialog.Header>
				{#if lossError}
					<p class="text-sm text-destructive" role="alert">{lossError}</p>
				{/if}
				<Dialog.Footer class="gap-2 sm:space-x-0">
					<a href="/portfolio/export" download class={buttonVariants({ variant: 'outline' })}
						>Download what is stored now</a
					>
					<Button variant="outline" onclick={() => (importing = false)}>Keep it</Button>
					<Button
						type="submit"
						form="import-form"
						variant="destructive"
						class="text-negative-foreground">Replace</Button
					>
				</Dialog.Footer>
			</Dialog.Content>
		</Dialog.Root>
	{/if}
</div>
