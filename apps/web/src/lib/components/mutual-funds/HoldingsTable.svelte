<script lang="ts">
	import type { Holdings, Holding } from '#lib/types/fund.js';
	import { SECTOR_LABELS } from '#lib/types/fund.js';
	import { SvelteSet } from 'svelte/reactivity';
	import ChevronDown from '@lucide/svelte/icons/chevron-down';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';

	interface Props {
		holdings: Holdings;
		netAssets: number;
	}

	let { holdings, netAssets }: Props = $props();

	// Track expanded sectors
	const expandedSectors = new SvelteSet<string>();

	interface SectorGroup {
		key: keyof Holdings;
		label: string;
		items: Holding[];
		total: number;
		percent: number;
	}

	// Group holdings by sector
	let sectorGroups = $derived.by((): SectorGroup[] => {
		const groups: SectorGroup[] = [];

		for (const [key, items] of Object.entries(holdings)) {
			if (!Array.isArray(items) || items.length === 0) continue;

			const total = items.reduce((sum, item) => sum + item.value, 0);
			groups.push({
				key: key as keyof Holdings,
				label: SECTOR_LABELS[key as keyof Holdings] || key,
				items: [...items].sort((a, b) => b.value - a.value),
				total,
				percent: (total / netAssets) * 100
			});
		}

		return groups.sort((a, b) => b.total - a.total);
	});

	function toggleSector(key: string) {
		if (expandedSectors.has(key)) {
			expandedSectors.delete(key);
		} else {
			expandedSectors.add(key);
		}
	}

	function fmtValue(value: number): string {
		if (value >= 10_000_000) return `${(value / 10_000_000).toFixed(2)} Cr`;
		if (value >= 100_000) return `${(value / 100_000).toFixed(2)} L`;
		return value.toLocaleString('en-NP');
	}

	function fmtUnits(units: number | undefined): string {
		if (!units) return '-';
		return units.toLocaleString('en-NP');
	}
	let maxPercent = $derived(Math.max(...sectorGroups.map((g) => g.percent), 1));
</script>

<div>
	<h2 class="font-serif text-2xl font-medium">Holdings by sector</h2>

	<div class="mt-4">
		{#each sectorGroups as group (group.key)}
			{@const isExpanded = expandedSectors.has(group.key)}
			<div class="border-b border-border/50 last:border-0">
				<!-- Sector Header -->
				<button
					class="-mx-2 flex w-[calc(100%+1rem)] items-center gap-2 rounded-md px-2 py-3 text-left transition-colors hover:bg-accent/40 sm:gap-3"
					onclick={() => toggleSector(group.key)}
					aria-expanded={isExpanded}
				>
					{#if isExpanded}
						<ChevronDown class="size-4 shrink-0 text-muted-foreground" />
					{:else}
						<ChevronRight class="size-4 shrink-0 text-muted-foreground" />
					{/if}

					<span class="min-w-0 flex-1 truncate text-sm font-medium sm:text-base">{group.label}</span
					>

					<!-- The share as a bar, scaled to the largest sector so the small ones still show. -->
					<span
						class="hidden h-1.5 w-32 overflow-hidden rounded-full bg-muted sm:block"
						aria-hidden="true"
					>
						<span
							class="block h-full bg-foreground/60"
							style="width: {(group.percent / maxPercent) * 100}%"
						></span>
					</span>

					<span class="hidden text-sm text-muted-foreground tabular-nums sm:inline">
						{group.items.length}
						{group.items.length === 1 ? 'holding' : 'holdings'}
					</span>

					<span class="w-14 text-right text-sm font-medium tabular-nums sm:w-20">
						{group.percent.toFixed(1)}%
					</span>

					<span class="hidden w-24 text-right text-sm text-muted-foreground tabular-nums sm:inline">
						{fmtValue(group.total)}
					</span>
				</button>

				<!-- Holdings List -->
				{#if isExpanded}
					<div class="mb-3 rounded-md bg-background/60">
						<!-- Mobile: Card layout -->
						<div class="sm:hidden">
							{#each group.items as item, i (item.name + i)}
								<div class="flex items-start justify-between gap-2 px-3 py-2">
									<span class="text-sm">{item.name}</span>
									<span class="shrink-0 text-sm text-muted-foreground tabular-nums">
										{fmtValue(item.value)}
									</span>
								</div>
							{/each}
						</div>

						<!-- Desktop: Table layout -->
						<table class="hidden w-full text-sm sm:table">
							<thead>
								<tr class="border-b border-border text-xs text-muted-foreground">
									<th class="px-4 py-2 text-left font-medium">Company</th>
									<th class="px-4 py-2 text-right font-medium">Units</th>
									<th class="px-4 py-2 text-right font-medium">Value</th>
									<th class="w-20 px-4 py-2 text-right font-medium">%</th>
								</tr>
							</thead>
							<tbody>
								{#each group.items as item, i (item.name + i)}
									<tr class="hover:bg-accent/30">
										<td class="px-4 py-2">{item.name}</td>
										<td class="px-4 py-2 text-right text-muted-foreground tabular-nums">
											{fmtUnits(item.units)}
										</td>
										<td class="px-4 py-2 text-right tabular-nums">
											{fmtValue(item.value)}
										</td>
										<td class="px-4 py-2 text-right text-muted-foreground tabular-nums">
											{((item.value / netAssets) * 100).toFixed(2)}%
										</td>
									</tr>
								{/each}
							</tbody>
						</table>
					</div>
				{/if}
			</div>
		{/each}
	</div>
</div>
