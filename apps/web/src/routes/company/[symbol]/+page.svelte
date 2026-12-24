<script lang="ts">
	import {
		StoryOpening,
		ClaimText,
		RatioHistory,
		PeerBars,
		FinancialsTable,
		MutualFundHoldings,
		FiscalYears,
		PayoutBars,
		OwnershipHistory,
		Snowflake,
		Fold
	} from '#lib/components/company/index.js';
	import { checksFor, score, type AxisId } from '#lib/components/company/snowflake.js';
	import { unrepeated } from '#lib/components/company/claims.js';
	import { EarningsChart } from '#lib/components/charts/index.js';
	import CompanyPlants from '#lib/components/hydro/CompanyPlants.svelte';
	import Gates from '#lib/components/portfolio/Gates.svelte';
	import ActionForm from '#lib/components/portfolio/ActionForm.svelte';
	import { byFiling } from '#lib/components/portfolio/gates.js';
	import { onMount } from 'svelte';
	import CircleCheck from '@lucide/svelte/icons/circle-check';
	import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
	import CircleDashed from '@lucide/svelte/icons/circle-dashed';
	import type { Claim, Check } from '#lib/gen/ntx/v1/story_pb.js';
	import BankMetricForm from '#lib/components/portfolio/BankMetricForm.svelte';
	import { companyJsonLd, companyUrl } from '#lib/company-export.js';
	import { isLender, sectorNames } from '#lib/utils.js';

	let { data } = $props();

	let company = $derived(data.company);
	let story = $derived(data.story);
	let fundamentalsHistory = $derived(data.fundamentalsHistory ?? []);
	let priceHistory = $derived(data.priceHistory ?? []);
	let fundHoldings = $derived(data.fundHoldings ?? []);
	let plants = $derived(data.plants ?? []);
	let thesis = $derived(data.thesis);
	const field = 'h-8 rounded-md border border-input bg-background px-2 text-sm';
	const bankColumns = [
		['npl_percent', 'NPL %'],
		['car_percent', 'CAR %'],
		['loan_growth_percent', 'Loan growth %'],
		['distributable_profit', 'Distributable profit Rs']
	] as const;
	const today = new Date().toISOString().slice(0, 10);
	let lastFiling = $derived(
		story?.lastFiling ? `Last filing: ${story.lastFiling}.` : 'No filings recorded.'
	);
	let filedDaysAgo = $derived(
		story?.filedAt ? Math.floor((Date.now() - Date.parse(story.filedAt)) / 86_400_000) : undefined
	);
	let allChecks = $derived(story?.checks ?? []);
	let holds = $derived(allChecks.filter((c) => c.verdict === 'holds'));
	let watch = $derived(allChecks.filter((c) => c.verdict === 'watch'));
	let unevaluated = $derived(allChecks.filter((c) => c.verdict === 'needs more history'));
	// Only the two PE checks give a reason: earnings that are not above zero.
	let noPe = $derived(unevaluated.filter((c) => c.finding));
	let pending = $derived(unevaluated.filter((c) => !c.finding));
	const names = (checks: Check[]) => checks.map((c) => c.name).join(', ');
	// The overview reads the first earnings and valuation sentences; each section repeats its own.
	let lede = $derived(
		['earnings', 'valuation']
			.map((k) => (story?.claims ?? []).find((c) => c.kind === k))
			.filter((c): c is Claim => !!c)
	);

	let pbPeers = $derived((story?.peers ?? []).filter((p) => p.pb !== undefined).length);

	const strip = (ratio: string) => story?.strips.find((x) => x.ratio === ratio);
	const RATIO: Record<string, string> = {
		pe: 'PE',
		pb: 'PB',
		eps: 'EPS, annualized',
		yield: 'Dividend yield'
	};
	function ratioFmt(ratio: string, v: number): string {
		const n = v.toLocaleString('en-NP', { maximumFractionDigits: 2 });
		return ratio === 'eps' ? `Rs ${n}` : ratio === 'yield' ? `${n}%` : `${n}x`;
	}

	let pricedOverYear = $derived(!!story?.pricedEps?.period.startsWith('4Q to '));

	const percent = (v: number) => `${v.toLocaleString('en-NP', { maximumFractionDigits: 2 })}%`;

	function claims(...kinds: string[]): Claim[] {
		return unrepeated(
			(story?.claims ?? []).filter((c) => kinds.includes(c.kind)),
			watch
		);
	}

	// A section shows the checks its snowflake axis reads (GLOSSARY: Check), unmet ones first.
	const ORDER = ['watch', 'needs more history', 'holds'];
	function axis(id: AxisId): Check[] {
		return checksFor(allChecks, id).toSorted(
			(a, b) => ORDER.indexOf(a.verdict) - ORDER.indexOf(b.verdict)
		);
	}

	// An API older than the finding sends only the rule, worded as the case that holds.
	const watchText = (c: Check) => c.finding || `Not met: ${c.rule}`;

	const counted = (checks: Check[]) =>
		checks.length ? `, ${checks.filter((c) => c.counts).length} counted in Quality` : '';

	const plural = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

	// "2 checks hold, 1 needs more history"
	function restLabel(rest: Check[]): string {
		const held = rest.filter((c) => c.verdict === 'holds').length;
		const short = rest.length - held;
		const parts = held ? [plural(held, 'check holds', 'checks hold')] : [];
		if (rest.some((c) => c.verdict !== 'holds' && c.finding))
			parts.push(`${held ? short : plural(short, 'check')} not judged`);
		else if (short)
			parts.push(
				held
					? plural(short, 'needs more history', 'need more history')
					: plural(short, 'check needs more history', 'checks need more history')
			);
		return parts.join(', ');
	}

	// A link to a section opens the charts and tables folded in it; a link to something inside
	// a fold opens that fold. Before the browser scrolls, so it lands in the right place.
	function reveal(hash: string): Element | null {
		const target = hash.length > 1 ? document.getElementById(hash.slice(1)) : null;
		if (!target) return null;
		for (let fold = target.closest('details'); fold;) {
			fold.open = true;
			fold = fold.parentElement?.closest('details') ?? null;
		}
		for (const fold of target.querySelectorAll<HTMLDetailsElement>('details[data-evidence]'))
			fold.open = true;
		return target;
	}
	function revealLinked(event: MouseEvent) {
		const link = event.target instanceof Element ? event.target.closest('a') : null;
		if (link?.hash && link.pathname === location.pathname) reveal(link.hash);
	}
	onMount(() => {
		reveal(location.hash)?.scrollIntoView();
	});

	const VERDICT: Record<string, string> = {
		holds: 'Holds',
		watch: 'Watch',
		'needs more history': 'Needs more history'
	};
	// A loss leaves no PE to compare, and more history would not change that.
	const verdictLabel = (c: Check) =>
		c.verdict === 'needs more history' && c.finding ? 'Not judged' : VERDICT[c.verdict];
