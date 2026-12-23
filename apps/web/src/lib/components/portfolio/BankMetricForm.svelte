<script lang="ts">
	import { untrack } from 'svelte';
	import ActionForm from './ActionForm.svelte';
	import type { BankFigure } from '#lib/gen/ntx/v1/portfolio_pb.js';
	import { bySource } from './gates.js';

	// One quarter of a lender's figures, typed from the filing with its date and URL
	// (ADR 0002). Shared by the company page and a needs-data candidate row.
	let {
		symbol,
		fiscalYear = '',
		quarter = 'Q1',
		known = []
	}: {
		symbol: string;
		fiscalYear?: string;
		quarter?: string;
		known?: BankFigure[];
	} = $props();

	// What the quarter in the form already has. A typed figure is filled in again, because saving
	// replaces the whole row; a published one is only named, so the owner types what is missing.
	let year = $state(untrack(() => fiscalYear));
	let q = $state(untrack(() => quarter));
	let have = $derived(known.filter((f) => f.period === `${q} ${year.trim()}`));
	let typed = $derived(have.filter((f) => f.typed));
	let published = $derived(
		have.filter((f) => !f.typed && !typed.some((t) => t.metric === f.metric))
	);
	const typedValue = (metric: string) => typed.find((f) => f.metric === metric)?.value ?? '';

	const field = 'h-8 rounded-md border border-input bg-background px-2 text-sm';
	const bankColumns = [
		['nplPercent', 'npl_percent', 'NPL %'],
		['carPercent', 'car_percent', 'CAR %'],
		['loanGrowthPercent', 'loan_growth_percent', 'Loan growth %'],
		['distributableProfit', 'distributable_profit', 'Distributable profit Rs']
	] as const;
</script>

<ActionForm action="?/bankMetric" class="mt-3 flex flex-wrap items-end gap-2 text-sm">
	<input type="hidden" name="symbol" value={symbol} />
	{#each bySource(published) as f (f.source)}
		<p class="basis-full text-sm text-muted-foreground">
			Already here: {f.text}, <a href={f.url} rel="noreferrer" class="underline">{f.source}</a>.
			Leave those fields blank, or type your own figures to use instead.
		</p>
	{/each}
	<input
		type="text"
		name="fiscal_year"
		placeholder="2083/84"
		bind:value={year}
		required
		aria-label="Fiscal year"
		class="{field} w-24"
	/>
	<select name="quarter" aria-label="Quarter" class={field} bind:value={q}>
		{#each ['Q1', 'Q2', 'Q3', 'Q4'] as name (name)}<option>{name}</option>{/each}
	</select>
	{#each bankColumns as [key, metric, label] (key)}
		<input
			type="number"
			step="any"
			name={key}
			placeholder={published.some((f) => f.metric === metric) ? `${label}, known` : label}
			defaultValue={typedValue(metric)}
			aria-label={label}
			class="{field} w-36 max-sm:w-full"
		/>
	{/each}
	<input
		type="date"
		name="published_date"
		defaultValue={typed[0]?.publishedDate ?? ''}
		required
		aria-label="Published date"
		class={field}
	/>
	<input
		type="url"
		name="source_url"
		defaultValue={typed[0]?.sourceUrl ?? ''}
		placeholder="https://… filing"
		required
		aria-label="Source URL"
		class="{field} min-w-64 flex-1"
	/>
	<button
		type="submit"
		class="h-8 rounded-md border border-input bg-background px-3 text-sm hover:bg-accent"
		>Save quarter</button
	>
</ActionForm>
