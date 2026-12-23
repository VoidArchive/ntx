<script lang="ts">
	import Figure from '#lib/components/Figure.svelte';
	import { formatLarge } from '#lib/utils.js';
	import type { Fundamental } from '#lib/gen/ntx/v1/common_pb.js';

	interface Props {
		fundamentals?: Fundamental[];
		class?: string;
	}

	let { fundamentals = [], class: className = '' }: Props = $props();

	function fmt(value: number | undefined): string {
		if (value === undefined || value === 0) return 'not recorded';
		return value.toLocaleString('en-NP', { maximumFractionDigits: 2 });
	}

	const yearFirst = (period: string) => period.split(' ').reverse().join(' ');

	// Rows as filed: profit is year-to-date and EPS annualized, unlike the bars above.
	let rows = $derived(
		fundamentals
			.filter((f) => !!f.quarter)
			// "Q1 2083/84" sorts as "2083/84 Q1": year first, then quarter.
			.sort((a, b) => yearFirst(b.period).localeCompare(yearFirst(a.period)))
			.slice(0, 8)
	);
	// Two columns of "not recorded" say less than one caption line.
	let provenance = $derived(rows.some((f) => f.publishedAt || f.sourceUrl));
</script>

<details class={className}>
	<summary class="cursor-pointer py-2.5 text-sm font-medium hover:underline sm:py-1"
		>Rows as filed{rows.length > 0 ? `, newest ${rows[0].period}` : ''}</summary
	>
	<!-- The id sits inside, so a link to it opens the details in the browser. -->
	<p id="filed-rows" class="my-2 scroll-mt-20 text-xs text-muted-foreground">
		For most companies, profit is year-to-date and EPS is annualized.{#if rows.length > 0 && !provenance}&nbsp;Published
			dates and source filings are not recorded.{/if}
	</p>

	{#if rows.length > 0}
		<div class="table-scroll">
			<table class="w-full text-sm whitespace-nowrap [&_td+td]:pl-4 [&_th+th]:pl-4">
				<thead>
					<tr class="border-b border-border text-left text-xs text-muted-foreground">
						<th class="pb-2 font-medium"> Period </th>
						<th class="pb-2 text-right font-medium">EPS, as filed</th>
						<th class="pb-2 text-right font-medium">P/E, as filed</th>
						<th class="pb-2 text-right font-medium">Book Value</th>
						<th class="pb-2 text-right font-medium">Net Profit</th>
						{#if provenance}
							<th class="pb-2 text-right font-medium">Published</th>
							<th class="pb-2 text-right font-medium">Source</th>
						{/if}
					</tr>
				</thead>
				<tbody>
					{#each rows as f (f.id)}
						<tr class="border-b border-dotted border-border last:border-0">
							<td class="py-2.5 font-medium">
								{f.period}
							</td>
							<td class="py-2.5 text-right tabular-nums"><Figure text={fmt(f.eps)} /></td>
							<td class="py-2.5 text-right tabular-nums"
								><Figure
									text={f.eps && f.eps < 0 ? 'none, a loss' : fmt(Math.max(f.peRatio ?? 0, 0))}
								/></td
							>
							<td class="py-2.5 text-right tabular-nums"><Figure text={fmt(f.bookValue)} /></td>
							<td class="py-2.5 text-right tabular-nums"
								><Figure
									text={f.profitAmount ? formatLarge(f.profitAmount, 1) : 'not recorded'}
								/></td
							>
							{#if provenance}
								<td
									class="py-2.5 text-right tabular-nums {f.publishedAt
										? ''
										: 'text-muted-foreground'}"
								>
									{f.publishedAt ?? 'not recorded'}
								</td>
								<td class="py-2.5 text-right">
									{#if f.sourceUrl}
										<a
											href={f.sourceUrl}
											target="_blank"
											rel="noopener noreferrer"
											class="underline underline-offset-2 hover:text-foreground">filing</a
										>
									{:else}
										<span class="text-muted-foreground">not recorded</span>
									{/if}
								</td>
							{/if}
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
</details>
