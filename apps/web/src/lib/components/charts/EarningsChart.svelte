<script lang="ts">
	import type { Quarter } from '#lib/gen/ntx/v1/story_pb.js';

	interface Props {
		quarters: Quarter[];
		class?: string;
	}

	let { quarters, class: className = '' }: Props = $props();

	// Eight quarters on wide screens; the CSS below hides the oldest four on phones.
	let shown = $derived(quarters.slice(-8));
	// Profits rise from the zero line and losses fall below it, on one scale.
	let maxProfit = $derived(Math.max(...shown.map((q) => q.profit), 0));
	let maxLoss = $derived(Math.max(...shown.map((q) => -q.profit), 0));
	let span = $derived(maxProfit + maxLoss || 1);
	let zero = $derived((maxLoss / span) * 100); // height of the zero line, in percent

	function crore(rs: number): string {
		return (rs / 1e7).toFixed(1);
	}
</script>

{#if shown.length > 0}
	<div class={className}>
		<div class="flex items-end gap-2">
			{#each shown as q, i (q.period)}
				<div
					class="min-w-0 flex-1 flex-col items-center justify-end text-center {i < shown.length - 4
						? 'hidden sm:flex'
						: 'flex'}"
					title="{q.period}: profit Rs {crore(q.profit)} Cr{q.isMonsoon ? ', monsoon quarter' : ''}"
				>
					<span class="mb-1 min-h-[3.75em] text-[11px] leading-tight text-chart-4">{q.label}</span>
					<span class="text-[11px] tabular-nums {q.profit < 0 ? 'text-negative' : ''}">
						{q.profit < 0 ? '▼ ' : ''}{crore(q.profit)}
					</span>
					<div class="relative h-40 w-full">
						{#if maxLoss > 0}
							<!-- Drawn per column and into the gaps, so it reads as one line. -->
							<div
								class="absolute -inset-x-1 border-t border-foreground/60"
								style="bottom: {zero}%"
								aria-hidden="true"
							></div>
						{/if}
						<div
							class="absolute inset-x-0 mx-auto max-w-9 {q.profit < 0
								? 'rounded-b bg-negative/70'
								: q.isMonsoon
									? 'rounded-t bg-positive/40'
									: 'rounded-t bg-positive/80'}"
							style="{q.profit < 0 ? `top: ${100 - zero}%` : `bottom: ${zero}%`}; height: {Math.max(
								(Math.abs(q.profit) / span) * 100,
								1
							)}%"
						></div>
					</div>
					<span class="mt-1 text-[11px] text-muted-foreground">{q.period}</span>
					<span class="text-[11px] text-muted-foreground tabular-nums">
						{q.eps !== undefined ? `EPS ${q.eps.toFixed(2)}` : ''}
					</span>
				</div>
			{/each}
		</div>
		<p class="mt-3 text-xs text-muted-foreground">
			Quarter-only net profit in Rs crore, derived from year-to-date filings. EPS is for the
			quarter.{shown.some((q) => q.isMonsoon)
				? ' Lighter bars are monsoon quarters.'
				: ''}{maxLoss > 0 ? ' Losses are below the zero line.' : ''}
		</p>
	</div>
{:else}
	<div
		class="flex h-[280px] items-center justify-center rounded-xl border border-dashed border-border"
	>
		<p class="text-sm text-muted-foreground">No earnings data available</p>
	</div>
{/if}