</script>

<svelte:window onclickcapture={revealLinked} onhashchange={() => reveal(location.hash)} />

{#snippet icon(verdict: string)}
	{#if verdict === 'holds'}
		<CircleCheck class="mt-0.5 size-4 shrink-0 text-positive" aria-hidden="true" />
	{:else if verdict === 'watch'}
		<TriangleAlert class="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
	{:else}
		<CircleDashed class="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
	{/if}
{/snippet}

<!-- Only the checks that do not count say so; the rest are what the letter is made of. -->
{#snippet shownOnly(check: Check)}
	{#if !check.counts}<span class="text-sm text-muted-foreground">Not counted in Quality.</span>{/if}
{/snippet}

<!-- One chip per section: how many of all its checks hold; one without history counts as not holding. -->
{#snippet chip(verdicts: Check[])}
	{@const s = score(verdicts)}
	<span
		class="inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium {s.total ===
			0 || s.evaluated === 0
			? 'border-border text-muted-foreground'
			: s.holds === s.total
				? 'border-positive/40 text-positive'
				: s.holds === 0
					? 'border-negative/40 text-negative'
					: 'border-border text-foreground'}"
		title={verdicts.length
			? verdicts.map((c) => `${c.name}: ${verdictLabel(c)}`).join(', ')
			: 'No published check covers this section'}
	>
		{#if s.total === 0}
			<CircleDashed class="size-3.5" aria-hidden="true" /> no checks
		{:else if s.evaluated === 0}
			<CircleDashed class="size-3.5" aria-hidden="true" /> needs more history
		{:else}
			{#if s.holds === 0}
				<TriangleAlert class="size-3.5" aria-hidden="true" />
			{:else}
				<CircleCheck class="size-3.5" aria-hidden="true" />
			{/if}
			{s.holds} of {s.total} hold
		{/if}
	</span>
{/snippet}

<!-- A section opens with its number and name, its chip, the sentence the filings support, then its checks. -->
{#snippet head(
	n: number,
	title: string,
	sentences: Claim[],
	verdicts: Check[],
	empty: string,
	folded = false // the empty sentence only describes what a phone keeps in a fold
)}
	<div class="flex flex-wrap items-center justify-between gap-3">
		<h2 class="font-serif text-2xl font-medium">
			<span class="mr-2 text-muted-foreground">{n}</span>{title}
		</h2>
		{@render chip(verdicts)}
	</div>
	{#if sentences.length > 0 || empty}
		<p class="mt-3 max-w-3xl font-serif text-xl leading-snug {folded ? 'max-sm:hidden' : ''}">
			{#if sentences.length > 0}
				<ClaimText claims={sentences} />
			{:else}
				<span class="text-muted-foreground">{empty}</span>
			{/if}
		</p>
	{/if}
	{#if verdicts.length > 0}
		{@const failed = verdicts.filter((c) => c.verdict === 'watch')}
		{@const rest = verdicts.filter((c) => c.verdict !== 'watch')}
		<div class="mt-3 text-sm sm:mt-5 sm:grid sm:grid-cols-2 sm:gap-x-8 sm:gap-y-3">
			{#if failed.length > 0}
				{@render checkList(failed, 'Checks not met')}
			{/if}
			{#if rest.length > 0}
				<Fold summary={restLabel(rest)} inline>
					{@render checkList(rest, 'Other checks')}
				</Fold>
			{/if}
		</div>
	{/if}
{/snippet}

{#snippet checkList(checks: Check[], label: string)}
	<!-- role, because display: contents can cost a list its semantics -->
	<ul class="space-y-3 sm:contents" role="list" aria-label={label}>
		{#each checks as check (check.name)}
			<li class="flex gap-2.5">
				{@render icon(check.verdict)}
				<span>
					<span class="font-medium">{check.name}</span>
					<span class="text-muted-foreground">
						· {verdictLabel(check)}{check.counts ? '' : ' · not counted in Quality'}</span
					>
					{#if check.verdict === 'watch' || check.finding}
						<span class="block">{watchText(check)}</span>
					{/if}
					{#if check.verdict === 'holds' || check.finding}
						<span class="block text-xs text-muted-foreground"
							>{check.finding ? 'Rule: ' : ''}{check.rule}</span
						>
					{/if}
				</span>
			</li>
		{/each}
	</ul>
{/snippet}

<svelte:head>
	{#if company}
		<title>{company.name} ({company.symbol}) share price and fundamentals · NTX</title>
		<meta
			name="description"
			content={lede.length
				? lede.map((c) => c.text).join(' ')
				: `${company.name} (${company.symbol}), ${sectorNames[company.sector] ?? 'Others'} sector on NEPSE: share price, quarterly filings and fundamentals.`}
		/>
		<link rel="alternate" type="application/json" href="{companyUrl(company.symbol)}.json" />
		<link rel="alternate" type="text/markdown" href="{companyUrl(company.symbol)}.md" />
		<!-- eslint-disable-next-line svelte/no-at-html-tags -- companyJsonLd escapes "<" -->
		{@html `<script type="application/ld+json">${companyJsonLd(company)}</${'script'}>`}
	{/if}
</svelte:head>

{#if company}
	<div class="mx-auto max-w-7xl px-4 py-6">
		<StoryOpening {company} {story} prices={priceHistory} />

		<!-- Overview: the sentences, the lists, the snowflake -->
		<section id="overview" class="mt-6 card-report">
			<div class="grid gap-3 sm:gap-8 lg:grid-cols-[1fr_340px]">
				<div class="min-w-0">
					<h2 class="font-serif text-2xl font-medium">{company.symbol} Stock Overview</h2>
					<p class="mt-3 max-w-3xl text-lg leading-relaxed">
						{#if lede.length === 0}
							Not enough filings to say anything yet. {lastFiling}
						{:else}
							<ClaimText claims={unrepeated(lede, watch)} />
						{/if}
					</p>

					<h3
						class="mt-7 font-sans text-xs font-semibold tracking-wider text-muted-foreground uppercase"
					>
						Watch: {watch.length}
						{watch.length === 1 ? 'rule' : 'rules'} not met{counted(watch)}
					</h3>
					{#if watch.length > 0}
						<ul class="mt-2 space-y-2">
							{#each watch as check (check.name)}
								<li class="flex gap-2.5">
									{@render icon(check.verdict)}
									<span>{watchText(check)} {@render shownOnly(check)}</span>
								</li>
							{/each}
						</ul>
					{:else}
						<p class="mt-2 text-sm text-muted-foreground">No check is on watch.</p>
					{/if}

					{#if holds.length > 0}
						<details class="mt-6">
							<summary
								class="cursor-pointer py-1 text-xs font-semibold tracking-wider text-muted-foreground uppercase hover:text-foreground"
							>
								Holds: {holds.length}
								{holds.length === 1 ? 'rule' : 'rules'} met{counted(holds)}
							</summary>
							<ul class="mt-2 space-y-2">
								{#each holds as check (check.name)}
									<li class="flex gap-2.5">
										{@render icon(check.verdict)}
										<span>{check.finding || check.rule} {@render shownOnly(check)}</span>
									</li>
								{/each}
							</ul>
						</details>
					{:else}
						<p class="mt-5 text-sm text-muted-foreground">No check holds yet.</p>
					{/if}

					{#if noPe.length > 0}
						<p class="mt-5 text-sm text-muted-foreground">
							{noPe[0].finding} Without a PE, these checks cannot be judged: {names(noPe)}.
						</p>
					{/if}
					{#if pending.length > 0}
						<p class="mt-5 text-sm text-muted-foreground">
							{pending.length} of {allChecks.length}
							{pending.length === 1 ? 'checks needs' : 'checks need'} more history: {names(
								pending
							)}.
						</p>
					{/if}
				</div>

				<div class="flex flex-col items-center lg:items-start">
					<Fold summary="Snowflake, the checks drawn by section" class="w-full">
						<div class="flex flex-col items-center lg:items-start">
							<Snowflake checks={allChecks} />
							<p class="mt-2 font-medium">Snowflake</p>
						</div>
					</Fold>
					<p class="mt-1 text-sm text-muted-foreground">
						The snowflake draws every check, including those not counted in Quality. Not a
						recommendation.
					</p>
					<details class="mt-2 w-full text-sm text-muted-foreground">
						<summary class="cursor-pointer py-1 hover:text-foreground">How it is worked out</summary
						>
						Each axis shows how many of its checks hold. A check on watch, or one that could not be judged,
						counts as zero.
						{#if story?.rating?.scale}
							<p id="rating-scale" class="mt-2 scroll-mt-24 lg:scroll-mt-6">
								{story.rating.scale}
							</p>
						{/if}
					</details>
				</div>
			</div>
		</section>

		<!-- Your thesis: the owner's own rules for this holding, shown only with the token (ADR 0006) -->
		{#if thesis?.holding}
			{@const h = thesis.holding}
			<section id="thesis" class="mt-6 card-report">
				<div class="flex flex-wrap items-center justify-between gap-3">
					<h2 class="font-serif text-2xl font-medium">Your thesis</h2>
					<a href="/portfolio" class="text-xs text-muted-foreground underline underline-offset-2"
						>Portfolio</a
					>
				</div>
				<p class="mt-3 max-w-3xl font-serif text-xl leading-snug">
					{#if h.thesis}{h.thesis}{:else}<span class="text-muted-foreground"
							>No thesis written. {h.quantity ? `${h.quantity} shares held.` : 'Watched.'}</span
						>{/if}
				</p>
				{#if thesis.bonusHint}
					<p class="mt-2 text-sm text-muted-foreground">{thesis.bonusHint}</p>
				{/if}
				<div class="mt-6 grid gap-6 lg:grid-cols-2">
					<div>
						<Gates symbol={h.symbol} gates={h.gates} />
					</div>
					<div>
						<h3 class="text-xs text-muted-foreground">Notes</h3>
						<ul class="mt-1 space-y-1 text-sm">
							{#each h.notes as note (note.id)}
								<li>
									<span class="text-muted-foreground tabular-nums">{note.day}</span>
									{note.text}
								</li>
							{:else}
								<li class="text-muted-foreground">No notes yet.</li>
							{/each}
						</ul>
						<ActionForm action="?/note" class="mt-3 flex flex-wrap gap-2 text-sm">
							<input type="hidden" name="symbol" value={h.symbol} />
							<input type="date" name="day" defaultValue={today} required class={field} />
							<input
								type="text"
								name="text"
								required
								aria-label="Note"
								class="{field} min-w-64 flex-1"
							/>
							<button
								type="submit"
								class="h-8 rounded-md border border-input bg-background px-3 text-sm hover:bg-accent"
								>Add</button
							>
						</ActionForm>
					</div>
				</div>
				<!-- The figures the owner typed and the ones Nepal Rastra Bank published, each with its own source (ADR 0002) -->
				{#if /bank|finance/i.test(h.sector) || thesis.bankFigures.length}
					<div class="mt-6">
						<h3 class="text-xs text-muted-foreground">Bank figures</h3>
						<div class="table-scroll mt-1">
							<table class="w-full text-sm whitespace-nowrap [&_td+td]:pl-3 [&_th+th]:pl-3">
								<thead class="text-xs text-muted-foreground">
									<tr>
										<th class="py-1 text-left font-normal">Period</th>
										{#each bankColumns as [, label] (label)}
											<th class="py-1 text-right font-normal">{label}</th>
										{/each}
										<th class="py-1 text-left font-normal">Source, date published</th>
									</tr>
								</thead>
								<tbody>
									{#each byFiling(thesis.bankFigures) as row (row.key)}
										<tr class="border-t border-border/60">
											<td class="py-1">{row.from.period}</td>
											{#each bankColumns as [metric] (metric)}
												<td class="py-1 text-right tabular-nums">
													{row.values.get(metric)?.toLocaleString('en-IN') ?? 'not recorded'}
												</td>
											{/each}
											<td class="py-1">
												<a href={row.from.sourceUrl} class="underline" rel="noreferrer"
													>{row.from.sourceName}, {row.from.publishedDate}</a
												>
											</td>
										</tr>
									{:else}
										<tr
											><td colspan="6" class="py-1 text-muted-foreground">No figures recorded.</td
											></tr
										>
									{/each}
								</tbody>
							</table>
						</div>
						<BankMetricForm symbol={h.symbol} known={thesis.bankFigures} />
					</div>
				{/if}
			</section>
		{/if}

		<!-- 1. Valuation: the four figures, then one chart per check -->
		<section id="valuation" class="mt-6 card-report">
			{@render head(
				1,
				'Valuation',
				[],
				axis('value'),
				story?.strips.length ? '' : `No ratios recorded. ${lastFiling}`
			)}
			{#if story?.price}
				<p id="price-label" class="mt-4 max-w-3xl scroll-mt-24 text-sm sm:mt-6 lg:scroll-mt-6">
					{#if story.price.label}<span class="font-medium">Price {story.price.label}.</span>{/if}
					{story.price.text}
				</p>
			{/if}
			{#if story?.strips.length}
				<dl class="mt-4 grid grid-cols-2 gap-x-6 gap-y-4 sm:mt-8 sm:grid-cols-4">
					{#each story.strips as st (st.ratio)}
						{@const overYear = st.ratio === 'eps' && pricedOverYear}
						{@const value = overYear ? story.pricedEps?.value : st.value}
						<div>
							<dt class="text-xs text-muted-foreground">
								{overYear ? 'EPS, last four quarters' : (RATIO[st.ratio] ?? st.ratio)}
							</dt>
							<dd class="mt-0.5 font-serif text-2xl font-medium tabular-nums">
								{#if value !== undefined}
									{ratioFmt(st.ratio, value)}
								{:else}
									<span class="text-lg"
										>{st.ratio === 'pe' && (story.pricedEps?.value ?? 1) <= 0
											? 'none, a loss'
											: 'not recorded'}</span
									>
								{/if}
							</dd>
							<dd class="text-xs text-muted-foreground tabular-nums">
								{#if overYear && st.value !== undefined}
									annualized {ratioFmt('eps', st.value)},
								{/if}
								{#if st.sector}
									sector median {ratioFmt(st.ratio, st.sector.median)}
								{:else}
									no sector figures
								{/if}
							</dd>
						</div>
					{/each}
				</dl>
				<p class="mt-2 text-xs text-muted-foreground">
					From {story.lastFiling || 'the latest filing'} and the latest close.
				</p>
				<Fold summary="How these figures are worked out">
					<p class="text-xs text-muted-foreground">
						PE is the close divided by the EPS shown beside it. That EPS covers the last four
						quarters when all four are filed, otherwise it is annualized. A company with a loss has
						no PE. Sector medians use each company's latest filed quarter, and the EPS median uses
						annualized figures.
					</p>
				</Fold>
			{/if}

			<div class="grid sm:mt-10 sm:gap-10 lg:grid-cols-2">
				<!-- Each chart answers one check; its verdict stands in the list above. -->
				<Fold evidence summary="PE history by quarter" class="min-w-0">
					<div id="strip-pe" class="scroll-mt-24 lg:scroll-mt-6">
						<h3 class="font-serif text-lg font-medium">
							Is the PE below its own three-year median?
						</h3>
						<RatioHistory
							quarters={story?.quarters ?? []}
							median={strip('pe')?.own?.median}
							current={strip('pe')?.value}
							class="mt-6"
						/>
					</div>
				</Fold>
				<Fold evidence summary="PB of {plural(pbPeers, 'peer')}" class="min-w-0">
					<div id="strip-pb" class="scroll-mt-24 lg:scroll-mt-6">
						<h3 class="font-serif text-lg font-medium">Is the PB below the sector median?</h3>
						<PeerBars
							peers={story?.peers ?? []}
							metric="pb"
							symbol={company.symbol}
							median={strip('pb')?.sector?.median}
							period={story?.lastFiling ?? ''}
							class="mt-6"
						/>
					</div>
				</Fold>
			</div>
		</section>

		<!-- 2. Past performance: quarter-only bars, rows as filed -->
		<section id="earnings" class="mt-6 card-report">
			{@render head(
				2,
				'Past Performance',
				claims('earnings', 'record'),
				axis('past'),
				`No quarterly filings. ${lastFiling}`
			)}
			{#if story?.quarters.length}
				<Fold
					evidence
					summary="Net profit chart, {plural(Math.min(story.quarters.length, 4), 'quarter')}"
					class="sm:mt-6"
				>
					<EarningsChart quarters={story.quarters} />
				</Fold>
			{/if}
			{#if fundamentalsHistory.some((f) => !!f.quarter)}
				<FinancialsTable fundamentals={fundamentalsHistory} class="sm:mt-6" />
			{/if}
		</section>

		<!-- 3. Financial health: book value and the fiscal-year rows with compounded growth -->
		<section id="health" class="mt-6 card-report">
			{@render head(
				3,
				'Financial Health',
				[],
				axis('health'),
				story?.fiscalYears.length
					? `Book value, profit and shares for each fiscal year, from full-year filings.${isLender(company.sector) ? ' NPL and capital ratio come from Nepal Rastra Bank.' : ''}`
					: `No full-year filings. ${lastFiling}`,
				!!story?.fiscalYears.length
			)}
			{#if isLender(company.sector)}
				{@const lender = story?.lenderHealth}
				<dl class="mt-4 grid grid-cols-2 gap-x-6 gap-y-4 sm:mt-8 sm:grid-cols-4">
					{#each [['NPL', lender?.nplPercent, lender?.nplSector], ['Capital ratio', lender?.carPercent, lender?.carSector]] as const as [label, value, sector] (label)}
						<div>
							<dt class="text-xs text-muted-foreground">{label}</dt>
							<dd class="mt-0.5 font-serif text-2xl font-medium tabular-nums">
								{value !== undefined ? percent(value) : 'not recorded'}
							</dd>
							<dd class="text-xs text-muted-foreground tabular-nums">
								{sector ? `sector median ${percent(sector.median)}` : 'no sector figures'}
							</dd>
						</div>
					{/each}
				</dl>
				{#if lender}
					<p class="mt-2 text-xs text-muted-foreground">
						{lender.period}, from
						<a href={lender.sourceUrl} class="underline hover:text-foreground" rel="noreferrer"
							>Nepal Rastra Bank's table</a
						>
						published {lender.publishedDate}. Medians cover {lender.nplSector?.count ?? 0} listed lenders
						in that quarter.
					</p>
				{/if}
				<Fold summary="What NPL and capital ratio mean">
					<p class="text-xs text-muted-foreground">
						NPL is the share of loans that borrowers have stopped repaying. A lender at 5% or more
						is rated C at best. The capital ratio is the lender's own capital against its loans and
						other assets, weighted by risk. It has a check of its own. Nepal Rastra Bank's figures
						are provisional and can be older than the latest filing.
					</p>
				</Fold>
			{/if}
			{#if story?.fiscalYears.length}
				<Fold
					evidence
					summary="{plural(story.fiscalYears.length, 'fiscal year')} and growth per year"
					class="sm:mt-6"
				>
					<FiscalYears years={story.fiscalYears} growth={story.growth} />
				</Fold>
			{/if}
		</section>

		<!-- 4. Dividend: cash and bonus per fiscal year -->
		<section id="payout" class="mt-6 card-report">
			{@render head(
				4,
				'Dividend',
				claims('payout'),
				axis('dividend'),
				story?.fiscalYears.length
					? 'NTX has no dividend notice yet, so the payout is not recorded.'
					: `No full-year filings or notices. ${lastFiling}`
			)}
			<!-- Bars only once a notice has arrived; a chart of gaps says nothing. -->
			{#if story?.fiscalYears.some((y) => y.payout !== 'not recorded')}
				<Fold
					evidence
					summary="Cash and bonus, {plural(Math.min(story.fiscalYears.length, 8), 'fiscal year')}"
					class="sm:mt-6"
				>
					<PayoutBars years={story.fiscalYears} />
				</Fold>
			{/if}
		</section>

		<!-- 5. Ownership over time -->
		<section id="ownership" class="mt-6 card-report">
			{@render head(
				5,
				'Ownership',
				claims('ownership'),
				axis('ownership'),
				'No shareholding recorded yet.'
			)}
			{#if story?.ownership.length}
				<Fold
					evidence
					summary="Promoter and public split, {plural(story.ownership.length, 'date')}"
					class="sm:mt-6"
				>
					<OwnershipHistory observations={story.ownership} />
				</Fold>
			{/if}
		</section>

		<!-- 6. Fund holdings -->
		<section id="funds" class="mt-6 card-report">
			{@render head(
				6,
				'Funds',
				claims('funds'),
				[],
				`No open-ended fund lists it in the NAV reports for ${data.navMonths || 'no month on file'}.`
			)}
			{#if fundHoldings.length > 0}
				<Fold evidence summary={plural(fundHoldings.length, 'fund')} class="sm:mt-6">
					<MutualFundHoldings holdings={fundHoldings} />
				</Fold>
			{/if}
		</section>

		<!-- 7. Plants, hydro companies only: river, basin, MW and today's state -->
		{#if plants.length > 0}
			<section id="plants" class="mt-6 card-report">
				<div class="flex flex-wrap items-center justify-between gap-3">
					<h2 class="font-serif text-2xl font-medium">
						<span class="mr-2 text-muted-foreground">7</span>Plants
					</h2>
					{@render chip([])}
				</div>
				<p class="mt-3 max-w-3xl font-serif text-xl leading-snug">{data.plantsOpening}</p>
				<Fold evidence summary={plural(plants.length, 'plant')} class="sm:mt-6">
					<CompanyPlants {plants} />
				</Fold>
			</section>
		{/if}

		<!-- How fresh the data is -->
		<footer class="mt-8 px-2 text-xs text-muted-foreground">
			<p class="tabular-nums">
				Last sync {story?.syncedAt ? `${story.syncedAt} UTC` : 'not recorded'} · Newest filing
				{#if story?.filedAt}
					{story.lastFiling}, {story.filedAtSeen ? 'first seen by NTX on' : 'published'}
					{story.filedAt} ({filedDaysAgo} days ago)
				{:else}
					none
				{/if}
				·
				<a href="#filed-rows" class="underline hover:text-foreground">raw rows</a>
			</p>
		</footer>
	</div>
{/if}
