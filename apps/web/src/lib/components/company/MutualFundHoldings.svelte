<script lang="ts">
	import type { FundHolding } from '#lib/fund-holdings.js';

	interface Props {
		holdings: FundHolding[];
	}

	let { holdings }: Props = $props();

	// Get max value for scaling bars
	let maxValue = $derived(Math.max(...holdings.map((h) => h.value)));

	let hasUnits = $derived(holdings.some((h) => (h.units ?? 0) > 0));

	function fmtValue(value: number): string {
		if (value >= 10_000_000) return `${(value / 10_000_000).toFixed(2)} Cr`;
		if (value >= 100_000) return `${(value / 100_000).toFixed(2)} L`;
		return value.toLocaleString('en-NP');
	}
</script>

{#if holdings.length > 0}
	<div>
		<p class="mb-4 text-sm text-muted-foreground">
			Open-ended funds, from the latest NAV reports.{hasUnits ? '' : ' Units not recorded.'}
		</p>

		<!-- Horizontal Bar Chart -->
		<div class="overflow-x-auto">
			<div class="space-y-3 sm:min-w-[36rem]">
				{#each holdings as holding (holding.fundSymbol)}
					{@const barWidth = (holding.value / maxValue) * 100}
					<a href="/mutual-funds/{holding.fundSymbol}" class="group flex items-center gap-3">
						<!-- Fund Symbol -->
						<span
							class="w-16 shrink-0 text-sm font-medium transition-colors group-hover:text-primary"
						>
							{holding.fundSymbol}
						</span>

						<!-- Bar -->
						<div class="relative h-6 flex-1">
							<div
								class="absolute inset-y-0 left-0 rounded bg-orange-400 transition-all group-hover:bg-orange-300"
								style="width: {barWidth}%"
							></div>
						</div>

						<!-- Value -->
						<span class="w-20 shrink-0 text-right text-sm text-muted-foreground tabular-nums">
							{fmtValue(holding.value)}
						</span>
						<span
							class="hidden w-28 shrink-0 text-right text-xs text-muted-foreground tabular-nums sm:block"
						>
							{holding.units ? `${holding.units.toLocaleString('en-NP')} units` : ''}
						</span>
						<span
							class="hidden w-24 shrink-0 text-right text-xs text-muted-foreground tabular-nums sm:block"
						>
							{holding.percentOfFund.toFixed(2)}% of fund
						</span>
					</a>
				{/each}
			</div>
		</div>
	</div>
{/if}
