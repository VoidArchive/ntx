<script lang="ts">
	import type { FiscalYear } from '#lib/gen/ntx/v1/story_pb.js';

	interface Props {
		years: FiscalYear[]; // newest first, as the API returns them
		class?: string;
	}

	let { years, class: className = '' }: Props = $props();

	let shown = $derived(years.slice(0, 8).reverse());
	let max = $derived(Math.max(...shown.map((y) => (y.cash ?? 0) + (y.bonus ?? 0)), 1));

	const BAR = 112; // px of the tallest bar

	// One decimal above a bar, where eight share a phone's width; the table has the exact figures.
	const share = (v: number) => `${v.toLocaleString('en-NP', { maximumFractionDigits: 1 })}%`;

	function pct(value: number | undefined): string {
		return value === undefined
			? 'not recorded'
			: `${value.toLocaleString('en-NP', { maximumFractionDigits: 2 })}%`;
	}
</script>

<!-- Labels carry the values; the bar only shows cash against bonus. A year whose
     notice never arrived is a gap, not a zero (GLOSSARY: Payout). -->
<div class={className}>
	<div class="flex gap-2" role="img" aria-label="Cash and bonus dividend per fiscal year">
		{#each shown as y (y.year)}
			{@const total = (y.cash ?? 0) + (y.bonus ?? 0)}
			{@const missing = y.payout === 'not recorded'}
			<div class="min-w-0 flex-1 text-center text-xs text-muted-foreground tabular-nums">
				<!-- The area has one height for every year, so the bars share a baseline. -->
				<div class="flex h-36 flex-col justify-end">
					<span class="mb-1 max-sm:text-[11px]">{missing ? '' : share(total)}</span>
					<div
						class="flex w-full shrink-0 flex-col-reverse overflow-hidden {missing
							? 'border-t border-dashed border-muted-foreground'
							: 'rounded-t'}"
						style="height: {missing ? 1 : (total / max) * BAR}px"
						title={missing ? 'Not recorded' : `Cash ${pct(y.cash)} · Bonus ${pct(y.bonus)}`}
					>
						<div
							class="bg-foreground"
							style="height: {total ? ((y.cash ?? 0) / total) * 100 : 0}%"
						></div>
						<div
							class="bg-muted-foreground/40"
							style="height: {total ? ((y.bonus ?? 0) / total) * 100 : 0}%"
						></div>
					</div>
				</div>
				<span class="mt-1 block"
					><span class="max-sm:hidden">{y.year.slice(0, 2)}</span>{y.year.slice(2)}</span
				>
			</div>
		{/each}
	</div>
	<p class="mt-2 text-xs text-muted-foreground">
		<span class="inline-block size-2 bg-foreground"></span> cash
		<span class="ml-3 inline-block size-2 bg-muted-foreground/40"></span> bonus, % of par · dashed: not
		recorded
	</p>
	<!-- A phone has no hover for the split; from sm the fiscal-year table is in view. -->
	<table class="mt-4 w-full text-sm tabular-nums sm:hidden">
		<thead class="text-xs text-muted-foreground">
			<tr class="border-b border-border">
				<th class="py-2 text-left font-normal">FY</th>
				<th class="py-2 text-right font-normal">Cash</th>
				<th class="py-2 text-right font-normal">Bonus</th>
			</tr>
		</thead>
		<tbody>
			{#each shown.toReversed() as y (y.year)}
				<tr class="border-b border-border/50">
					<td class="py-1.5">{y.year}</td>
					{#each [y.cash, y.bonus] as part, i (i)}
						<td class="py-1.5 text-right">{pct(part ?? (y.payout === 'none' ? 0 : undefined))}</td>
					{/each}
				</tr>
			{/each}
		</tbody>
	</table>
</div>
